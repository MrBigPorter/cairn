// Package adapter implements cross-module ports using the audit module's
// logging backend.
package adapter

import (
	"context"
	"log/slog"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

// AuditAdapter writes identity audit records to the structured context logger.
type AuditAdapter struct{}

// NewAuditAdapter creates an audit sink backed by platform logging.
func NewAuditAdapter() *AuditAdapter {
	return &AuditAdapter{}
}

// EmitAudit writes one structured identity audit event with the same field
// names, omission rules, levels, and duration_ms as the legacy transport.
func (a *AuditAdapter) EmitAudit(ctx context.Context, record identitydomain.AuditRecord) {
	level := slog.LevelWarn
	if record.Result == identitydomain.AuditResultSuccess {
		level = slog.LevelInfo
	}
	logger := logging.FromContext(ctx)
	fields := record.Fields
	attrs := make([]any, 0, 24)
	attrs = append(attrs, "event", record.Event, "result", record.Result)
	if fields.AppID != "" {
		attrs = append(attrs, "app_id", fields.AppID)
	}
	if fields.APIKeyID != "" {
		attrs = append(attrs, "api_key_id", fields.APIKeyID)
	}
	if fields.PrincipalID != "" {
		attrs = append(attrs, "principal_id", fields.PrincipalID)
	}
	if fields.ParticipantID != "" {
		attrs = append(attrs, "participant_id", fields.ParticipantID)
	}
	if fields.PrincipalType != "" {
		attrs = append(attrs, "principal_type", string(fields.PrincipalType))
	}
	if fields.Provider != "" {
		attrs = append(attrs, "provider", fields.Provider)
	}
	if fields.Issuer != "" {
		attrs = append(attrs, "issuer", fields.Issuer)
	}
	if len(fields.Scopes) > 0 {
		attrs = append(attrs, "scopes", append([]string(nil), fields.Scopes...))
	}
	if fields.ErrorCode != "" {
		attrs = append(attrs, "error_code", fields.ErrorCode)
	}
	attrs = append(attrs, "duration_ms", time.Since(record.StartedAt).Milliseconds())
	logger.Log(ctx, level, record.Event, attrs...)
}
