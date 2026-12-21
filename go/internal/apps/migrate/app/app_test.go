package app

import (
	"bytes"
	"strings"
	"testing"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("LOG_LEVEL", "verbose")
	t.Setenv("GATEWAY_MIGRATION_DATABASE_URL", "postgres://cairn_migrator:TEST_SECRET_MARKER_42@127.0.0.1:5432/cairn_gateway?sslmode=disable")

	var stdout, stderr bytes.Buffer
	code := Run(nil, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "LOG_LEVEL") {
		t.Fatalf("stderr missing failing key: %s", stderr.String())
	}
	if strings.Contains(stderr.String(), "TEST_SECRET_MARKER_42") || strings.Contains(stderr.String(), "postgres://") {
		t.Fatalf("stderr leaked secret: %s", stderr.String())
	}
}
