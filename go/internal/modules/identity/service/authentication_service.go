package identity

import (
	"context"
	"fmt"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
)

// TokenVerifier verifies a platform access token before identity lookup.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (identitydomain.TokenClaims, error)
}

// IdentityLookup loads the app and app-scoped principal for a verified token.
type IdentityLookup interface {
	FindAppByID(ctx context.Context, appID string) (identitydomain.App, bool, error)
	FindPrincipalByID(ctx context.Context, appID, principalID string) (identitydomain.Principal, bool, error)
}

// ParticipantLookup loads the IM participant projection for a principal.
type ParticipantLookup interface {
	FindParticipant(ctx context.Context, appID, principalID string) (identitydomain.ParticipantProjection, bool, error)
}

// AuthenticationDependencies configures a protected-route authentication use
// case.
type AuthenticationDependencies struct {
	TokenVerifier      TokenVerifier
	Identities         IdentityLookup
	Participants       ParticipantLookup
	AuditSink          identitydomain.AuditSink
	RequiredScopes     []string
	RequireParticipant bool
}

// AuthenticatedIdentity is the server-resolved identity for a protected
// request. It never comes from client headers or body fields.
type AuthenticatedIdentity struct {
	AppID         string
	PrincipalID   string
	PrincipalType identitydomain.PrincipalType
	Scopes        []string
	ParticipantID string
}

// Authorization returns the domain value used for resource authorization
// checks.
func (i AuthenticatedIdentity) Authorization() identitydomain.AuthorizationIdentity {
	return identitydomain.AuthorizationIdentity{
		AppID:         i.AppID,
		PrincipalID:   i.PrincipalID,
		PrincipalType: i.PrincipalType,
		Scopes:        append([]string(nil), i.Scopes...),
		ParticipantID: i.ParticipantID,
	}
}

// AuthenticationService resolves and validates protected-request identities
// and emits identity_auth_failed audit events on rejection.
type AuthenticationService struct {
	verifier           TokenVerifier
	identities         IdentityLookup
	participants       ParticipantLookup
	auditSink          identitydomain.AuditSink
	requiredScopes     []string
	requireParticipant bool
}

// NewAuthenticationService constructs the authentication use case after
// validating its dependencies and required scopes.
func NewAuthenticationService(deps AuthenticationDependencies) (*AuthenticationService, error) {
	if deps.TokenVerifier == nil {
		return nil, fmt.Errorf("identity service: token verifier is required")
	}
	if deps.Identities == nil {
		return nil, fmt.Errorf("identity service: identity lookup is required")
	}
	if deps.RequireParticipant && deps.Participants == nil {
		return nil, fmt.Errorf("identity service: participant lookup is required when participant is required")
	}
	if deps.AuditSink == nil {
		return nil, fmt.Errorf("identity service: audit sink is required")
	}
	requiredScopes, err := normalizeRequiredScopes(deps.RequiredScopes)
	if err != nil {
		return nil, err
	}
	if deps.RequireParticipant && !containsScope(requiredScopes, identitydomain.ScopeIM) {
		return nil, fmt.Errorf("identity service: participant resolution requires the im scope")
	}
	return &AuthenticationService{
		verifier:           deps.TokenVerifier,
		identities:         deps.Identities,
		participants:       deps.Participants,
		auditSink:          deps.AuditSink,
		requiredScopes:     requiredScopes,
		requireParticipant: deps.RequireParticipant,
	}, nil
}

// Authenticate resolves the server identity for token and emits
// identity_auth_failed on failure with any safe fields resolved before the
// failure.
func (s *AuthenticationService) Authenticate(ctx context.Context, token string) (AuthenticatedIdentity, error) {
	startedAt := time.Now()
	resolved, err := s.resolveIdentity(ctx, token)
	if err != nil {
		s.emitAuthFailed(ctx, startedAt, resolved, err)
		return resolved, err
	}
	return resolved, nil
}

// RecordAuthRejection emits identity_auth_failed for protocol failures that
// happen before token resolution (for example bearer extraction failures). It
// records no request fields or credentials.
func (s *AuthenticationService) RecordAuthRejection(ctx context.Context, err error) {
	s.emitAuthFailed(ctx, time.Now(), AuthenticatedIdentity{}, err)
}

