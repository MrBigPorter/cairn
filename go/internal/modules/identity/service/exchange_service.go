package identity

import (
	"context"
	"fmt"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
)

// ExchangeDependencies lists the ports required by the token exchange use case.
type ExchangeDependencies struct {
	Verifier                    identitydomain.IdentityAssertionVerifier
	IdentityRepository          identitydomain.IdentityRepository
	APIKeyRepository            identitydomain.APIKeyRepository
	AppIdentitySourceRepository identitydomain.AppIdentitySourceRepository
	ParticipantProvisioner      identitydomain.ParticipantProvisioner
	TokenIssuer                 identitydomain.TokenIssuer
	Transactor                  identitydomain.Transactor
	Clock                       identitydomain.Clock
	AuditSink                   identitydomain.AuditSink
	KnownScopes                 []string
}

// ExchangeInput is the validated external input for POST /v1/auth/token.
type ExchangeInput struct {
	APIKey        string
	Provider      string
	Issuer        string
	Subject       string
	PrincipalType identitydomain.PrincipalType
	Scopes        []string
	Profile       identitydomain.Profile
}

// ExchangeResult contains the issued token and safe audit identifiers. On
// failure, fields learned before the failure may still be populated for audit
// logging; callers must not expose them to the client.
type ExchangeResult struct {
	Token         identitydomain.IssuedToken
	AppID         string
	APIKeyID      string
	PrincipalID   string
	ParticipantID string
	PrincipalType identitydomain.PrincipalType
	Provider      string
	Issuer        string
	Scopes        []string
}

// ExchangeService implements the platform access token exchange use case. It
// depends only on identity domain ports and never touches IM tables directly.
type ExchangeService struct {
	verifier     identitydomain.IdentityAssertionVerifier
	identities   identitydomain.IdentityRepository
	apiKeys      identitydomain.APIKeyRepository
	sources      identitydomain.AppIdentitySourceRepository
	participants identitydomain.ParticipantProvisioner
	tokens       identitydomain.TokenIssuer
	transactor   identitydomain.Transactor
	clock        identitydomain.Clock
	auditSink    identitydomain.AuditSink
	knownScopes  map[string]struct{}
}

// NewExchangeService constructs the exchange use case after validating its
// dependencies and configured capability scopes.
func NewExchangeService(deps ExchangeDependencies) (*ExchangeService, error) {
	if deps.Verifier == nil {
		return nil, fmt.Errorf("identity service: assertion verifier is required")
	}
	if deps.IdentityRepository == nil {
		return nil, fmt.Errorf("identity service: identity repository is required")
	}
	if deps.APIKeyRepository == nil {
		return nil, fmt.Errorf("identity service: api key repository is required")
	}
	if deps.AppIdentitySourceRepository == nil {
		return nil, fmt.Errorf("identity service: app identity source repository is required")
	}
	if deps.ParticipantProvisioner == nil {
		return nil, fmt.Errorf("identity service: participant provisioner is required")
	}
	if deps.TokenIssuer == nil {
		return nil, fmt.Errorf("identity service: token issuer is required")
	}
	if deps.Transactor == nil {
		return nil, fmt.Errorf("identity service: transactor is required")
	}
	if deps.AuditSink == nil {
		return nil, fmt.Errorf("identity service: audit sink is required")
	}
	clock := deps.Clock
	if clock == nil {
		clock = identitydomain.SystemClock{}
	}
	knownScopes, err := normalizeKnownScopes(deps.KnownScopes)
	if err != nil {
		return nil, err
	}
	return &ExchangeService{
		verifier:     deps.Verifier,
		identities:   deps.IdentityRepository,
		apiKeys:      deps.APIKeyRepository,
		sources:      deps.AppIdentitySourceRepository,
		participants: deps.ParticipantProvisioner,
		tokens:       deps.TokenIssuer,
		transactor:   deps.Transactor,
		clock:        clock,
		auditSink:    deps.AuditSink,
		knownScopes:  knownScopes,
	}, nil
}

func normalizeKnownScopes(configured []string) (map[string]struct{}, error) {
	if configured == nil {
		// Default to the IM business scope plus the explicit admin scope so
		// operators can issue and exchange im_admin API keys through identityctl.
		configured = []string{identitydomain.ScopeIM, identitydomain.ScopeIMAdmin}
	}
	if len(configured) == 0 {
		return nil, fmt.Errorf("identity service: at least one known scope is required")
	}
	seen := make(map[string]struct{}, len(configured))
	for _, scope := range configured {
		if !identitydomain.ValidScope(scope) {
			return nil, fmt.Errorf("identity service: invalid known scope %q", scope)
		}
		if _, duplicate := seen[scope]; duplicate {
			return nil, fmt.Errorf("identity service: duplicate known scope %q", scope)
		}
		seen[scope] = struct{}{}
	}
	return seen, nil
}

