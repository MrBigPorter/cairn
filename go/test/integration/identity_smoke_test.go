package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/apps/gateway/router"
	auditadapter "github.com/MrBigPorter/cairn/go/internal/modules/audit/adapter"
	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/modules/identity/repository"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
	tokengateway "github.com/MrBigPorter/cairn/go/internal/modules/identity/token"
	imadapter "github.com/MrBigPorter/cairn/go/internal/modules/im/adapter"
	imrepo "github.com/MrBigPorter/cairn/go/internal/modules/im/repository"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	platformmw "github.com/MrBigPorter/cairn/go/internal/platform/middleware"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

const smokeSigningKey = "integration-smoke-signing-key-32-bytes!!"

type smokeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *smokeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *smokeClock) Advance(delta time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(delta)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type smokeProbeFunc func(ctx context.Context) error

func (f smokeProbeFunc) Check(ctx context.Context) error { return f(ctx) }

type smokeResponse struct {
	status int
	header http.Header
	body   []byte
	json   map[string]any
}

type smokeHarness struct {
	baseURL      string
	tokens       *tokengateway.Issuer
	provisioning *serviceidentity.ProvisioningService
	logs         *syncBuffer
	client       *http.Client
}

func newSmokeHarness(t *testing.T, db *gorm.DB, clock identitydomain.Clock, knownScopes []string, crossAppTarget string) *smokeHarness {
	t.Helper()
	tokens, err := tokengateway.New(tokengateway.Config{
		SigningKey:   smokeSigningKey,
		SigningKeyID: "smoke-1",
		TTL:          60 * time.Second,
		Clock:        clock,
	})
	if err != nil {
		t.Fatalf("token.New() error = %v", err)
	}
	identities := identityrepo.NewIdentityRepository(db)
	apiKeys := identityrepo.NewAPIKeyRepository(db)
	sources := identityrepo.NewAppIdentitySourceRepository(db)
	participants := imadapter.NewParticipantAdapter(imrepo.NewParticipantRepository(db))
	exchanger, err := serviceidentity.NewExchangeService(serviceidentity.ExchangeDependencies{
		Verifier:                    serviceidentity.NewTrustedBackendAssertionVerifier(),
		IdentityRepository:          identities,
		APIKeyRepository:            apiKeys,
		AppIdentitySourceRepository: sources,
		ParticipantProvisioner:      participants,
		TokenIssuer:                 tokens,
		Transactor:                  identityrepo.NewTransactor(db),
		Clock:                       clock,
		KnownScopes:                 knownScopes,
		AuditSink:                   auditadapter.NewAuditAdapter(),
	})
	if err != nil {
		t.Fatalf("NewExchangeService() error = %v", err)
	}
	authService, err := serviceidentity.NewAuthenticationService(serviceidentity.AuthenticationDependencies{
		TokenVerifier:      tokens,
		Identities:         identities,
		Participants:       participants,
		AuditSink:          auditadapter.NewAuditAdapter(),
		RequiredScopes:     []string{identitydomain.ScopeIM},
		RequireParticipant: true,
	})
	if err != nil {
		t.Fatalf("NewAuthenticationService() error = %v", err)
	}
	protectedAuth, err := identityhandler.Authentication(authService)
	if err != nil {
		t.Fatalf("Authentication() error = %v", err)
	}

	logs := &syncBuffer{}
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  logs,
		Secrets: []string{smokeSigningKey},
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	schemaVersion, err := gatewaymigrations.LatestVersion()
	if err != nil {
		t.Fatalf("gatewaymigrations.LatestVersion() error = %v", err)
	}
	cfg := config.Config{
		AppEnv:      "test",
		ServiceName: "gateway",
		Version:     "0.1.0",
		LogLevel:    "debug",
		HTTP: config.HTTPConfig{
			Addr:              "127.0.0.1:0",
			ReadHeaderTimeout: 2 * time.Second,
			ReadTimeout:       5 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       10 * time.Second,
			RequestTimeout:    4 * time.Second,
			MaxBodyBytes:      1 << 20,
			RateLimitRPS:      10000,
			RateLimitBurst:    10000,
		},
		ReadinessTimeout: 2 * time.Second,
		ShutdownTimeout:  2 * time.Second,
	}
	limiter, err := platformmw.NewRateLimiter(cfg.HTTP.RateLimitRPS, cfg.HTTP.RateLimitBurst)
	if err != nil {
		t.Fatalf("middleware.NewRateLimiter() error = %v", err)
	}
	t.Cleanup(limiter.Close)
	engine, err := router.New(router.Options{
		Config:         cfg,
		Logger:         logger,
		Probe:          database.NewSchemaProbe(db, schemaVersion),
		RateLimiter:    limiter,
		TokenExchanger: exchanger,
		ProtectedAuth:  protectedAuth,
		ProtectedRoutes: []func(*gin.RouterGroup){
			func(group *gin.RouterGroup) {
				group.GET("/v1/protected/im", func(c *gin.Context) {
					neutral, ok := requestcontext.IdentityFromContext(c.Request.Context())
					if !ok {
						identityhandler.WriteError(c, identitydomain.ErrInvalidCredential)
						return
					}
					identity := smokeAuthorizationIdentity(neutral)
					if err := identity.AuthorizeParticipant(identity.AppID, identity.ParticipantID); err != nil {
						identityhandler.WriteError(c, err)
						return
					}
					c.JSON(http.StatusOK, gin.H{
						"app_id":              neutral.AppID,
						"principal_id":        neutral.PrincipalID,
						"principal_type":      neutral.PrincipalType,
						"participant_id":      neutral.ParticipantID,
						"scopes":              neutral.Scopes,
						"header_app_id":       c.GetHeader(identityhandler.HeaderAppID),
						"header_principal_id": c.GetHeader(identityhandler.HeaderPrincipalID),
						"header_type":         c.GetHeader(identityhandler.HeaderPrincipalType),
						"header_scopes":       c.GetHeader(identityhandler.HeaderScopes),
					})
				})
				group.GET("/v1/protected/cross-app", func(c *gin.Context) {
					neutral, ok := requestcontext.IdentityFromContext(c.Request.Context())
					if !ok {
						identityhandler.WriteError(c, identitydomain.ErrInvalidCredential)
						return
					}
					identity := smokeAuthorizationIdentity(neutral)
					if err := identity.AuthorizeApp(crossAppTarget); err != nil {
						identityhandler.WriteError(c, err)
						return
					}
					c.Status(http.StatusOK)
				})
			},
		},
	})
	if err != nil {
		t.Fatalf("router.New() error = %v", err)
	}
	httpSrv := httptest.NewServer(engine)
	t.Cleanup(httpSrv.Close)

	provisioning, err := serviceidentity.NewProvisioningService(serviceidentity.ProvisioningDependencies{
		Repository: identityrepo.NewProvisioningRepository(db),
	})
	if err != nil {
		t.Fatalf("NewProvisioningService() error = %v", err)
	}
	return &smokeHarness{
		baseURL:      httpSrv.URL,
		tokens:       tokens,
		provisioning: provisioning,
		logs:         logs,
		client:       &http.Client{Timeout: 5 * time.Second},
	}
}

func (h *smokeHarness) request(t *testing.T, method, path string, headers map[string]string, body string) smokeResponse {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, h.baseURL+path, reader)
	if err != nil {
		t.Fatalf("NewRequest(%s %s) error = %v", method, path, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("Do(%s %s) error = %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	var decoded map[string]any
	if len(data) > 0 && data[0] == '{' {
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("decode response JSON: %v; body=%s", err, data)
		}
	}
	return smokeResponse{status: resp.StatusCode, header: resp.Header, body: data, json: decoded}
}

func (h *smokeHarness) exchange(t *testing.T, apiKey, body string) smokeResponse {
	t.Helper()
	headers := map[string]string{}
	if apiKey != "" {
		headers["X-API-Key"] = apiKey
	}
	return h.request(t, http.MethodPost, "/v1/auth/token", headers, body)
}

func (h *smokeHarness) protected(t *testing.T, path, bearer string, extra map[string]string) smokeResponse {
	t.Helper()
	headers := map[string]string{}
	for key, value := range extra {
		headers[key] = value
	}
	if bearer != "" {
		headers["Authorization"] = "Bearer " + bearer
	}
	return h.request(t, http.MethodGet, path, headers, "")
}

func smokeTokenBody(scopes string) string {
	return `{"provider":"joymini","issuer":"user","subject":"user-42","principal_type":"HUMAN","scopes":` + scopes + `,"profile":{"display_name":"Smoke Marker Name","avatar_url":"https://cdn.example.test/smoke.png"}}`
}

func expectSmokeError(t *testing.T, resp smokeResponse, wantStatus int, wantCode string) {
	t.Helper()
	if resp.status != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", resp.status, wantStatus, resp.body)
	}
	if got := resp.json["code"]; got != wantCode {
		t.Fatalf("code = %v, want %s; body=%s", got, wantCode, resp.body)
	}
	if _, ok := resp.json["request_id"]; !ok {
		t.Fatalf("error body missing request_id: %s", resp.body)
	}
}

func tokenFromExchange(t *testing.T, resp smokeResponse) string {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("exchange status = %d, want 200; body=%s", resp.status, resp.body)
	}
	token, _ := resp.json["access_token"].(string)
	if token == "" {
		t.Fatalf("exchange response missing access_token: %s", resp.body)
	}
	return token
}

