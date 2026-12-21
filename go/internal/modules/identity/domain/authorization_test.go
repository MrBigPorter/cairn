package identity

import (
	"errors"
	"testing"
)

func testAuthorizationIdentity() AuthorizationIdentity {
	return AuthorizationIdentity{
		AppID:         "app-1",
		PrincipalID:   "principal-1",
		PrincipalType: PrincipalTypeHuman,
		Scopes:        []string{ScopeIM},
		ParticipantID: "participant-1",
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestAuthorizationIdentity_AllowsMatchingTargets(t *testing.T) {
	identity := testAuthorizationIdentity()
	if err := identity.AuthorizeApp("app-1"); err != nil {
		t.Fatalf("AuthorizeApp() error = %v", err)
	}
	if err := identity.AuthorizePrincipal("app-1", "principal-1"); err != nil {
		t.Fatalf("AuthorizePrincipal() error = %v", err)
	}
	if err := identity.AuthorizeParticipant("app-1", "participant-1"); err != nil {
		t.Fatalf("AuthorizeParticipant() error = %v", err)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuthorizationIdentity_RejectsMismatches(t *testing.T) {
	cases := []struct {
		name string
		call func() error
	}{
		{name: "empty identity app", call: func() error { return (AuthorizationIdentity{}).AuthorizeApp("app-1") }},
		{name: "empty target app", call: func() error { return testAuthorizationIdentity().AuthorizeApp("") }},
		{name: "cross app", call: func() error { return testAuthorizationIdentity().AuthorizeApp("app-2") }},
		{name: "cross app principal", call: func() error { return testAuthorizationIdentity().AuthorizePrincipal("app-2", "principal-1") }},
		{name: "other principal", call: func() error { return testAuthorizationIdentity().AuthorizePrincipal("app-1", "principal-2") }},
		{name: "empty principal target", call: func() error { return testAuthorizationIdentity().AuthorizePrincipal("app-1", "") }},
		{name: "cross app participant", call: func() error { return testAuthorizationIdentity().AuthorizeParticipant("app-2", "participant-1") }},
		{name: "other participant", call: func() error { return testAuthorizationIdentity().AuthorizeParticipant("app-1", "participant-2") }},
		{name: "empty participant identity", call: func() error {
			identity := testAuthorizationIdentity()
			identity.ParticipantID = ""
			return identity.AuthorizeParticipant("app-1", "participant-1")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, ErrForbidden) {
				t.Fatalf("authorization error = %v, want ErrForbidden", err)
			}
		})
	}
}
