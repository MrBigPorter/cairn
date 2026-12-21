package identity

import (
	"context"
	"errors"
	"fmt"
	"testing"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
)

type authFakeVerifier struct {
	claims identitydomain.TokenClaims
	err    error
	calls  int
}

func (v *authFakeVerifier) Verify(context.Context, string) (identitydomain.TokenClaims, error) {
	v.calls++
	if v.err != nil {
		return identitydomain.TokenClaims{}, v.err
	}
	return v.claims, nil
}

type authFakeLookup struct {
	apps           map[string]identitydomain.App
	principals     map[string]identitydomain.Principal
	appErr         error
	principalErr   error
	appCalls       int
	principalCalls int
}

func newAuthFakeLookup() *authFakeLookup {
	return &authFakeLookup{
		apps:       map[string]identitydomain.App{},
		principals: map[string]identitydomain.Principal{},
	}
}

func (l *authFakeLookup) FindAppByID(_ context.Context, appID string) (identitydomain.App, bool, error) {
	l.appCalls++
	if l.appErr != nil {
		return identitydomain.App{}, false, l.appErr
	}
	app, ok := l.apps[appID]
	return app, ok, nil
}

func (l *authFakeLookup) FindPrincipalByID(_ context.Context, appID, principalID string) (identitydomain.Principal, bool, error) {
	l.principalCalls++
	if l.principalErr != nil {
		return identitydomain.Principal{}, false, l.principalErr
	}
	principal, ok := l.principals[appID+"/"+principalID]
	return principal, ok, nil
}

type authFakeParticipants struct {
	participants map[string]identitydomain.ParticipantProjection
	err          error
	calls        int
}

func newAuthFakeParticipants() *authFakeParticipants {
	return &authFakeParticipants{participants: map[string]identitydomain.ParticipantProjection{}}
}

func (p *authFakeParticipants) FindParticipant(_ context.Context, appID, principalID string) (identitydomain.ParticipantProjection, bool, error) {
	p.calls++
	if p.err != nil {
		return identitydomain.ParticipantProjection{}, false, p.err
	}
	projection, ok := p.participants[appID+"/"+principalID]
	return projection, ok, nil
}

const (
	authTestApp         = "11111111-1111-4111-8111-111111111111"
	authTestPrincipal   = "22222222-2222-4222-8222-222222222222"
	authTestParticipant = "55555555-5555-4555-8555-555555555555"
)

type authServiceHarness struct {
	service      *AuthenticationService
	verifier     *authFakeVerifier
	lookup       *authFakeLookup
	participants *authFakeParticipants
	audit        *fakeAuditSink
}

