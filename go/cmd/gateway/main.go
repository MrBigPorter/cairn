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

	"github.com/MrBigPorter/cairn/go/internal/gateway"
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

	server := gateway.NewServer(cfg, logger, database.NewSchemaProbe(pool, schemaVersion), pool.Close)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := server.ListenAndServe(ctx); err != nil {
		logger.Error("server_exit", "reason", err.Error())
		return 1
	}
	logger.Info("server_stopped")
	return 0
}
