package auditrepo

import "errors"

var (
	// ErrInvalidAuditEvent marks malformed audit event input rejected before persistence.
	ErrInvalidAuditEvent = errors.New("audit: invalid audit event")
	// ErrAuditPersistenceUnavailable marks audit storage failures that must fail closed.
	ErrAuditPersistenceUnavailable = errors.New("audit: persistence unavailable")
)
