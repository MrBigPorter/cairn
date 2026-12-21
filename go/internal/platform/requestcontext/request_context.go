// Package requestcontext stores and reads the server-resolved, cross-module
// request identity on context.
package requestcontext

import "context"

// Identity carries neutral, server-resolved request identity fields. It never
// comes from client headers or body fields and must not expose domain types.
type Identity struct {
	AppID         string
	PrincipalID   string
	PrincipalType string
	Scopes        []string
	ParticipantID string
}

type contextKey struct{}

// WithIdentity returns a derived context carrying identity with cloned scopes.
func WithIdentity(ctx context.Context, identity Identity) context.Context {
	identity.Scopes = cloneScopes(identity.Scopes)
	return context.WithValue(ctx, contextKey{}, identity)
}

// IdentityFromContext returns the authenticated request identity stored in ctx.
func IdentityFromContext(ctx context.Context) (Identity, bool) {
	if ctx == nil {
		return Identity{}, false
	}
	identity, ok := ctx.Value(contextKey{}).(Identity)
	if !ok {
		return Identity{}, false
	}
	identity.Scopes = cloneScopes(identity.Scopes)
	return identity, true
}

func cloneScopes(scopes []string) []string {
	if scopes == nil {
		return nil
	}
	return append([]string(nil), scopes...)
}
