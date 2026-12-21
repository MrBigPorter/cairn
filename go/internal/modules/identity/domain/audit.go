package identity

import (
	"context"
	"time"
)

const (
	// AuditEventTokenExchange is emitted for every token exchange attempt.
	AuditEventTokenExchange = "identity_token_exchange"
	// AuditEventAuthFailed is emitted when protected-route authentication fails.
	AuditEventAuthFailed = "identity_auth_failed"

	// AuditResultSuccess is the audit result for a successful attempt.
	AuditResultSuccess = "success"
	// AuditResultFailure is the audit result for a failed attempt.
	AuditResultFailure = "failure"
)

// AuditFields carries only safe identifiers and metadata allowed in identity
// audit logs. It must never contain credentials, tokens, subjects, or profile
// display fields.
type AuditFields struct {
	AppID         string
	APIKeyID      string
	PrincipalID   string
	ParticipantID string
	PrincipalType PrincipalType
	Provider      string
	Issuer        string
	Scopes        []string
	ErrorCode     string
}

// AuditRecord is one protocol-neutral identity audit event. StartedAt lets the
// adapter report duration_ms without the domain importing logging packages.
type AuditRecord struct {
	Event     string
	Result    string
	StartedAt time.Time
	Fields    AuditFields
}

// AuditSink records identity audit events through a module-external adapter.
type AuditSink interface {
	EmitAudit(ctx context.Context, record AuditRecord)
}
