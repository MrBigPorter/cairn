package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestNew_JSONLoggerRedactsSensitiveFieldsAndSecrets(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_LOG_42"
	const dsn = "postgres://cairn_runtime:" + marker + "@db.internal:5432/cairn_gateway?sslmode=require"
	var buf bytes.Buffer
	logger, err := New(Options{
		Level:   "info",
		Format:  "json",
		Service: "gateway",
		Output:  &buf,
		Secrets: []string{marker, dsn},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Error("request_failed",
		"req_id", "req-123",
		"password", marker,
		"database_url", dsn,
		"reason", "dial failed: "+dsn,
		"status", 503,
	)

	raw := buf.String()
	for _, forbidden := range []string{marker, dsn} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("log output leaked %q: %s", forbidden, raw)
		}
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		t.Fatalf("log output is not valid JSON: %v\n%s", err, raw)
	}
	if entry["service"] != "gateway" {
		t.Errorf("service = %v, want gateway", entry["service"])
	}
	if entry["req_id"] != "req-123" {
		t.Errorf("req_id = %v, want req-123", entry["req_id"])
	}
	if entry["status"] != float64(503) {
		t.Errorf("status = %v, want 503", entry["status"])
	}
	if _, ok := entry["ts"]; !ok {
		t.Errorf("log entry missing ts field: %s", raw)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestNew_AuditLoggerKeepsSafeIDsAndRedactsSecrets(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_AUDIT_77"
	var buf bytes.Buffer
	logger, err := New(Options{
		Level:   "info",
		Format:  "json",
		Service: "gateway",
		Output:  &buf,
		Secrets: []string{marker},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info("identity_token_exchange",
		"event", "identity_token_exchange",
		"req_id", "req-audit-1",
		"api_key_id", "key-123",
		"principal_id", "principal-456",
		"api_key", marker,
		"access_token", "issued-"+marker,
		"authorization", "Bearer "+marker,
	)
	raw := buf.String()
	if strings.Contains(raw, marker) {
		t.Fatalf("audit log leaked marker: %s", raw)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &entry); err != nil {
		t.Fatalf("invalid JSON log: %v\n%s", err, raw)
	}
	if entry["api_key_id"] != "key-123" {
		t.Fatalf("api_key_id = %v, want key-123 (must not be redacted)", entry["api_key_id"])
	}
	if entry["principal_id"] != "principal-456" {
		t.Fatalf("principal_id = %v, want principal-456", entry["principal_id"])
	}
	for _, key := range []string{"api_key", "access_token", "authorization"} {
		if entry[key] != "[REDACTED]" {
			t.Fatalf("%s = %v, want [REDACTED]", key, entry[key])
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestNew_DevLoggerUsesTextFormat(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(Options{Level: "debug", Format: "text", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	logger.Info("server_started", "addr", "127.0.0.1:8080")
	if strings.HasPrefix(strings.TrimSpace(buf.String()), "{") {
		t.Fatalf("dev logger unexpectedly emitted JSON: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "server_started") {
		t.Fatalf("dev logger missing event: %s", buf.String())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestContextLoggerRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(Options{Level: "info", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx := WithLogger(t.Context(), logger.With("req_id", "req-ctx"))
	FromContext(ctx).Info("from_context")
	if !strings.Contains(buf.String(), "req-ctx") {
		t.Fatalf("context logger not used: %s", buf.String())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestNew_RejectsInvalidOptions(t *testing.T) {
	if _, err := New(Options{Level: "verbose", Format: "json", Service: "gateway"}); err == nil {
		t.Fatal("New() accepted invalid log level")
	}
	if _, err := New(Options{Level: "info", Format: "xml", Service: "gateway"}); err == nil {
		t.Fatal("New() accepted invalid log format")
	}
}

var _ = slog.LevelInfo
