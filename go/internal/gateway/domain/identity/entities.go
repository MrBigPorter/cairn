package identity

import "time"

// App is a downstream platform/tenant isolation boundary that integrates with Cairn.
type App struct {
	ID        string
	Code      string
	Name      string
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Active reports whether the app is enabled.
func (a App) Active() bool {
	return a.Status.Active()
}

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

// AppIdentitySource registers an external identity namespace an app may assert.
type AppIdentitySource struct {
	AppID     string
	Provider  string
	Issuer    string
	CreatedAt time.Time
}

// Account is the global platform identity container shared across apps.
type Account struct {
	ID        string
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Active reports whether the account is enabled.
func (a Account) Active() bool {
	return a.Status.Active()
}

// ExternalIdentity maps one external (provider, issuer, subject) namespace
// identity to exactly one account.
type ExternalIdentity struct {
	ID        string
	AccountID string
	Provider  string
	Issuer    string
	Subject   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Profile is the minimal optional display profile stored on a principal.
type Profile struct {
	DisplayName *string
	AvatarURL   *string
}

// Valid reports whether all optional profile fields satisfy the minimal
// display profile contract.
func (p Profile) Valid() bool {
	if p.DisplayName != nil && !ValidDisplayName(*p.DisplayName) {
		return false
	}
	if p.AvatarURL != nil && !ValidAvatarURL(*p.AvatarURL) {
		return false
	}
	return true
}

// Principal is an app-scoped authenticatable identity backed by an account
// when the type requires one.
type Principal struct {
	ID            string
	AppID         string
	AccountID     *string
	PrincipalType PrincipalType
	DisplayName   *string
	AvatarURL     *string
	Status        Status
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Active reports whether the principal is enabled.
func (p Principal) Active() bool {
	return p.Status.Active()
}
