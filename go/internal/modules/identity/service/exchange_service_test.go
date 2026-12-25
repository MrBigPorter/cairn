package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	tokengateway "github.com/MrBigPorter/cairn/go/internal/modules/identity/token"
)

const (
	testAppOne     = "11111111-1111-4111-8111-111111111111"
	testAppTwo     = "22222222-2222-4222-8222-222222222222"
	testSigningKey = "service-tests-signing-key-at-least-32-bytes!!"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func strPtr(value string) *string { return &value }

func testAPIKey(prefix string) string {
	return "cairn_ak_" + prefix + "_" + strings.Repeat("s", 40)
}

type fakeAPIKeyRepo struct {
	keys      map[string]identitydomain.APIKey
	findErr   error
	touchErr  error
	touches   []string
	touchTime []time.Time
}

func newFakeAPIKeyRepo() *fakeAPIKeyRepo {
	return &fakeAPIKeyRepo{keys: map[string]identitydomain.APIKey{}}
}

func (r *fakeAPIKeyRepo) seed(raw string, appID string, scopes []string, status identitydomain.APIKeyStatus) {
	prefix, ok := identitydomain.ParseAPIKey(raw)
	if !ok {
		panic("bad test api key")
	}
	key := identitydomain.APIKey{
		ID:        fmt.Sprintf("key-%d", len(r.keys)+1),
		AppID:     appID,
		Name:      "test-key-" + prefix,
		KeyPrefix: prefix,
		KeyHash:   identitydomain.HashAPIKey(raw),
		Scopes:    append([]string(nil), scopes...),
		Status:    status,
	}
	if status == identitydomain.APIKeyStatusRevoked {
		now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
		key.RevokedAt = &now
	}
	r.keys[prefix] = key
}

func (r *fakeAPIKeyRepo) FindByPrefix(_ context.Context, prefix string) (identitydomain.APIKey, bool, error) {
	if r.findErr != nil {
		return identitydomain.APIKey{}, false, r.findErr
	}
	key, ok := r.keys[prefix]
	if !ok {
		return identitydomain.APIKey{}, false, nil
	}
	return key, true, nil
}

func (r *fakeAPIKeyRepo) TouchLastUsedAt(_ context.Context, apiKeyID string, at time.Time) error {
	if r.touchErr != nil {
		return r.touchErr
	}
	r.touches = append(r.touches, apiKeyID)
	r.touchTime = append(r.touchTime, at)
	return nil
}

type externalKey struct {
	provider string
	issuer   string
	subject  string
}

type fakeIdentityRepo struct {
	apps             map[string]identitydomain.App
	accounts         map[string]identitydomain.Account
	externals        map[externalKey]identitydomain.ExternalIdentity
	principals       map[string]identitydomain.Principal // appID|accountID
	appErr           error
	appCalls         int
	disableAppOnCall int
	ensureAcctErr    error
	ensurePrincErr   error
	nextAccount      int
	nextPrincipal    int
	nextExternal     int
	ensureAcctCall   int
	ensurePrinCall   int
}

func newFakeIdentityRepo() *fakeIdentityRepo {
	return &fakeIdentityRepo{
		apps:       map[string]identitydomain.App{},
		accounts:   map[string]identitydomain.Account{},
		externals:  map[externalKey]identitydomain.ExternalIdentity{},
		principals: map[string]identitydomain.Principal{},
	}
}

func principalMapKey(appID, accountID string) string { return appID + "|" + accountID }

func (r *fakeIdentityRepo) seedApp(app identitydomain.App) {
	r.apps[app.ID] = app
}

func (r *fakeIdentityRepo) seedDisabledPrincipal(appID, accountID string) identitydomain.Principal {
	accountPtr := accountID
	principal := identitydomain.Principal{
		ID:            fmt.Sprintf("principal-%d", r.nextPrincipal+1),
		AppID:         appID,
		AccountID:     &accountPtr,
		PrincipalType: identitydomain.PrincipalTypeHuman,
		Status:        identitydomain.StatusDisabled,
	}
	r.nextPrincipal++
	r.principals[principalMapKey(appID, accountID)] = principal
	return principal
}

func (r *fakeIdentityRepo) FindAppByID(_ context.Context, appID string) (identitydomain.App, bool, error) {
	r.appCalls++
	if r.appErr != nil {
		return identitydomain.App{}, false, r.appErr
	}
	app, ok := r.apps[appID]
	if ok && r.disableAppOnCall > 0 && r.appCalls >= r.disableAppOnCall {
		app.Status = identitydomain.StatusDisabled
	}
	return app, ok, nil
}

func (r *fakeIdentityRepo) FindAccountByID(_ context.Context, accountID string) (identitydomain.Account, bool, error) {
	account, ok := r.accounts[accountID]
	return account, ok, nil
}

func (r *fakeIdentityRepo) FindPrincipalByID(_ context.Context, appID, principalID string) (identitydomain.Principal, bool, error) {
	for _, principal := range r.principals {
		if principal.AppID == appID && principal.ID == principalID {
			return principal, true, nil
		}
	}
	return identitydomain.Principal{}, false, nil
}

func (r *fakeIdentityRepo) EnsureAccountForExternalIdentity(_ context.Context, input identitydomain.ExternalIdentityInput) (identitydomain.Account, identitydomain.ExternalIdentity, error) {
	r.ensureAcctCall++
	if r.ensureAcctErr != nil {
		return identitydomain.Account{}, identitydomain.ExternalIdentity{}, r.ensureAcctErr
	}
	key := externalKey{input.Provider, input.Issuer, input.Subject}
	if ext, ok := r.externals[key]; ok {
		account, ok := r.accounts[ext.AccountID]
		if !ok {
			return identitydomain.Account{}, identitydomain.ExternalIdentity{}, fmt.Errorf("%w: missing account", identitydomain.ErrPersistenceUnavailable)
		}
		return account, ext, nil
	}
	r.nextAccount++
	account := identitydomain.Account{ID: fmt.Sprintf("account-%d", r.nextAccount), Status: identitydomain.StatusActive}
	r.accounts[account.ID] = account
	r.nextExternal++
	ext := identitydomain.ExternalIdentity{
		ID:        fmt.Sprintf("external-%d", r.nextExternal),
		AccountID: account.ID,
		Provider:  input.Provider,
		Issuer:    input.Issuer,
		Subject:   input.Subject,
	}
	r.externals[key] = ext
	return account, ext, nil
}

func (r *fakeIdentityRepo) EnsurePrincipal(_ context.Context, input identitydomain.PrincipalUpsert) (identitydomain.Principal, error) {
	r.ensurePrinCall++
	if r.ensurePrincErr != nil {
		return identitydomain.Principal{}, r.ensurePrincErr
	}
	key := principalMapKey(input.AppID, input.AccountID)
	if principal, ok := r.principals[key]; ok {
		return principal, nil
	}
	r.nextPrincipal++
	accountID := input.AccountID
	principal := identitydomain.Principal{
		ID:            fmt.Sprintf("principal-%d", r.nextPrincipal),
		AppID:         input.AppID,
		AccountID:     &accountID,
		PrincipalType: input.PrincipalType,
		DisplayName:   input.Profile.DisplayName,
		AvatarURL:     input.Profile.AvatarURL,
		Status:        identitydomain.StatusActive,
	}
	r.principals[key] = principal
	return principal, nil
}

type sourceKey struct {
	appID    string
	provider string
	issuer   string
}

type fakeAppIdentitySourceRepo struct {
	sources map[sourceKey]bool
	err     error
	calls   int
}

func newFakeSourceRepo() *fakeAppIdentitySourceRepo {
	return &fakeAppIdentitySourceRepo{sources: map[sourceKey]bool{}}
}

func (r *fakeAppIdentitySourceRepo) seed(appID, provider, issuer string) {
	r.sources[sourceKey{appID, provider, issuer}] = true
}

func (r *fakeAppIdentitySourceRepo) Exists(_ context.Context, appID, provider, issuer string) (bool, error) {
	r.calls++
	if r.err != nil {
		return false, r.err
	}
	return r.sources[sourceKey{appID, provider, issuer}], nil
}

type fakeParticipantProvisioner struct {
	projections  map[string]identitydomain.ParticipantProjection // principalID
	calls        []identitydomain.ParticipantProjectionInput
	err          error
	seedDisabled map[string]bool
	nextID       int
}

func newFakeParticipantProvisioner() *fakeParticipantProvisioner {
	return &fakeParticipantProvisioner{projections: map[string]identitydomain.ParticipantProjection{}, seedDisabled: map[string]bool{}}
}

func (r *fakeParticipantProvisioner) EnsureParticipant(_ context.Context, input identitydomain.ParticipantProjectionInput) (identitydomain.ParticipantProjection, error) {
	r.calls = append(r.calls, input)
	if r.err != nil {
		return identitydomain.ParticipantProjection{}, r.err
	}
	if projection, ok := r.projections[input.PrincipalID]; ok {
		return projection, nil
	}
	r.nextID++
	projection := identitydomain.ParticipantProjection{
		ID:          fmt.Sprintf("participant-%d", r.nextID),
		AppID:       input.AppID,
		PrincipalID: input.PrincipalID,
		Status:      identitydomain.StatusActive,
	}
	if r.seedDisabled[input.PrincipalID] {
		projection.Status = identitydomain.StatusDisabled
	}
	r.projections[input.PrincipalID] = projection
	return projection, nil
}

type fakeTransactor struct {
	calls int
	err   error
}

func (t *fakeTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	t.calls++
	if t.err != nil {
		return t.err
	}
	return fn(ctx)
}

type funcVerifier func(ctx context.Context, input identitydomain.AssertionInput) (identitydomain.IdentityAssertion, error)

func (f funcVerifier) VerifyAssertion(ctx context.Context, input identitydomain.AssertionInput) (identitydomain.IdentityAssertion, error) {
	return f(ctx, input)
}

type exchangeHarness struct {
	service      *ExchangeService
	keys         *fakeAPIKeyRepo
	identities   *fakeIdentityRepo
	sources      *fakeAppIdentitySourceRepo
	participants *fakeParticipantProvisioner
	transactor   *fakeTransactor
	tokens       *tokengateway.Issuer
	clock        *fakeClock
	audit        *fakeAuditSink
}

func newExchangeHarness(t *testing.T, mutate func(*ExchangeDependencies)) *exchangeHarness {
	t.Helper()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: now}
	tokens, err := tokengateway.New(tokengateway.Config{
		SigningKey:   testSigningKey,
		SigningKeyID: "test-1",
		TTL:          15 * time.Minute,
		Clock:        clock,
	})
	if err != nil {
		t.Fatalf("token.New() error = %v", err)
	}
	auditSink := &fakeAuditSink{}
	deps := ExchangeDependencies{
		Verifier:                    NewTrustedBackendAssertionVerifier(),
		IdentityRepository:          newFakeIdentityRepo(),
		APIKeyRepository:            newFakeAPIKeyRepo(),
		AppIdentitySourceRepository: newFakeSourceRepo(),
		ParticipantProvisioner:      newFakeParticipantProvisioner(),
		TokenIssuer:                 tokens,
		Transactor:                  &fakeTransactor{},
		Clock:                       clock,
		AuditSink:                   auditSink,
	}
	if mutate != nil {
		mutate(&deps)
	}
	service, err := NewExchangeService(deps)
	if err != nil {
		t.Fatalf("NewExchangeService() error = %v", err)
	}
	return &exchangeHarness{
		service:      service,
		keys:         deps.APIKeyRepository.(*fakeAPIKeyRepo),
		identities:   deps.IdentityRepository.(*fakeIdentityRepo),
		sources:      deps.AppIdentitySourceRepository.(*fakeAppIdentitySourceRepo),
		participants: deps.ParticipantProvisioner.(*fakeParticipantProvisioner),
		transactor:   deps.Transactor.(*fakeTransactor),
		tokens:       tokens,
		clock:        clock,
		audit:        auditSink,
	}
}

