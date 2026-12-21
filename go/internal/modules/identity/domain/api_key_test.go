package identity

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Req: 平台访问令牌换发
// Type: positive
func TestAPIKeyStatus_ValidAndActive(t *testing.T) {
	cases := []struct {
		name       string
		status     APIKeyStatus
		wantValid  bool
		wantActive bool
	}{
		{name: "active", status: APIKeyStatusActive, wantValid: true, wantActive: true},
		{name: "revoked", status: APIKeyStatusRevoked, wantValid: true, wantActive: false},
		{name: "disabled is not api key status", status: "DISABLED", wantValid: false, wantActive: false},
		{name: "empty", status: "", wantValid: false, wantActive: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.status.Valid(); got != tc.wantValid {
				t.Errorf("%q.Valid() = %v, want %v", tc.status, got, tc.wantValid)
			}
			if got := tc.status.Active(); got != tc.wantActive {
				t.Errorf("%q.Active() = %v, want %v", tc.status, got, tc.wantActive)
			}
		})
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestAPIKey_GrantsScopesAndActiveState(t *testing.T) {
	key := APIKey{
		Scopes: []string{ScopeIM, "ai"},
		Status: APIKeyStatusActive,
	}
	if !key.Active() {
		t.Fatal("active key without revoked_at must be active")
	}
	if !key.GrantsScopes([]string{ScopeIM}) || !key.GrantsScopes([]string{"ai", ScopeIM}) {
		t.Fatal("key should grant subsets of its scopes")
	}
	if key.GrantsScopes(nil) || key.GrantsScopes([]string{}) {
		t.Fatal("empty requested scopes must not be granted")
	}
	if key.GrantsScopes([]string{"unknown"}) {
		t.Fatal("unlisted scope must not be granted")
	}

	revokedAt := time.Now()
	revoked := APIKey{Status: APIKeyStatusRevoked, RevokedAt: &revokedAt}
	if revoked.Active() {
		t.Fatal("revoked key must not be active")
	}
	inconsistent := APIKey{Status: APIKeyStatusActive, RevokedAt: &revokedAt}
	if inconsistent.Active() {
		t.Fatal("active key with revoked_at must not be active")
	}
	err := fmt.Errorf("exchange failed: %w", ErrScopeNotAllowed)
	if !errors.Is(err, ErrScopeNotAllowed) {
		t.Fatal("wrapped sentinel errors must remain matchable with errors.Is")
	}
}
