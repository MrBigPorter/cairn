package transport

import (
	"errors"
	"fmt"
	"testing"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

// Req: 平台访问令牌换发
// Type: negative
func TestErrorFor_MapsIdentityErrorsToContractCodes(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantCode  apperror.Code
		retryable bool
	}{
		{name: "invalid input", err: identitydomain.ErrInvalidIdentityInput, wantCode: apperror.CodeInvalidRequest},
		{name: "wrapped invalid input", err: fmt.Errorf("%w: detail", identitydomain.ErrInvalidIdentityInput), wantCode: apperror.CodeInvalidRequest},
		{name: "invalid credential", err: identitydomain.ErrInvalidCredential, wantCode: apperror.CodeUnauthorized},
		{name: "wrapped invalid credential", err: fmt.Errorf("%w: bad signature", identitydomain.ErrInvalidCredential), wantCode: apperror.CodeUnauthorized},
		{name: "credential disabled", err: identitydomain.ErrCredentialDisabled, wantCode: apperror.CodeUnauthorized},
		{name: "forbidden", err: identitydomain.ErrForbidden, wantCode: apperror.CodeForbidden},
		{name: "scope not allowed", err: identitydomain.ErrScopeNotAllowed, wantCode: apperror.CodeForbidden},
		{name: "source not allowed", err: identitydomain.ErrIdentitySourceNotAllowed, wantCode: apperror.CodeForbidden},
		{name: "not found", err: identitydomain.ErrNotFound, wantCode: apperror.CodeNotFound},
		{name: "persistence unavailable", err: identitydomain.ErrPersistenceUnavailable, wantCode: apperror.CodeServiceUnavailable, retryable: true},
		{name: "wrapped persistence unavailable", err: fmt.Errorf("%w: commit", identitydomain.ErrPersistenceUnavailable), wantCode: apperror.CodeServiceUnavailable, retryable: true},
		{name: "unknown error", err: errors.New("unexpected sensitive detail"), wantCode: apperror.CodeInternalError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appErr := ErrorFor(tc.err)
			if appErr.Code != tc.wantCode {
				t.Fatalf("Code = %q, want %q", appErr.Code, tc.wantCode)
			}
			spec, ok := apperror.Spec(appErr.Code)
			if !ok || spec.Retryable != tc.retryable {
				t.Fatalf("retryable = %v, want %v", spec.Retryable, tc.retryable)
			}
		})
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestErrorFor_PreservesExistingAppError(t *testing.T) {
	original := apperror.New(apperror.CodeInvalidRequest).WithDetails(map[string]any{"fields": []string{"Scopes"}})
	got := ErrorFor(fmt.Errorf("wrapped: %w", original))
	if got != original {
		t.Fatalf("ErrorFor() did not preserve existing app error")
	}
}
