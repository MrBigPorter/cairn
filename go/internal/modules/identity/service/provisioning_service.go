package identity

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
)

// ProvisioningDependencies lists the ports and hooks required by controlled
// app and API key provisioning.
type ProvisioningDependencies struct {
	Repository  identitydomain.IdentityProvisioningRepository
	Clock       identitydomain.Clock
	KnownScopes []string
	GenerateKey func() (identitydomain.APIKeyMaterial, error)
}

// IssuedAPIKey is the one-time result of issuing an API key. RawKey must only
// be shown to the operator once and never persisted or logged.
type IssuedAPIKey struct {
	APIKey identitydomain.APIKey
	RawKey string
}

// ProvisioningService implements controlled app, identity source, and named
// API key provisioning for operational CLI usage.
type ProvisioningService struct {
	repo        identitydomain.IdentityProvisioningRepository
	clock       identitydomain.Clock
	knownScopes map[string]struct{}
	generateKey func() (identitydomain.APIKeyMaterial, error)
}

// NewProvisioningService constructs the provisioning service.
func NewProvisioningService(deps ProvisioningDependencies) (*ProvisioningService, error) {
	if deps.Repository == nil {
		return nil, fmt.Errorf("identity provisioning: repository is required")
	}
	clock := deps.Clock
	if clock == nil {
		clock = identitydomain.SystemClock{}
	}
	knownScopes, err := normalizeKnownScopes(deps.KnownScopes)
	if err != nil {
		return nil, err
	}
	generateKey := deps.GenerateKey
	if generateKey == nil {
		generateKey = identitydomain.GenerateAPIKeyMaterial
	}
	return &ProvisioningService{
		repo:        deps.Repository,
		clock:       clock,
		knownScopes: knownScopes,
		generateKey: generateKey,
	}, nil
}

// CreateApp creates an active app.
func (s *ProvisioningService) CreateApp(ctx context.Context, code, name string) (identitydomain.App, error) {
	if !identitydomain.ValidSlug(code) {
		return identitydomain.App{}, fmt.Errorf("%w: app code must be a normalized slug", identitydomain.ErrInvalidIdentityInput)
	}
	if !validTrimmedText(name, 200) {
		return identitydomain.App{}, fmt.Errorf("%w: app name must be 1-200 trimmed characters", identitydomain.ErrInvalidIdentityInput)
	}
	return s.repo.CreateApp(ctx, identitydomain.AppCreateInput{Code: code, Name: name})
}

// DisableApp disables an app so its API keys and issued tokens stop working.
func (s *ProvisioningService) DisableApp(ctx context.Context, code string) (identitydomain.App, error) {
	if !identitydomain.ValidSlug(code) {
		return identitydomain.App{}, fmt.Errorf("%w: app code must be a normalized slug", identitydomain.ErrInvalidIdentityInput)
	}
	return s.repo.SetAppStatus(ctx, code, identitydomain.StatusDisabled)
}

// AddIdentitySource registers an external identity namespace for an app.
func (s *ProvisioningService) AddIdentitySource(ctx context.Context, appCode, provider, issuer string) (identitydomain.AppIdentitySource, error) {
	if !identitydomain.ValidSlug(appCode) {
		return identitydomain.AppIdentitySource{}, fmt.Errorf("%w: app code must be a normalized slug", identitydomain.ErrInvalidIdentityInput)
	}
	if !identitydomain.ValidSlug(provider) || !identitydomain.ValidSlug(issuer) {
		return identitydomain.AppIdentitySource{}, fmt.Errorf("%w: provider and issuer must be normalized slugs", identitydomain.ErrInvalidIdentityInput)
	}
	return s.repo.AddIdentitySource(ctx, appCode, provider, issuer)
}

// IssueAPIKey creates a named API key and returns its plaintext exactly once.
func (s *ProvisioningService) IssueAPIKey(ctx context.Context, appCode, name string, scopes []string) (IssuedAPIKey, error) {
	if !identitydomain.ValidSlug(appCode) {
		return IssuedAPIKey{}, fmt.Errorf("%w: app code must be a normalized slug", identitydomain.ErrInvalidIdentityInput)
	}
	if !validTrimmedText(name, 100) {
		return IssuedAPIKey{}, fmt.Errorf("%w: api key name must be 1-100 trimmed characters", identitydomain.ErrInvalidIdentityInput)
	}
	normalizedScopes, err := s.validateScopes(scopes)
	if err != nil {
		return IssuedAPIKey{}, err
	}
	material, err := s.generateKey()
	if err != nil {
		return IssuedAPIKey{}, err
	}
	prefix, ok := identitydomain.ParseAPIKey(material.Raw)
	if !ok || prefix != material.Prefix || len(material.Hash) != 32 {
		return IssuedAPIKey{}, fmt.Errorf("%w: generated api key material is invalid", identitydomain.ErrInvalidIdentityInput)
	}
	key, err := s.repo.CreateAPIKey(ctx, identitydomain.APIKeyCreateInput{
		AppCode:   appCode,
		Name:      name,
		KeyPrefix: material.Prefix,
		KeyHash:   append([]byte(nil), material.Hash...),
		Scopes:    normalizedScopes,
	})
	if err != nil {
		return IssuedAPIKey{}, err
	}
	return IssuedAPIKey{APIKey: key, RawKey: material.Raw}, nil
}

// RevokeAPIKey revokes a named API key and pairs REVOKED with revoked_at.
func (s *ProvisioningService) RevokeAPIKey(ctx context.Context, appCode, name string) (identitydomain.APIKey, error) {
	if !identitydomain.ValidSlug(appCode) {
		return identitydomain.APIKey{}, fmt.Errorf("%w: app code must be a normalized slug", identitydomain.ErrInvalidIdentityInput)
	}
	if !validTrimmedText(name, 100) {
		return identitydomain.APIKey{}, fmt.Errorf("%w: api key name must be 1-100 trimmed characters", identitydomain.ErrInvalidIdentityInput)
	}
	return s.repo.RevokeAPIKey(ctx, appCode, name, s.clock.Now().UTC())
}

func (s *ProvisioningService) validateScopes(requested []string) ([]string, error) {
	if len(requested) == 0 {
		return nil, fmt.Errorf("%w: scopes must not be empty", identitydomain.ErrInvalidIdentityInput)
	}
	scopes := make([]string, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, scope := range requested {
		if !identitydomain.ValidScope(scope) {
			return nil, fmt.Errorf("%w: scope is malformed", identitydomain.ErrInvalidIdentityInput)
		}
		if _, known := s.knownScopes[scope]; !known {
			return nil, fmt.Errorf("%w: scope is not supported", identitydomain.ErrInvalidIdentityInput)
		}
		if _, duplicate := seen[scope]; duplicate {
			return nil, fmt.Errorf("%w: duplicate scope", identitydomain.ErrInvalidIdentityInput)
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	// Protected IM routes require the im scope and a participant; an
	// im_admin-only key could never authenticate on any route.
	if _, ok := seen[identitydomain.ScopeIMAdmin]; ok {
		if _, ok := seen[identitydomain.ScopeIM]; !ok {
			return nil, fmt.Errorf("%w: im_admin requires im scope", identitydomain.ErrInvalidIdentityInput)
		}
	}
	return scopes, nil
}

func validTrimmedText(value string, maxRunes int) bool {
	if value == "" || strings.TrimSpace(value) != value {
		return false
	}
	if utf8.RuneCountInString(value) > maxRunes {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
