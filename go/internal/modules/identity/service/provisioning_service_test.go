package identity_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
)

type fakeProvisioningRepo struct {
	app            identitydomain.App
	apiKey         identitydomain.APIKey
	appCreateInput identitydomain.AppCreateInput
	apiKeyInput    identitydomain.APIKeyCreateInput
	statusCall     struct {
		code   string
		status identitydomain.Status
	}
	sourceCall struct{ appCode, provider, issuer string }
	revokeCall struct {
		appCode, name string
		at            time.Time
	}
	createAppCalls  int
	statusCalls     int
	sourceCalls     int
	createKeyCalls  int
	revokeKeyCalls  int
	err             error
	returnedSources identitydomain.AppIdentitySource
}

func (f *fakeProvisioningRepo) CreateApp(_ context.Context, input identitydomain.AppCreateInput) (identitydomain.App, error) {
	f.createAppCalls++
	f.appCreateInput = input
	if f.err != nil {
		return identitydomain.App{}, f.err
	}
	app := identitydomain.App{ID: "app-1", Code: input.Code, Name: input.Name, Status: identitydomain.StatusActive}
	f.app = app
	return app, nil
}

func (f *fakeProvisioningRepo) SetAppStatus(_ context.Context, appCode string, status identitydomain.Status) (identitydomain.App, error) {
	f.statusCalls++
	f.statusCall = struct {
		code   string
		status identitydomain.Status
	}{code: appCode, status: status}
	if f.err != nil {
		return identitydomain.App{}, f.err
	}
	app := identitydomain.App{ID: "app-1", Code: appCode, Name: "JoyMini", Status: status}
	f.app = app
	return app, nil
}

func (f *fakeProvisioningRepo) AddIdentitySource(_ context.Context, appCode, provider, issuer string) (identitydomain.AppIdentitySource, error) {
	f.sourceCalls++
	f.sourceCall = struct{ appCode, provider, issuer string }{appCode: appCode, provider: provider, issuer: issuer}
	if f.err != nil {
		return identitydomain.AppIdentitySource{}, f.err
	}
	return identitydomain.AppIdentitySource{AppID: "app-1", Provider: provider, Issuer: issuer}, nil
}

func (f *fakeProvisioningRepo) CreateAPIKey(_ context.Context, input identitydomain.APIKeyCreateInput) (identitydomain.APIKey, error) {
	f.createKeyCalls++
	f.apiKeyInput = input
	if f.err != nil {
		return identitydomain.APIKey{}, f.err
	}
	key := identitydomain.APIKey{
		ID:        "key-1",
		AppID:     "app-1",
		Name:      input.Name,
		KeyPrefix: input.KeyPrefix,
		KeyHash:   append([]byte(nil), input.KeyHash...),
		Scopes:    append([]string(nil), input.Scopes...),
		Status:    identitydomain.APIKeyStatusActive,
	}
	f.apiKey = key
	return key, nil
}

