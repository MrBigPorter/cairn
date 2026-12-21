package identity

import (
	"context"
	"reflect"
	"testing"
)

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