func waitForLog(t *testing.T, logs *syncBuffer, needle string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if strings.Contains(logs.String(), needle) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("log does not contain %q: %s", needle, logs.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func smokeAuthorizationIdentity(neutral requestcontext.Identity) identitydomain.AuthorizationIdentity {
	return identitydomain.AuthorizationIdentity{
		AppID:         neutral.AppID,
		PrincipalID:   neutral.PrincipalID,
		PrincipalType: identitydomain.PrincipalType(neutral.PrincipalType),
		Scopes:        neutral.Scopes,
		ParticipantID: neutral.ParticipantID,
	}
}

// Req: 平台访问令牌换发; 受保护接口鉴权与凭据安全; 接入平台、身份来源与主体模型
// Type: positive
func TestGatewayIdentitySmoke_FullStackFlowAndRejections(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	clock := &smokeClock{now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)}
	provisioning, err := serviceidentity.NewProvisioningService(serviceidentity.ProvisioningDependencies{
		Repository: identityrepo.NewProvisioningRepository(pool.gorm),
		Clock:      clock,
	})
	if err != nil {
		t.Fatalf("NewProvisioningService() error = %v", err)
	}
	ctx := context.Background()
	app, err := provisioning.CreateApp(ctx, "joymini", "JoyMini")
	if err != nil {
		t.Fatalf("CreateApp(joymini) error = %v", err)
	}
	if _, err := provisioning.AddIdentitySource(ctx, "joymini", "joymini", "user"); err != nil {
		t.Fatalf("AddIdentitySource(joymini,user) error = %v", err)
	}
	partner, err := provisioning.CreateApp(ctx, "partner", "Partner")
	if err != nil {
		t.Fatalf("CreateApp(partner) error = %v", err)
	}
	if _, err := provisioning.AddIdentitySource(ctx, "partner", "joymini", "user"); err != nil {
		t.Fatalf("AddIdentitySource(partner) error = %v", err)
	}
	clientKey, err := provisioning.IssueAPIKey(ctx, "joymini", "joymini-client", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey(joymini-client) error = %v", err)
	}
	adminKey, err := provisioning.IssueAPIKey(ctx, "joymini", "joymini-admin", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey(joymini-admin) error = %v", err)
	}
	partnerKey, err := provisioning.IssueAPIKey(ctx, "partner", "partner-client", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey(partner-client) error = %v", err)
	}

	h := newSmokeHarness(t, pool.gorm, clock, nil, partner.ID)

	for _, path := range []string{"/health", "/ready"} {
		resp := h.request(t, http.MethodGet, path, nil, "")
		if resp.status != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200; body=%s", path, resp.status, resp.body)
		}
	}

	firstResp := h.exchange(t, clientKey.RawKey, smokeTokenBody(`["im"]`))
	token1 := tokenFromExchange(t, firstResp)
	if got := firstResp.header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if firstResp.json["token_type"] != "Bearer" || firstResp.json["expires_in"] != float64(60) {
		t.Fatalf("exchange response fields = %v", firstResp.json)
	}
	for _, forbidden := range []string{"user-42", "Smoke Marker Name", "cdn.example.test", "participant"} {
		if strings.Contains(string(firstResp.body), forbidden) {
			t.Fatalf("exchange response leaked %q: %s", forbidden, firstResp.body)
		}
	}
	claims1, err := h.tokens.Verify(ctx, token1)
	if err != nil {
		t.Fatalf("Verify(token1) error = %v", err)
	}
	if claims1.AppID != app.ID || len(claims1.Scopes) != 1 || claims1.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("claims1 = %+v, want app %s with im scope", claims1, app.ID)
	}

	// Same external identity via the same key and another named key keeps one principal/projection.
	for _, raw := range []string{clientKey.RawKey, adminKey.RawKey} {
		resp := h.exchange(t, raw, smokeTokenBody(`["im"]`))
		token := tokenFromExchange(t, resp)
		claims, err := h.tokens.Verify(ctx, token)
		if err != nil {
			t.Fatalf("Verify(repeat token) error = %v", err)
		}
		if claims.Subject != claims1.Subject || claims.AppID != app.ID {
			t.Fatalf("repeat claims sub/app = %s/%s, want %s/%s", claims.Subject, claims.AppID, claims1.Subject, app.ID)
		}
	}
	for _, table := range []string{"accounts", "external_identities", "principals", "participants"} {
		if got := countRows(t, pool, table); got != 1 {
			t.Fatalf("%s rows after same-app exchanges = %d, want 1", table, got)
		}
	}

	// Another app with the same external identity shares the account but isolates principal/participant.
	partnerToken := tokenFromExchange(t, h.exchange(t, partnerKey.RawKey, smokeTokenBody(`["im"]`)))
	claimsPartner, err := h.tokens.Verify(ctx, partnerToken)
	if err != nil {
		t.Fatalf("Verify(partner token) error = %v", err)
	}
	if claimsPartner.AppID != partner.ID || claimsPartner.Subject == claims1.Subject {
		t.Fatalf("partner claims = %+v, want app %s and distinct subject", claimsPartner, partner.ID)
	}
	for _, table := range []string{"accounts", "external_identities"} {
		if got := countRows(t, pool, table); got != 1 {
			t.Fatalf("%s rows after cross-app exchange = %d, want 1 shared", table, got)
		}
	}
	for _, table := range []string{"principals", "participants"} {
		if got := countRows(t, pool, table); got != 2 {
			t.Fatalf("%s rows after cross-app exchange = %d, want 2 isolated", table, got)
		}
	}

	// Protected route uses server-resolved identity and overwrites forged identity headers.
	protected := h.protected(t, "/v1/protected/im?app_id=forged&principal_id=forged", token1, map[string]string{
		"X-App-Id":         "forged-app",
		"X-Principal-Id":   "forged-principal",
		"X-Principal-Type": "SERVICE",
		"X-Scopes":         "ai,admin",
	})
	if protected.status != http.StatusOK {
		t.Fatalf("GET protected status = %d, want 200; body=%s", protected.status, protected.body)
	}
	participantID := queryID(t, pool, `SELECT id::text FROM participants WHERE principal_id = $1::uuid`, claims1.Subject)
	if protected.json["app_id"] != app.ID || protected.json["principal_id"] != claims1.Subject ||
		protected.json["participant_id"] != participantID || protected.json["header_app_id"] != app.ID ||
		protected.json["header_principal_id"] != claims1.Subject || protected.json["header_type"] != string(identitydomain.PrincipalTypeHuman) ||
		protected.json["header_scopes"] != identitydomain.ScopeIM {
		t.Fatalf("protected resolved identity = %s", protected.body)
	}
	if strings.Contains(string(protected.body), "forged") {
		t.Fatalf("protected response echoed forged identity: %s", protected.body)
	}
	if partnerCall := h.protected(t, "/v1/protected/im", partnerToken, nil); partnerCall.status != http.StatusOK ||
		partnerCall.json["app_id"] != partner.ID {
		t.Fatalf("partner protected call = status:%d body:%s", partnerCall.status, partnerCall.body)
	}
	expectSmokeError(t, h.protected(t, "/v1/protected/cross-app", token1, nil), http.StatusForbidden, "FORBIDDEN")

	// Unregistered identity namespace and requested scope beyond key grant are forbidden without writes.
	unregistered := h.exchange(t, clientKey.RawKey, strings.Replace(smokeTokenBody(`["im"]`), `"issuer":"user"`, `"issuer":"admin"`, 1))
	expectSmokeError(t, unregistered, http.StatusForbidden, "FORBIDDEN")
	scopeHarness := newSmokeHarness(t, pool.gorm, clock, []string{identitydomain.ScopeIM, "ai"}, partner.ID)
	scopeExceeded := scopeHarness.exchange(t, clientKey.RawKey, smokeTokenBody(`["ai"]`))
	expectSmokeError(t, scopeExceeded, http.StatusForbidden, "FORBIDDEN")
	for _, table := range []string{"accounts", "external_identities"} {
		if got := countRows(t, pool, table); got != 1 {
			t.Fatalf("%s rows after rejected exchanges = %d, want 1", table, got)
		}
	}

	// Credential types are not interchangeable and query credentials are rejected.
	mixedExchange := h.request(t, http.MethodPost, "/v1/auth/token", map[string]string{
		"Authorization": "Bearer " + token1,
	}, smokeTokenBody(`["im"]`))
	expectSmokeError(t, mixedExchange, http.StatusUnauthorized, "UNAUTHORIZED")
	expectSmokeError(t, h.protected(t, "/v1/protected/im", "", map[string]string{
		"X-API-Key": clientKey.RawKey,
	}), http.StatusUnauthorized, "UNAUTHORIZED")
	expectSmokeError(t, h.request(t, http.MethodGet, "/v1/protected/im?access_token="+token1, nil, ""),
		http.StatusUnauthorized, "UNAUTHORIZED")
	expectSmokeError(t, h.request(t, http.MethodPost, "/v1/auth/token", nil, smokeTokenBody(`["im"]`)),
		http.StatusUnauthorized, "UNAUTHORIZED")

	// Revoking one named key rejects only that key.
	if _, err := provisioning.RevokeAPIKey(ctx, "joymini", "joymini-admin"); err != nil {
		t.Fatalf("RevokeAPIKey(joymini-admin) error = %v", err)
	}
	expectSmokeError(t, h.exchange(t, adminKey.RawKey, smokeTokenBody(`["im"]`)),
		http.StatusUnauthorized, "UNAUTHORIZED")
	if okResp := h.exchange(t, clientKey.RawKey, smokeTokenBody(`["im"]`)); okResp.status != http.StatusOK {
		t.Fatalf("active key exchange after revoking sibling = status %d; body=%s", okResp.status, okResp.body)
	}

	waitForLog(t, h.logs, `"event":"identity_token_exchange"`)
	waitForLog(t, h.logs, `"event":"identity_auth_failed"`)
	logs := h.logs.String()
	for _, forbidden := range []string{
		clientKey.RawKey, adminKey.RawKey, partnerKey.RawKey, token1, partnerToken,
		smokeSigningKey, "user-42", "Smoke Marker Name", "cdn.example.test",
	} {
		if strings.Contains(logs, forbidden) {
			t.Fatalf("logs leaked %q: %s", forbidden, logs)
		}
	}
}

