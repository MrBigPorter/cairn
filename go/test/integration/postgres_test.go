package integration_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

type integrationDB struct {
	gorm    *gorm.DB
	closeFn func()
}

func (d *integrationDB) Close() {
	if d == nil || d.closeFn == nil {
		return
	}
	d.closeFn()
}

func (d *integrationDB) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return d.gorm.WithContext(ctx).Raw(query, args...).Row()
}

func (d *integrationDB) Exec(ctx context.Context, query string, args ...any) error {
	return d.gorm.WithContext(ctx).Exec(query, args...).Error
}

func requireTestDatabaseURL() (string, error) {
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		return "", errors.New("TEST_DATABASE_URL is not set; PostgreSQL integration tests require it")
	}
	return raw, nil
}

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	raw, err := requireTestDatabaseURL()
	if err != nil {
		t.Skipf("skipping PostgreSQL integration test: %v", err)
	}
	return raw
}

func openIntegrationDB(databaseURL, applicationName string) (*integrationDB, error) {
	db, closeFn, err := database.Open(testDatabaseConfig(databaseURL), applicationName)
	if err != nil {
		return nil, err
	}
	return &integrationDB{gorm: db, closeFn: closeFn}, nil
}

func newIntegrationDB(t *testing.T, databaseURL, applicationName string) *integrationDB {
	t.Helper()
	db, err := openIntegrationDB(databaseURL, applicationName)
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

func createTempDatabase(t *testing.T, maintenanceURL string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	maintenance, err := openIntegrationDB(maintenanceURL, "test-maintenance")
	if err != nil {
		t.Fatalf("open maintenance database: %v", err)
	}
	defer maintenance.Close()

	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatalf("generate database name: %v", err)
	}
	dbName := "cairn_test_" + hex.EncodeToString(random[:])
	if err := maintenance.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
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
		cleanupDB, err := openIntegrationDB(maintenanceURL, "test-maintenance-cleanup")
		if err != nil {
			t.Logf("cleanup connect failed for %s: %v", dbName, err)
			return
		}
		defer cleanupDB.Close()
		if err := cleanupDB.Exec(cleanupCtx, "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)"); err != nil {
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

func TestRequireTestDatabaseURL_ExplicitlyFailsWhenUnset(t *testing.T) {
	t.Setenv("TEST_DATABASE_URL", "")
	_, err := requireTestDatabaseURL()
	if err == nil {
		t.Fatal("requireTestDatabaseURL() error = nil, want explicit failure")
	}
	if !strings.Contains(err.Error(), "TEST_DATABASE_URL") {
		t.Fatalf("requireTestDatabaseURL() error = %v, want TEST_DATABASE_URL message", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestGatewayMigrations_ApplyProbeRollbackAndReapply(t *testing.T) {
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	ctx := t.Context()

	db, closeDB, err := database.Open(testDatabaseConfig(dbURL), "gateway-test")
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	defer closeDB()

	expectedVersion, err := gatewaymigrations.LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion() error = %v", err)
	}
	probe := database.NewSchemaProbe(db, expectedVersion)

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

	mismatchProbe := database.NewSchemaProbe(db, expectedVersion+1)
	if err := mismatchProbe.Check(ctx); !errors.Is(err, database.ErrSchemaVersionMismatch) {
		t.Fatalf("probe with mismatched expected version = %v, want ErrSchemaVersionMismatch", err)
	}

	if err := db.WithContext(ctx).Exec("UPDATE schema_migrations SET dirty = true").Error; err != nil {
		t.Fatalf("mark dirty: %v", err)
	}
	if err := probe.Check(ctx); !errors.Is(err, database.ErrSchemaDirty) {
		t.Fatalf("probe dirty = %v, want ErrSchemaDirty", err)
	}
	if err := db.WithContext(ctx).Exec("UPDATE schema_migrations SET dirty = false").Error; err != nil {
		t.Fatalf("clear dirty: %v", err)
	}

	for query, want := range map[string]string{
		"SHOW statement_timeout":                   "5s",
		"SHOW lock_timeout":                        "2s",
		"SHOW idle_in_transaction_session_timeout": "10s",
		"SHOW application_name":                    "gateway-test",
	} {
		var got string
		if err := db.WithContext(ctx).Raw(query).Scan(&got).Error; err != nil {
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

	closeDB()
	if err := probe.Check(ctx); !errors.Is(err, database.ErrDatabaseUnavailable) {
		t.Fatalf("probe with closed database = %v, want ErrDatabaseUnavailable", err)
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

	db := newIntegrationDB(t, dbURL, "gateway-test")

	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name = 'should_rollback'
	)`).Scan(&exists); err != nil {
		t.Fatalf("check partial table: %v", err)
	}
	if exists {
		t.Fatal("failed migration left partial table behind")
	}

	probe := database.NewSchemaProbe(db.gorm, 1)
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
