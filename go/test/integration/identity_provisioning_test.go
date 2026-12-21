package integration_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/modules/identity/repository"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
)

type integrationClock struct {
	now time.Time
}

func (c integrationClock) Now() time.Time { return c.now }

func setupProvisioningService(
	t *testing.T,
	dbURL string,
	clock identitydomain.Clock,
	generate func() (identitydomain.APIKeyMaterial, error),
) *serviceidentity.ProvisioningService {
	t.Helper()
	pool := newRepositoryIntegrationDB(t, dbURL)
	deps := serviceidentity.ProvisioningDependencies{
		Repository:  identityrepo.NewProvisioningRepository(pool.gorm),
		Clock:       clock,
		GenerateKey: generate,
	}
	service, err := serviceidentity.NewProvisioningService(deps)
	if err != nil {
		t.Fatalf("NewProvisioningService() error = %v", err)
	}
	return service
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestIdentityProvisioningRepository_IssueRotateRevokeAndDisableApp(t *testing.T) {
	dbURL, pool := setupIdentityRepositoryDatabase(t)
	revokeAt := time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	service := setupProvisioningService(t, dbURL, integrationClock{now: revokeAt}, nil)
	ctx := context.Background()

	app, err := service.CreateApp(ctx, "joymini", "JoyMini")
	if err != nil {
		t.Fatalf("CreateApp() error = %v", err)
	}
	if app.Code != "joymini" || app.Name != "JoyMini" || app.Status != identitydomain.StatusActive || app.ID == "" {
		t.Fatalf("CreateApp() = %+v", app)
	}

	source, err := service.AddIdentitySource(ctx, "joymini", "joymini", "user")
	if err != nil {
		t.Fatalf("AddIdentitySource() error = %v", err)
	}
	if source.AppID != app.ID || source.Provider != "joymini" || source.Issuer != "user" {
		t.Fatalf("AddIdentitySource() = %+v", source)
	}
	if _, err := service.AddIdentitySource(ctx, "joymini", "joymini", "admin"); err != nil {
		t.Fatalf("AddIdentitySource(admin) error = %v", err)
	}

	clientKey, err := service.IssueAPIKey(ctx, "joymini", "joymini-client", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey(client) error = %v", err)
	}
	adminKey, err := service.IssueAPIKey(ctx, "joymini", "joymini-admin", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey(admin) error = %v", err)
	}
	if clientKey.RawKey == adminKey.RawKey {
		t.Fatal("distinct named keys returned identical plaintext")
	}
	if _, ok := identitydomain.ParseAPIKey(clientKey.RawKey); !ok {
		t.Fatalf("client raw key is malformed")
	}
	if len(clientKey.APIKey.KeyHash) != 32 || len(adminKey.APIKey.KeyHash) != 32 {
		t.Fatalf("stored key hashes must be 32-byte SHA-256 digests")
	}

	// Plaintext must never be stored: key columns contain only prefix and hash.
	var storedHash []byte
	var storedPrefix string
	if err := pool.QueryRow(ctx, `SELECT key_prefix, key_hash FROM api_keys WHERE id = $1::uuid`,
		clientKey.APIKey.ID).Scan(&storedPrefix, &storedHash); err != nil {
		t.Fatalf("read stored api key: %v", err)
	}
	if storedPrefix != clientKey.APIKey.KeyPrefix {
		t.Fatalf("stored prefix = %q, want %q", storedPrefix, clientKey.APIKey.KeyPrefix)
	}
	if !bytes.Equal(storedHash, identitydomain.HashAPIKey(clientKey.RawKey)) {
		t.Fatal("stored key_hash does not match SHA-256 of issued plaintext")
	}
	if bytes.Contains(storedHash, []byte("cairn_ak_")) || storedPrefix == clientKey.RawKey {
		t.Fatal("plaintext API key material was persisted")
	}

	// Both named keys belong to the same app and remain independently usable.
	apiKeys := identityrepo.NewAPIKeyRepository(pool.gorm)
	for _, issued := range []serviceidentity.IssuedAPIKey{clientKey, adminKey} {
		key, found, err := apiKeys.FindByPrefix(ctx, issued.APIKey.KeyPrefix)
		if err != nil || !found {
			t.Fatalf("FindByPrefix(%q) = found:%v err:%v", issued.APIKey.KeyPrefix, found, err)
		}
		if key.AppID != app.ID || !key.Active() || !identitydomain.APIKeyMatchesHash(key, issued.RawKey) {
			t.Fatalf("loaded key %+v does not match issued key", key)
		}
		if len(key.Scopes) != 1 || key.Scopes[0] != identitydomain.ScopeIM {
			t.Fatalf("loaded scopes = %v, want [im]", key.Scopes)
		}
	}

	revoked, err := service.RevokeAPIKey(ctx, "joymini", "joymini-client")
	if err != nil {
		t.Fatalf("RevokeAPIKey() error = %v", err)
	}
	if revoked.Status != identitydomain.APIKeyStatusRevoked || revoked.RevokedAt == nil ||
		!revoked.RevokedAt.Equal(revokeAt) {
		t.Fatalf("revoked key = %+v, want REVOKED at %s", revoked, revokeAt)
	}
	// Revocation is idempotent and preserves the original revoked_at.
	laterService := setupProvisioningService(t, dbURL, integrationClock{now: revokeAt.Add(time.Hour)}, nil)
	revokedAgain, err := laterService.RevokeAPIKey(ctx, "joymini", "joymini-client")
	if err != nil {
		t.Fatalf("second RevokeAPIKey() error = %v", err)
	}
	if revokedAgain.Status != identitydomain.APIKeyStatusRevoked || revokedAgain.RevokedAt == nil ||
		!revokedAgain.RevokedAt.Equal(revokeAt) {
		t.Fatalf("second revoke = %+v, want preserved revoked_at %s", revokedAgain, revokeAt)
	}
	adminReloaded, found, err := apiKeys.FindByPrefix(ctx, adminKey.APIKey.KeyPrefix)
	if err != nil || !found {
		t.Fatalf("FindByPrefix(admin) = found:%v err:%v", found, err)
	}
	if !adminReloaded.Active() {
		t.Fatalf("revoking one named key disabled another key: %+v", adminReloaded)
	}
	clientReloaded, found, err := apiKeys.FindByPrefix(ctx, clientKey.APIKey.KeyPrefix)
	if err != nil || !found {
		t.Fatalf("FindByPrefix(client) = found:%v err:%v", found, err)
	}
	if clientReloaded.Active() || clientReloaded.Status != identitydomain.APIKeyStatusRevoked || clientReloaded.RevokedAt == nil {
		t.Fatalf("revoked key reloaded = %+v", clientReloaded)
	}

	disabled, err := service.DisableApp(ctx, "joymini")
	if err != nil {
		t.Fatalf("DisableApp() error = %v", err)
	}
	if disabled.Status != identitydomain.StatusDisabled || disabled.ID != app.ID {
		t.Fatalf("DisableApp() = %+v", disabled)
	}
	identities := identityrepo.NewIdentityRepository(pool.gorm)
	loadedApp, found, err := identities.FindAppByID(ctx, app.ID)
	if err != nil || !found {
		t.Fatalf("FindAppByID() = found:%v err:%v", found, err)
	}
	if loadedApp.Status != identitydomain.StatusDisabled {
		t.Fatalf("reloaded app status = %s, want DISABLED", loadedApp.Status)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: negative
func TestIdentityProvisioningRepository_RejectsDuplicatesAndMissingRecords(t *testing.T) {
	dbURL, _ := setupIdentityRepositoryDatabase(t)
	service := setupProvisioningService(t, dbURL, nil, nil)
	ctx := context.Background()

	if _, err := service.CreateApp(ctx, "joymini", "JoyMini"); err != nil {
		t.Fatalf("CreateApp() error = %v", err)
	}
	if _, err := service.CreateApp(ctx, "joymini", "Another"); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("duplicate CreateApp() error = %v, want ErrInvalidIdentityInput", err)
	}

	if _, err := service.AddIdentitySource(ctx, "joymini", "joymini", "user"); err != nil {
		t.Fatalf("AddIdentitySource() error = %v", err)
	}
	if _, err := service.AddIdentitySource(ctx, "joymini", "joymini", "user"); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("duplicate AddIdentitySource() error = %v, want ErrInvalidIdentityInput", err)
	}

	if _, err := service.IssueAPIKey(ctx, "joymini", "joymini-client", []string{identitydomain.ScopeIM}); err != nil {
		t.Fatalf("IssueAPIKey() error = %v", err)
	}
	if _, err := service.IssueAPIKey(ctx, "joymini", "joymini-client", []string{identitydomain.ScopeIM}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("duplicate key name IssueAPIKey() error = %v, want ErrInvalidIdentityInput", err)
	}

	// A generated prefix collision is rejected by the unique key_prefix index.
	collisionPrefix := "abcd1234"
	firstCollision := func() (identitydomain.APIKeyMaterial, error) {
		return materialFromRawKey(t, "cairn_ak_"+collisionPrefix+"_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"), nil
	}
	collisionService := setupProvisioningService(t, dbURL, nil, firstCollision)
	if _, err := collisionService.IssueAPIKey(ctx, "joymini", "key-a", []string{identitydomain.ScopeIM}); err != nil {
		t.Fatalf("first collision key IssueAPIKey() error = %v", err)
	}
	secondCollision := func() (identitydomain.APIKeyMaterial, error) {
		return materialFromRawKey(t, "cairn_ak_"+collisionPrefix+"_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"), nil
	}
	collisionService = setupProvisioningService(t, dbURL, nil, secondCollision)
	if _, err := collisionService.IssueAPIKey(ctx, "joymini", "key-b", []string{identitydomain.ScopeIM}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("duplicate prefix IssueAPIKey() error = %v, want ErrInvalidIdentityInput", err)
	}

	if _, err := service.DisableApp(ctx, "missing"); !errors.Is(err, identitydomain.ErrNotFound) {
		t.Fatalf("DisableApp(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := service.AddIdentitySource(ctx, "missing", "p", "i"); !errors.Is(err, identitydomain.ErrNotFound) {
		t.Fatalf("AddIdentitySource(missing app) error = %v, want ErrNotFound", err)
	}
	if _, err := service.IssueAPIKey(ctx, "missing", "key", []string{identitydomain.ScopeIM}); !errors.Is(err, identitydomain.ErrNotFound) {
		t.Fatalf("IssueAPIKey(missing app) error = %v, want ErrNotFound", err)
	}
	if _, err := service.RevokeAPIKey(ctx, "joymini", "missing-key"); !errors.Is(err, identitydomain.ErrNotFound) {
		t.Fatalf("RevokeAPIKey(missing key) error = %v, want ErrNotFound", err)
	}
}

func materialFromRawKey(t *testing.T, raw string) identitydomain.APIKeyMaterial {
	t.Helper()
	prefix, ok := identitydomain.ParseAPIKey(raw)
	if !ok {
		t.Fatalf("invalid test raw key")
	}
	return identitydomain.APIKeyMaterial{
		Raw:    raw,
		Prefix: prefix,
		Hash:   identitydomain.HashAPIKey(raw),
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestIdentityProvisioningRepository_ConcurrentRevokeKeepsPairedState(t *testing.T) {
	dbURL, pool := setupIdentityRepositoryDatabase(t)
	ctx := context.Background()
	service := setupProvisioningService(t, dbURL, nil, nil)
	if _, err := service.CreateApp(ctx, "joymini", "JoyMini"); err != nil {
		t.Fatalf("CreateApp() error = %v", err)
	}
	issued, err := service.IssueAPIKey(ctx, "joymini", "joymini-client", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey() error = %v", err)
	}

	const workers = 6
	var wg sync.WaitGroup
	errs := make([]error, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			key, err := service.RevokeAPIKey(ctx, "joymini", "joymini-client")
			if err != nil {
				errs[index] = err
				return
			}
			if key.Status != identitydomain.APIKeyStatusRevoked || key.RevokedAt == nil {
				errs[index] = errors.New("revocation returned unpaired status/revoked_at")
			}
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d revoke error = %v", i, err)
		}
	}
	var status string
	var revokedAt *time.Time
	if err := pool.QueryRow(ctx, `SELECT status, revoked_at FROM api_keys WHERE id = $1::uuid`, issued.APIKey.ID).
		Scan(&status, &revokedAt); err != nil {
		t.Fatalf("read revoked key: %v", err)
	}
	if status != string(identitydomain.APIKeyStatusRevoked) || revokedAt == nil {
		t.Fatalf("stored revocation = status:%s revoked_at:%v", status, revokedAt)
	}
}