func (s *AuthenticationService) emitAuthFailed(ctx context.Context, startedAt time.Time, identity AuthenticatedIdentity, err error) {
	errorCode := "UNAUTHORIZED"
	if err != nil {
		errorCode = string(ErrorCode(err))
	}
	s.auditSink.EmitAudit(ctx, identitydomain.AuditRecord{
		Event:     identitydomain.AuditEventAuthFailed,
		Result:    identitydomain.AuditResultFailure,
		StartedAt: startedAt,
		Fields: identitydomain.AuditFields{
			AppID:         identity.AppID,
			PrincipalID:   identity.PrincipalID,
			ParticipantID: identity.ParticipantID,
			PrincipalType: identity.PrincipalType,
			Scopes:        append([]string(nil), identity.Scopes...),
			ErrorCode:     errorCode,
		},
	})
}

func (s *AuthenticationService) resolveIdentity(ctx context.Context, token string) (AuthenticatedIdentity, error) {
	var resolved AuthenticatedIdentity
	claims, err := s.verifier.Verify(ctx, token)
	if err != nil {
		return resolved, fmt.Errorf("%w: token verification failed", identitydomain.ErrInvalidCredential)
	}
	if !validClaims(claims) {
		return resolved, fmt.Errorf("%w: token claims are incomplete", identitydomain.ErrInvalidCredential)
	}
	resolved.Scopes = append([]string(nil), claims.Scopes...)

	app, found, err := s.identities.FindAppByID(ctx, claims.AppID)
	if err != nil {
		return resolved, err
	}
	if !found || !app.Active() || app.ID != claims.AppID {
		return resolved, fmt.Errorf("%w: app credential is not usable", identitydomain.ErrInvalidCredential)
	}
	resolved.AppID = app.ID

	principal, found, err := s.identities.FindPrincipalByID(ctx, claims.AppID, claims.Subject)
	if err != nil {
		return resolved, err
	}
	if !found || !principal.Active() || principal.AppID != claims.AppID || principal.ID != claims.Subject ||
		!principal.PrincipalType.Valid() {
		return resolved, fmt.Errorf("%w: principal credential is not usable", identitydomain.ErrInvalidCredential)
	}
	resolved.PrincipalID = principal.ID
	resolved.PrincipalType = principal.PrincipalType

	if !hasRequiredScopes(claims.Scopes, s.requiredScopes) {
		return resolved, fmt.Errorf("%w: required scope is missing", identitydomain.ErrForbidden)
	}

	if s.requireParticipant {
		projection, found, err := s.participants.FindParticipant(ctx, claims.AppID, claims.Subject)
		if err != nil {
			return resolved, err
		}
		if !found || !projection.Status.Active() || projection.ID == "" ||
			projection.AppID != claims.AppID || projection.PrincipalID != claims.Subject {
			return resolved, fmt.Errorf("%w: participant credential is not usable", identitydomain.ErrInvalidCredential)
		}
		resolved.ParticipantID = projection.ID
	}

	return resolved, nil
}

func normalizeRequiredScopes(configured []string) ([]string, error) {
	if len(configured) == 0 {
		return nil, nil
	}
	scopes := make([]string, 0, len(configured))
	seen := make(map[string]struct{}, len(configured))
	for _, scope := range configured {
		if !identitydomain.ValidScope(scope) {
			return nil, fmt.Errorf("identity service: invalid required scope %q", scope)
		}
		if _, duplicate := seen[scope]; duplicate {
			return nil, fmt.Errorf("identity service: duplicate required scope %q", scope)
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	return scopes, nil
}

func validClaims(claims identitydomain.TokenClaims) bool {
	if claims.AppID == "" || claims.Subject == "" || len(claims.Scopes) == 0 {
		return false
	}
	for _, scope := range claims.Scopes {
		if !identitydomain.ValidScope(scope) {
			return false
		}
	}
	return true
}

func hasRequiredScopes(tokenScopes, requiredScopes []string) bool {
	for _, required := range requiredScopes {
		if !containsScope(tokenScopes, required) {
			return false
		}
	}
	return true
}

func containsScope(scopes []string, target string) bool {
	for _, scope := range scopes {
		if scope == target {
			return true
		}
	}
	return false
}
