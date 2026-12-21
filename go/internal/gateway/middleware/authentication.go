// Package middleware contains gateway-level authentication and request
// identity propagation middleware.
package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/gateway/transport"
)

const (
	// HeaderAppID carries the server-resolved app ID to internal handlers.
	HeaderAppID = "X-App-Id"
	// HeaderPrincipalID carries the server-resolved principal ID to internal handlers.
	HeaderPrincipalID = "X-Principal-Id"
	// HeaderPrincipalType carries the server-resolved principal type to internal handlers.
	HeaderPrincipalType = "X-Principal-Type"
	// HeaderScopes carries the token capability scopes to internal handlers.
	HeaderScopes = "X-Scopes"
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

// AuthDependencies configures an Authentication middleware instance for a
// protected route group.
type AuthDependencies struct {
	TokenVerifier      TokenVerifier
	Identities         IdentityLookup
	Participants       ParticipantLookup
	RequiredScopes     []string
	RequireParticipant bool
}

// RequestIdentity is the server-resolved identity attached to a protected
// request context. It never comes from client headers or body fields.
type RequestIdentity struct {
	AppID         string
	PrincipalID   string
	PrincipalType identitydomain.PrincipalType
	Scopes        []string
	ParticipantID string
}

// AuthorizeApp checks that the authenticated identity belongs to targetAppID.
func (i RequestIdentity) AuthorizeApp(targetAppID string) error {
	if i.AppID == "" || targetAppID == "" || i.AppID != targetAppID {
		return fmt.Errorf("%w: cross-app access denied", identitydomain.ErrForbidden)
	}
	return nil
}

// AuthorizePrincipal checks that the authenticated identity is the target
// app-scoped principal.
func (i RequestIdentity) AuthorizePrincipal(appID, principalID string) error {
	if err := i.AuthorizeApp(appID); err != nil {
		return err
	}
	if i.PrincipalID == "" || principalID == "" || i.PrincipalID != principalID {
		return fmt.Errorf("%w: principal access denied", identitydomain.ErrForbidden)
	}
	return nil
}

// AuthorizeParticipant checks that the authenticated identity resolves to the
// target IM participant in the target app.
func (i RequestIdentity) AuthorizeParticipant(appID, participantID string) error {
	if err := i.AuthorizeApp(appID); err != nil {
		return err
	}
	if i.ParticipantID == "" || participantID == "" || i.ParticipantID != participantID {
		return fmt.Errorf("%w: participant access denied", identitydomain.ErrForbidden)
	}
	return nil
}

type requestIdentityContextKey struct{}

// RequestIdentityFromContext returns the authenticated request identity.
func RequestIdentityFromContext(ctx context.Context) (RequestIdentity, bool) {
	if ctx == nil {
		return RequestIdentity{}, false
	}
	identity, ok := ctx.Value(requestIdentityContextKey{}).(RequestIdentity)
	if !ok {
		return RequestIdentity{}, false
	}
	identity.Scopes = cloneScopes(identity.Scopes)
	return identity, true
}

func withRequestIdentity(ctx context.Context, identity RequestIdentity) context.Context {
	identity.Scopes = cloneScopes(identity.Scopes)
	return context.WithValue(ctx, requestIdentityContextKey{}, identity)
}

func cloneScopes(scopes []string) []string {
	if scopes == nil {
		return nil
	}
	return append([]string(nil), scopes...)
}

// Authentication validates the Authorization bearer credential, resolves the
// enabled app/principal (and IM participant when required) from the server,
// checks required scopes, and writes the resolved identity to the request
// context and internal propagation headers. Protected routes must be mounted
// after the global middleware and readiness gate.
func Authentication(deps AuthDependencies) (gin.HandlerFunc, error) {
	if deps.TokenVerifier == nil {
		return nil, fmt.Errorf("gateway middleware: token verifier is required")
	}
	if deps.Identities == nil {
		return nil, fmt.Errorf("gateway middleware: identity lookup is required")
	}
	if deps.RequireParticipant && deps.Participants == nil {
		return nil, fmt.Errorf("gateway middleware: participant lookup is required when participant is required")
	}
	requiredScopes, err := normalizeRequiredScopes(deps.RequiredScopes)
	if err != nil {
		return nil, err
	}
	if deps.RequireParticipant && !containsScope(requiredScopes, identitydomain.ScopeIM) {
		return nil, fmt.Errorf("gateway middleware: participant resolution requires the im scope")
	}

	return func(c *gin.Context) {
		start := time.Now()
		token, err := extractBearerToken(c.Request)
		if err != nil {
			writeAuthError(c, err)
			transport.LogAuthFailed(c.Request.Context(), start, transport.AuditFields{}, err)
			return
		}
		identity, err := resolveIdentity(c.Request.Context(), deps, requiredScopes, token)
		if err != nil {
			writeAuthError(c, err)
			transport.LogAuthFailed(c.Request.Context(), start, auditFieldsFromIdentity(identity), err)
			return
		}
		setInternalHeaders(c.Request, identity)
		c.Request = c.Request.WithContext(withRequestIdentity(c.Request.Context(), identity))
		c.Next()
	}, nil
}

func normalizeRequiredScopes(configured []string) ([]string, error) {
	if len(configured) == 0 {
		return nil, nil
	}
	scopes := make([]string, 0, len(configured))
	seen := make(map[string]struct{}, len(configured))
	for _, scope := range configured {
		if !identitydomain.ValidScope(scope) {
			return nil, fmt.Errorf("gateway middleware: invalid required scope %q", scope)
		}
		if _, duplicate := seen[scope]; duplicate {
			return nil, fmt.Errorf("gateway middleware: duplicate required scope %q", scope)
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	return scopes, nil
}

func extractBearerToken(r *http.Request) (string, error) {
	if transport.HasQueryCredential(r.URL) {
		return "", fmt.Errorf("%w: credentials are not accepted in query", identitydomain.ErrInvalidCredential)
	}
	if len(r.Header.Values("X-API-Key")) > 0 {
		return "", fmt.Errorf("%w: X-API-Key is not accepted for protected routes", identitydomain.ErrInvalidCredential)
	}
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", fmt.Errorf("%w: Authorization bearer credential is required", identitydomain.ErrInvalidCredential)
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", fmt.Errorf("%w: malformed Authorization bearer credential", identitydomain.ErrInvalidCredential)
	}
	return token, nil
}

func resolveIdentity(ctx context.Context, deps AuthDependencies, requiredScopes []string, token string) (RequestIdentity, error) {
	var resolved RequestIdentity
	claims, err := deps.TokenVerifier.Verify(ctx, token)
	if err != nil {
		return resolved, fmt.Errorf("%w: token verification failed", identitydomain.ErrInvalidCredential)
	}
	if !validClaims(claims) {
		return resolved, fmt.Errorf("%w: token claims are incomplete", identitydomain.ErrInvalidCredential)
	}
	resolved.Scopes = cloneScopes(claims.Scopes)

	app, found, err := deps.Identities.FindAppByID(ctx, claims.AppID)
	if err != nil {
		return resolved, err
	}
	if !found || !app.Active() || app.ID != claims.AppID {
		return resolved, fmt.Errorf("%w: app credential is not usable", identitydomain.ErrInvalidCredential)
	}
	resolved.AppID = app.ID

	principal, found, err := deps.Identities.FindPrincipalByID(ctx, claims.AppID, claims.Subject)
	if err != nil {
		return resolved, err
	}
	if !found || !principal.Active() || principal.AppID != claims.AppID || principal.ID != claims.Subject ||
		!principal.PrincipalType.Valid() {
		return resolved, fmt.Errorf("%w: principal credential is not usable", identitydomain.ErrInvalidCredential)
	}
	resolved.PrincipalID = principal.ID
	resolved.PrincipalType = principal.PrincipalType

	if !hasRequiredScopes(claims.Scopes, requiredScopes) {
		return resolved, fmt.Errorf("%w: required scope is missing", identitydomain.ErrForbidden)
	}

	if deps.RequireParticipant {
		projection, found, err := deps.Participants.FindParticipant(ctx, claims.AppID, claims.Subject)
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

func auditFieldsFromIdentity(identity RequestIdentity) transport.AuditFields {
	return transport.AuditFields{
		AppID:         identity.AppID,
		PrincipalID:   identity.PrincipalID,
		ParticipantID: identity.ParticipantID,
		PrincipalType: identity.PrincipalType,
		Scopes:        cloneScopes(identity.Scopes),
	}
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

func setInternalHeaders(r *http.Request, identity RequestIdentity) {
	r.Header.Set(HeaderAppID, identity.AppID)
	r.Header.Set(HeaderPrincipalID, identity.PrincipalID)
	r.Header.Set(HeaderPrincipalType, string(identity.PrincipalType))
	r.Header.Set(HeaderScopes, strings.Join(identity.Scopes, ","))
}

func writeAuthError(c *gin.Context, err error) {
	transport.WriteError(c, err)
	c.Abort()
}
