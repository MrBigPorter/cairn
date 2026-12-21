package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	auditadapter "github.com/MrBigPorter/cairn/go/internal/modules/audit/adapter"
	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/modules/identity/repository"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
	tokengateway "github.com/MrBigPorter/cairn/go/internal/modules/identity/token"
	imadapter "github.com/MrBigPorter/cairn/go/internal/modules/im/adapter"
	imrepo "github.com/MrBigPorter/cairn/go/internal/modules/im/repository"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

const integrationSigningKey = "integration-test-signing-key-32-bytes-min!!"

func integrationRawKey(prefix string) string {
	return "cairn_ak_" + prefix + "_" + strings.Repeat("s", 40)
}

func integrationTokenBody(scopes string) string {
	return `{"provider":"joymini","issuer":"user","subject":"user-42","principal_type":"HUMAN","scopes":` + scopes + `,"profile":{"display_name":"Joy User","avatar_url":"https://cdn.example.test/u.png"}}`
}

func newIntegrationExchangeRouter(t *testing.T, db *gorm.DB, mutate func(*serviceidentity.ExchangeDependencies)) (*gin.Engine, *tokengateway.Issuer) {
	t.Helper()
	tokens, err := tokengateway.New(tokengateway.Config{
		SigningKey:   integrationSigningKey,
		SigningKeyID: "integration-1",
		TTL:          15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("token.New() error = %v", err)
	}
	deps := serviceidentity.ExchangeDependencies{
		Verifier:                    serviceidentity.NewTrustedBackendAssertionVerifier(),
		IdentityRepository:          identityrepo.NewIdentityRepository(db),
		APIKeyRepository:            identityrepo.NewAPIKeyRepository(db),
		AppIdentitySourceRepository: identityrepo.NewAppIdentitySourceRepository(db),
		ParticipantProvisioner:      imadapter.NewParticipantAdapter(imrepo.NewParticipantRepository(db)),
		TokenIssuer:                 tokens,
		Transactor:                  identityrepo.NewTransactor(db),
		AuditSink:                   auditadapter.NewAuditAdapter(),
	}
	if mutate != nil {
		mutate(&deps)
	}
	service, err := serviceidentity.NewExchangeService(deps)
	if err != nil {
		t.Fatalf("NewExchangeService() error = %v", err)
	}
	engine := httpx.NewEngine()
	engine.Use(middleware.Recovery(nil), middleware.RequestID)
	identityhandler.NewTokenHandler(service).Register(engine)
	return engine, tokens
}

func doIntegrationTokenExchange(engine *gin.Engine, target, apiKey, body string) (*httptest.ResponseRecorder, map[string]any) {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	var decoded map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec, decoded
}

// Req: 平台访问令牌换发
// Type: positive
func TestIdentityExchange_IntegrationSuccessIdempotencySameAppKeysAndCrossAppIsolation(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	app1 := insertTestApp(t, pool, "joymini")
	app2 := insertTestApp(t, pool, "partner")
	insertTestSource(t, pool, app1, "joymini", "user")
	insertTestSource(t, pool, app2, "joymini", "user")
	key1Raw := integrationRawKey("intkeyone")
	key2Raw := integrationRawKey("intkeytwo")
	key3Raw := integrationRawKey("intpartner")
	key1ID := insertTestAPIKey(t, pool, app1, "joymini-client", key1Raw)
	key2ID := insertTestAPIKey(t, pool, app1, "joymini-admin", key2Raw)
	insertTestAPIKey(t, pool, app2, "partner-client", key3Raw)

	engine, tokens := newIntegrationExchangeRouter(t, pool.gorm, nil)
	body := integrationTokenBody(`["im"]`)

	rec, resp := doIntegrationTokenExchange(engine, "/v1/auth/token", key1Raw, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("first exchange status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	token1, _ := resp["access_token"].(string)
	claims1, err := tokens.Verify(context.Background(), token1)
	if err != nil {
		t.Fatalf("Verify(token1) error = %v", err)
	}
	if claims1.AppID != app1 || len(claims1.Scopes) != 1 || claims1.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("claims1 = %+v, want app %s with im scope", claims1, app1)
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 1 {
			t.Fatalf("%s rows after first exchange = %d, want 1", table, got)
		}
	}

	// Repeat and second key under same app keep the same principal/participant.
	for _, raw := range []string{key1Raw, key2Raw} {
		rec, resp = doIntegrationTokenExchange(engine, "/v1/auth/token", raw, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("repeat exchange status = %d: %s", rec.Code, rec.Body.String())
		}
		token, _ := resp["access_token"].(string)
		claims, err := tokens.Verify(context.Background(), token)
		if err != nil {
			t.Fatalf("Verify(repeat token) error = %v", err)
		}
		if claims.Subject != claims1.Subject || claims.AppID != app1 {
			t.Fatalf("repeat token sub/app = %s/%s, want %s/%s", claims.Subject, claims.AppID, claims1.Subject, app1)
		}
	}
	if got := countRows(t, pool, "principals"); got != 1 {
		t.Fatalf("principals after repeat/same-app key = %d, want 1", got)
	}
	if got := countRows(t, pool, "participants"); got != 1 {
		t.Fatalf("participants after repeat/same-app key = %d, want 1", got)
	}
	for _, keyID := range []string{key1ID, key2ID} {
		var lastUsed *time.Time
		if err := pool.QueryRow(context.Background(), `SELECT last_used_at FROM api_keys WHERE id = $1::uuid`, keyID).Scan(&lastUsed); err != nil {
			t.Fatalf("read last_used_at: %v", err)
		}
		if lastUsed == nil {
			t.Fatalf("api key %s last_used_at is nil after successful exchange", keyID)
		}
	}

	// Another app with the same external identity shares the account but isolates principal/participant.
	rec, resp = doIntegrationTokenExchange(engine, "/v1/auth/token", key3Raw, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("cross-app exchange status = %d: %s", rec.Code, rec.Body.String())
	}
	token3, _ := resp["access_token"].(string)
	claims3, err := tokens.Verify(context.Background(), token3)
	if err != nil {
		t.Fatalf("Verify(cross-app token) error = %v", err)
	}
	if claims3.AppID != app2 || claims3.Subject == claims1.Subject {
		t.Fatalf("cross-app claims = %+v, want app %s and distinct subject from %s", claims3, app2, claims1.Subject)
	}
	for _, table := range []string{"accounts", "external_identities"} {
		if got := countRows(t, pool, table); got != 1 {
			t.Fatalf("%s rows after cross-app = %d, want 1 shared", table, got)
		}
	}
	for _, table := range []string{"principals", "participants"} {
		if got := countRows(t, pool, table); got != 2 {
			t.Fatalf("%s rows after cross-app = %d, want 2 isolated", table, got)
		}
	}
}

type failAfterParticipantProvisioner struct {
	inner identitydomain.ParticipantProvisioner
}

func (f failAfterParticipantProvisioner) EnsureParticipant(ctx context.Context, input identitydomain.ParticipantProjectionInput) (identitydomain.ParticipantProjection, error) {
	if _, err := f.inner.EnsureParticipant(ctx, input); err != nil {
		return identitydomain.ParticipantProjection{}, err
	}
	return identitydomain.ParticipantProjection{}, fmt.Errorf("%w: injected failure after participant write", identitydomain.ErrPersistenceUnavailable)
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestIdentityExchange_IntegrationTransactionFailureRollsBackAndReturns503(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	appID := insertTestApp(t, pool, "joymini")
	insertTestSource(t, pool, appID, "joymini", "user")
	rawKey := integrationRawKey("introollbk")
	keyID := insertTestAPIKey(t, pool, appID, "rollback-client", rawKey)

	engine, _ := newIntegrationExchangeRouter(t, pool.gorm, func(deps *serviceidentity.ExchangeDependencies) {
		deps.ParticipantProvisioner = failAfterParticipantProvisioner{inner: deps.ParticipantProvisioner}
	})
	rec, resp := doIntegrationTokenExchange(engine, "/v1/auth/token", rawKey, integrationTokenBody(`["im"]`))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("failed exchange status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
	if resp["code"] != "SERVICE_UNAVAILABLE" || resp["retryable"] != true {
		t.Fatalf("failed exchange envelope = %v", resp)
	}
	if strings.Contains(rec.Body.String(), "injected failure") {
		t.Fatalf("response leaked internal failure: %s", rec.Body.String())
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 0 {
			t.Fatalf("%s rows after rollback = %d, want 0", table, got)
		}
	}
	var lastUsed *time.Time
	if err := pool.QueryRow(context.Background(), `SELECT last_used_at FROM api_keys WHERE id = $1::uuid`, keyID).Scan(&lastUsed); err != nil {
		t.Fatalf("read last_used_at: %v", err)
	}
	if lastUsed != nil {
		t.Fatalf("last_used_at after rollback = %v, want nil", lastUsed)
	}

	// A healthy service can immediately exchange using the same key, proving no partial rows/locks remain.
	healthy, _ := newIntegrationExchangeRouter(t, pool.gorm, nil)
	rec, _ = doIntegrationTokenExchange(healthy, "/v1/auth/token", rawKey, integrationTokenBody(`["im"]`))
	if rec.Code != http.StatusOK {
		t.Fatalf("retry exchange after rollback status = %d: %s", rec.Code, rec.Body.String())
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 1 {
			t.Fatalf("%s rows after retry = %d, want 1", table, got)
		}
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestIdentityExchange_IntegrationRejectionsReturnContractStatuses(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	appID := insertTestApp(t, pool, "joymini")
	insertTestSource(t, pool, appID, "joymini", "user")
	activeKey := integrationRawKey("intactive")
	revokedKey := integrationRawKey("intrevoked")
	insertTestAPIKey(t, pool, appID, "active-client", activeKey)
	revokedID := insertTestAPIKey(t, pool, appID, "revoked-client", revokedKey)
	execSQL(t, pool, `UPDATE api_keys SET status = 'REVOKED', revoked_at = now() WHERE id = $1::uuid`, revokedID)

	engine, _ := newIntegrationExchangeRouter(t, pool.gorm, func(deps *serviceidentity.ExchangeDependencies) {
		deps.KnownScopes = []string{identitydomain.ScopeIM, "ai"}
	})

	cases := []struct {
		name       string
		target     string
		key        string
		body       string
		wantStatus int
		wantCode   string
	}{
		{name: "revoked key", target: "/v1/auth/token", key: revokedKey, body: integrationTokenBody(`["im"]`), wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED"},
		{name: "missing key", target: "/v1/auth/token", body: integrationTokenBody(`["im"]`), wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED"},
		{name: "query key", target: "/v1/auth/token?api_key=" + activeKey, key: activeKey, body: integrationTokenBody(`["im"]`), wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED"},
		{name: "scope exceeds key grant", target: "/v1/auth/token", key: activeKey, body: integrationTokenBody(`["ai"]`), wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "unknown scope", target: "/v1/auth/token", key: activeKey, body: integrationTokenBody(`["billing"]`), wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST"},
		{name: "unregistered source", target: "/v1/auth/token", key: activeKey, body: strings.Replace(integrationTokenBody(`["im"]`), `"issuer":"user"`, `"issuer":"admin"`, 1), wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "malformed subject", target: "/v1/auth/token", key: activeKey, body: strings.Replace(integrationTokenBody(`["im"]`), `"subject":"user-42"`, `"subject":" user-42 "`, 1), wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST"},
		{name: "unknown json field", target: "/v1/auth/token", key: activeKey, body: `{"provider":"joymini","issuer":"user","subject":"user-42","principal_type":"HUMAN","scopes":["im"],"extra":1}`, wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, resp := doIntegrationTokenExchange(engine, tc.target, tc.key, tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if resp["code"] != tc.wantCode {
				t.Fatalf("code = %v, want %s: %s", resp["code"], tc.wantCode, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 0 {
			t.Fatalf("%s rows after rejected exchanges = %d, want 0", table, got)
		}
	}
}

// Req: 平台访问令牌换发
// Type: negative
func TestIdentityExchange_IntegrationDatabaseOutageReturns503(t *testing.T) {
	dbURL, _ := setupIdentityRepositoryDatabase(t)
	closedDB, closeDB, err := database.Open(testDatabaseConfig(dbURL), "identity-exchange-closed-test")
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	closeDB()
	engine, _ := newIntegrationExchangeRouter(t, closedDB, nil)
	rec, resp := doIntegrationTokenExchange(engine, "/v1/auth/token", integrationRawKey("intclosed"), integrationTokenBody(`["im"]`))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
	if resp["code"] != "SERVICE_UNAVAILABLE" || resp["retryable"] != true {
		t.Fatalf("envelope = %v", resp)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestIdentityExchange_IntegrationConcurrentNamedKeysShareSingleIdentity(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	appID := insertTestApp(t, pool, "joymini")
	insertTestSource(t, pool, appID, "joymini", "user")
	key1Raw := integrationRawKey("intconcat1")
	key2Raw := integrationRawKey("intconcat2")
	key1ID := insertTestAPIKey(t, pool, appID, "joymini-client", key1Raw)
	key2ID := insertTestAPIKey(t, pool, appID, "joymini-admin", key2Raw)

	engine, tokens := newIntegrationExchangeRouter(t, pool.gorm, nil)
	body := integrationTokenBody(`["im"]`)
	const workers = 4
	start := make(chan struct{})
	tokensOut := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			rawKey := key1Raw
			if index%2 == 1 {
				rawKey = key2Raw
			}
			<-start
			rec, resp := doIntegrationTokenExchange(engine, "/v1/auth/token", rawKey, body)
			if rec.Code != http.StatusOK {
				errs[index] = fmt.Errorf("worker %d status = %d: %s", index, rec.Code, rec.Body.String())
				return
			}
			token, _ := resp["access_token"].(string)
			if token == "" {
				errs[index] = fmt.Errorf("worker %d returned no access_token", index)
				return
			}
			tokensOut[index] = token
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent exchange worker %d error = %v", i, err)
		}
	}

	firstClaims, err := tokens.Verify(context.Background(), tokensOut[0])
	if err != nil {
		t.Fatalf("Verify(first token) error = %v", err)
	}
	for i, token := range tokensOut {
		claims, err := tokens.Verify(context.Background(), token)
		if err != nil {
			t.Fatalf("Verify(worker %d token) error = %v", i, err)
		}
		if claims.Subject != firstClaims.Subject || claims.AppID != appID {
			t.Fatalf("worker %d claims sub/app = %s/%s, want shared %s/%s",
				i, claims.Subject, claims.AppID, firstClaims.Subject, appID)
		}
		if len(claims.Scopes) != 1 || claims.Scopes[0] != identitydomain.ScopeIM {
			t.Fatalf("worker %d claim scopes = %v, want [im]", i, claims.Scopes)
		}
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 1 {
			t.Fatalf("%s rows after concurrent same-app exchanges = %d, want 1", table, got)
		}
	}
	for _, keyID := range []string{key1ID, key2ID} {
		var lastUsed *time.Time
		if err := pool.QueryRow(context.Background(), `SELECT last_used_at FROM api_keys WHERE id = $1::uuid`, keyID).Scan(&lastUsed); err != nil {
			t.Fatalf("read last_used_at for key %s: %v", keyID, err)
		}
		if lastUsed == nil {
			t.Fatalf("api key %s last_used_at is nil after concurrent exchange", keyID)
		}
	}
}