func activeApp(id, code string) identitydomain.App {
	return identitydomain.App{ID: id, Code: code, Name: code, Status: identitydomain.StatusActive}
}

func validExchangeInput(key string) ExchangeInput {
	display := "Alice"
	avatar := "https://cdn.example.test/a.png"
	return ExchangeInput{
		APIKey:        key,
		Provider:      "joymini",
		Issuer:        "user",
		Subject:       "user-42",
		PrincipalType: identitydomain.PrincipalTypeHuman,
		Scopes:        []string{identitydomain.ScopeIM},
		Profile: identitydomain.Profile{
			DisplayName: &display,
			AvatarURL:   &avatar,
		},
	}
}

func seedStandardHarness(t *testing.T, mutate func(*ExchangeDependencies)) (*exchangeHarness, string) {
	t.Helper()
	h := newExchangeHarness(t, mutate)
	key := testAPIKey("keyone")
	h.identities.seedApp(activeApp(testAppOne, "joymini"))
	h.keys.seed(key, testAppOne, []string{identitydomain.ScopeIM}, identitydomain.APIKeyStatusActive)
	h.sources.seed(testAppOne, "joymini", "user")
	return h, key
}

// Req: 平台访问令牌换发
// Type: positive
func TestExchangeService_SuccessIssuesTokenAndCreatesProjection(t *testing.T) {
	h, key := seedStandardHarness(t, nil)
	result, err := h.service.Exchange(context.Background(), validExchangeInput(key))
	if err != nil {
		t.Fatalf("Exchange() error = %v", err)
	}
	if result.Token.AccessToken == "" || result.Token.TokenType != identitydomain.TokenTypeBearer || result.Token.ExpiresIn != 900 {
		t.Fatalf("issued token = %+v", result.Token)
	}
	if len(result.Token.Scopes) != 1 || result.Token.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("token scopes = %v, want [im]", result.Token.Scopes)
	}
	claims, err := h.tokens.Verify(context.Background(), result.Token.AccessToken)
	if err != nil {
		t.Fatalf("Verify(issued token) error = %v", err)
	}
	if claims.Subject != result.PrincipalID || claims.AppID != testAppOne {
		t.Fatalf("claims sub/app = %s/%s, want %s/%s", claims.Subject, claims.AppID, result.PrincipalID, testAppOne)
	}
	if len(claims.Scopes) != 1 || claims.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("claims scopes = %v, want [im]", claims.Scopes)
	}
	if result.APIKeyID == "" || result.PrincipalID == "" || result.ParticipantID == "" {
		t.Fatalf("result missing ids: %+v", result)
	}
	if len(h.identities.accounts) != 1 || len(h.identities.externals) != 1 || len(h.identities.principals) != 1 {
		t.Fatalf("identity row counts accounts=%d externals=%d principals=%d, want 1/1/1",
			len(h.identities.accounts), len(h.identities.externals), len(h.identities.principals))
	}
	if len(h.participants.calls) != 1 || len(h.participants.projections) != 1 {
		t.Fatalf("participant calls=%d projections=%d, want 1/1", len(h.participants.calls), len(h.participants.projections))
	}
	call := h.participants.calls[0]
	if call.AppID != testAppOne || call.PrincipalID != result.PrincipalID || call.ParticipantType != identitydomain.PrincipalTypeHuman {
		t.Fatalf("participant input = %+v", call)
	}
	if len(h.keys.touches) != 1 || h.keys.touches[0] != result.APIKeyID || !h.keys.touchTime[0].Equal(h.clock.now) {
		t.Fatalf("touches = %v at %v, want %s at %v", h.keys.touches, h.keys.touchTime, result.APIKeyID, h.clock.now)
	}
	if h.transactor.calls != 1 {
		t.Fatalf("transaction calls = %d, want 1", h.transactor.calls)
	}
	if result.Provider != "joymini" || result.Issuer != "user" || result.PrincipalType != identitydomain.PrincipalTypeHuman {
		t.Fatalf("result audit fields = %+v", result)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestExchangeService_IdempotentAndSharesWithinAppIsolatesAcrossApps(t *testing.T) {
	h, keyOne := seedStandardHarness(t, nil)
	keyTwo := testAPIKey("keytwo")
	h.keys.seed(keyTwo, testAppOne, []string{identitydomain.ScopeIM}, identitydomain.APIKeyStatusActive)

	first, err := h.service.Exchange(context.Background(), validExchangeInput(keyOne))
	if err != nil {
		t.Fatalf("first Exchange() error = %v", err)
	}
	second, err := h.service.Exchange(context.Background(), validExchangeInput(keyOne))
	if err != nil {
		t.Fatalf("second Exchange() error = %v", err)
	}
	if second.PrincipalID != first.PrincipalID || second.ParticipantID != first.ParticipantID {
		t.Fatalf("repeat exchange ids = %s/%s, want %s/%s", second.PrincipalID, second.ParticipantID, first.PrincipalID, first.ParticipantID)
	}
	if len(h.identities.accounts) != 1 || len(h.identities.externals) != 1 || len(h.identities.principals) != 1 || len(h.participants.projections) != 1 {
		t.Fatalf("repeat created duplicates: accounts=%d externals=%d principals=%d participants=%d",
			len(h.identities.accounts), len(h.identities.externals), len(h.identities.principals), len(h.participants.projections))
	}

	viaSecondKey, err := h.service.Exchange(context.Background(), validExchangeInput(keyTwo))
	if err != nil {
		t.Fatalf("second key Exchange() error = %v", err)
	}
	if viaSecondKey.PrincipalID != first.PrincipalID || viaSecondKey.ParticipantID != first.ParticipantID {
		t.Fatalf("same-app second key ids = %s/%s, want shared %s/%s", viaSecondKey.PrincipalID, viaSecondKey.ParticipantID, first.PrincipalID, first.ParticipantID)
	}
	if viaSecondKey.APIKeyID == first.APIKeyID {
		t.Fatalf("second key audit api_key_id reused %q", viaSecondKey.APIKeyID)
	}
	if len(h.identities.principals) != 1 || len(h.participants.projections) != 1 {
		t.Fatalf("same-app second key created duplicates: principals=%d participants=%d", len(h.identities.principals), len(h.participants.projections))
	}

	h.identities.seedApp(activeApp(testAppTwo, "other-app"))
	appTwoKey := testAPIKey("apptwo")
	h.keys.seed(appTwoKey, testAppTwo, []string{identitydomain.ScopeIM}, identitydomain.APIKeyStatusActive)
	h.sources.seed(testAppTwo, "joymini", "user")
	otherApp, err := h.service.Exchange(context.Background(), validExchangeInput(appTwoKey))
	if err != nil {
		t.Fatalf("cross-app Exchange() error = %v", err)
	}
	if otherApp.PrincipalID == first.PrincipalID || otherApp.ParticipantID == first.ParticipantID {
		t.Fatalf("cross-app ids reused: principal %s->%s participant %s->%s", first.PrincipalID, otherApp.PrincipalID, first.ParticipantID, otherApp.ParticipantID)
	}
	if otherApp.AppID != testAppTwo {
		t.Fatalf("cross-app AppID = %q, want %q", otherApp.AppID, testAppTwo)
	}
	if len(h.identities.accounts) != 1 || len(h.identities.externals) != 1 {
		t.Fatalf("cross-app account/external should be shared: accounts=%d externals=%d", len(h.identities.accounts), len(h.identities.externals))
	}
	if len(h.identities.principals) != 2 || len(h.participants.projections) != 2 {
		t.Fatalf("cross-app principals/participants = %d/%d, want 2/2", len(h.identities.principals), len(h.participants.projections))
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestExchangeService_AlternativeVerifierAndControlledScopeWithoutIM(t *testing.T) {
	verifierCalls := 0
	altVerifier := funcVerifier(func(_ context.Context, input identitydomain.AssertionInput) (identitydomain.IdentityAssertion, error) {
		verifierCalls++
		if input.AppID != testAppOne {
			return identitydomain.IdentityAssertion{}, errors.New("missing app context")
		}
		return identitydomain.IdentityAssertion{
			Provider:      "cairn",
			Issuer:        "phone",
			Subject:       "+639171234567",
			PrincipalType: identitydomain.PrincipalTypeHuman,
			Profile:       identitydomain.Profile{DisplayName: strPtr("Phone User")},
		}, nil
	})
	h := newExchangeHarness(t, func(deps *ExchangeDependencies) {
		deps.Verifier = altVerifier
		deps.KnownScopes = []string{identitydomain.ScopeIM, "ai"}
	})
	key := testAPIKey("scopeai")
	h.identities.seedApp(activeApp(testAppOne, "joymini"))
	h.keys.seed(key, testAppOne, []string{"ai"}, identitydomain.APIKeyStatusActive)
	h.sources.seed(testAppOne, "cairn", "phone")

	input := ExchangeInput{
		APIKey:        key,
		Provider:      "frontend",
		Issuer:        "browser",
		Subject:       "opaque-login-session",
		PrincipalType: identitydomain.PrincipalTypeHuman,
		Scopes:        []string{"ai"},
	}
	result, err := h.service.Exchange(context.Background(), input)
	if err != nil {
		t.Fatalf("Exchange() error = %v", err)
	}
	if verifierCalls != 1 {
		t.Fatalf("verifier calls = %d, want 1", verifierCalls)
	}
	if len(h.participants.calls) != 0 || len(h.participants.projections) != 0 || result.ParticipantID != "" {
		t.Fatalf("non-im scope must not project participant: calls=%d projections=%d id=%q",
			len(h.participants.calls), len(h.participants.projections), result.ParticipantID)
	}
	if len(h.identities.accounts) != 1 || len(h.identities.principals) != 1 {
		t.Fatalf("account/principal rows = %d/%d, want 1/1", len(h.identities.accounts), len(h.identities.principals))
	}
	ext, ok := h.identities.externals[externalKey{"cairn", "phone", "+639171234567"}]
	if !ok || ext.Subject != "+639171234567" {
		t.Fatalf("verified assertion namespace not persisted: %+v ok=%v", h.identities.externals, ok)
	}
	claims, err := h.tokens.Verify(context.Background(), result.Token.AccessToken)
	if err != nil {
		t.Fatalf("Verify(token) error = %v", err)
	}
	if len(claims.Scopes) != 1 || claims.Scopes[0] != "ai" {
		t.Fatalf("claim scopes = %v, want [ai] without im", claims.Scopes)
	}
	if result.Token.ExpiresIn != 900 || claims.Subject != result.PrincipalID {
		t.Fatalf("claims/result mismatch: claims=%+v result=%+v", claims, result)
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestExchangeService_RejectsInvalidInputWithoutWrites(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ExchangeInput)
	}{
		{name: "missing provider", mutate: func(in *ExchangeInput) { in.Provider = "" }},
		{name: "bad provider slug", mutate: func(in *ExchangeInput) { in.Provider = "JoyMini" }},
		{name: "bad issuer slug", mutate: func(in *ExchangeInput) { in.Issuer = "-admin" }},
		{name: "missing subject", mutate: func(in *ExchangeInput) { in.Subject = "" }},
		{name: "subject edge whitespace", mutate: func(in *ExchangeInput) { in.Subject = " user-42 " }},
		{name: "subject control char", mutate: func(in *ExchangeInput) { in.Subject = "user\x0042" }},
		{name: "subject too long", mutate: func(in *ExchangeInput) { in.Subject = strings.Repeat("s", 256) }},
		{name: "missing principal type", mutate: func(in *ExchangeInput) { in.PrincipalType = "" }},
		{name: "magic principal type", mutate: func(in *ExchangeInput) { in.PrincipalType = "awaiting_human" }},
		{name: "empty scopes", mutate: func(in *ExchangeInput) { in.Scopes = []string{} }},
		{name: "nil scopes", mutate: func(in *ExchangeInput) { in.Scopes = nil }},
		{name: "unknown scope", mutate: func(in *ExchangeInput) { in.Scopes = []string{"ai"} }},
		{name: "invalid scope syntax", mutate: func(in *ExchangeInput) { in.Scopes = []string{"IM"} }},
		{name: "duplicate scope", mutate: func(in *ExchangeInput) { in.Scopes = []string{"im", "im"} }},
		{name: "invalid display name", mutate: func(in *ExchangeInput) { in.Profile.DisplayName = strPtr("") }},
		{name: "display name control", mutate: func(in *ExchangeInput) { in.Profile.DisplayName = strPtr("Al\x00ice") }},
		{name: "invalid avatar", mutate: func(in *ExchangeInput) { in.Profile.AvatarURL = strPtr("") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, key := seedStandardHarness(t, nil)
			input := validExchangeInput(key)
			tc.mutate(&input)
			_, err := h.service.Exchange(context.Background(), input)
			if !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
				t.Fatalf("Exchange() error = %v, want ErrInvalidIdentityInput", err)
			}
			if len(h.identities.accounts) != 0 || len(h.identities.externals) != 0 || len(h.identities.principals) != 0 ||
				len(h.participants.calls) != 0 || len(h.keys.touches) != 0 || h.transactor.calls != 0 {
				t.Fatalf("invalid input wrote state: accounts=%d externals=%d principals=%d participantCalls=%d touches=%d txCalls=%d",
					len(h.identities.accounts), len(h.identities.externals), len(h.identities.principals),
					len(h.participants.calls), len(h.keys.touches), h.transactor.calls)
			}
		})
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestExchangeService_RejectsUnallowedScopesAndUnregisteredSources(t *testing.T) {
	t.Run("scope not granted by api key", func(t *testing.T) {
		h, key := seedStandardHarness(t, func(deps *ExchangeDependencies) {
			deps.KnownScopes = []string{identitydomain.ScopeIM, "ai"}
		})
		input := validExchangeInput(key)
		input.Scopes = []string{"ai"}
		_, err := h.service.Exchange(context.Background(), input)
		if !errors.Is(err, identitydomain.ErrScopeNotAllowed) {
			t.Fatalf("Exchange() error = %v, want ErrScopeNotAllowed", err)
		}
		if len(h.identities.accounts) != 0 || len(h.participants.calls) != 0 || len(h.keys.touches) != 0 || h.sources.calls != 0 {
			t.Fatalf("scope rejection wrote or queried: accounts=%d participantCalls=%d touches=%d sourceCalls=%d",
				len(h.identities.accounts), len(h.participants.calls), len(h.keys.touches), h.sources.calls)
		}
	})

	t.Run("unregistered provider issuer", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		h.sources.sources = map[sourceKey]bool{}
		input := validExchangeInput(key)
		_, err := h.service.Exchange(context.Background(), input)
		if !errors.Is(err, identitydomain.ErrIdentitySourceNotAllowed) {
			t.Fatalf("Exchange() error = %v, want ErrIdentitySourceNotAllowed", err)
		}
		if len(h.identities.accounts) != 0 || len(h.identities.externals) != 0 || len(h.identities.principals) != 0 ||
			len(h.participants.calls) != 0 || len(h.keys.touches) != 0 || h.transactor.calls != 0 {
			t.Fatalf("source rejection wrote state: accounts=%d externals=%d principals=%d participantCalls=%d touches=%d txCalls=%d",
				len(h.identities.accounts), len(h.identities.externals), len(h.identities.principals),
				len(h.participants.calls), len(h.keys.touches), h.transactor.calls)
		}
	})

	t.Run("alternative verifier namespace not allowlisted", func(t *testing.T) {
		h, key := seedStandardHarness(t, func(deps *ExchangeDependencies) {
			deps.Verifier = funcVerifier(func(context.Context, identitydomain.AssertionInput) (identitydomain.IdentityAssertion, error) {
				return identitydomain.IdentityAssertion{
					Provider: "cairn", Issuer: "oauth", Subject: "sub-1", PrincipalType: identitydomain.PrincipalTypeHuman,
				}, nil
			})
		})
		_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
		if !errors.Is(err, identitydomain.ErrIdentitySourceNotAllowed) {
			t.Fatalf("Exchange() error = %v, want ErrIdentitySourceNotAllowed", err)
		}
		if len(h.identities.accounts) != 0 || len(h.participants.calls) != 0 || h.transactor.calls != 0 {
			t.Fatalf("verified namespace rejection wrote state: accounts=%d participantCalls=%d txCalls=%d",
				len(h.identities.accounts), len(h.participants.calls), h.transactor.calls)
		}
	})
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestExchangeService_RejectsInvalidAndInactiveCredentials(t *testing.T) {
	t.Run("malformed missing unknown or mismatched api key", func(t *testing.T) {
		validRaw := testAPIKey("keyone")
		cases := []struct {
			name  string
			key   string
			setup func(*fakeAPIKeyRepo)
		}{
			{name: "empty", key: ""},
			{name: "malformed", key: "not-a-cairn-key"},
			{name: "prefix too short", key: "cairn_ak_ab_" + strings.Repeat("s", 40)},
			{name: "secret too short", key: "cairn_ak_keyone_short"},
			{name: "not found", key: testAPIKey("missing")},
			{name: "hash mismatch", key: "cairn_ak_keyone_" + strings.Repeat("x", 40)},
			{name: "revoked", key: validRaw, setup: func(r *fakeAPIKeyRepo) {
				prefix, _ := identitydomain.ParseAPIKey(validRaw)
				key := r.keys[prefix]
				key.Status = identitydomain.APIKeyStatusRevoked
				now := time.Now()
				key.RevokedAt = &now
				r.keys[prefix] = key
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				h, key := seedStandardHarness(t, nil)
				if tc.setup != nil {
					tc.setup(h.keys)
				}
				input := validExchangeInput(key)
				input.APIKey = tc.key
				_, err := h.service.Exchange(context.Background(), input)
				want := identitydomain.ErrInvalidCredential
				if tc.name == "revoked" {
					want = identitydomain.ErrCredentialDisabled
				}
				if !errors.Is(err, want) {
					t.Fatalf("Exchange() error = %v, want %v", err, want)
				}
				if len(h.identities.accounts) != 0 || len(h.identities.externals) != 0 || len(h.identities.principals) != 0 ||
					len(h.participants.calls) != 0 || len(h.keys.touches) != 0 || h.transactor.calls != 0 {
					t.Fatalf("credential rejection wrote state")
				}
			})
		}
	})

	t.Run("disabled app", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		h.identities.apps[testAppOne] = identitydomain.App{ID: testAppOne, Code: "joymini", Name: "joymini", Status: identitydomain.StatusDisabled}
		_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
		if !errors.Is(err, identitydomain.ErrCredentialDisabled) {
			t.Fatalf("Exchange() error = %v, want ErrCredentialDisabled", err)
		}
		if len(h.identities.accounts) != 0 || h.transactor.calls != 0 || len(h.keys.touches) != 0 {
			t.Fatalf("disabled app wrote state")
		}
	})

	t.Run("app disabled after pre-transaction lookup", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		h.identities.disableAppOnCall = 2
		_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
		if !errors.Is(err, identitydomain.ErrCredentialDisabled) {
			t.Fatalf("Exchange() error = %v, want ErrCredentialDisabled", err)
		}
		if h.identities.appCalls < 2 {
			t.Fatalf("app lookups = %d, want at least 2 (inside transaction recheck)", h.identities.appCalls)
		}
		if h.identities.ensureAcctCall != 0 || len(h.participants.calls) != 0 || len(h.keys.touches) != 0 {
			t.Fatalf("disabled app inside transaction wrote state: accounts=%d participants=%d touches=%d",
				h.identities.ensureAcctCall, len(h.participants.calls), len(h.keys.touches))
		}
	})

	t.Run("disabled account", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		account := identitydomain.Account{ID: "account-disabled", Status: identitydomain.StatusDisabled}
		h.identities.accounts[account.ID] = account
		h.identities.externals[externalKey{"joymini", "user", "user-42"}] = identitydomain.ExternalIdentity{
			ID: "external-disabled", AccountID: account.ID, Provider: "joymini", Issuer: "user", Subject: "user-42",
		}
		_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
		if !errors.Is(err, identitydomain.ErrCredentialDisabled) {
			t.Fatalf("Exchange() error = %v, want ErrCredentialDisabled", err)
		}
		if len(h.identities.principals) != 0 || len(h.participants.calls) != 0 || len(h.keys.touches) != 0 {
			t.Fatalf("disabled account wrote state")
		}
	})

	t.Run("disabled principal", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		account := identitydomain.Account{ID: "account-disabled-principal", Status: identitydomain.StatusActive}
		h.identities.accounts[account.ID] = account
		h.identities.externals[externalKey{"joymini", "user", "user-42"}] = identitydomain.ExternalIdentity{
			ID: "external-disabled-principal", AccountID: account.ID, Provider: "joymini", Issuer: "user", Subject: "user-42",
		}
		h.identities.seedDisabledPrincipal(testAppOne, account.ID)
		_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
		if !errors.Is(err, identitydomain.ErrCredentialDisabled) {
			t.Fatalf("Exchange() error = %v, want ErrCredentialDisabled", err)
		}
		if len(h.participants.calls) != 0 || len(h.keys.touches) != 0 {
			t.Fatalf("disabled principal wrote state")
		}
	})

	t.Run("disabled participant", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		account := identitydomain.Account{ID: "account-disabled-participant", Status: identitydomain.StatusActive}
		h.identities.accounts[account.ID] = account
		h.identities.externals[externalKey{"joymini", "user", "user-42"}] = identitydomain.ExternalIdentity{
			ID: "external-disabled-participant", AccountID: account.ID, Provider: "joymini", Issuer: "user", Subject: "user-42",
		}
		accountID := account.ID
		principal := identitydomain.Principal{
			ID: "principal-disabled-participant", AppID: testAppOne, AccountID: &accountID,
			PrincipalType: identitydomain.PrincipalTypeHuman, Status: identitydomain.StatusActive,
		}
		h.identities.principals[principalMapKey(testAppOne, account.ID)] = principal
		h.participants.seedDisabled[principal.ID] = true
		_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
		if !errors.Is(err, identitydomain.ErrCredentialDisabled) {
			t.Fatalf("Exchange() error = %v, want ErrCredentialDisabled", err)
		}
		if len(h.keys.touches) != 0 {
			t.Fatalf("disabled participant touched api key")
		}
	})

	t.Run("principal type mismatch", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		account := identitydomain.Account{ID: "account-type-mismatch", Status: identitydomain.StatusActive}
		h.identities.accounts[account.ID] = account
		h.identities.externals[externalKey{"joymini", "user", "user-42"}] = identitydomain.ExternalIdentity{
			ID: "external-type-mismatch", AccountID: account.ID, Provider: "joymini", Issuer: "user", Subject: "user-42",
		}
		accountID := account.ID
		principal := identitydomain.Principal{
			ID: "principal-bot", AppID: testAppOne, AccountID: &accountID,
			PrincipalType: identitydomain.PrincipalTypeBot, Status: identitydomain.StatusActive,
		}
		h.identities.principals[principalMapKey(testAppOne, account.ID)] = principal
		_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
		if !errors.Is(err, identitydomain.ErrForbidden) {
			t.Fatalf("Exchange() error = %v, want ErrForbidden", err)
		}
		if len(h.participants.calls) != 0 || len(h.keys.touches) != 0 {
			t.Fatalf("principal type mismatch wrote state")
		}
	})
}