// Req: 受保护接口鉴权与凭据安全; 平台访问令牌换发
// Type: adversarial
func TestGatewayIdentitySmoke_TokenExpiryReexchangeAndDisabledIdentities(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	clock := &smokeClock{now: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)}
	provisioning, err := serviceidentity.NewProvisioningService(serviceidentity.ProvisioningDependencies{
		Repository: identityrepo.NewProvisioningRepository(pool.gorm),
		Clock:      clock,
	})
	if err != nil {
		t.Fatalf("NewProvisioningService() error = %v", err)
	}
	ctx := context.Background()
	app, err := provisioning.CreateApp(ctx, "joymini", "JoyMini")
	if err != nil {
		t.Fatalf("CreateApp() error = %v", err)
	}
	if _, err := provisioning.AddIdentitySource(ctx, "joymini", "joymini", "user"); err != nil {
		t.Fatalf("AddIdentitySource() error = %v", err)
	}
	key, err := provisioning.IssueAPIKey(ctx, "joymini", "joymini-client", []string{identitydomain.ScopeIM})
	if err != nil {
		t.Fatalf("IssueAPIKey() error = %v", err)
	}
	h := newSmokeHarness(t, pool.gorm, clock, nil, app.ID)

	token1 := tokenFromExchange(t, h.exchange(t, key.RawKey, smokeTokenBody(`["im"]`)))
	if resp := h.protected(t, "/v1/protected/im", token1, nil); resp.status != http.StatusOK {
		t.Fatalf("protected call before expiry = status %d; body=%s", resp.status, resp.body)
	}

	clock.Advance(60 * time.Second)
	expectSmokeError(t, h.protected(t, "/v1/protected/im", token1, nil),
		http.StatusUnauthorized, "UNAUTHORIZED")
	token2 := tokenFromExchange(t, h.exchange(t, key.RawKey, smokeTokenBody(`["im"]`)))
	claims2, err := h.tokens.Verify(ctx, token2)
	if err != nil {
		t.Fatalf("Verify(token2) error = %v", err)
	}
	if resp := h.protected(t, "/v1/protected/im", token2, nil); resp.status != http.StatusOK {
		t.Fatalf("protected call after re-exchange = status %d; body=%s", resp.status, resp.body)
	}

	// A valid token lacking the required IM scope is forbidden.
	noIMToken, err := h.tokens.Issue(ctx, identitydomain.TokenIssueInput{
		AppID:       app.ID,
		PrincipalID: claims2.Subject,
		Scopes:      []string{"ai"},
	})
	if err != nil {
		t.Fatalf("Issue(no-im token) error = %v", err)
	}
	expectSmokeError(t, h.protected(t, "/v1/protected/im", noIMToken.AccessToken, nil),
		http.StatusForbidden, "FORBIDDEN")

	// Disabled participant and principal invalidate existing tokens and exchanges until re-enabled.
	participantID := queryID(t, pool, `SELECT id::text FROM participants WHERE principal_id = $1::uuid`, claims2.Subject)
	execSQL(t, pool, `UPDATE participants SET status = 'DISABLED' WHERE id = $1::uuid`, participantID)
	expectSmokeError(t, h.protected(t, "/v1/protected/im", token2, nil),
		http.StatusUnauthorized, "UNAUTHORIZED")
	expectSmokeError(t, h.exchange(t, key.RawKey, smokeTokenBody(`["im"]`)),
		http.StatusUnauthorized, "UNAUTHORIZED")
	execSQL(t, pool, `UPDATE participants SET status = 'ACTIVE' WHERE id = $1::uuid`, participantID)

	execSQL(t, pool, `UPDATE principals SET status = 'DISABLED' WHERE id = $1::uuid`, claims2.Subject)
	expectSmokeError(t, h.protected(t, "/v1/protected/im", token2, nil),
		http.StatusUnauthorized, "UNAUTHORIZED")
	expectSmokeError(t, h.exchange(t, key.RawKey, smokeTokenBody(`["im"]`)),
		http.StatusUnauthorized, "UNAUTHORIZED")
	execSQL(t, pool, `UPDATE principals SET status = 'ACTIVE' WHERE id = $1::uuid`, claims2.Subject)
	if resp := h.protected(t, "/v1/protected/im", token2, nil); resp.status != http.StatusOK {
		t.Fatalf("protected call after principal re-enabled = status %d; body=%s", resp.status, resp.body)
	}

	if _, err := provisioning.DisableApp(ctx, "joymini"); err != nil {
		t.Fatalf("DisableApp() error = %v", err)
	}
	expectSmokeError(t, h.protected(t, "/v1/protected/im", token2, nil),
		http.StatusUnauthorized, "UNAUTHORIZED")
	expectSmokeError(t, h.exchange(t, key.RawKey, smokeTokenBody(`["im"]`)),
		http.StatusUnauthorized, "UNAUTHORIZED")

}