func newAuthServiceHarness(t *testing.T, mutate func(*AuthenticationDependencies)) *authServiceHarness {
	t.Helper()
	verifier := &authFakeVerifier{claims: identitydomain.TokenClaims{
		AppID:   authTestApp,
		Subject: authTestPrincipal,
		Scopes:  []string{identitydomain.ScopeIM},
	}}
	lookup := newAuthFakeLookup()
	lookup.apps[authTestApp] = identitydomain.App{ID: authTestApp, Code: "joymini", Name: "JoyMini", Status: identitydomain.StatusActive}
	lookup.principals[authTestApp+"/"+authTestPrincipal] = identitydomain.Principal{
		ID: authTestPrincipal, AppID: authTestApp, PrincipalType: identitydomain.PrincipalTypeHuman, Status: identitydomain.StatusActive,
	}
	participants := newAuthFakeParticipants()
	participants.participants[authTestApp+"/"+authTestPrincipal] = identitydomain.ParticipantProjection{
		ID: authTestParticipant, AppID: authTestApp, PrincipalID: authTestPrincipal, Status: identitydomain.StatusActive,
	}
	auditSink := &fakeAuditSink{}
	deps := AuthenticationDependencies{
		TokenVerifier:      verifier,
		Identities:         lookup,
		Participants:       participants,
		AuditSink:          auditSink,
		RequiredScopes:     []string{identitydomain.ScopeIM},
		RequireParticipant: true,
	}
	if mutate != nil {
		mutate(&deps)
	}
	service, err := NewAuthenticationService(deps)
	if err != nil {
		t.Fatalf("NewAuthenticationService() error = %v", err)
	}
	return &authServiceHarness{
		service:      service,
		verifier:     verifier,
		lookup:       lookup,
		participants: participants,
		audit:        auditSink,
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestAuthenticationService_ResolvesIdentityAndSkipsAuditOnSuccess(t *testing.T) {
	h := newAuthServiceHarness(t, nil)
	identity, err := h.service.Authenticate(context.Background(), "opaque-token")
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if identity.AppID != authTestApp || identity.PrincipalID != authTestPrincipal ||
		identity.PrincipalType != identitydomain.PrincipalTypeHuman ||
		identity.ParticipantID != authTestParticipant || len(identity.Scopes) != 1 ||
		identity.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("identity = %+v", identity)
	}
	if len(h.audit.recordsSnapshot()) != 0 {
		t.Fatalf("success emitted audit records: %+v", h.audit.recordsSnapshot())
	}
	authorization := identity.Authorization()
	if err := authorization.AuthorizeParticipant(authTestApp, authTestParticipant); err != nil {
		t.Fatalf("Authorization().AuthorizeParticipant() error = %v", err)
	}
	if err := authorization.AuthorizeApp(authTestApp); err != nil {
		t.Fatalf("Authorization().AuthorizeApp() error = %v", err)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestAuthenticationService_NonParticipantRouteSkipsParticipantLookup(t *testing.T) {
	h := newAuthServiceHarness(t, func(deps *AuthenticationDependencies) {
		deps.RequiredScopes = []string{"ai"}
		deps.RequireParticipant = false
	})
	h.verifier.claims.Scopes = []string{"ai"}
	identity, err := h.service.Authenticate(context.Background(), "opaque-token")
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if identity.ParticipantID != "" || h.participants.calls != 0 {
		t.Fatalf("participant resolved on non-participant route: id=%q calls=%d", identity.ParticipantID, h.participants.calls)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuthenticationService_RejectionsPreserveOrderAndAuditFields(t *testing.T) {
	persistenceErr := fmt.Errorf("%w: db down", identitydomain.ErrPersistenceUnavailable)
	unknownErr := errors.New("sensitive lookup detail")

	tests := []struct {
		name                 string
		setup                func(*authServiceHarness, *AuthenticationDependencies)
		wantErr              error
		wantCode             string
		wantAppID            string
		wantPrincipal        string
		wantParticipant      string
		wantScopes           []string
		wantAppCalls         int
		wantPrincipalCalls   int
		wantParticipantCalls int
	}{
		{
			name:     "token verification failure",
			setup:    func(h *authServiceHarness, _ *AuthenticationDependencies) { h.verifier.err = errors.New("expired") },
			wantErr:  identitydomain.ErrInvalidCredential,
			wantCode: "UNAUTHORIZED",
		},
		{
			name: "incomplete claims",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				h.verifier.claims.Scopes = []string{"IM"}
			},
			wantErr:  identitydomain.ErrInvalidCredential,
			wantCode: "UNAUTHORIZED",
		},
		{
			name: "missing app",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				delete(h.lookup.apps, authTestApp)
			},
			wantErr:      identitydomain.ErrInvalidCredential,
			wantCode:     "UNAUTHORIZED",
			wantScopes:   []string{identitydomain.ScopeIM},
			wantAppCalls: 1,
		},
		{
			name: "disabled app wins over missing principal",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				app := h.lookup.apps[authTestApp]
				app.Status = identitydomain.StatusDisabled
				h.lookup.apps[authTestApp] = app
				delete(h.lookup.principals, authTestApp+"/"+authTestPrincipal)
			},
			wantErr:      identitydomain.ErrInvalidCredential,
			wantCode:     "UNAUTHORIZED",
			wantScopes:   []string{identitydomain.ScopeIM},
			wantAppCalls: 1,
		},
		{
			name: "app lookup persistence failure",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				h.lookup.appErr = persistenceErr
			},
			wantErr:      identitydomain.ErrPersistenceUnavailable,
			wantCode:     "SERVICE_UNAVAILABLE",
			wantScopes:   []string{identitydomain.ScopeIM},
			wantAppCalls: 1,
		},
		{
			name: "unknown app lookup failure",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				h.lookup.appErr = unknownErr
			},
			wantErr:      unknownErr,
			wantCode:     "INTERNAL_ERROR",
			wantScopes:   []string{identitydomain.ScopeIM},
			wantAppCalls: 1,
		},
		{
			name: "disabled principal wins over missing scope",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				principal := h.lookup.principals[authTestApp+"/"+authTestPrincipal]
				principal.Status = identitydomain.StatusDisabled
				h.lookup.principals[authTestApp+"/"+authTestPrincipal] = principal
			},
			wantErr:            identitydomain.ErrInvalidCredential,
			wantCode:           "UNAUTHORIZED",
			wantAppID:          authTestApp,
			wantScopes:         []string{identitydomain.ScopeIM},
			wantAppCalls:       1,
			wantPrincipalCalls: 1,
		},
		{
			name: "invalid principal type",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				principal := h.lookup.principals[authTestApp+"/"+authTestPrincipal]
				principal.PrincipalType = identitydomain.PrincipalType("awaiting_human")
				h.lookup.principals[authTestApp+"/"+authTestPrincipal] = principal
			},
			wantErr:            identitydomain.ErrInvalidCredential,
			wantCode:           "UNAUTHORIZED",
			wantAppID:          authTestApp,
			wantScopes:         []string{identitydomain.ScopeIM},
			wantAppCalls:       1,
			wantPrincipalCalls: 1,
		},
		{
			name: "principal lookup persistence failure",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				h.lookup.principalErr = persistenceErr
			},
			wantErr:            identitydomain.ErrPersistenceUnavailable,
			wantCode:           "SERVICE_UNAVAILABLE",
			wantAppID:          authTestApp,
			wantScopes:         []string{identitydomain.ScopeIM},
			wantAppCalls:       1,
			wantPrincipalCalls: 1,
		},
		{
			name: "missing required scope",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				h.verifier.claims.Scopes = []string{"ai"}
			},
			wantErr:            identitydomain.ErrForbidden,
			wantCode:           "FORBIDDEN",
			wantAppID:          authTestApp,
			wantPrincipal:      authTestPrincipal,
			wantScopes:         []string{"ai"},
			wantAppCalls:       1,
			wantPrincipalCalls: 1,
		},
		{
			name: "disabled participant",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				projection := h.participants.participants[authTestApp+"/"+authTestPrincipal]
				projection.Status = identitydomain.StatusDisabled
				h.participants.participants[authTestApp+"/"+authTestPrincipal] = projection
			},
			wantErr:              identitydomain.ErrInvalidCredential,
			wantCode:             "UNAUTHORIZED",
			wantAppID:            authTestApp,
			wantPrincipal:        authTestPrincipal,
			wantScopes:           []string{identitydomain.ScopeIM},
			wantAppCalls:         1,
			wantPrincipalCalls:   1,
			wantParticipantCalls: 1,
		},
		{
			name: "participant belongs to another app",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				projection := h.participants.participants[authTestApp+"/"+authTestPrincipal]
				projection.AppID = "33333333-3333-4333-8333-333333333333"
				h.participants.participants[authTestApp+"/"+authTestPrincipal] = projection
			},
			wantErr:              identitydomain.ErrInvalidCredential,
			wantCode:             "UNAUTHORIZED",
			wantAppID:            authTestApp,
			wantPrincipal:        authTestPrincipal,
			wantScopes:           []string{identitydomain.ScopeIM},
			wantAppCalls:         1,
			wantPrincipalCalls:   1,
			wantParticipantCalls: 1,
		},
		{
			name: "participant lookup persistence failure",
			setup: func(h *authServiceHarness, _ *AuthenticationDependencies) {
				h.participants.err = persistenceErr
			},
			wantErr:              identitydomain.ErrPersistenceUnavailable,
			wantCode:             "SERVICE_UNAVAILABLE",
			wantAppID:            authTestApp,
			wantPrincipal:        authTestPrincipal,
			wantScopes:           []string{identitydomain.ScopeIM},
			wantAppCalls:         1,
			wantPrincipalCalls:   1,
			wantParticipantCalls: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var deps AuthenticationDependencies
			h := newAuthServiceHarness(t, func(d *AuthenticationDependencies) {
				deps = *d
			})
			tc.setup(h, &deps)
			_, err := h.service.Authenticate(context.Background(), "opaque-token")
			if err == nil {
				t.Fatal("Authenticate() error = nil, want rejection")
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("Authenticate() error = %v, want %v", err, tc.wantErr)
			}
			records := h.audit.recordsSnapshot()
			if len(records) != 1 {
				t.Fatalf("audit records = %d, want 1", len(records))
			}
			record := records[0]
			if record.Event != identitydomain.AuditEventAuthFailed || record.Result != identitydomain.AuditResultFailure ||
				record.Fields.ErrorCode != tc.wantCode {
				t.Fatalf("audit event/result/code = %q/%q/%q, want auth_failed/failure/%s",
					record.Event, record.Result, record.Fields.ErrorCode, tc.wantCode)
			}
			if record.Fields.AppID != tc.wantAppID || record.Fields.PrincipalID != tc.wantPrincipal ||
				record.Fields.ParticipantID != tc.wantParticipant {
				t.Fatalf("audit partial fields = %+v, want app=%q principal=%q participant=%q",
					record.Fields, tc.wantAppID, tc.wantPrincipal, tc.wantParticipant)
			}
			if len(record.Fields.Scopes) != len(tc.wantScopes) {
				t.Fatalf("audit scopes = %v, want %v", record.Fields.Scopes, tc.wantScopes)
			}
			for i, scope := range tc.wantScopes {
				if record.Fields.Scopes[i] != scope {
					t.Fatalf("audit scopes = %v, want %v", record.Fields.Scopes, tc.wantScopes)
				}
			}
			if h.lookup.appCalls != tc.wantAppCalls || h.lookup.principalCalls != tc.wantPrincipalCalls ||
				h.participants.calls != tc.wantParticipantCalls {
				t.Fatalf("lookup calls app=%d principal=%d participant=%d, want %d/%d/%d",
					h.lookup.appCalls, h.lookup.principalCalls, h.participants.calls,
					tc.wantAppCalls, tc.wantPrincipalCalls, tc.wantParticipantCalls)
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuthenticationService_RecordRejectionAuditsWithoutIdentityFields(t *testing.T) {
	h := newAuthServiceHarness(t, nil)
	h.service.RecordAuthRejection(context.Background(), fmt.Errorf("%w: malformed", identitydomain.ErrInvalidCredential))
	records := h.audit.recordsSnapshot()
	if len(records) != 1 {
		t.Fatalf("audit records = %d, want 1", len(records))
	}
	record := records[0]
	if record.Event != identitydomain.AuditEventAuthFailed || record.Result != identitydomain.AuditResultFailure ||
		record.Fields.ErrorCode != "UNAUTHORIZED" {
		t.Fatalf("rejection audit = %+v", record)
	}
	if record.Fields.AppID != "" || record.Fields.PrincipalID != "" || record.Fields.ParticipantID != "" ||
		len(record.Fields.Scopes) != 0 {
		t.Fatalf("rejection audit leaked identity fields: %+v", record.Fields)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestNewAuthenticationService_RejectsInvalidConfiguration(t *testing.T) {
	base := func() AuthenticationDependencies {
		return AuthenticationDependencies{
			TokenVerifier:  &authFakeVerifier{},
			Identities:     newAuthFakeLookup(),
			Participants:   newAuthFakeParticipants(),
			AuditSink:      &fakeAuditSink{},
			RequiredScopes: []string{identitydomain.ScopeIM},
		}
	}
	mutations := []struct {
		name   string
		mutate func(*AuthenticationDependencies)
	}{
		{name: "missing token verifier", mutate: func(d *AuthenticationDependencies) { d.TokenVerifier = nil }},
		{name: "missing identity lookup", mutate: func(d *AuthenticationDependencies) { d.Identities = nil }},
		{name: "missing audit sink", mutate: func(d *AuthenticationDependencies) { d.AuditSink = nil }},
		{name: "invalid required scope", mutate: func(d *AuthenticationDependencies) { d.RequiredScopes = []string{"IM"} }},
		{name: "empty required scope", mutate: func(d *AuthenticationDependencies) { d.RequiredScopes = []string{""} }},
		{name: "duplicate required scope", mutate: func(d *AuthenticationDependencies) { d.RequiredScopes = []string{"im", "im"} }},
		{name: "participant required without resolver", mutate: func(d *AuthenticationDependencies) {
			d.RequireParticipant = true
			d.Participants = nil
		}},
		{name: "participant required without im scope", mutate: func(d *AuthenticationDependencies) {
			d.RequireParticipant = true
			d.RequiredScopes = []string{"ai"}
		}},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			deps := base()
			tc.mutate(&deps)
			if _, err := NewAuthenticationService(deps); err == nil {
				t.Fatal("NewAuthenticationService() error = nil, want configuration error")
			}
		})
	}
	t.Run("nil participants accepted when participant not required", func(t *testing.T) {
		deps := base()
		deps.RequireParticipant = false
		deps.Participants = nil
		deps.RequiredScopes = []string{"ai"}
		if _, err := NewAuthenticationService(deps); err != nil {
			t.Fatalf("NewAuthenticationService() error = %v, want nil", err)
		}
	})
}