// Req: 平台访问令牌换发
// Type: negative
func TestExchangeService_PersistenceFailuresPropagateAndRollbackSignal(t *testing.T) {
	boom := fmt.Errorf("%w: injected failure", identitydomain.ErrPersistenceUnavailable)
	cases := []struct {
		name  string
		setup func(*exchangeHarness)
	}{
		{name: "api key lookup", setup: func(h *exchangeHarness) { h.keys.findErr = boom }},
		{name: "app lookup", setup: func(h *exchangeHarness) { h.identities.appErr = boom }},
		{name: "source lookup", setup: func(h *exchangeHarness) { h.sources.err = boom }},
		{name: "account ensure", setup: func(h *exchangeHarness) { h.identities.ensureAcctErr = boom }},
		{name: "principal ensure", setup: func(h *exchangeHarness) { h.identities.ensurePrincErr = boom }},
		{name: "participant ensure", setup: func(h *exchangeHarness) { h.participants.err = boom }},
		{name: "touch key", setup: func(h *exchangeHarness) { h.keys.touchErr = boom }},
		{name: "transaction begin/commit", setup: func(h *exchangeHarness) { h.transactor.err = boom }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, key := seedStandardHarness(t, nil)
			tc.setup(h)
			_, err := h.service.Exchange(context.Background(), validExchangeInput(key))
			if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
				t.Fatalf("Exchange() error = %v, want ErrPersistenceUnavailable", err)
			}
		})
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestNewExchangeService_RejectsMissingDependenciesAndInvalidKnownScopes(t *testing.T) {
	base := func() ExchangeDependencies {
		now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
		tokens, err := tokengateway.New(tokengateway.Config{
			SigningKey: testSigningKey, SigningKeyID: "test-1", TTL: 15 * time.Minute, Clock: &fakeClock{now: now},
		})
		if err != nil {
			t.Fatalf("token.New() error = %v", err)
		}
		return ExchangeDependencies{
			Verifier:                    NewTrustedBackendAssertionVerifier(),
			IdentityRepository:          newFakeIdentityRepo(),
			APIKeyRepository:            newFakeAPIKeyRepo(),
			AppIdentitySourceRepository: newFakeSourceRepo(),
			ParticipantProvisioner:      newFakeParticipantProvisioner(),
			TokenIssuer:                 tokens,
			Transactor:                  &fakeTransactor{},
			AuditSink:                   &fakeAuditSink{},
		}
	}
	mutations := []struct {
		name   string
		mutate func(*ExchangeDependencies)
	}{
		{name: "missing verifier", mutate: func(d *ExchangeDependencies) { d.Verifier = nil }},
		{name: "missing identity repository", mutate: func(d *ExchangeDependencies) { d.IdentityRepository = nil }},
		{name: "missing api key repository", mutate: func(d *ExchangeDependencies) { d.APIKeyRepository = nil }},
		{name: "missing source repository", mutate: func(d *ExchangeDependencies) { d.AppIdentitySourceRepository = nil }},
		{name: "missing participant provisioner", mutate: func(d *ExchangeDependencies) { d.ParticipantProvisioner = nil }},
		{name: "missing token issuer", mutate: func(d *ExchangeDependencies) { d.TokenIssuer = nil }},
		{name: "missing transactor", mutate: func(d *ExchangeDependencies) { d.Transactor = nil }},
		{name: "missing audit sink", mutate: func(d *ExchangeDependencies) { d.AuditSink = nil }},
		{name: "explicit empty known scopes", mutate: func(d *ExchangeDependencies) { d.KnownScopes = []string{} }},
		{name: "invalid known scope", mutate: func(d *ExchangeDependencies) { d.KnownScopes = []string{"IM"} }},
		{name: "duplicate known scope", mutate: func(d *ExchangeDependencies) { d.KnownScopes = []string{"im", "im"} }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			deps := base()
			tc.mutate(&deps)
			if _, err := NewExchangeService(deps); err == nil {
				t.Fatal("NewExchangeService() succeeded, want validation error")
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestExchangeService_EmitsTokenExchangeAudit(t *testing.T) {
	t.Run("success includes safe identifiers and no error code", func(t *testing.T) {
		h, key := seedStandardHarness(t, nil)
		input := validExchangeInput(key)
		result, err := h.service.Exchange(context.Background(), input)
		if err != nil {
			t.Fatalf("Exchange() error = %v", err)
		}
		records := h.audit.recordsSnapshot()
		if len(records) != 1 {
			t.Fatalf("audit records = %d, want 1", len(records))
		}
		record := records[0]
		if record.Event != identitydomain.AuditEventTokenExchange || record.Result != identitydomain.AuditResultSuccess {
			t.Fatalf("audit event/result = %q/%q", record.Event, record.Result)
		}
		fields := record.Fields
		if fields.AppID != testAppOne || fields.APIKeyID != result.APIKeyID ||
			fields.PrincipalID != result.PrincipalID || fields.ParticipantID != result.ParticipantID ||
			fields.PrincipalType != identitydomain.PrincipalTypeHuman || fields.Provider != "joymini" ||
			fields.Issuer != "user" || len(fields.Scopes) != 1 || fields.Scopes[0] != identitydomain.ScopeIM {
			t.Fatalf("audit fields = %+v", fields)
		}
		if fields.ErrorCode != "" {
			t.Fatalf("success audit error_code = %q, want empty", fields.ErrorCode)
		}
	})

	t.Run("failure records known fields and error code", func(t *testing.T) {
		h, key := seedStandardHarness(t, func(deps *ExchangeDependencies) {
			deps.KnownScopes = []string{identitydomain.ScopeIM, "ai"}
		})
		input := validExchangeInput(key)
		input.Scopes = []string{"ai"}
		_, err := h.service.Exchange(context.Background(), input)
		if !errors.Is(err, identitydomain.ErrScopeNotAllowed) {
			t.Fatalf("Exchange() error = %v, want ErrScopeNotAllowed", err)
		}
		records := h.audit.recordsSnapshot()
		if len(records) != 1 {
			t.Fatalf("audit records = %d, want 1", len(records))
		}
		record := records[0]
		if record.Result != identitydomain.AuditResultFailure || record.Fields.ErrorCode != "FORBIDDEN" {
			t.Fatalf("failure audit result/code = %q/%q", record.Result, record.Fields.ErrorCode)
		}
		if record.Fields.AppID != testAppOne || record.Fields.APIKeyID == "" ||
			record.Fields.PrincipalID != "" || len(record.Fields.Scopes) != 1 || record.Fields.Scopes[0] != "ai" {
			t.Fatalf("failure audit fields = %+v", record.Fields)
		}
	})
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestExchangeService_RecordRejectionAuditsWithoutRequestFields(t *testing.T) {
	h, _ := seedStandardHarness(t, nil)
	h.service.RecordTokenExchangeRejection(context.Background(), fmt.Errorf("%w: marker", identitydomain.ErrInvalidCredential))
	records := h.audit.recordsSnapshot()
	if len(records) != 1 {
		t.Fatalf("audit records = %d, want 1", len(records))
	}
	record := records[0]
	if record.Event != identitydomain.AuditEventTokenExchange || record.Result != identitydomain.AuditResultFailure ||
		record.Fields.ErrorCode != "UNAUTHORIZED" {
		t.Fatalf("rejection audit = %+v", record)
	}
	if record.Fields.AppID != "" || record.Fields.APIKeyID != "" || record.Fields.PrincipalID != "" ||
		record.Fields.ParticipantID != "" || len(record.Fields.Scopes) != 0 {
		t.Fatalf("rejection audit leaked request fields: %+v", record.Fields)
	}
}

// Req: 策略管理授权与租户隔离
// Type: positive
func TestExchangeService_DefaultKnownScopesAllowIMAdmin(t *testing.T) {
	h := newExchangeHarness(t, nil)
	h.identities.seedApp(activeApp(testAppOne, "joymini"))
	key := testAPIKey("adminone")
	h.keys.seed(key, testAppOne, []string{identitydomain.ScopeIM, identitydomain.ScopeIMAdmin}, identitydomain.APIKeyStatusActive)
	h.sources.seed(testAppOne, "joymini", "user")

	input := validExchangeInput(key)
	input.Scopes = []string{identitydomain.ScopeIM, identitydomain.ScopeIMAdmin}
	result, err := h.service.Exchange(context.Background(), input)
	if err != nil {
		t.Fatalf("Exchange() error = %v", err)
	}
	if len(result.Token.Scopes) != 2 || result.Token.Scopes[0] != identitydomain.ScopeIM ||
		result.Token.Scopes[1] != identitydomain.ScopeIMAdmin {
		t.Fatalf("token scopes = %v, want [im im_admin]", result.Token.Scopes)
	}
	if result.ParticipantID == "" {
		t.Fatal("admin key including im scope must provision participant")
	}
}
