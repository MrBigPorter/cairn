package identity

import (
	"context"
	"time"
)

// TokenTypeBearer is the only token_type returned by token exchange.
const TokenTypeBearer = "Bearer"

// AssertionInput is the untrusted assertion received at a token exchange entry.
type AssertionInput struct {
	AppID         string
	Provider      string
	Issuer        string
	Subject       string
	PrincipalType PrincipalType
	Profile       Profile
}

// IdentityAssertion is a verified external identity assertion.
type IdentityAssertion struct {
	Provider      string
	Issuer        string
	Subject       string
	PrincipalType PrincipalType
	Profile       Profile
}

// IdentityAssertionVerifier verifies an external identity assertion before the
// shared account, principal, participant, and token flow runs.
type IdentityAssertionVerifier interface {
	VerifyAssertion(ctx context.Context, input AssertionInput) (IdentityAssertion, error)
}

// ExternalIdentityInput identifies an external identity namespace subject.
type ExternalIdentityInput struct {
	Provider string
	Issuer   string
	Subject  string
}

// PrincipalUpsert describes the app-scoped principal to create or reuse.
type PrincipalUpsert struct {
	AppID         string
	AccountID     string
	PrincipalType PrincipalType
	Profile       Profile
}

// IdentityRepository persists and loads platform identity entities. Callers
// pass the context of an active transaction to make all writes atomic.
type IdentityRepository interface {
	FindAppByID(ctx context.Context, appID string) (App, bool, error)
	FindAccountByID(ctx context.Context, accountID string) (Account, bool, error)
	FindPrincipalByID(ctx context.Context, appID, principalID string) (Principal, bool, error)
	EnsureAccountForExternalIdentity(ctx context.Context, input ExternalIdentityInput) (Account, ExternalIdentity, error)
	EnsurePrincipal(ctx context.Context, input PrincipalUpsert) (Principal, error)
}

// APIKeyRepository loads API keys by prefix and records successful use.
type APIKeyRepository interface {
	FindByPrefix(ctx context.Context, keyPrefix string) (APIKey, bool, error)
	TouchLastUsedAt(ctx context.Context, apiKeyID string, at time.Time) error
}

// AppIdentitySourceRepository checks the app's allowed assertion namespaces.
type AppIdentitySourceRepository interface {
	Exists(ctx context.Context, appID, provider, issuer string) (bool, error)
}

// ParticipantProjectionInput requests an IM participant projection for a principal.
type ParticipantProjectionInput struct {
	AppID           string
	PrincipalID     string
	ParticipantType PrincipalType
}

// ParticipantProjection is the IM module's minimal projection returned through
// the platform identity port.
type ParticipantProjection struct {
	ID          string
	AppID       string
	PrincipalID string
	Status      Status
}

// ParticipantProvisioner creates or reuses an IM participant projection in the
// same transaction as the identity writes.
type ParticipantProvisioner interface {
	EnsureParticipant(ctx context.Context, input ParticipantProjectionInput) (ParticipantProjection, error)
}

// ParticipantResolver loads the IM participant projection for authentication.
type ParticipantResolver interface {
	FindParticipant(ctx context.Context, appID, principalID string) (ParticipantProjection, bool, error)
}

// TokenIssueInput describes the platform access token to issue.
type TokenIssueInput struct {
	AppID       string
	PrincipalID string
	Scopes      []string
}

// IssuedToken is the externally returned platform access token response.
type IssuedToken struct {
	AccessToken string
	TokenType   string
	ExpiresIn   int
	Scopes      []string
}

// TokenClaims are the verified platform access token claims.
type TokenClaims struct {
	Issuer    string
	Audience  string
	Subject   string
	AppID     string
	Scopes    []string
	TokenID   string
	IssuedAt  time.Time
	ExpiresAt time.Time
	KeyID     string
}

// TokenIssuer signs and verifies platform access tokens.
type TokenIssuer interface {
	Issue(ctx context.Context, input TokenIssueInput) (IssuedToken, error)
	Verify(ctx context.Context, token string) (TokenClaims, error)
}

// Transactor runs a function inside a database transaction so repositories
// sharing the returned context commit or roll back together.
type Transactor interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

// AppCreateInput describes a new app to provision.
type AppCreateInput struct {
	Code string
	Name string
}

// APIKeyCreateInput describes a new named API key. Only the lookup prefix and
// SHA-256 hash are stored; plaintext never reaches the repository.
type APIKeyCreateInput struct {
	AppCode   string
	Name      string
	KeyPrefix string
	KeyHash   []byte
	Scopes    []string
}

// IdentityProvisioningRepository is the controlled provisioning port for apps,
// identity source allowlists, and named API keys. It is used by operational
// CLI tooling, not by runtime authentication paths.
type IdentityProvisioningRepository interface {
	CreateApp(ctx context.Context, input AppCreateInput) (App, error)
	SetAppStatus(ctx context.Context, appCode string, status Status) (App, error)
	AddIdentitySource(ctx context.Context, appCode, provider, issuer string) (AppIdentitySource, error)
	CreateAPIKey(ctx context.Context, input APIKeyCreateInput) (APIKey, error)
	RevokeAPIKey(ctx context.Context, appCode, name string, revokedAt time.Time) (APIKey, error)
}
