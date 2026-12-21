package im

import "errors"

// ErrorCode is the stable domain error category translated by the HTTP
// handler into the shared response envelope.
type ErrorCode string

const (
	ErrorCodeInvalidRequest     ErrorCode = "INVALID_REQUEST"
	ErrorCodeForbidden          ErrorCode = "FORBIDDEN"
	ErrorCodeNotFound           ErrorCode = "NOT_FOUND"
	ErrorCodeConflict           ErrorCode = "CONFLICT"
	ErrorCodeServiceUnavailable ErrorCode = "SERVICE_UNAVAILABLE"
	ErrorCodeCancelled          ErrorCode = "CANCELLED"
	ErrorCodeUpstreamTimeout    ErrorCode = "UPSTREAM_TIMEOUT"
	ErrorCodeInternal           ErrorCode = "INTERNAL_ERROR"
)

// Valid reports whether c is a known IM domain error code.
func (c ErrorCode) Valid() bool {
	switch c {
	case ErrorCodeInvalidRequest, ErrorCodeForbidden, ErrorCodeNotFound, ErrorCodeConflict,
		ErrorCodeServiceUnavailable, ErrorCodeCancelled, ErrorCodeUpstreamTimeout, ErrorCodeInternal:
		return true
	default:
		return false
	}
}

// DomainError is a typed IM domain error. It carries a stable code and an
// optional internal cause that is never part of the client-safe message.
type DomainError struct {
	code  ErrorCode
	cause error
}

// Code returns the stable error code. A nil receiver maps to internal error.
func (e *DomainError) Code() ErrorCode {
	if e == nil || !e.code.Valid() {
		return ErrorCodeInternal
	}
	return e.code
}

// Error returns a generic message containing only the error code, never raw
// payloads, metadata, idempotency keys, SQL, or stack details.
func (e *DomainError) Error() string {
	if e == nil {
		return "im: " + string(ErrorCodeInternal)
	}
	return "im: " + string(e.Code())
}

// Unwrap exposes the internal cause to errors.Is/errors.As without including
// it in Error().
func (e *DomainError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// Is matches domain errors by stable code so wrapped causes preserve identity.
func (e *DomainError) Is(target error) bool {
	targetErr, ok := target.(*DomainError)
	if !ok || e == nil || targetErr == nil {
		return false
	}
	return e.Code() == targetErr.Code()
}

// NewDomainError creates a typed domain error. Unknown codes are normalized to
// ErrorCodeInternal so callers cannot mint unstable response categories.
func NewDomainError(code ErrorCode, cause error) *DomainError {
	if !code.Valid() {
		code = ErrorCodeInternal
	}
	return &DomainError{code: code, cause: cause}
}

var (
	// ErrInvalidRequest marks malformed or rule-violating request input.
	ErrInvalidRequest = &DomainError{code: ErrorCodeInvalidRequest}
	// ErrForbidden marks muted, policy-denied, or otherwise unauthorized actions.
	ErrForbidden = &DomainError{code: ErrorCodeForbidden}
	// ErrNotFound marks unknown, archived, or non-member conversations without
	// revealing which condition applied.
	ErrNotFound = &DomainError{code: ErrorCodeNotFound}
	// ErrConflict marks an idempotency key reused with a different request hash.
	ErrConflict = &DomainError{code: ErrorCodeConflict}
	// ErrServiceUnavailable marks database or transaction failures that may be retried.
	ErrServiceUnavailable = &DomainError{code: ErrorCodeServiceUnavailable}
	// ErrCancelled marks request cancellation.
	ErrCancelled = &DomainError{code: ErrorCodeCancelled}
	// ErrUpstreamTimeout marks request deadline expiry.
	ErrUpstreamTimeout = &DomainError{code: ErrorCodeUpstreamTimeout}
	// ErrInternal marks unclassified internal failures.
	ErrInternal = &DomainError{code: ErrorCodeInternal}
)

// CodeOf extracts the stable domain error code from err or any wrapped error.
func CodeOf(err error) (ErrorCode, bool) {
	if err == nil {
		return "", false
	}
	var domainErr *DomainError
	if !errors.As(err, &domainErr) || domainErr == nil {
		return "", false
	}
	return domainErr.Code(), true
}
