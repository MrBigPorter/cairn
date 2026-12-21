package redaction

import (
	"strings"
	"testing"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: adverse
func TestSanitize_RemovesSecretsAndDatabaseURLs(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_PASSWORD_42"
	const dsn = "postgres://cairn_runtime:" + marker + "@db.internal:5432/cairn_gateway?sslmode=require"

	input := "connect failed: " + dsn + " password=" + marker + " bearer=Bearer abc.def.ghi"
	got := Sanitize(input, marker)

	for _, forbidden := range []string{marker, dsn, "abc.def.ghi"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("Sanitize() leaked %q in %q", forbidden, got)
		}
	}
	if !strings.Contains(got, "[REDACTED]") {
		t.Errorf("Sanitize() = %q, want redaction marker", got)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestIsSensitiveKey(t *testing.T) {
	sensitive := []string{"password", "DATABASE_URL", "dsn", "api_key", "authorization", "internal_token", "client_secret"}
	for _, key := range sensitive {
		if !IsSensitiveKey(key) {
			t.Errorf("IsSensitiveKey(%q) = false, want true", key)
		}
	}
	notSensitive := []string{
		"request_id", "status", "service", "duration_ms", "error_code", "version",
		"api_key_id", "app_id", "principal_id", "participant_id", "principal_type", "provider", "issuer", "scopes",
	}
	for _, key := range notSensitive {
		if IsSensitiveKey(key) {
			t.Errorf("IsSensitiveKey(%q) = true, want false", key)
		}
	}
}
