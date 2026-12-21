package identity

import "errors"

var (
	// ErrInvalidCredential marks missing, malformed, expired, tampered, or
	// mismatched credentials, including unknown signing key IDs.
	ErrInvalidCredential = errors.New("identity: invalid credential")
	// ErrCredentialDisabled marks revoked keys and disabled apps, accounts,
	// principals, or participants.
	ErrCredentialDisabled = errors.New("identity: credential disabled")
	// ErrForbidden marks authorization failures that do not reveal existence.
	ErrForbidden = errors.New("identity: forbidden")
	// ErrInvalidIdentityInput marks malformed token exchange input.
	ErrInvalidIdentityInput = errors.New("identity: invalid identity input")
	// ErrScopeNotAllowed marks requested scopes outside the API key allowance.
	ErrScopeNotAllowed = errors.New("identity: scope not allowed")
	// ErrIdentitySourceNotAllowed marks an assertion namespace not allowlisted
	// for the authenticated app.
	ErrIdentitySourceNotAllowed = errors.New("identity: identity source not allowed")
	// ErrPersistenceUnavailable marks database failures and transaction errors.
	ErrPersistenceUnavailable = errors.New("identity: persistence unavailable")
	// ErrNotFound marks a missing record when a lookup distinguishes absence.
	ErrNotFound = errors.New("identity: not found")
)
