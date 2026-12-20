package database

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestNewPool_RejectsInvalidURLWithoutLeakingCredentials(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_POOL_42"
	_, err := NewPool(config.DatabaseConfig{
		URL: "postgres://cairn_runtime:" + marker + "@127.0.0.1:notaport/cairn_gateway",
	}, "gateway")
	if err == nil {
		t.Fatal("NewPool() succeeded with invalid URL")
	}
	if strings.Contains(err.Error(), marker) || strings.Contains(err.Error(), "postgres://") {
		t.Fatalf("NewPool() error leaked credentials: %v", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestSchemaProbe_NilPoolIsUnavailable(t *testing.T) {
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
