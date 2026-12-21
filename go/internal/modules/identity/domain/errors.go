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

// ErrorCategory is the contract error category used for audit records and HTTP
// error mapping without importing platform packages into the domain.
type ErrorCategory string

const (
	ErrorCategoryInvalidRequest     ErrorCategory = "INVALID_REQUEST"
	ErrorCategoryUnauthorized       ErrorCategory = "UNAUTHORIZED"
	ErrorCategoryForbidden          ErrorCategory = "FORBIDDEN"
	ErrorCategoryNotFound           ErrorCategory = "NOT_FOUND"
	ErrorCategoryServiceUnavailable ErrorCategory = "SERVICE_UNAVAILABLE"
)

// ErrorCategoryOf maps identity sentinel errors to their stable contract
// category. Unknown errors return the empty category.
func ErrorCategoryOf(err error) ErrorCategory {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, ErrInvalidIdentityInput):
		return ErrorCategoryInvalidRequest
	case errors.Is(err, ErrInvalidCredential), errors.Is(err, ErrCredentialDisabled):
		return ErrorCategoryUnauthorized
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrScopeNotAllowed), errors.Is(err, ErrIdentitySourceNotAllowed):
		return ErrorCategoryForbidden
	case errors.Is(err, ErrNotFound):
		return ErrorCategoryNotFound
	case errors.Is(err, ErrPersistenceUnavailable):
		return ErrorCategoryServiceUnavailable
	default:
		return ""
	}
}
