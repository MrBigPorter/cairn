package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	auditadapter "github.com/MrBigPorter/cairn/go/internal/modules/audit/adapter"
	auditrepo "github.com/MrBigPorter/cairn/go/internal/modules/audit/repository"
	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/modules/identity/repository"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/token"
	imadapter "github.com/MrBigPorter/cairn/go/internal/modules/im/adapter"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	imrepo "github.com/MrBigPorter/cairn/go/internal/modules/im/repository"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/redaction"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

// Run executes the gateway command and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gateway", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configFile := flags.String("config", "", "optional non-secret YAML configuration file")
	dotEnvFile := flags.String("dotenv", "", "optional local dotenv file (ignored in staging/prod)")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	cfg, err := config.Load(config.Options{ConfigFile: *configFile, DotEnvFile: *dotEnvFile})
	if err != nil {
		fmt.Fprintln(stderr, redaction.Sanitize(err.Error()))
		return 1
	}
	logger, err := logging.New(logging.Options{
		Level:   cfg.LogLevel,
		Format:  cfg.LogFormat(),
		Service: cfg.ServiceName,
		Output:  stdout,
		Secrets: cfg.SecretValues(),
	})
	if err != nil {
		fmt.Fprintln(stderr, redaction.Sanitize(err.Error(), cfg.SecretValues()...))
		return 1
	}

	schemaVersion, err := gatewaymigrations.LatestVersion()
	if err != nil {
		logger.Error("startup_failed", "stage", "migrations", "reason", err.Error())
		return 1
	}
	db, closeDB, err := database.Open(cfg.Database, cfg.ServiceName, database.WithLogger(logger))
	if err != nil {
		logger.Error("startup_failed", "stage", "database", "reason", err.Error())
		return 1
	}

	options, err := BuildServerOptions(cfg, db)
	if err != nil {
		closeDB()
		logger.Error("startup_failed", "stage", "identity", "reason", err.Error())
		return 1
	}
	server, err := NewServerWithOptions(
		cfg,
		logger,
		database.NewSchemaProbe(db, schemaVersion),
		closeDB,
		options,
	)
	if err != nil {
		closeDB()
		logger.Error("startup_failed", "stage", "server", "reason", err.Error())
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := server.ListenAndServe(ctx); err != nil {
		logger.Error("server_exit", "reason", err.Error())
		return 1
	}
	logger.Info("server_stopped")
	return 0
}

// BuildServerOptions composes the platform identity stack and the IM messaging
// stack for the gateway: token issuer/verifier, assertion verifier,
// repositories, identity exchange use case, B1 authentication middleware, IM
// use-case services, and the protected IM HTTP routes.
func BuildServerOptions(cfg config.Config, db *gorm.DB) (ServerOptions, error) {
	tokens, err := token.New(token.Config{
		SigningKey:         cfg.Auth.SigningKey,
		SigningKeyID:       cfg.Auth.SigningKeyID,
		PreviousVerifyKeys: cfg.Auth.PreviousVerifyKeys,
		TTL:                cfg.Auth.TokenTTL,
	})
	if err != nil {
		return ServerOptions{}, err
	}
	verifier, err := serviceidentity.NewAssertionVerifier(cfg.AppEnv, cfg.Auth.MockIdentityEnabled)
	if err != nil {
		return ServerOptions{}, err
	}
	identities := identityrepo.NewIdentityRepository(db)
	apiKeys := identityrepo.NewAPIKeyRepository(db)
	sources := identityrepo.NewAppIdentitySourceRepository(db)
	participantRepository := imrepo.NewParticipantRepository(db)
	participants := imadapter.NewParticipantAdapter(participantRepository)
	auditSink := auditadapter.NewAuditAdapter()

	exchanger, err := serviceidentity.NewExchangeService(serviceidentity.ExchangeDependencies{
		Verifier:                    verifier,
		IdentityRepository:          identities,
		APIKeyRepository:            apiKeys,
		AppIdentitySourceRepository: sources,
		ParticipantProvisioner:      participants,
		TokenIssuer:                 tokens,
		Transactor:                  identityrepo.NewTransactor(db),
		AuditSink:                   auditSink,
	})
	if err != nil {
		return ServerOptions{}, err
	}
	authService, err := serviceidentity.NewAuthenticationService(serviceidentity.AuthenticationDependencies{
		TokenVerifier:      tokens,
		Identities:         identities,
		Participants:       participants,
		AuditSink:          auditSink,
		RequiredScopes:     []string{identitydomain.ScopeIM},
		RequireParticipant: true,
	})
	if err != nil {
		return ServerOptions{}, err
	}
	protectedAuth, err := identityhandler.Authentication(authService)
	if err != nil {
		return ServerOptions{}, err
	}

	conversationQueries := imrepo.NewConversationQueryRepository(db)
	transactor := imrepo.NewTransactor(db)
	clock := imdomain.SystemClock{}
	ids := imadapter.NewUUIDv7Generator()
	policyAdminAuthorizer, err := serviceim.NewScopePolicyAdminAuthorizer()
	if err != nil {
		return ServerOptions{}, err
	}
	auditEvents := auditrepo.NewAuditEventRepository(db)
	policyAudit := auditadapter.NewPolicyAuditAdapter(auditEvents)
	capabilityPolicyService := serviceim.NewCapabilityPolicyService(
		imrepo.NewCapabilityPolicyRepository(db),
		transactor,
		policyAudit,
		policyAdminAuthorizer,
		clock,
	)
	conversationService := serviceim.NewConversationService(
		participantRepository,
		imrepo.NewConversationRepository(db),
		imrepo.NewConversationCreationRepository(db),
		conversationQueries,
		transactor,
		capabilityPolicyService,
		clock,
		ids,
	)
	messageService := serviceim.NewMessageService(
		imrepo.NewMessageRepository(db),
		conversationQueries,
		transactor,
		capabilityPolicyService,
		serviceim.NoopMessageEventRecorder{},
		clock,
		ids,
	)
	historyService := serviceim.NewMessageHistoryService(
		imrepo.NewMessageHistoryRepository(db),
		conversationQueries,
	)
	imHandler := imhandler.NewHandler(conversationService, messageService, historyService)
	policyHandler := imhandler.NewCapabilityPolicyHandler(capabilityPolicyService, policyAdminAuthorizer)

	return ServerOptions{
		TokenExchanger: exchanger,
		ProtectedAuth:  protectedAuth,
		ProtectedRoutes: []func(*gin.RouterGroup){
			func(group *gin.RouterGroup) {
				imHandler.Register(group)
				policyHandler.Register(group)
			},
		},
	}, nil
}