// Exchange verifies the API key and identity assertion, atomically creates or
// reuses account/external identity/principal (and an IM participant projection
// only when scopes include im), touches the key, and issues a platform token.
func (s *ExchangeService) Exchange(ctx context.Context, input ExchangeInput) (result ExchangeResult, err error) {
	startedAt := time.Now()
	result = ExchangeResult{
		Provider:      input.Provider,
		Issuer:        input.Issuer,
		PrincipalType: input.PrincipalType,
	}
	defer func() {
		fields := identitydomain.AuditFields{
			AppID:         result.AppID,
			APIKeyID:      result.APIKeyID,
			PrincipalID:   result.PrincipalID,
			ParticipantID: result.ParticipantID,
			PrincipalType: result.PrincipalType,
			Provider:      result.Provider,
			Issuer:        result.Issuer,
			Scopes:        append([]string(nil), result.Scopes...),
		}
		auditResult := identitydomain.AuditResultSuccess
		if err != nil {
			auditResult = identitydomain.AuditResultFailure
			fields.ErrorCode = string(ErrorCode(err))
		}
		s.auditSink.EmitAudit(ctx, identitydomain.AuditRecord{
			Event:     identitydomain.AuditEventTokenExchange,
			Result:    auditResult,
			StartedAt: startedAt,
			Fields:    fields,
		})
	}()

	prefix, ok := identitydomain.ParseAPIKey(input.APIKey)
	if !ok {
		return result, fmt.Errorf("%w: malformed api key", identitydomain.ErrInvalidCredential)
	}
	apiKey, found, err := s.apiKeys.FindByPrefix(ctx, prefix)
	if err != nil {
		return result, err
	}
	if !found || !identitydomain.APIKeyMatchesHash(apiKey, input.APIKey) {
		return result, fmt.Errorf("%w: api key not recognized", identitydomain.ErrInvalidCredential)
	}
	result.APIKeyID = apiKey.ID
	result.AppID = apiKey.AppID
	if !apiKey.Active() {
		return result, fmt.Errorf("%w: api key is not active", identitydomain.ErrCredentialDisabled)
	}

	app, found, err := s.identities.FindAppByID(ctx, apiKey.AppID)
	if err != nil {
		return result, err
	}
	if !found {
		return result, fmt.Errorf("%w: app not found", identitydomain.ErrInvalidCredential)
	}
	if !app.Active() {
		return result, fmt.Errorf("%w: app is not active", identitydomain.ErrCredentialDisabled)
	}

	if !identitydomain.ValidSlug(input.Provider) || !identitydomain.ValidSlug(input.Issuer) {
		return result, fmt.Errorf("%w: provider and issuer must be normalized slugs", identitydomain.ErrInvalidIdentityInput)
	}
	if !identitydomain.ValidSubject(input.Subject) {
		return result, fmt.Errorf("%w: subject is malformed", identitydomain.ErrInvalidIdentityInput)
	}
	if !input.PrincipalType.Valid() {
		return result, fmt.Errorf("%w: principal_type is invalid", identitydomain.ErrInvalidIdentityInput)
	}
	if !input.Profile.Valid() {
		return result, fmt.Errorf("%w: profile is malformed", identitydomain.ErrInvalidIdentityInput)
	}
	scopes, err := s.validateRequestedScopes(input.Scopes)
	if err != nil {
		return result, err
	}
	result.Scopes = append([]string(nil), scopes...)
	if !apiKey.GrantsScopes(scopes) {
		return result, fmt.Errorf("%w: requested scopes exceed api key grant", identitydomain.ErrScopeNotAllowed)
	}

	assertion, err := s.verifier.VerifyAssertion(ctx, identitydomain.AssertionInput{
		AppID:         app.ID,
		Provider:      input.Provider,
		Issuer:        input.Issuer,
		Subject:       input.Subject,
		PrincipalType: input.PrincipalType,
		Profile:       copyProfile(input.Profile),
	})
	if err != nil {
		return result, err
	}
	if !verifiedAssertionValid(assertion) {
		return result, fmt.Errorf("%w: verified assertion is malformed", identitydomain.ErrInvalidIdentityInput)
	}
	result.Provider = assertion.Provider
	result.Issuer = assertion.Issuer
	result.PrincipalType = assertion.PrincipalType

	allowed, err := s.sources.Exists(ctx, app.ID, assertion.Provider, assertion.Issuer)
	if err != nil {
		return result, err
	}
	if !allowed {
		return result, fmt.Errorf("%w: assertion namespace is not allowlisted", identitydomain.ErrIdentitySourceNotAllowed)
	}

	txErr := s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		// Re-check app status inside the transaction so an app disabled while
		// the assertion verifier was running cannot still commit a token.
		txApp, found, err := s.identities.FindAppByID(txCtx, app.ID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("%w: app not found", identitydomain.ErrInvalidCredential)
		}
		if !txApp.Active() || txApp.ID != app.ID {
			return fmt.Errorf("%w: app is not active", identitydomain.ErrCredentialDisabled)
		}
		account, external, err := s.identities.EnsureAccountForExternalIdentity(txCtx, identitydomain.ExternalIdentityInput{
			Provider: assertion.Provider,
			Issuer:   assertion.Issuer,
			Subject:  assertion.Subject,
		})
		if err != nil {
			return err
		}
		if external.AccountID != account.ID ||
			external.Provider != assertion.Provider ||
			external.Issuer != assertion.Issuer ||
			external.Subject != assertion.Subject {
			return fmt.Errorf("%w: inconsistent external identity result", identitydomain.ErrPersistenceUnavailable)
		}
		if !account.Active() {
			return fmt.Errorf("%w: account is not active", identitydomain.ErrCredentialDisabled)
		}

		principal, err := s.identities.EnsurePrincipal(txCtx, identitydomain.PrincipalUpsert{
			AppID:         app.ID,
			AccountID:     account.ID,
			PrincipalType: assertion.PrincipalType,
			Profile:       copyProfile(assertion.Profile),
		})
		if err != nil {
			return err
		}
		if principal.AppID != app.ID || principal.AccountID == nil || *principal.AccountID != account.ID {
			return fmt.Errorf("%w: inconsistent principal result", identitydomain.ErrPersistenceUnavailable)
		}
		if principal.PrincipalType != assertion.PrincipalType {
			return fmt.Errorf("%w: principal type does not match assertion", identitydomain.ErrForbidden)
		}
		if !principal.Active() {
			return fmt.Errorf("%w: principal is not active", identitydomain.ErrCredentialDisabled)
		}
		result.PrincipalID = principal.ID
		result.PrincipalType = principal.PrincipalType

		if hasScope(scopes, identitydomain.ScopeIM) {
			projection, err := s.participants.EnsureParticipant(txCtx, identitydomain.ParticipantProjectionInput{
				AppID:           app.ID,
				PrincipalID:     principal.ID,
				ParticipantType: assertion.PrincipalType,
			})
			if err != nil {
				return err
			}
			if projection.AppID != app.ID || projection.PrincipalID != principal.ID {
				return fmt.Errorf("%w: inconsistent participant result", identitydomain.ErrPersistenceUnavailable)
			}
			if !projection.Status.Active() {
				return fmt.Errorf("%w: participant is not active", identitydomain.ErrCredentialDisabled)
			}
			result.ParticipantID = projection.ID
		}

		if err := s.apiKeys.TouchLastUsedAt(txCtx, apiKey.ID, s.clock.Now().UTC()); err != nil {
			return err
		}
		issued, err := s.tokens.Issue(txCtx, identitydomain.TokenIssueInput{
			AppID:       app.ID,
			PrincipalID: principal.ID,
			Scopes:      scopes,
		})
		if err != nil {
			return err
		}
		result.Token = issued
		return nil
	})
	if txErr != nil {
		return result, txErr
	}
	return result, nil
}

