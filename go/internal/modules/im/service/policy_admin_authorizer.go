package im

import (
	"context"
	"strings"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// capabilityPolicyAdminScope is the server-side scope that grants capability
// policy administration for an app. It matches identity.domain.ScopeIMAdmin;
// the IM module keeps its own copy to avoid cross-module imports.
const capabilityPolicyAdminScope = "im_admin"

// DenyAllPolicyAdminAuthorizer rejects every policy administration request. It
// is the fail-closed default for tests and any wiring without an explicit
// administrator scope grant.
type DenyAllPolicyAdminAuthorizer struct{}

var _ imdomain.PolicyAdminAuthorizer = DenyAllPolicyAdminAuthorizer{}

// AuthorizePolicyAdmin always returns ErrForbidden.
func (DenyAllPolicyAdminAuthorizer) AuthorizePolicyAdmin(_ context.Context, _ imdomain.PolicyAdminInput) error {
	return imdomain.ErrForbidden
}

// ScopePolicyAdminAuthorizer grants policy administration only when the
// server-side identity scopes include im_admin. Principal type, environment
// variables, and request payloads never grant access.
type ScopePolicyAdminAuthorizer struct{}

var _ imdomain.PolicyAdminAuthorizer = (*ScopePolicyAdminAuthorizer)(nil)

// NewScopePolicyAdminAuthorizer validates the compiled-in feature registry and
// baseline snapshot, then returns the scope-based administrator authorizer.
func NewScopePolicyAdminAuthorizer() (*ScopePolicyAdminAuthorizer, error) {
	baseline := imdomain.NewDefaultPolicySnapshot()
	if _, _, err := imdomain.ValidateAndHashPolicySnapshot(baseline); err != nil {
		return nil, err
	}
	return &ScopePolicyAdminAuthorizer{}, nil
}

// AuthorizePolicyAdmin allows the request only when the authenticated
// principal carries the im_admin scope. Missing identity fields fail closed.
func (*ScopePolicyAdminAuthorizer) AuthorizePolicyAdmin(_ context.Context, input imdomain.PolicyAdminInput) error {
	if strings.TrimSpace(input.AppID) == "" || strings.TrimSpace(input.PrincipalID) == "" {
		return imdomain.ErrForbidden
	}
	for _, scope := range input.Scopes {
		if scope == capabilityPolicyAdminScope {
			return nil
		}
	}
	return imdomain.ErrForbidden
}
