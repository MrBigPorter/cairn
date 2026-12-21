package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

func decodeAuditEntries(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var entries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func newAuditLogger(t *testing.T, buf *bytes.Buffer) context.Context {
	t.Helper()
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	return logging.WithLogger(context.Background(), logger)
}

// Req: 平台访问令牌换发
// Type: positive
func TestAuditAdapter_EmitsTokenExchangeSuccessFields(t *testing.T) {
	var buf bytes.Buffer
	ctx := newAuditLogger(t, &buf)
	scopes := []string{"im"}
	NewAuditAdapter().EmitAudit(ctx, identitydomain.AuditRecord{
		Event:     identitydomain.AuditEventTokenExchange,
		Result:    identitydomain.AuditResultSuccess,
		StartedAt: time.Now(),
		Fields: identitydomain.AuditFields{
			AppID:         "app-1",
			APIKeyID:      "key-1",
			PrincipalID:   "principal-1",
			ParticipantID: "participant-1",
			PrincipalType: identitydomain.PrincipalTypeHuman,
			Provider:      "joymini",
			Issuer:        "user",
			Scopes:        scopes,
		},
	})
	entries := decodeAuditEntries(t, buf.String())
	if len(entries) != 1 {
		t.Fatalf("entries = %v, want 1", entries)
	}
	entry := entries[0]
	for key, want := range map[string]any{
		"level":          "INFO",
		"msg":            "identity_token_exchange",
		"event":          "identity_token_exchange",
		"result":         "success",
		"app_id":         "app-1",
		"api_key_id":     "key-1",
		"principal_id":   "principal-1",
		"participant_id": "participant-1",
		"principal_type": "HUMAN",
		"provider":       "joymini",
		"issuer":         "user",
	} {
		if entry[key] != want {
			t.Errorf("%s = %v, want %v (entry=%v)", key, entry[key], want, entry)
		}
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Errorf("audit missing duration_ms: %v", entry)
	}
	if _, ok := entry["error_code"]; ok {
		t.Errorf("success audit must omit error_code: %v", entry)
	}
	scopesOut, _ := entry["scopes"].([]any)
	if len(scopesOut) != 1 || scopesOut[0] != "im" {
		t.Errorf("scopes = %v, want [im]", entry["scopes"])
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuditAdapter_EmitsFailureFieldsAndOmitsEmptyValues(t *testing.T) {
	var buf bytes.Buffer
	ctx := newAuditLogger(t, &buf)
	NewAuditAdapter().EmitAudit(ctx, identitydomain.AuditRecord{
		Event:     identitydomain.AuditEventAuthFailed,
		Result:    identitydomain.AuditResultFailure,
		StartedAt: time.Now(),
		Fields: identitydomain.AuditFields{
			AppID:         "app-1",
			PrincipalID:   "principal-1",
			PrincipalType: identitydomain.PrincipalTypeHuman,
			Scopes:        []string{"ai"},
			ErrorCode:     "FORBIDDEN",
		},
	})
	entries := decodeAuditEntries(t, buf.String())
	if len(entries) != 1 {
		t.Fatalf("entries = %v, want 1", entries)
	}
	entry := entries[0]
	if entry["level"] != "WARN" || entry["msg"] != "identity_auth_failed" ||
		entry["result"] != "failure" || entry["error_code"] != "FORBIDDEN" {
		t.Fatalf("unexpected entry: %v", entry)
	}
	for _, omitted := range []string{"participant_id", "api_key_id", "provider", "issuer"} {
		if _, ok := entry[omitted]; ok {
			t.Errorf("empty field %s must be omitted: %v", omitted, entry)
		}
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Errorf("audit missing duration_ms: %v", entry)
	}
}
