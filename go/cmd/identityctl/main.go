// Command identityctl performs controlled operational provisioning of apps,
// identity source allowlists, and named API keys.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/gateway/repository/identity"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/gateway/service/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/redaction"
)

const usageText = `Usage:
  identityctl [--config FILE] [--dotenv FILE] <command> [flags]

Commands:
  create-app   --code CODE --name NAME
  disable-app  --code CODE
  add-source   --app APP --provider PROVIDER --issuer ISSUER
  issue-key    --app APP --name NAME --scopes comma,separated
  revoke-key   --app APP --name NAME

The command reads GATEWAY_MIGRATION_DATABASE_URL (or --config/--dotenv) and
writes only key_prefix and SHA-256 key_hash. The issue-key plaintext is printed
to stdout exactly once and must be stored by the operator; it is never persisted.
`

type provisioner interface {
	CreateApp(ctx context.Context, code, name string) (identitydomain.App, error)
	DisableApp(ctx context.Context, code string) (identitydomain.App, error)
	AddIdentitySource(ctx context.Context, appCode, provider, issuer string) (identitydomain.AppIdentitySource, error)
	IssueAPIKey(ctx context.Context, appCode, name string, scopes []string) (serviceidentity.IssuedAPIKey, error)
	RevokeAPIKey(ctx context.Context, appCode, name string) (identitydomain.APIKey, error)
}

type provisionerSession struct {
	Provisioner provisioner
	Close       func()
	Secrets     []string
}

type provisionerFactory func(opts config.Options) (provisionerSession, error)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithFactory(args, stdout, stderr, openProvisioner)
}

func openProvisioner(opts config.Options) (provisionerSession, error) {
	cfg, err := config.LoadMigration(opts)
	if err != nil {
		return provisionerSession{}, err
	}
	pool, err := database.NewPool(config.DatabaseConfig{
		URL:              cfg.DatabaseURL,
		ConnectTimeout:   5 * time.Second,
		MaxConns:         2,
		StatementTimeout: 5 * time.Second,
		LockTimeout:      2 * time.Second,
	}, "identityctl")
	if err != nil {
		return provisionerSession{}, err
	}
	service, err := serviceidentity.NewProvisioningService(serviceidentity.ProvisioningDependencies{
		Repository: identityrepo.NewProvisioningRepository(pool),
	})
	if err != nil {
		pool.Close()
		return provisionerSession{}, err
	}
	return provisionerSession{
		Provisioner: service,
		Close:       pool.Close,
		Secrets:     cfg.SecretValues(),
	}, nil
}

