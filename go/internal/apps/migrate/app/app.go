// Package app implements the gateway PostgreSQL migration command.
package app

import (
	"flag"
	"fmt"
	"io"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/redaction"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

// Run executes the migrate command and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configFile := flags.String("config", "", "optional non-secret YAML configuration file")
	dotEnvFile := flags.String("dotenv", "", "optional local dotenv file (ignored in staging/prod)")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	cfg, err := config.LoadMigration(config.Options{ConfigFile: *configFile, DotEnvFile: *dotEnvFile})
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
	if err := database.MigrateUp(cfg.DatabaseURL, gatewaymigrations.Files); err != nil {
		logger.Error("migration_failed", "reason", redaction.Sanitize(err.Error(), cfg.SecretValues()...))
		return 1
	}
	latest, err := gatewaymigrations.LatestVersion()
	if err != nil {
		logger.Error("migration_failed", "reason", err.Error())
		return 1
	}
	logger.Info("migrations_applied", "schema_version", latest)
	return 0
}
