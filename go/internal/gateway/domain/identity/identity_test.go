package identity

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestPrincipalType_Valid(t *testing.T) {
	cases := []struct {
		name  string
		value PrincipalType
		want  bool
	}{
		{name: "human", value: PrincipalTypeHuman, want: true},
		{name: "bot", value: PrincipalTypeBot, want: true},
		{name: "agent", value: PrincipalTypeAgent, want: true},
		{name: "operator", value: PrincipalTypeOperator, want: true},
		{name: "service", value: PrincipalTypeService, want: true},
		{name: "lowercase human", value: "human", want: false},
		{name: "magic awaiting human", value: "awaiting_human", want: false},
		{name: "empty", value: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.value.Valid(); got != tc.want {
				t.Fatalf("%q.Valid() = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestStatus_ValidAndActive(t *testing.T) {
	cases := []struct {
		name       string
		status     Status
		wantValid  bool
		wantActive bool
	}{
		{name: "active", status: StatusActive, wantValid: true, wantActive: true},
		{name: "disabled", status: StatusDisabled, wantValid: true, wantActive: false},
		{name: "revoked is api key only", status: "REVOKED", wantValid: false, wantActive: false},
		{name: "lowercase active", status: "active", wantValid: false, wantActive: false},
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
// Type: adversarial
func TestValidationHelpers(t *testing.T) {
	slugCases := []struct {
		value string
		want  bool
	}{
		{"joymini", true},
		{"joy-mini_2", true},
		{"0bot", true},
		{"", false},
		{"JoyMini", false},
		{"-joymini", false},
		{"joymini!", false},
		{strings.Repeat("a", 64), true},
		{strings.Repeat("a", 65), false},
	}
	for _, tc := range slugCases {
		if got := ValidSlug(tc.value); got != tc.want {
			t.Errorf("ValidSlug(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}

	scopeCases := []struct {
		value string
		want  bool
	}{
		{ScopeIM, true},
		{"ai", true},
		{"", false},
		{"IM", false},
		{"im.v1", false},
		{"1im", false},
		{strings.Repeat("a", 32), true},
		{strings.Repeat("a", 33), false},
	}
	for _, tc := range scopeCases {
		if got := ValidScope(tc.value); got != tc.want {
			t.Errorf("ValidScope(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}

	subjectCases := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "numeric id", value: "42", want: true},
		{name: "mixed case preserved", value: "User-42", want: true},
		{name: "max length", value: strings.Repeat("x", 255), want: true},
		{name: "too long", value: strings.Repeat("x", 256), want: false},
		{name: "empty", value: "", want: false},
		{name: "leading space", value: " 42", want: false},
		{name: "trailing space", value: "42 ", want: false},
		{name: "newline control", value: "42\n43", want: false},
		{name: "tab control", value: "42\t43", want: false},
		{name: "unicode control", value: "42\u008543", want: false},
	}
	for _, tc := range subjectCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidSubject(tc.value); got != tc.want {
				t.Fatalf("ValidSubject(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}

	displayNameCases := []struct {
		value string
		want  bool
	}{
		{"Joy User", true},
		{"", false},
		{strings.Repeat("名", 255), true},
		{strings.Repeat("名", 256), false},
		{"Joy\nUser", false},
	}
	for _, tc := range displayNameCases {
		if got := ValidDisplayName(tc.value); got != tc.want {
			t.Errorf("ValidDisplayName(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}

	avatarCases := []struct {
		value string
		want  bool
	}{
		{"https://cdn.example.com/a.png", true},
		{"", false},
		{"https://cdn.example.com/" + strings.Repeat("a", 2048), false},
		{"https://cdn.example.com/\n", false},
	}
	for _, tc := range avatarCases {
		if got := ValidAvatarURL(tc.value); got != tc.want {
			t.Errorf("ValidAvatarURL(%q) = %v, want %v", tc.value, got, tc.want)
		}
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

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestEntityActiveAndClockDefaults(t *testing.T) {
	if !(App{Status: StatusActive}).Active() || (App{Status: StatusDisabled}).Active() {
		t.Fatal("app active state must follow status")
	}
	if !(Account{Status: StatusActive}).Active() || (Account{Status: StatusDisabled}).Active() {
		t.Fatal("account active state must follow status")
	}
	if !(Principal{Status: StatusActive}).Active() || (Principal{Status: StatusDisabled}).Active() {
		t.Fatal("principal active state must follow status")
	}

	var clock Clock = SystemClock{}
	now := clock.Now()
	if now.IsZero() || now.Location() != time.UTC {
		t.Fatalf("SystemClock.Now() = %v, want non-zero UTC time", now)
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestIdentityAssertionVerifierPortAcceptsContextAndReturnsAssertion(t *testing.T) {
	display := "Joy User"
	verifier := stubVerifier{assertion: IdentityAssertion{
		Provider:      "joymini",
		Issuer:        "user",
		Subject:       "42",
		PrincipalType: PrincipalTypeHuman,
		Profile:       Profile{DisplayName: &display},
	}}
	got, err := verifier.VerifyAssertion(context.Background(), AssertionInput{
		AppID:         "app-1",
		Provider:      "joymini",
		Issuer:        "user",
		Subject:       "42",
		PrincipalType: PrincipalTypeHuman,
	})
	if err != nil {
		t.Fatalf("VerifyAssertion() error = %v", err)
	}
	if !reflect.DeepEqual(got, verifier.assertion) {
		t.Fatalf("VerifyAssertion() = %#v, want %#v", got, verifier.assertion)
	}
}

type stubVerifier struct {
	assertion IdentityAssertion
}

func (s stubVerifier) VerifyAssertion(context.Context, AssertionInput) (IdentityAssertion, error) {
	return s.assertion, nil
}
