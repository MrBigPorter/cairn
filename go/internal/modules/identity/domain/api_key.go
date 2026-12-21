package identity

import "time"

// APIKey is a named server-side credential under an app. Only the prefix and
// SHA-256 hash are stored; plaintext is never persisted.
type APIKey struct {
	ID         string
	AppID      string
	Name       string
	KeyPrefix  string
	KeyHash    []byte
	Scopes     []string
	Status     APIKeyStatus
	LastUsedAt *time.Time
	CreatedAt  time.Time
	RevokedAt  *time.Time
}

// Active reports whether the key is usable: ACTIVE status with no revoked_at.
func (k APIKey) Active() bool {
	return k.Status.Active() && k.RevokedAt == nil
}

// GrantsScopes reports whether every requested capability scope is allowed by
// this API key. Empty requests are never granted.
func (k APIKey) GrantsScopes(requested []string) bool {
	if len(requested) == 0 {
		return false
	}
	allowed := make(map[string]struct{}, len(k.Scopes))
	for _, scope := range k.Scopes {
		allowed[scope] = struct{}{}
	}
	for _, scope := range requested {
		if _, ok := allowed[scope]; !ok {
			return false
		}
	}
	return true
}
