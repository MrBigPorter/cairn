package transport

import (
	"context"
	"log/slog"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

const (
	// AuditEventTokenExchange is emitted for every token exchange attempt.
	AuditEventTokenExchange = "identity_token_exchange"
	// AuditEventAuthFailed is emitted when protected-route authentication fails.
	AuditEventAuthFailed = "identity_auth_failed"

	auditResultSuccess = "success"
	auditResultFailure = "failure"
)

// AuditFields carries only safe identifiers and metadata allowed in identity
// audit logs. It must never contain credentials, tokens, subjects, or profile
// display fields.
type AuditFields struct {
	AppID         string
	APIKeyID      string
	PrincipalID   string
	ParticipantID string
	PrincipalType identitydomain.PrincipalType
	Provider      string
	Issuer        string
	Scopes        []string
	ErrorCode     apperror.Code
}

// LogTokenExchange emits one structured identity_token_exchange audit event.
func LogTokenExchange(ctx context.Context, start time.Time, fields AuditFields, err error) {
	if err != nil {
		fields.ErrorCode = ErrorFor(err).Code
		emitAudit(ctx, slog.LevelWarn, AuditEventTokenExchange, auditResultFailure, start, fields)
		return
	}
	fields.ErrorCode = ""
	emitAudit(ctx, slog.LevelInfo, AuditEventTokenExchange, auditResultSuccess, start, fields)
}

// LogAuthFailed emits one structured identity_auth_failed audit event.
func LogAuthFailed(ctx context.Context, start time.Time, fields AuditFields, err error) {
	if err != nil {
		fields.ErrorCode = ErrorFor(err).Code
	} else {
		fields.ErrorCode = apperror.CodeUnauthorized
	}
	emitAudit(ctx, slog.LevelWarn, AuditEventAuthFailed, auditResultFailure, start, fields)
}

func emitAudit(ctx context.Context, level slog.Level, event, result string, start time.Time, fields AuditFields) {
	logger := logging.FromContext(ctx)
	attrs := make([]any, 0, 24)
	attrs = append(attrs, "event", event, "result", result)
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
		attrs = append(attrs, "error_code", string(fields.ErrorCode))
	}
	attrs = append(attrs, "duration_ms", time.Since(start).Milliseconds())
	logger.Log(ctx, level, event, attrs...)
}
