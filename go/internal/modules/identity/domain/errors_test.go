package identity

import (
	"errors"
	"fmt"
	"testing"
)

// Req: 平台访问令牌换发
// Type: positive
func TestErrorCategoryOf_MapsIdentitySentinels(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want ErrorCategory
	}{
		{name: "invalid input", err: ErrInvalidIdentityInput, want: ErrorCategoryInvalidRequest},
		{name: "wrapped invalid input", err: fmt.Errorf("wrap: %w", ErrInvalidIdentityInput), want: ErrorCategoryInvalidRequest},
		{name: "invalid credential", err: ErrInvalidCredential, want: ErrorCategoryUnauthorized},
		{name: "credential disabled", err: ErrCredentialDisabled, want: ErrorCategoryUnauthorized},
		{name: "forbidden", err: ErrForbidden, want: ErrorCategoryForbidden},
		{name: "scope not allowed", err: ErrScopeNotAllowed, want: ErrorCategoryForbidden},
		{name: "identity source not allowed", err: ErrIdentitySourceNotAllowed, want: ErrorCategoryForbidden},
		{name: "not found", err: ErrNotFound, want: ErrorCategoryNotFound},
		{name: "persistence unavailable", err: ErrPersistenceUnavailable, want: ErrorCategoryServiceUnavailable},
		{name: "unknown", err: errors.New("unexpected"), want: ""},
		{name: "nil", err: nil, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ErrorCategoryOf(tc.err); got != tc.want {
				t.Fatalf("ErrorCategoryOf() = %q, want %q", got, tc.want)
			}
		})
	}
}
