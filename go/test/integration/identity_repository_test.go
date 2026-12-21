package integration_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/gateway/repository/identity"
	imrepo "github.com/MrBigPorter/cairn/go/internal/gateway/repository/im"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

func newRepositoryIntegrationPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := database.NewPool(testDatabaseConfig(databaseURL), "identity-repository-test")
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func setupIdentityRepositoryDatabase(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	return dbURL, newRepositoryIntegrationPool(t, dbURL)
}

func insertTestApp(t *testing.T, pool *pgxpool.Pool, code string) string {
	t.Helper()
	return queryID(t, pool, `INSERT INTO apps (code, name) VALUES ($1, $1) RETURNING id::text`, code)
}

func insertTestSource(t *testing.T, pool *pgxpool.Pool, appID, provider, issuer string) {
	t.Helper()
	execSQL(t, pool, `INSERT INTO app_identity_sources (app_id, provider, issuer)
		VALUES ($1::uuid, $2, $3)`, appID, provider, issuer)
}

func insertTestAPIKey(t *testing.T, pool *pgxpool.Pool, appID, name, rawKey string) string {
	t.Helper()
	prefix, ok := identitydomain.ParseAPIKey(rawKey)
	if !ok {
		t.Fatalf("invalid test API key format for prefix extraction")
	}
	hash := identitydomain.HashAPIKey(rawKey)
	return queryID(t, pool, `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, $2, $3, $4, ARRAY['im']::text[]) RETURNING id::text`,
		appID, name, prefix, hash)
}

func testDisplayNamePtr(value string) *string { return &value }

type repositoryExchangeResult struct {
	AccountID     string
	ExternalID    string
	PrincipalID   string
	ParticipantID string
}

