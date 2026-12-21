// Command gateway runs the Cairn IM gateway process.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/gateway"
	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/gateway/middleware"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/gateway/repository/identity"
	imrepo "github.com/MrBigPorter/cairn/go/internal/gateway/repository/im"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/gateway/service/identity"
	"github.com/MrBigPorter/cairn/go/internal/gateway/token"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/redaction"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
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
		Output:  os.Stdout,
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
	pool, err := database.NewPool(cfg.Database, cfg.ServiceName)
	if err != nil {
		logger.Error("startup_failed", "stage", "database", "reason", err.Error())
		return 1
	}

	options, err := buildServerOptions(cfg, pool)
	if err != nil {
		pool.Close()
		logger.Error("startup_failed", "stage", "identity", "reason", err.Error())
		return 1
	}
	server, err := gateway.NewServerWithOptions(
		cfg,
		logger,
		database.NewSchemaProbe(pool, schemaVersion),
		pool.Close,
		options,
	)
	if err != nil {
		pool.Close()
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

// buildServerOptions composes the platform identity stack for the gateway:
// token issuer/verifier, assertion verifier, repositories, exchange use case,
// and the B1 IM authentication middleware.
func buildServerOptions(cfg config.Config, pool *pgxpool.Pool) (gateway.ServerOptions, error) {
	tokens, err := token.New(token.Config{
		SigningKey:         cfg.Auth.SigningKey,
		SigningKeyID:       cfg.Auth.SigningKeyID,
		PreviousVerifyKeys: cfg.Auth.PreviousVerifyKeys,
		TTL:                cfg.Auth.TokenTTL,
	})
	if err != nil {
		return gateway.ServerOptions{}, err
	}
	verifier, err := serviceidentity.NewAssertionVerifier(cfg.AppEnv, cfg.Auth.MockIdentityEnabled)
	if err != nil {
		return gateway.ServerOptions{}, err
	}
	identities := identityrepo.NewIdentityRepository(pool)
	apiKeys := identityrepo.NewAPIKeyRepository(pool)
	sources := identityrepo.NewAppIdentitySourceRepository(pool)
	participants := imrepo.NewParticipantRepository(pool)

	exchanger, err := serviceidentity.NewExchangeService(serviceidentity.ExchangeDependencies{
		Verifier:                    verifier,
		IdentityRepository:          identities,
		APIKeyRepository:            apiKeys,
		AppIdentitySourceRepository: sources,
		ParticipantProvisioner:      participants,
		TokenIssuer:                 tokens,
		Transactor:                  identityrepo.NewTransactor(database.NewTxManager(pool)),
	})
	if err != nil {
		return gateway.ServerOptions{}, err
	}
	protectedAuth, err := middleware.Authentication(middleware.AuthDependencies{
		TokenVerifier:      tokens,
		Identities:         identities,
		Participants:       participants,
		RequiredScopes:     []string{identitydomain.ScopeIM},
		RequireParticipant: true,
	})
	if err != nil {
		return gateway.ServerOptions{}, err
	}
	return gateway.ServerOptions{
		TokenExchanger: exchanger,
		ProtectedAuth:  protectedAuth,
	}, nil
}
