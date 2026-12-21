// Package identity implements platform identity use cases and B1 assertion
// verifiers over the domain ports.
package identity

import (
	"context"
	"fmt"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
)

// TrustedBackendAssertionVerifier accepts identity assertions forwarded by a
// business backend already authenticated with an app API key. It still
// validates the assertion shape before the shared identity flow persists it.
type TrustedBackendAssertionVerifier struct{}

// NewTrustedBackendAssertionVerifier constructs the B1 backend assertion verifier.
func NewTrustedBackendAssertionVerifier() *TrustedBackendAssertionVerifier {
	return &TrustedBackendAssertionVerifier{}
}

// VerifyAssertion validates and returns the verified assertion.
func (v *TrustedBackendAssertionVerifier) VerifyAssertion(_ context.Context, input identitydomain.AssertionInput) (identitydomain.IdentityAssertion, error) {
	return verifiedAssertionFromInput(input)
}

// MockAssertionVerifier is a dev/test-only identity assertion adapter. It
// exists to prove that alternative identity sources reuse the shared account,
// principal, participant, and token flow without production exposure.
type MockAssertionVerifier struct{}

// NewMockAssertionVerifier constructs the mock adapter only for dev/test.
func NewMockAssertionVerifier(appEnv string) (*MockAssertionVerifier, error) {
	if appEnv != "dev" && appEnv != "test" {
		return nil, fmt.Errorf("identity: mock identity verifier is allowed only in dev/test")
	}
	return &MockAssertionVerifier{}, nil
}

// VerifyAssertion validates and returns the verified assertion.
func (v *MockAssertionVerifier) VerifyAssertion(_ context.Context, input identitydomain.AssertionInput) (identitydomain.IdentityAssertion, error) {
	return verifiedAssertionFromInput(input)
}

// NewAssertionVerifier selects the B1 identity assertion adapter. Mock is only
// honored when explicitly enabled and the environment is dev/test.
func NewAssertionVerifier(appEnv string, mockEnabled bool) (identitydomain.IdentityAssertionVerifier, error) {
	if mockEnabled {
		return NewMockAssertionVerifier(appEnv)
	}
	return NewTrustedBackendAssertionVerifier(), nil
}

func verifiedAssertionFromInput(input identitydomain.AssertionInput) (identitydomain.IdentityAssertion, error) {
	if !identitydomain.ValidSlug(input.Provider) || !identitydomain.ValidSlug(input.Issuer) {
		return identitydomain.IdentityAssertion{}, fmt.Errorf("%w: provider and issuer must be normalized slugs", identitydomain.ErrInvalidIdentityInput)
	}
	if !identitydomain.ValidSubject(input.Subject) {
		return identitydomain.IdentityAssertion{}, fmt.Errorf("%w: subject is malformed", identitydomain.ErrInvalidIdentityInput)
	}
	if !input.PrincipalType.Valid() {
		return identitydomain.IdentityAssertion{}, fmt.Errorf("%w: principal_type is invalid", identitydomain.ErrInvalidIdentityInput)
	}
	if !input.Profile.Valid() {
		return identitydomain.IdentityAssertion{}, fmt.Errorf("%w: profile is malformed", identitydomain.ErrInvalidIdentityInput)
	}
	return identitydomain.IdentityAssertion{
		Provider:      input.Provider,
		Issuer:        input.Issuer,
		Subject:       input.Subject,
		PrincipalType: input.PrincipalType,
		Profile:       copyProfile(input.Profile),
	}, nil
}

func copyProfile(profile identitydomain.Profile) identitydomain.Profile {
	out := identitydomain.Profile{}
	if profile.DisplayName != nil {
		value := *profile.DisplayName
		out.DisplayName = &value
	}
	if profile.AvatarURL != nil {
		value := *profile.AvatarURL
		out.AvatarURL = &value
	}
	return out
}