func runRepositoryExchange(
	ctx context.Context,
	pool *pgxpool.Pool,
	appID string,
	input identitydomain.ExternalIdentityInput,
	principalType identitydomain.PrincipalType,
	displayName *string,
) (repositoryExchangeResult, error) {
	txManager := database.NewTxManager(pool)
	identityRepository := identityrepo.NewIdentityRepository(pool)
	participantRepository := imrepo.NewParticipantRepository(pool)
	var result repositoryExchangeResult
	err := txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		account, externalIdentity, err := identityRepository.EnsureAccountForExternalIdentity(txCtx, input)
		if err != nil {
			return err
		}
		principal, err := identityRepository.EnsurePrincipal(txCtx, identitydomain.PrincipalUpsert{
			AppID:         appID,
			AccountID:     account.ID,
			PrincipalType: principalType,
			Profile:       identitydomain.Profile{DisplayName: displayName},
		})
		if err != nil {
			return err
		}
		participant, err := participantRepository.EnsureParticipant(txCtx, identitydomain.ParticipantProjectionInput{
			AppID:           appID,
			PrincipalID:     principal.ID,
			ParticipantType: principalType,
		})
		if err != nil {
			return err
		}
		result = repositoryExchangeResult{
			AccountID:     account.ID,
			ExternalID:    externalIdentity.ID,
			PrincipalID:   principal.ID,
			ParticipantID: participant.ID,
		}
		return nil
	})
	return result, err
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestIdentityRepository_ConcurrentExchangeCreatesSingleIdentityRows(t *testing.T) {
	dbURL, mainPool := setupIdentityRepositoryDatabase(t)
	appID := insertTestApp(t, mainPool, "joymini")
	insertTestSource(t, mainPool, appID, "joymini", "user")

	const workers = 8
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := make(chan struct{})
	results := make([]repositoryExchangeResult, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			pool, err := database.NewPool(testDatabaseConfig(dbURL), fmt.Sprintf("identity-repo-concurrent-%d", index))
			if err != nil {
				errs[index] = err
				return
			}
			defer pool.Close()
			<-start
			result, err := runRepositoryExchange(ctx, pool, appID,
				identitydomain.ExternalIdentityInput{Provider: "joymini", Issuer: "user", Subject: "42"},
				identitydomain.PrincipalTypeHuman, testDisplayNamePtr("Joy User"))
			results[index] = result
			errs[index] = err
		}(i)
	}
	close(start)
	wg.Wait()
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d exchange error = %v", i, errs[i])
		}
		if results[i] != results[0] {
			t.Fatalf("worker %d result = %+v, want %+v", i, results[i], results[0])
		}
		if results[i].AccountID == "" || results[i].PrincipalID == "" || results[i].ParticipantID == "" {
			t.Fatalf("worker %d returned incomplete IDs: %+v", i, results[i])
		}
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, mainPool, table); got != 1 {
			t.Errorf("%s row count = %d, want 1", table, got)
		}
	}
	var participantType, participantAppID, participantPrincipalID string
	if err := mainPool.QueryRow(context.Background(), `SELECT participant_type, app_id::text, principal_id::text FROM participants`).
		Scan(&participantType, &participantAppID, &participantPrincipalID); err != nil {
		t.Fatalf("read participant: %v", err)
	}
	if participantType != string(identitydomain.PrincipalTypeHuman) ||
		participantAppID != appID || participantPrincipalID != results[0].PrincipalID {
		t.Fatalf("participant = type:%s app:%s principal:%s, want HUMAN/%s/%s",
			participantType, participantAppID, participantPrincipalID, appID, results[0].PrincipalID)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestIdentityRepository_SameAppKeysShareIdentityAndDifferentAppsIsolate(t *testing.T) {
	dbURL, pool := setupIdentityRepositoryDatabase(t)
	_ = dbURL
	app1 := insertTestApp(t, pool, "joymini")
	app2 := insertTestApp(t, pool, "partner")
	insertTestSource(t, pool, app1, "joymini", "user")
	insertTestSource(t, pool, app2, "joymini", "user")

	key1Raw := "cairn_ak_k1abcd12_" + string(make([]byte, 0)) + "ssssssssssssssssssssssssssssssssssssssss"
	key2Raw := "cairn_ak_k2abcd12_tttttttttttttttttttttttttttttttttttttttt"
	key3Raw := "cairn_ak_k3abcd12_uuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuuu"
	insertTestAPIKey(t, pool, app1, "joymini-client", key1Raw)
	insertTestAPIKey(t, pool, app1, "joymini-admin", key2Raw)
	insertTestAPIKey(t, pool, app2, "partner-client", key3Raw)

	apiKeys := identityrepo.NewAPIKeyRepository(pool)
	checkKey := func(raw string) identitydomain.APIKey {
		t.Helper()
		prefix, ok := identitydomain.ParseAPIKey(raw)
		if !ok {
			t.Fatalf("ParseAPIKey failed for test key")
		}
		key, found, err := apiKeys.FindByPrefix(context.Background(), prefix)
		if err != nil {
			t.Fatalf("FindByPrefix() error = %v", err)
		}
		if !found {
			t.Fatalf("FindByPrefix() did not find seeded key prefix %q", prefix)
		}
		if !identitydomain.APIKeyMatchesHash(key, raw) {
			t.Fatalf("stored hash does not match raw key with prefix %q", prefix)
		}
		if !key.Active() {
			t.Fatalf("seeded key prefix %q is not active", prefix)
		}
		return key
	}
	key1 := checkKey(key1Raw)
	key2 := checkKey(key2Raw)
	key3 := checkKey(key3Raw)
	if key1.AppID != app1 || key2.AppID != app1 || key3.AppID != app2 {
		t.Fatalf("API key app assignments = %s/%s/%s, want %s/%s/%s", key1.AppID, key2.AppID, key3.AppID, app1, app1, app2)
	}

	ctx := context.Background()
	input := identitydomain.ExternalIdentityInput{Provider: "joymini", Issuer: "user", Subject: "same-user"}
	first, err := runRepositoryExchange(ctx, pool, app1, input, identitydomain.PrincipalTypeHuman, testDisplayNamePtr("Joy User"))
	if err != nil {
		t.Fatalf("first exchange error = %v", err)
	}
	second, err := runRepositoryExchange(ctx, pool, app1, input, identitydomain.PrincipalTypeHuman, testDisplayNamePtr("Joy User"))
	if err != nil {
		t.Fatalf("second exchange error = %v", err)
	}
	if second != first {
		t.Fatalf("second exchange with another app key = %+v, want same identity %+v", second, first)
	}
	other, err := runRepositoryExchange(ctx, pool, app2, input, identitydomain.PrincipalTypeHuman, testDisplayNamePtr("Joy User"))
	if err != nil {
		t.Fatalf("other app exchange error = %v", err)
	}
	if other.AccountID != first.AccountID || other.ExternalID != first.ExternalID {
		t.Fatalf("other app account/external = %s/%s, want shared %s/%s", other.AccountID, other.ExternalID, first.AccountID, first.ExternalID)
	}
	if other.PrincipalID == first.PrincipalID || other.ParticipantID == first.ParticipantID {
		t.Fatalf("other app principal/participant must be isolated: %+v vs %+v", other, first)
	}
	if got := countRows(t, pool, "accounts"); got != 1 {
		t.Errorf("accounts = %d, want 1", got)
	}
	if got := countRows(t, pool, "external_identities"); got != 1 {
		t.Errorf("external_identities = %d, want 1", got)
	}
	if got := countRows(t, pool, "principals"); got != 2 {
		t.Errorf("principals = %d, want 2", got)
	}
	if got := countRows(t, pool, "participants"); got != 2 {
		t.Errorf("participants = %d, want 2", got)
	}
	var wrongAppParticipants int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM participants p
		JOIN principals pr ON pr.id = p.principal_id
		WHERE p.app_id <> pr.app_id`).Scan(&wrongAppParticipants); err != nil {
		t.Fatalf("check participant app consistency: %v", err)
	}
	if wrongAppParticipants != 0 {
		t.Fatalf("found %d participants whose app differs from principal app", wrongAppParticipants)
	}

	usedAt := time.Now().UTC().Truncate(time.Microsecond)
	if err := apiKeys.TouchLastUsedAt(ctx, key1.ID, usedAt); err != nil {
		t.Fatalf("TouchLastUsedAt() error = %v", err)
	}
	refreshed, found, err := apiKeys.FindByPrefix(ctx, key1.KeyPrefix)
	if err != nil || !found {
		t.Fatalf("FindByPrefix after touch = (%v, %v)", found, err)
	}
	if refreshed.LastUsedAt == nil || !refreshed.LastUsedAt.Equal(usedAt) {
		t.Fatalf("last_used_at = %v, want %v", refreshed.LastUsedAt, usedAt)
	}
	// Touching a second time with an earlier timestamp must not move last_used_at backwards.
	earlier := usedAt.Add(-time.Hour)
	if err := apiKeys.TouchLastUsedAt(ctx, key1.ID, earlier); err != nil {
		t.Fatalf("second TouchLastUsedAt() error = %v", err)
	}
	refreshed, _, _ = apiKeys.FindByPrefix(ctx, key1.KeyPrefix)
	if refreshed.LastUsedAt == nil || !refreshed.LastUsedAt.Equal(usedAt) {
		t.Fatalf("last_used_at after earlier touch = %v, want monotonic %v", refreshed.LastUsedAt, usedAt)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestAppIdentitySourceRepository_UnregisteredSourceHasNoWrites(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	appID := insertTestApp(t, pool, "joymini")
	insertTestSource(t, pool, appID, "joymini", "user")
	sourceRepo := identityrepo.NewAppIdentitySourceRepository(pool)

	allowed, err := sourceRepo.Exists(context.Background(), appID, "joymini", "user")
	if err != nil || !allowed {
		t.Fatalf("registered source Exists() = (%v, %v), want (true, nil)", allowed, err)
	}
	allowed, err = sourceRepo.Exists(context.Background(), appID, "joymini", "admin")
	if err != nil || allowed {
		t.Fatalf("unregistered source Exists() = (%v, %v), want (false, nil)", allowed, err)
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 0 {
			t.Errorf("%s row count = %d, want 0", table, got)
		}
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestIdentityRepository_TransactionFailureRollsBackAllIdentityWrites(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	app1 := insertTestApp(t, pool, "joymini")
	app2 := insertTestApp(t, pool, "partner")
	insertTestSource(t, pool, app1, "joymini", "user")
	ctx := context.Background()

	txManager := database.NewTxManager(pool)
	identityRepository := identityrepo.NewIdentityRepository(pool)
	participantRepository := imrepo.NewParticipantRepository(pool)
	err := txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		account, _, err := identityRepository.EnsureAccountForExternalIdentity(txCtx,
			identitydomain.ExternalIdentityInput{Provider: "joymini", Issuer: "user", Subject: "42"})
		if err != nil {
			return err
		}
		principal, err := identityRepository.EnsurePrincipal(txCtx, identitydomain.PrincipalUpsert{
			AppID: app1, AccountID: account.ID, PrincipalType: identitydomain.PrincipalTypeHuman,
		})
		if err != nil {
			return err
		}
		// Wrong app triggers the participant composite foreign key and aborts the transaction.
		_, err = participantRepository.EnsureParticipant(txCtx, identitydomain.ParticipantProjectionInput{
			AppID: app2, PrincipalID: principal.ID, ParticipantType: identitydomain.PrincipalTypeHuman,
		})
		return err
	})
	if err == nil {
		t.Fatal("transaction with mismatched participant app succeeded, want error")
	}
	if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("transaction error = %v, want ErrPersistenceUnavailable", err)
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 0 {
			t.Errorf("%s row count after rollback = %d, want 0", table, got)
		}
	}

	// A subsequent valid exchange must succeed, proving no partial state or stuck lock remains.
	result, err := runRepositoryExchange(ctx, pool, app1,
		identitydomain.ExternalIdentityInput{Provider: "joymini", Issuer: "user", Subject: "42"},
		identitydomain.PrincipalTypeHuman, nil)
	if err != nil {
		t.Fatalf("retry exchange after rollback error = %v", err)
	}
	if result.AccountID == "" || result.PrincipalID == "" || result.ParticipantID == "" {
		t.Fatalf("retry exchange returned incomplete result: %+v", result)
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestAPIKeyRepository_RevokedKeyAndDatabaseFailure(t *testing.T) {
	dbURL, pool := setupIdentityRepositoryDatabase(t)
	_ = dbURL
	appID := insertTestApp(t, pool, "joymini")
	rawKey := "cairn_ak_rvk12345_ssssssssssssssssssssssssssssssssssssssss"
	keyID := insertTestAPIKey(t, pool, appID, "revoked-client", rawKey)
	execSQL(t, pool, `UPDATE api_keys SET status = 'REVOKED', revoked_at = now() WHERE id = $1::uuid`, keyID)

	repo := identityrepo.NewAPIKeyRepository(pool)
	prefix, _ := identitydomain.ParseAPIKey(rawKey)
	key, found, err := repo.FindByPrefix(context.Background(), prefix)
	if err != nil || !found {
		t.Fatalf("FindByPrefix() = (%v, %v), want found", found, err)
	}
	if key.Active() {
		t.Fatal("revoked key must not be active")
	}
	if err := repo.TouchLastUsedAt(context.Background(), key.ID, time.Now()); !errors.Is(err, identitydomain.ErrCredentialDisabled) {
		t.Fatalf("TouchLastUsedAt() on revoked key = %v, want ErrCredentialDisabled", err)
	}
	refreshed, _, _ := repo.FindByPrefix(context.Background(), prefix)
	if refreshed.LastUsedAt != nil {
		t.Fatalf("revoked key last_used_at = %v, want nil", refreshed.LastUsedAt)
	}

	// Closed pool surfaces as persistence unavailable.
	closedPool, err := database.NewPool(testDatabaseConfig(dbURL), "identity-repository-closed-test")
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}
	closedPool.Close()
	closedRepo := identityrepo.NewAPIKeyRepository(closedPool)
	if _, _, err := closedRepo.FindByPrefix(context.Background(), prefix); !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("FindByPrefix() on closed pool = %v, want ErrPersistenceUnavailable", err)
	}
	if err := closedRepo.TouchLastUsedAt(context.Background(), key.ID, time.Now()); !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("TouchLastUsedAt() on closed pool = %v, want ErrPersistenceUnavailable", err)
	}
}