func runWithFactory(args []string, stdout, stderr io.Writer, factory provisionerFactory) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return 0
	case "create-app", "disable-app", "add-source", "issue-key", "revoke-key":
	default:
		fmt.Fprintf(stderr, "identityctl: unknown command %q\n\n%s", args[0], usageText)
		return 2
	}

	command := args[0]
	flags := flag.NewFlagSet("identityctl "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	configFile := flags.String("config", "", "optional non-secret YAML configuration file")
	dotEnvFile := flags.String("dotenv", "", "optional local dotenv file (ignored in staging/prod)")

	var code, name, app, provider, issuer, scopesRaw *string
	switch command {
	case "create-app":
		code = flags.String("code", "", "app code slug")
		name = flags.String("name", "", "app display name")
	case "disable-app":
		code = flags.String("code", "", "app code slug")
	case "add-source":
		app = flags.String("app", "", "app code slug")
		provider = flags.String("provider", "", "identity provider slug")
		issuer = flags.String("issuer", "", "identity issuer slug")
	case "issue-key":
		app = flags.String("app", "", "app code slug")
		name = flags.String("name", "", "unique key name within the app")
		scopesRaw = flags.String("scopes", "", "comma-separated allowed scopes, e.g. im")
	case "revoke-key":
		app = flags.String("app", "", "app code slug")
		name = flags.String("name", "", "key name within the app")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "identityctl: unexpected arguments: %s\n", strings.Join(flags.Args(), " "))
		return 2
	}
	if err := requireFlags(map[string]*string{
		"code": code, "name": name, "app": app, "provider": provider, "issuer": issuer, "scopes": scopesRaw,
	}); err != nil {
		fmt.Fprintf(stderr, "identityctl %s: %v\n", command, err)
		return 2
	}
	var scopes []string
	if command == "issue-key" {
		parsed, err := parseScopes(*scopesRaw)
		if err != nil {
			fmt.Fprintf(stderr, "identityctl issue-key: %v\n", err)
			return 2
		}
		scopes = parsed
	}

	session, err := factory(config.Options{ConfigFile: *configFile, DotEnvFile: *dotEnvFile})
	if err != nil {
		fmt.Fprintln(stderr, redaction.Sanitize(err.Error()))
		return 1
	}
	if session.Close != nil {
		defer session.Close()
	}
	if session.Provisioner == nil {
		fmt.Fprintln(stderr, "identityctl: provisioning session is unavailable")
		return 1
	}

	ctx := context.Background()
	var output any
	switch command {
	case "create-app":
		result, err := session.Provisioner.CreateApp(ctx, *code, *name)
		if err != nil {
			return reportError(stderr, session.Secrets, err)
		}
		output = appOutput(result)
	case "disable-app":
		result, err := session.Provisioner.DisableApp(ctx, *code)
		if err != nil {
			return reportError(stderr, session.Secrets, err)
		}
		output = appOutput(result)
	case "add-source":
		result, err := session.Provisioner.AddIdentitySource(ctx, *app, *provider, *issuer)
		if err != nil {
			return reportError(stderr, session.Secrets, err)
		}
		output = struct {
			AppID    string `json:"app_id"`
			Provider string `json:"provider"`
			Issuer   string `json:"issuer"`
		}{AppID: result.AppID, Provider: result.Provider, Issuer: result.Issuer}
	case "issue-key":
		result, err := session.Provisioner.IssueAPIKey(ctx, *app, *name, scopes)
		if err != nil {
			return reportError(stderr, session.Secrets, err)
		}
		output = struct {
			ID        string   `json:"id"`
			AppID     string   `json:"app_id"`
			Name      string   `json:"name"`
			KeyPrefix string   `json:"key_prefix"`
			Scopes    []string `json:"scopes"`
			Status    string   `json:"status"`
			APIKey    string   `json:"api_key"`
		}{
			ID:        result.APIKey.ID,
			AppID:     result.APIKey.AppID,
			Name:      result.APIKey.Name,
			KeyPrefix: result.APIKey.KeyPrefix,
			Scopes:    result.APIKey.Scopes,
			Status:    string(result.APIKey.Status),
			APIKey:    result.RawKey,
		}
	case "revoke-key":
		result, err := session.Provisioner.RevokeAPIKey(ctx, *app, *name)
		if err != nil {
			return reportError(stderr, session.Secrets, err)
		}
		revokedAt := ""
		if result.RevokedAt != nil {
			revokedAt = result.RevokedAt.UTC().Format(time.RFC3339)
		}
		output = struct {
			ID        string   `json:"id"`
			AppID     string   `json:"app_id"`
			Name      string   `json:"name"`
			KeyPrefix string   `json:"key_prefix"`
			Scopes    []string `json:"scopes"`
			Status    string   `json:"status"`
			RevokedAt string   `json:"revoked_at"`
		}{
			ID:        result.ID,
			AppID:     result.AppID,
			Name:      result.Name,
			KeyPrefix: result.KeyPrefix,
			Scopes:    result.Scopes,
			Status:    string(result.Status),
			RevokedAt: revokedAt,
		}
	}

	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintf(stderr, "identityctl: encode output: %v\n", err)
		return 1
	}
	return 0
}

func appOutput(app identitydomain.App) any {
	return struct {
		ID     string `json:"id"`
		Code   string `json:"code"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}{ID: app.ID, Code: app.Code, Name: app.Name, Status: string(app.Status)}
}

func requireFlags(values map[string]*string) error {
	var missing []string
	for name, value := range values {
		if value == nil {
			continue
		}
		if strings.TrimSpace(*value) == "" {
			missing = append(missing, "--"+name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required flag(s): %s", strings.Join(missing, ", "))
	}
	return nil
}

func parseScopes(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	scopes := make([]string, 0, len(parts))
	for _, part := range parts {
		scope := strings.TrimSpace(part)
		if scope == "" {
			return nil, fmt.Errorf("--scopes must be a comma-separated list of non-empty scopes")
		}
		scopes = append(scopes, scope)
	}
	if len(scopes) == 0 {
		return nil, fmt.Errorf("--scopes must not be empty")
	}
	return scopes, nil
}

func reportError(stderr io.Writer, secrets []string, err error) int {
	fmt.Fprintln(stderr, redaction.Sanitize(err.Error(), secrets...))
	return 1
}
