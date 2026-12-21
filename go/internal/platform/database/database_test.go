package database

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"gorm.io/gorm/logger"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestOpen_RejectsInvalidURLWithoutLeakingCredentials(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_POOL_42"
	db, closeDB, err := Open(config.DatabaseConfig{
		URL: "postgres://cairn_runtime:" + marker + "@127.0.0.1:notaport/cairn_gateway",
	}, "gateway")
	if err == nil {
		t.Fatal("Open() succeeded with invalid URL")
	}
	if db != nil {
		t.Fatal("Open() returned a database handle on error")
	}
	if closeDB != nil {
		t.Fatal("Open() returned a close function on error")
	}
	if strings.Contains(err.Error(), marker) || strings.Contains(err.Error(), "postgres://") {
		t.Fatalf("Open() error leaked credentials: %v", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestOpen_ReturnsLazyGORMHandleWithSilentLoggerAndNoDefaultTransaction(t *testing.T) {
	db, closeDB, err := Open(config.DatabaseConfig{
		URL:            "postgres://cairn_runtime:TEST_SECRET_MARKER_LAZY@127.0.0.1:1/cairn_gateway?sslmode=disable",
		MaxConns:       2,
		ConnectTimeout: 50,
	}, "gateway-test")
	if err != nil {
		t.Fatalf("Open() must be lazy and not require a reachable database: %v", err)
	}
	if db == nil || closeDB == nil {
		t.Fatal("Open() returned nil handle or close function")
	}
	defer closeDB()
	if !db.Config.SkipDefaultTransaction {
		t.Fatal("Open() must disable GORM default transactions")
	}
	if !db.Config.DisableForeignKeyConstraintWhenMigrating {
		t.Fatal("Open() must keep migration constraint handling disabled")
	}
	if db.Logger != logger.Discard {
		t.Fatalf("Open() logger = %T, want silent logger.Discard", db.Logger)
	}
}

// Req: 会话基础与单聊唯一性
// Type: lifecycle
func TestNewCloser_ClosesInOrderAndIsIdempotent(t *testing.T) {
	var (
		mu    sync.Mutex
		order []string
	)
	closeDB := newCloser(
		func() { mu.Lock(); order = append(order, "sql"); mu.Unlock() },
		func() { mu.Lock(); order = append(order, "pool"); mu.Unlock() },
	)
	closeDB()
	closeDB()

	if len(order) != 2 || order[0] != "sql" || order[1] != "pool" {
		t.Fatalf("close order = %v, want [sql pool] exactly once", order)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestSchemaProbe_NilDBIsUnavailable(t *testing.T) {
	probe := NewSchemaProbe(nil, 1)
	if err := probe.Check(context.Background()); !errors.Is(err, ErrDatabaseUnavailable) {
		t.Fatalf("probe.Check() = %v, want ErrDatabaseUnavailable", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestMigrateDownSteps_RejectsNonPositiveSteps(t *testing.T) {
	files := fstest.MapFS{
		"0001_test.up.sql":   &fstest.MapFile{Data: []byte("SELECT 1;")},
		"0001_test.down.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	}
	if err := MigrateDownSteps("postgres://user:pass@127.0.0.1:1/db", files, 0); err == nil {
		t.Fatal("MigrateDownSteps(0) succeeded, want error")
	}
}
