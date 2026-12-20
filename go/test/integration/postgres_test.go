package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}
	return raw
}

func createTempDatabase(t *testing.T, maintenanceURL string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	maintenance, err := pgxpool.New(ctx, maintenanceURL)
	if err != nil {
		t.Fatalf("connect maintenance database: %v", err)
	}
	defer maintenance.Close()

	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatalf("generate database name: %v", err)
	}
	dbName := "cairn_test_" + hex.EncodeToString(random[:])
	if _, err := maintenance.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatalf("create test database %s: %v", dbName, err)
	}

	parsed, err := url.Parse(maintenanceURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	parsed.Path = "/" + dbName

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		cleanupPool, err := pgxpool.New(cleanupCtx, maintenanceURL)
		if err != nil {
			t.Logf("cleanup connect failed for %s: %v", dbName, err)
			return
		}
		defer cleanupPool.Close()
		if _, err := cleanupPool.Exec(cleanupCtx, "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)"); err != nil {
			t.Logf("cleanup drop database %s failed: %v", dbName, err)
		}
	})
	return parsed.String()
}

func testDatabaseConfig(databaseURL string) config.DatabaseConfig {
	return config.DatabaseConfig{
		URL:                    databaseURL,
		ConnectTimeout:         5 * time.Second,
		MaxConns:               5,
		MinConns:               1,
		ConnMaxLifetime:        5 * time.Minute,
		StatementTimeout:       5 * time.Second,
		LockTimeout:            2 * time.Second,
		IdleTransactionTimeout: 10 * time.Second,
	}
}

func schemaNotReady(err error) bool {
	return errors.Is(err, database.ErrSchemaNotInitialized) ||
		errors.Is(err, database.ErrSchemaDirty) ||
		errors.Is(err, database.ErrSchemaVersionMismatch)
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestGatewayMigrations_ApplyProbeRollbackAndReapply(t *testing.T) {
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	ctx := t.Context()

	pool, err := database.NewPool(testDatabaseConfig(dbURL), "gateway-test")
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}
	defer pool.Close()

	expectedVersion, err := gatewaymigrations.LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion() error = %v", err)
	}
	probe := database.NewSchemaProbe(pool, expectedVersion)

	if err := probe.Check(ctx); !errors.Is(err, database.ErrSchemaNotInitialized) {
		t.Fatalf("probe before migration = %v, want ErrSchemaNotInitialized", err)
	}

	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("second MigrateUp() must be idempotent: %v", err)
	}
	if err := probe.Check(ctx); err != nil {
		t.Fatalf("probe after migration = %v, want nil", err)
	}

	mismatchProbe := database.NewSchemaProbe(pool, expectedVersion+1)
	if err := mismatchProbe.Check(ctx); !errors.Is(err, database.ErrSchemaVersionMismatch) {
		t.Fatalf("probe with mismatched expected version = %v, want ErrSchemaVersionMismatch", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE schema_migrations SET dirty = true"); err != nil {
		t.Fatalf("mark dirty: %v", err)
	}
	if err := probe.Check(ctx); !errors.Is(err, database.ErrSchemaDirty) {
		t.Fatalf("probe dirty = %v, want ErrSchemaDirty", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE schema_migrations SET dirty = false"); err != nil {
		t.Fatalf("clear dirty: %v", err)
	}

	for query, want := range map[string]string{
		"SHOW statement_timeout":                   "5s",
		"SHOW lock_timeout":                        "2s",
		"SHOW idle_in_transaction_session_timeout": "10s",
		"SHOW application_name":                    "gateway-test",
	} {
		var got string
		if err := pool.QueryRow(ctx, query).Scan(&got); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		if got != want {
			t.Errorf("%s = %q, want %q", query, got, want)
		}
	}

	if err := database.MigrateDownSteps(dbURL, gatewaymigrations.Files, 1); err != nil {
		t.Fatalf("MigrateDownSteps() error = %v", err)
	}
	if err := probe.Check(ctx); !schemaNotReady(err) {
		t.Fatalf("probe after down = %v, want schema not ready", err)
	}
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() after down error = %v", err)
	}
	if err := probe.Check(ctx); err != nil {
		t.Fatalf("probe after re-up = %v, want nil", err)
	}

	pool.Close()
	if err := probe.Check(ctx); !errors.Is(err, database.ErrDatabaseUnavailable) {
		t.Fatalf("probe with closed pool = %v, want ErrDatabaseUnavailable", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestMigrateUp_FailureLeavesNoPartialSchemaAndBlocksReadiness(t *testing.T) {
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	ctx := t.Context()

	brokenFS := fstest.MapFS{
		"0001_create_partial.up.sql": &fstest.MapFile{
			Data: []byte("CREATE TABLE should_rollback (id integer);\nTHIS IS NOT VALID SQL;\n"),
		},
		"0001_create_partial.down.sql": &fstest.MapFile{
			Data: []byte("DROP TABLE IF EXISTS should_rollback;\n"),
		},
	}
	if err := database.MigrateUp(dbURL, brokenFS); err == nil {
		t.Fatal("MigrateUp() with invalid SQL succeeded, want error")
	}

	pool, err := database.NewPool(testDatabaseConfig(dbURL), "gateway-test")
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}
	defer pool.Close()

	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name = 'should_rollback'
	)`).Scan(&exists); err != nil {
		t.Fatalf("check partial table: %v", err)
	}
	if exists {
		t.Fatal("failed migration left partial table behind")
	}

	probe := database.NewSchemaProbe(pool, 1)
	if err := probe.Check(ctx); !errors.Is(err, database.ErrSchemaDirty) {
		t.Fatalf("probe after failed migration = %v, want ErrSchemaDirty", err)
	}
}

func TestTempDatabaseNameIsSafeIdentifier(t *testing.T) {
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	parsed, err := url.Parse(dbURL)
	if err != nil {
		t.Fatalf("parse temp URL: %v", err)
	}
	if !strings.HasPrefix(parsed.Path, "/cairn_test_") || strings.ContainsAny(parsed.Path, `"'; `) {
		t.Fatalf("unsafe temp database path: %q", parsed.Path)
	}
}