// RecordTokenExchangeRejection emits the token exchange failure audit event for
// protocol failures that happen before the service is invoked (credential
// extraction or JSON binding). It records no request fields or credentials.
func (s *ExchangeService) RecordTokenExchangeRejection(ctx context.Context, err error) {
	startedAt := time.Now()
	result := identitydomain.AuditResultSuccess
	errorCode := ""
	if err != nil {
		result = identitydomain.AuditResultFailure
		errorCode = string(ErrorCode(err))
	}
	s.auditSink.EmitAudit(ctx, identitydomain.AuditRecord{
		Event:     identitydomain.AuditEventTokenExchange,
		Result:    result,
		StartedAt: startedAt,
		Fields:    identitydomain.AuditFields{ErrorCode: errorCode},
	})
}

func (s *ExchangeService) validateRequestedScopes(requested []string) ([]string, error) {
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
	return scopes, nil
}

func verifiedAssertionValid(assertion identitydomain.IdentityAssertion) bool {
	if !identitydomain.ValidSlug(assertion.Provider) || !identitydomain.ValidSlug(assertion.Issuer) {
		return false
	}
	if !identitydomain.ValidSubject(assertion.Subject) {
		return false
	}
	if !assertion.PrincipalType.Valid() {
		return false
	}
	return assertion.Profile.Valid()
}

func hasScope(scopes []string, wanted string) bool {
	for _, scope := range scopes {
		if scope == wanted {
			return true
		}
	}
	return false
}