func (f *fakeProvisioningRepo) RevokeAPIKey(_ context.Context, appCode, name string, revokedAt time.Time) (identitydomain.APIKey, error) {
	f.revokeKeyCalls++
	f.revokeCall = struct {
		appCode, name string
		at            time.Time
	}{appCode: appCode, name: name, at: revokedAt}
	if f.err != nil {
		return identitydomain.APIKey{}, f.err
	}
	at := revokedAt
	return identitydomain.APIKey{
		ID:        "key-1",
		AppID:     "app-1",
		Name:      name,
		KeyPrefix: "abcd1234",
		Scopes:    []string{identitydomain.ScopeIM},
		Status:    identitydomain.APIKeyStatusRevoked,
		RevokedAt: &at,
	}, nil
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time { return c.now }

func newProvisioningService(t *testing.T, repo *fakeProvisioningRepo, mutate func(*serviceidentity.ProvisioningDependencies)) *serviceidentity.ProvisioningService {
	t.Helper()
	deps := serviceidentity.ProvisioningDependencies{Repository: repo}
	if mutate != nil {
		mutate(&deps)
	}
	service, err := serviceidentity.NewProvisioningService(deps)
	if err != nil {
		t.Fatalf("NewProvisioningService() error = %v", err)
	}
	return service
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestProvisioningService_CreateDisableAppAndAddSource(t *testing.T) {
	repo := &fakeProvisioningRepo{}
	service := newProvisioningService(t, repo, nil)
	ctx := context.Background()

	app, err := service.CreateApp(ctx, "joymini", "JoyMini")
	if err != nil {
		t.Fatalf("CreateApp() error = %v", err)
	}
	if app.Code != "joymini" || app.Status != identitydomain.StatusActive || repo.createAppCalls != 1 {
		t.Fatalf("CreateApp() = %+v calls=%d", app, repo.createAppCalls)
	}

	disabled, err := service.DisableApp(ctx, "joymini")
	if err != nil {
		t.Fatalf("DisableApp() error = %v", err)
	}
	if disabled.Status != identitydomain.StatusDisabled || repo.statusCall.code != "joymini" ||
		repo.statusCall.status != identitydomain.StatusDisabled {
		t.Fatalf("DisableApp() = %+v call=%+v", disabled, repo.statusCall)
	}

	source, err := service.AddIdentitySource(ctx, "joymini", "joymini", "user")
	if err != nil {
		t.Fatalf("AddIdentitySource() error = %v", err)
	}
	if source.Provider != "joymini" || source.Issuer != "user" ||
		repo.sourceCall != (struct{ appCode, provider, issuer string }{"joymini", "joymini", "user"}) {
		t.Fatalf("AddIdentitySource() = %+v call=%+v", source, repo.sourceCall)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestProvisioningService_RejectsInvalidAppAndSourceInput(t *testing.T) {
	repo := &fakeProvisioningRepo{}
	service := newProvisioningService(t, repo, nil)
	ctx := context.Background()

	if _, err := service.CreateApp(ctx, "JoyMini", "JoyMini"); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("CreateApp(uppercase code) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.CreateApp(ctx, "joymini", " padded "); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("CreateApp(padded name) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.CreateApp(ctx, "joymini", strings.Repeat("n", 201)); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("CreateApp(too long name) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.DisableApp(ctx, ""); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("DisableApp(empty) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.AddIdentitySource(ctx, "joymini", "JoyMini", "user"); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("AddIdentitySource(uppercase provider) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.AddIdentitySource(ctx, "joymini", "joymini", "bad issuer"); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("AddIdentitySource(spaced issuer) error = %v, want ErrInvalidIdentityInput", err)
	}
	if repo.createAppCalls != 0 || repo.statusCalls != 0 || repo.sourceCalls != 0 {
		t.Fatalf("invalid inputs touched repository: app=%d status=%d source=%d",
			repo.createAppCalls, repo.statusCalls, repo.sourceCalls)
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestProvisioningService_IssueAPIKeyReturnsPlaintextOnceAndStoresOnlyHash(t *testing.T) {
	repo := &fakeProvisioningRepo{}
	service := newProvisioningService(t, repo, nil)
	ctx := context.Background()

	issued, err := service.IssueAPIKey(ctx, "joymini", "joymini-client", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey() error = %v", err)
	}
	if repo.createKeyCalls != 1 {
		t.Fatalf("CreateAPIKey calls = %d, want 1", repo.createKeyCalls)
	}
	prefix, ok := identitydomain.ParseAPIKey(issued.RawKey)
	if !ok {
		t.Fatalf("issued raw key is malformed: %q", issued.RawKey)
	}
	if prefix != repo.apiKeyInput.KeyPrefix || issued.APIKey.KeyPrefix != prefix {
		t.Fatalf("prefix mismatch: parse=%q input=%q result=%q", prefix, repo.apiKeyInput.KeyPrefix, issued.APIKey.KeyPrefix)
	}
	if repo.apiKeyInput.AppCode != "joymini" || repo.apiKeyInput.Name != "joymini-client" {
		t.Fatalf("CreateAPIKey input = %+v", repo.apiKeyInput)
	}
	if len(repo.apiKeyInput.KeyHash) != 32 ||
		string(repo.apiKeyInput.KeyHash) != string(identitydomain.HashAPIKey(issued.RawKey)) {
		t.Fatalf("stored hash does not match raw key")
	}
	if len(repo.apiKeyInput.Scopes) != 1 || repo.apiKeyInput.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("stored scopes = %v, want [im]", repo.apiKeyInput.Scopes)
	}
	if issued.APIKey.Status != identitydomain.APIKeyStatusActive || issued.APIKey.RevokedAt != nil {
		t.Fatalf("issued key status = %+v", issued.APIKey)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestProvisioningService_RejectsMalformedKeyInputsAndGeneratorFailures(t *testing.T) {
	repo := &fakeProvisioningRepo{}
	ctx := context.Background()

	service := newProvisioningService(t, repo, nil)
	if _, err := service.IssueAPIKey(ctx, "joymini", " padded ", []string{identitydomain.ScopeIM}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(padded name) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.IssueAPIKey(ctx, "joymini", "key", nil); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(empty scopes) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.IssueAPIKey(ctx, "joymini", "key", []string{"IM"}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(uppercase scope) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.IssueAPIKey(ctx, "joymini", "key", []string{"ai"}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(unknown scope) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.IssueAPIKey(ctx, "joymini", "key", []string{identitydomain.ScopeIM, identitydomain.ScopeIM}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(duplicate scope) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.IssueAPIKey(ctx, "joymini", "key", []string{identitydomain.ScopeIMAdmin}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(im_admin without im) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.IssueAPIKey(ctx, "JoyMini", "key", []string{identitydomain.ScopeIM}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(invalid app code) error = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := service.RevokeAPIKey(ctx, "joymini", " "); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("RevokeAPIKey(blank name) error = %v, want ErrInvalidIdentityInput", err)
	}
	if repo.createKeyCalls != 0 || repo.revokeKeyCalls != 0 {
		t.Fatalf("invalid inputs touched repository: create=%d revoke=%d", repo.createKeyCalls, repo.revokeKeyCalls)
	}

	generatorErr := errors.New("entropy failure")
	service = newProvisioningService(t, repo, func(deps *serviceidentity.ProvisioningDependencies) {
		deps.GenerateKey = func() (identitydomain.APIKeyMaterial, error) {
			return identitydomain.APIKeyMaterial{}, generatorErr
		}
	})
	if _, err := service.IssueAPIKey(ctx, "joymini", "key", []string{identitydomain.ScopeIM}); !errors.Is(err, generatorErr) {
		t.Fatalf("IssueAPIKey(generator failure) error = %v, want %v", err, generatorErr)
	}
	if repo.createKeyCalls != 0 {
		t.Fatalf("generator failure still called repository %d times", repo.createKeyCalls)
	}

	service = newProvisioningService(t, repo, func(deps *serviceidentity.ProvisioningDependencies) {
		deps.GenerateKey = func() (identitydomain.APIKeyMaterial, error) {
			return identitydomain.APIKeyMaterial{
				Raw:    "not-a-cairn-key",
				Prefix: "abcd1234",
				Hash:   make([]byte, 32),
			}, nil
		}
	})
	if _, err := service.IssueAPIKey(ctx, "joymini", "key", []string{identitydomain.ScopeIM}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("IssueAPIKey(malformed generator output) error = %v, want ErrInvalidIdentityInput", err)
	}
	if repo.createKeyCalls != 0 {
		t.Fatalf("malformed generated key still called repository %d times", repo.createKeyCalls)
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestProvisioningService_RevokeAPIKeyUsesInjectedClockAndPropagatesRepositoryErrors(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	repo := &fakeProvisioningRepo{}
	service := newProvisioningService(t, repo, func(deps *serviceidentity.ProvisioningDependencies) {
		deps.Clock = fixedClock{now: now}
	})
	ctx := context.Background()

	revoked, err := service.RevokeAPIKey(ctx, "joymini", "joymini-client")
	if err != nil {
		t.Fatalf("RevokeAPIKey() error = %v", err)
	}
	if revoked.Status != identitydomain.APIKeyStatusRevoked || revoked.RevokedAt == nil || !revoked.RevokedAt.Equal(now) {
		t.Fatalf("RevokeAPIKey() result = %+v", revoked)
	}
	if repo.revokeCall.appCode != "joymini" || repo.revokeCall.name != "joymini-client" || !repo.revokeCall.at.Equal(now) {
		t.Fatalf("RevokeAPIKey repo call = %+v", repo.revokeCall)
	}

	repoErr := errors.New("database unavailable")
	repo.err = repoErr
	for name, call := range map[string]func() error{
		"CreateApp":         func() error { _, err := service.CreateApp(ctx, "other", "Other"); return err },
		"DisableApp":        func() error { _, err := service.DisableApp(ctx, "other"); return err },
		"AddIdentitySource": func() error { _, err := service.AddIdentitySource(ctx, "other", "p", "i"); return err },
		"IssueAPIKey": func() error {
			_, err := service.IssueAPIKey(ctx, "other", "key", []string{identitydomain.ScopeIM})
			return err
		},
		"RevokeAPIKey": func() error { _, err := service.RevokeAPIKey(ctx, "other", "key"); return err },
	} {
		if err := call(); !errors.Is(err, repoErr) {
			t.Errorf("%s error = %v, want propagated repository error", name, err)
		}
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: negative
func TestNewProvisioningService_RejectsMissingRepositoryAndInvalidKnownScopes(t *testing.T) {
	if _, err := serviceidentity.NewProvisioningService(serviceidentity.ProvisioningDependencies{}); err == nil {
		t.Fatal("NewProvisioningService() accepted nil repository")
	}
	if _, err := serviceidentity.NewProvisioningService(serviceidentity.ProvisioningDependencies{
		Repository:  &fakeProvisioningRepo{},
		KnownScopes: []string{"IM"},
	}); err == nil {
		t.Fatal("NewProvisioningService() accepted invalid known scope")
	}
	if _, err := serviceidentity.NewProvisioningService(serviceidentity.ProvisioningDependencies{
		Repository:  &fakeProvisioningRepo{},
		KnownScopes: []string{identitydomain.ScopeIM, identitydomain.ScopeIM},
	}); err == nil {
		t.Fatal("NewProvisioningService() accepted duplicate known scope")
	}
}

// Req: 策略管理授权与租户隔离
// Type: positive
func TestProvisioningService_DefaultKnownScopesAllowIMAdmin(t *testing.T) {
	repo := &fakeProvisioningRepo{}
	service := newProvisioningService(t, repo, nil)
	issued, err := service.IssueAPIKey(context.Background(), "joymini", "admin-client",
		[]string{identitydomain.ScopeIM, identitydomain.ScopeIMAdmin})
	if err != nil {
		t.Fatalf("IssueAPIKey() error = %v", err)
	}
	if len(issued.APIKey.Scopes) != 2 || issued.APIKey.Scopes[0] != identitydomain.ScopeIM ||
		issued.APIKey.Scopes[1] != identitydomain.ScopeIMAdmin {
		t.Fatalf("issued scopes = %v, want [im im_admin]", issued.APIKey.Scopes)
	}
}
