package handler_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/token"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	platformmw "github.com/MrBigPorter/cairn/go/internal/platform/middleware"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

const (
	testAppA         = "11111111-1111-4111-8111-111111111111"
	testAppB         = "33333333-3333-4333-8333-333333333333"
	testPrincipalA   = "22222222-2222-4222-8222-222222222222"
	testPrincipalB   = "44444444-4444-4444-8444-444444444444"
	testParticipantA = "55555555-5555-4555-8555-555555555555"
	testParticipantB = "66666666-6666-4666-8666-666666666666"
	testSigningKey   = "middleware-test-signing-key-at-least-32-bytes!!"
	testOtherKey     = "middleware-other-signing-key-at-least-32-bytes!"
	testKeyID        = "test-1"
	testRequestID    = "req-auth-test"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

type fakeIdentityLookup struct {
	apps           map[string]identitydomain.App
	principals     map[string]identitydomain.Principal
	appErr         error
	principalErr   error
	appCalls       int
	principalCalls int
}

func newFakeIdentityLookup() *fakeIdentityLookup {
	return &fakeIdentityLookup{
		apps:       map[string]identitydomain.App{},
		principals: map[string]identitydomain.Principal{},
	}
}

func principalKey(appID, principalID string) string {
	return appID + "/" + principalID
}

func (f *fakeIdentityLookup) seedApp(app identitydomain.App) {
	f.apps[app.ID] = app
}

func (f *fakeIdentityLookup) seedPrincipal(principal identitydomain.Principal) {
	f.principals[principalKey(principal.AppID, principal.ID)] = principal
}

func (f *fakeIdentityLookup) FindAppByID(_ context.Context, appID string) (identitydomain.App, bool, error) {
	f.appCalls++
	if f.appErr != nil {
		return identitydomain.App{}, false, f.appErr
	}
	app, ok := f.apps[appID]
	return app, ok, nil
}

func (f *fakeIdentityLookup) FindPrincipalByID(_ context.Context, appID, principalID string) (identitydomain.Principal, bool, error) {
	f.principalCalls++
	if f.principalErr != nil {
		return identitydomain.Principal{}, false, f.principalErr
	}
	principal, ok := f.principals[principalKey(appID, principalID)]
	return principal, ok, nil
}

type fakeParticipantLookup struct {
	participants map[string]identitydomain.ParticipantProjection
	err          error
	calls        int
}

func newFakeParticipantLookup() *fakeParticipantLookup {
	return &fakeParticipantLookup{participants: map[string]identitydomain.ParticipantProjection{}}
}

func (f *fakeParticipantLookup) seed(projection identitydomain.ParticipantProjection) {
	f.participants[principalKey(projection.AppID, projection.PrincipalID)] = projection
}

func (f *fakeParticipantLookup) FindParticipant(_ context.Context, appID, principalID string) (identitydomain.ParticipantProjection, bool, error) {
	f.calls++
	if f.err != nil {
		return identitydomain.ParticipantProjection{}, false, f.err
	}
	projection, ok := f.participants[principalKey(appID, principalID)]
	return projection, ok, nil
}

type recordingAuditSink struct {
	records []identitydomain.AuditRecord
}

func (s *recordingAuditSink) EmitAudit(_ context.Context, record identitydomain.AuditRecord) {
	s.records = append(s.records, record)
}

func (s *recordingAuditSink) entries(event string) []identitydomain.AuditRecord {
	var matched []identitydomain.AuditRecord
	for _, record := range s.records {
		if record.Event == event {
			matched = append(matched, record)
		}
	}
	return matched
}

type authHarness struct {
	clock        *testClock
	issuer       *token.Issuer
	lookup       *fakeIdentityLookup
	participants *fakeParticipantLookup
	audit        *recordingAuditSink
	logger       *slog.Logger
	auth         gin.HandlerFunc
	handlerCalls int
}

func newAuthHarness(t *testing.T, mutate func(*serviceidentity.AuthenticationDependencies)) *authHarness {
	t.Helper()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := &testClock{now: now}
	issuer, err := token.New(token.Config{
		SigningKey:   testSigningKey,
		SigningKeyID: testKeyID,
		TTL:          15 * time.Minute,
		Clock:        clock,
	})
	if err != nil {
		t.Fatalf("token.New() error = %v", err)
	}
	lookup := newFakeIdentityLookup()
	lookup.seedApp(identitydomain.App{ID: testAppA, Code: "joymini", Name: "JoyMini", Status: identitydomain.StatusActive})
	lookup.seedApp(identitydomain.App{ID: testAppB, Code: "other", Name: "Other", Status: identitydomain.StatusActive})
	lookup.seedPrincipal(identitydomain.Principal{
		ID: testPrincipalA, AppID: testAppA, PrincipalType: identitydomain.PrincipalTypeHuman, Status: identitydomain.StatusActive,
	})
	lookup.seedPrincipal(identitydomain.Principal{
		ID: testPrincipalB, AppID: testAppB, PrincipalType: identitydomain.PrincipalTypeOperator, Status: identitydomain.StatusActive,
	})
	participants := newFakeParticipantLookup()
	participants.seed(identitydomain.ParticipantProjection{
		ID: testParticipantA, AppID: testAppA, PrincipalID: testPrincipalA, Status: identitydomain.StatusActive,
	})
	participants.seed(identitydomain.ParticipantProjection{
		ID: testParticipantB, AppID: testAppB, PrincipalID: testPrincipalB, Status: identitydomain.StatusActive,
	})

	audit := &recordingAuditSink{}
	deps := serviceidentity.AuthenticationDependencies{
		TokenVerifier:      issuer,
		Identities:         lookup,
		Participants:       participants,
		AuditSink:          audit,
		RequiredScopes:     []string{identitydomain.ScopeIM},
		RequireParticipant: true,
	}
	if mutate != nil {
		mutate(&deps)
	}
	service, err := serviceidentity.NewAuthenticationService(deps)
	if err != nil {
		t.Fatalf("NewAuthenticationService() error = %v", err)
	}
	auth, err := identityhandler.Authentication(service)
	if err != nil {
		t.Fatalf("Authentication() error = %v", err)
	}
	discardLogger, err := logging.New(logging.Options{Level: "error", Format: "json", Service: "gateway", Output: io.Discard})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	return &authHarness{
		clock:        clock,
		issuer:       issuer,
		lookup:       lookup,
		participants: participants,
		audit:        audit,
		logger:       discardLogger,
		auth:         auth,
	}
}

func (h *authHarness) issue(t *testing.T, appID, principalID string, scopes ...string) string {
	t.Helper()
	issued, err := h.issuer.Issue(context.Background(), identitydomain.TokenIssueInput{
		AppID:       appID,
		PrincipalID: principalID,
		Scopes:      scopes,
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	return issued.AccessToken
}

func (h *authHarness) engine(handler gin.HandlerFunc) *gin.Engine {
	engine := httpx.NewEngine()
	engine.Use(platformmw.RequestID, platformmw.AccessLog(h.logger))
	if handler == nil {
		handler = h.echoIdentity
	}
	engine.GET("/protected", h.auth, handler)
	return engine
}

func (h *authHarness) echoIdentity(c *gin.Context) {
	h.handlerCalls++
	identity, ok := requestcontext.IdentityFromContext(c.Request.Context())
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "missing request identity"})
		return
	}
	body, _ := io.ReadAll(c.Request.Body)
	c.JSON(http.StatusOK, map[string]any{
		"app_id":              identity.AppID,
		"principal_id":        identity.PrincipalID,
		"principal_type":      identity.PrincipalType,
		"participant_id":      identity.ParticipantID,
		"scopes":              identity.Scopes,
		"request_app_id":      c.GetHeader(identityhandler.HeaderAppID),
		"request_principal":   c.GetHeader(identityhandler.HeaderPrincipalID),
		"request_type":        c.GetHeader(identityhandler.HeaderPrincipalType),
		"request_scopes":      c.GetHeader(identityhandler.HeaderScopes),
		"request_body_length": len(body),
	})
}

func doAuthRequest(engine http.Handler, target string, headers map[string][]string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, body)
	req.Header.Set("X-Request-Id", testRequestID)
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not JSON: %v; body=%s", err, rec.Body.String())
	}
	return out
}

func assertErrorEnvelope(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string, wantRetryable bool) map[string]any {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, wantStatus, rec.Body.String())
	}
	body := decodeMap(t, rec)
	if body["code"] != wantCode {
		t.Fatalf("code = %v, want %s; body=%s", body["code"], wantCode, rec.Body.String())
	}
	if body["request_id"] != testRequestID {
		t.Fatalf("request_id = %v, want %s", body["request_id"], testRequestID)
	}
	if retryable, _ := body["retryable"].(bool); retryable != wantRetryable {
		t.Fatalf("retryable = %v, want %v", body["retryable"], wantRetryable)
	}
	if rec.Header().Get("X-Request-Id") != testRequestID {
		t.Fatalf("X-Request-Id = %q, want %s", rec.Header().Get("X-Request-Id"), testRequestID)
	}
	return body
}

func bearer(token string) map[string][]string {
	return map[string][]string{"Authorization": {"Bearer " + token}}
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestAuthentication_ValidTokenResolvesServerIdentityAndOverwritesForgedHeaders(t *testing.T) {
	h := newAuthHarness(t, nil)
	tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
	engine := h.engine(nil)

	forgedBody := fmt.Sprintf(`{"app_id":%q,"principal_id":%q,"participant_id":%q}`, testAppB, testPrincipalB, testParticipantB)
	rec := doAuthRequest(engine, "/protected", map[string][]string{
		"Authorization":                     {"Bearer " + tokenValue},
		identityhandler.HeaderAppID:         {testAppB},
		identityhandler.HeaderPrincipalID:   {testPrincipalB},
		identityhandler.HeaderPrincipalType: {"OPERATOR"},
		identityhandler.HeaderScopes:        {"ai"},
	}, strings.NewReader(forgedBody))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	body := decodeMap(t, rec)
	if body["app_id"] != testAppA || body["principal_id"] != testPrincipalA ||
		body["principal_type"] != string(identitydomain.PrincipalTypeHuman) ||
		body["participant_id"] != testParticipantA {
		t.Fatalf("resolved identity = %v", body)
	}
	scopes, _ := body["scopes"].([]any)
	if len(scopes) != 1 || scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("scopes = %v, want [im]", body["scopes"])
	}
	if body["request_app_id"] != testAppA || body["request_principal"] != testPrincipalA ||
		body["request_type"] != string(identitydomain.PrincipalTypeHuman) || body["request_scopes"] != identitydomain.ScopeIM {
		t.Fatalf("internal propagation headers were not overwritten with server identity: %v", body)
	}
	if body["request_body_length"].(float64) != float64(len(forgedBody)) {
		t.Fatalf("handler did not receive body untouched: %v", body["request_body_length"])
	}
	for _, header := range []string{identityhandler.HeaderAppID, identityhandler.HeaderPrincipalID, identityhandler.HeaderPrincipalType, identityhandler.HeaderScopes} {
		if rec.Header().Get(header) != "" {
			t.Fatalf("response leaked internal propagation header %s = %q", header, rec.Header().Get(header))
		}
	}
	if h.handlerCalls != 1 || h.lookup.appCalls != 1 || h.lookup.principalCalls != 1 || h.participants.calls != 1 {
		t.Fatalf("calls = handler:%d app:%d principal:%d participant:%d, want 1 each",
			h.handlerCalls, h.lookup.appCalls, h.lookup.principalCalls, h.participants.calls)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestAuthentication_NonIMRouteAcceptsControlledScopeWithoutParticipantResolution(t *testing.T) {
	h := newAuthHarness(t, func(deps *serviceidentity.AuthenticationDependencies) {
		deps.RequiredScopes = []string{"ai"}
		deps.RequireParticipant = false
	})
	tokenValue := h.issue(t, testAppA, testPrincipalA, "ai")
	engine := h.engine(nil)

	rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	body := decodeMap(t, rec)
	if body["participant_id"] != "" {
		t.Fatalf("participant_id = %v, want empty on non-im route", body["participant_id"])
	}
	scopes, _ := body["scopes"].([]any)
	if len(scopes) != 1 || scopes[0] != "ai" {
		t.Fatalf("scopes = %v, want [ai]", body["scopes"])
	}
	if h.participants.calls != 0 {
		t.Fatalf("participant resolver calls = %d, want 0", h.participants.calls)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestAuthentication_RejectsMissingMalformedAndInvalidCredentials(t *testing.T) {
	validClock := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	claims := func() map[string]any {
		return validClaims(validClock, testAppA, testPrincipalA, []string{identitydomain.ScopeIM})
	}

	tests := []struct {
		name    string
		request func(t *testing.T, h *authHarness) (target string, headers map[string][]string, sensitive string)
	}{
		{
			name: "missing authorization",
			request: func(*testing.T, *authHarness) (string, map[string][]string, string) {
				return "/protected", nil, ""
			},
		},
		{
			name: "non bearer scheme",
			request: func(*testing.T, *authHarness) (string, map[string][]string, string) {
				return "/protected", map[string][]string{"Authorization": {"Basic dXNlcjpwYXNz"}}, "dXNlcjpwYXNz"
			},
		},
		{
			name: "empty bearer value",
			request: func(*testing.T, *authHarness) (string, map[string][]string, string) {
				return "/protected", map[string][]string{"Authorization": {"Bearer "}}, ""
			},
		},
		{
			name: "multiple authorization headers",
			request: func(t *testing.T, h *authHarness) (string, map[string][]string, string) {
				value := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
				return "/protected", map[string][]string{"Authorization": {"Bearer " + value, "Bearer " + value}}, value
			},
		},
		{
			name: "malformed token",
			request: func(*testing.T, *authHarness) (string, map[string][]string, string) {
				return "/protected", map[string][]string{"Authorization": {"Bearer not-a-jwt"}}, "not-a-jwt"
			},
		},
		{
			name: "token in query only",
			request: func(t *testing.T, h *authHarness) (string, map[string][]string, string) {
				value := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
				return "/protected?token=" + url.QueryEscape(value), nil, value
			},
		},
		{
			name: "x api key only",
			request: func(*testing.T, *authHarness) (string, map[string][]string, string) {
				key := "cairn_ak_test_prefix_" + strings.Repeat("s", 32)
				return "/protected", map[string][]string{"X-API-Key": {key}}, key
			},
		},
		{
			name: "expired token",
			request: func(t *testing.T, h *authHarness) (string, map[string][]string, string) {
				value := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
				h.clock.now = validClock.Add(15 * time.Minute)
				return "/protected", bearer(value), value
			},
		},
		{
			name: "wrong algorithm none",
			request: func(t *testing.T, _ *authHarness) (string, map[string][]string, string) {
				value := forgeJWT(t, map[string]any{"alg": "none", "typ": "JWT", "kid": testKeyID}, claims(), "")
				return "/protected", bearer(value), value
			},
		},
		{
			name: "wrong algorithm HS384",
			request: func(t *testing.T, _ *authHarness) (string, map[string][]string, string) {
				value := forgeJWT(t, map[string]any{"alg": "HS384", "typ": "JWT", "kid": testKeyID}, claims(), testSigningKey)
				return "/protected", bearer(value), value
			},
		},
		{
			name: "missing kid",
			request: func(t *testing.T, _ *authHarness) (string, map[string][]string, string) {
				value := forgeJWT(t, map[string]any{"alg": "HS256", "typ": "JWT"}, claims(), testSigningKey)
				return "/protected", bearer(value), value
			},
		},
		{
			name: "unknown kid",
			request: func(t *testing.T, _ *authHarness) (string, map[string][]string, string) {
				value := forgeJWT(t, map[string]any{"alg": "HS256", "typ": "JWT", "kid": "unknown-kid"}, claims(), testSigningKey)
				return "/protected", bearer(value), value
			},
		},
		{
			name: "wrong signing key",
			request: func(t *testing.T, _ *authHarness) (string, map[string][]string, string) {
				value := forgeJWT(t, map[string]any{"alg": "HS256", "typ": "JWT", "kid": testKeyID}, claims(), testOtherKey)
				return "/protected", bearer(value), value
			},
		},
		{
			name: "tampered signature",
			request: func(t *testing.T, h *authHarness) (string, map[string][]string, string) {
				value := tamperSignature(h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM))
				return "/protected", bearer(value), value
			},
		},
		{
			name: "tampered payload claims",
			request: func(t *testing.T, h *authHarness) (string, map[string][]string, string) {
				value := tamperPayloadAppID(h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM), testAppB)
				return "/protected", bearer(value), value
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newAuthHarness(t, nil)
			target, headers, sensitive := tc.request(t, h)
			engine := h.engine(nil)

			rec := doAuthRequest(engine, target, headers, nil)
			body := assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", false)
			if msg, _ := body["message"].(string); msg == "" || strings.Contains(strings.ToLower(msg), "expired") ||
				strings.Contains(strings.ToLower(msg), "disabled") || strings.Contains(strings.ToLower(msg), "not found") {
				t.Fatalf("error message leaks failure detail: %q", msg)
			}
			if h.handlerCalls != 0 {
				t.Fatalf("handler called %d times, want 0", h.handlerCalls)
			}
			if h.lookup.appCalls != 0 || h.lookup.principalCalls != 0 || h.participants.calls != 0 {
				t.Fatalf("credential rejection queried DB: app=%d principal=%d participant=%d",
					h.lookup.appCalls, h.lookup.principalCalls, h.participants.calls)
			}
			if sensitive != "" && strings.Contains(rec.Body.String(), sensitive) {
				t.Fatal("error response leaked credential material")
			}
			if strings.Contains(rec.Body.String(), "cairn_ak_") {
				t.Fatal("error response leaked api key text")
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuthentication_RejectsCredentialMixingAndQueryCredentials(t *testing.T) {
	h := newAuthHarness(t, nil)
	tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
	engine := h.engine(nil)

	cases := []struct {
		name    string
		target  string
		headers map[string][]string
	}{
		{
			name: "bearer and x api key",
			headers: map[string][]string{
				"Authorization": {"Bearer " + tokenValue},
				"X-API-Key":     {"cairn_ak_test_prefix_" + strings.Repeat("s", 32)},
			},
		},
		{
			name:    "valid bearer with api key in query",
			target:  "/protected?api_key=" + url.QueryEscape("cairn_ak_test_prefix_"+strings.Repeat("s", 32)),
			headers: bearer(tokenValue),
		},
		{
			name:    "valid bearer with jwt value in query",
			target:  "/protected?session=" + url.QueryEscape(tokenValue),
			headers: bearer(tokenValue),
		},
		{
			name:    "valid bearer with bearer header in query",
			target:  "/protected?anything=" + url.QueryEscape("Bearer "+tokenValue),
			headers: bearer(tokenValue),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target := tc.target
			if target == "" {
				target = "/protected"
			}
			rec := doAuthRequest(engine, target, tc.headers, nil)
			assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", false)
			if h.handlerCalls != 0 || h.lookup.appCalls != 0 || h.participants.calls != 0 {
				t.Fatalf("credential mixing reached lookup/handler: handler=%d app=%d participant=%d",
					h.handlerCalls, h.lookup.appCalls, h.participants.calls)
			}
			if strings.Contains(rec.Body.String(), tokenValue) || strings.Contains(rec.Body.String(), "cairn_ak_") {
				t.Fatal("error response leaked credential material")
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestAuthentication_RejectsDisabledOrMissingIdentities(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, h *authHarness)
	}{
		{name: "disabled app", setup: func(_ *testing.T, h *authHarness) {
			app := h.lookup.apps[testAppA]
			app.Status = identitydomain.StatusDisabled
			h.lookup.seedApp(app)
		}},
		{name: "missing app", setup: func(_ *testing.T, h *authHarness) {
			delete(h.lookup.apps, testAppA)
		}},
		{name: "disabled principal", setup: func(_ *testing.T, h *authHarness) {
			principal := h.lookup.principals[principalKey(testAppA, testPrincipalA)]
			principal.Status = identitydomain.StatusDisabled
			h.lookup.seedPrincipal(principal)
		}},
		{name: "missing principal", setup: func(_ *testing.T, h *authHarness) {
			delete(h.lookup.principals, principalKey(testAppA, testPrincipalA))
		}},
		{name: "principal belongs to another app", setup: func(_ *testing.T, h *authHarness) {
			delete(h.lookup.principals, principalKey(testAppA, testPrincipalA))
			other := identitydomain.Principal{
				ID: testPrincipalA, AppID: testAppB, PrincipalType: identitydomain.PrincipalTypeHuman, Status: identitydomain.StatusActive,
			}
			h.lookup.seedPrincipal(other)
		}},
		{name: "disabled participant", setup: func(_ *testing.T, h *authHarness) {
			projection := h.participants.participants[principalKey(testAppA, testPrincipalA)]
			projection.Status = identitydomain.StatusDisabled
			h.participants.seed(projection)
		}},
		{name: "missing participant", setup: func(_ *testing.T, h *authHarness) {
			delete(h.participants.participants, principalKey(testAppA, testPrincipalA))
		}},
		{name: "participant belongs to another principal", setup: func(_ *testing.T, h *authHarness) {
			key := principalKey(testAppA, testPrincipalA)
			projection := h.participants.participants[key]
			projection.PrincipalID = testPrincipalB
			h.participants.participants[key] = projection
		}},
		{name: "participant belongs to another app", setup: func(_ *testing.T, h *authHarness) {
			key := principalKey(testAppA, testPrincipalA)
			projection := h.participants.participants[key]
			projection.AppID = testAppB
			h.participants.participants[key] = projection
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newAuthHarness(t, nil)
			tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
			tc.setup(t, h)
			engine := h.engine(nil)

			rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
			body := assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", false)
			if msg, _ := body["message"].(string); strings.Contains(msg, "app") || strings.Contains(msg, "principal") ||
				strings.Contains(msg, "participant") || strings.Contains(msg, "disabled") {
				t.Fatalf("error message leaks which identity object failed: %q", msg)
			}
			if h.handlerCalls != 0 {
				t.Fatalf("handler called %d times, want 0", h.handlerCalls)
			}
			if strings.Contains(rec.Body.String(), tokenValue) {
				t.Fatal("error response leaked the access token")
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestAuthentication_RejectsMissingRequiredScopesWithForbidden(t *testing.T) {
	t.Run("token lacks im scope", func(t *testing.T) {
		h := newAuthHarness(t, nil)
		tokenValue := h.issue(t, testAppA, testPrincipalA, "ai")
		engine := h.engine(nil)

		rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", false)
		if h.handlerCalls != 0 || h.participants.calls != 0 {
			t.Fatalf("forbidden request ran handler/participant resolution: handler=%d participant=%d",
				h.handlerCalls, h.participants.calls)
		}
	})

	t.Run("token has only subset of required scopes", func(t *testing.T) {
		h := newAuthHarness(t, func(deps *serviceidentity.AuthenticationDependencies) {
			deps.RequiredScopes = []string{"im", "ai"}
			deps.RequireParticipant = true
		})
		tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
		engine := h.engine(nil)

		rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", false)
		if h.handlerCalls != 0 || h.participants.calls != 0 {
			t.Fatalf("forbidden request ran handler/participant resolution: handler=%d participant=%d",
				h.handlerCalls, h.participants.calls)
		}
	})

	t.Run("disabled identity wins over missing scope", func(t *testing.T) {
		h := newAuthHarness(t, func(deps *serviceidentity.AuthenticationDependencies) {
			deps.RequiredScopes = []string{"ai"}
			deps.RequireParticipant = false
		})
		principal := h.lookup.principals[principalKey(testAppA, testPrincipalA)]
		principal.Status = identitydomain.StatusDisabled
		h.lookup.seedPrincipal(principal)
		tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
		engine := h.engine(nil)

		rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", false)
		if h.handlerCalls != 0 {
			t.Fatalf("handler called %d times, want 0", h.handlerCalls)
		}
	})
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestAuthentication_ContextAuthorizationEnforcesAppPrincipalAndParticipant(t *testing.T) {
	h := newAuthHarness(t, nil)
	tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
	engine := h.engine(func(c *gin.Context) {
		neutral, ok := requestcontext.IdentityFromContext(c.Request.Context())
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		identity := identitydomain.AuthorizationIdentity{
			AppID:         neutral.AppID,
			PrincipalID:   neutral.PrincipalID,
			PrincipalType: identitydomain.PrincipalType(neutral.PrincipalType),
			Scopes:        neutral.Scopes,
			ParticipantID: neutral.ParticipantID,
		}
		if appID := c.Query("target_app"); appID != "" {
			if err := identity.AuthorizeApp(appID); err != nil {
				identityhandler.WriteError(c, err)
				return
			}
		}
		if principalID := c.Query("target_principal"); principalID != "" {
			appID := c.DefaultQuery("target_app", identity.AppID)
			if err := identity.AuthorizePrincipal(appID, principalID); err != nil {
				identityhandler.WriteError(c, err)
				return
			}
		}
		if participantID := c.Query("target_participant"); participantID != "" {
			appID := c.DefaultQuery("target_app", identity.AppID)
			if err := identity.AuthorizeParticipant(appID, participantID); err != nil {
				identityhandler.WriteError(c, err)
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	t.Run("same app principal and participant allowed", func(t *testing.T) {
		target := "/protected?target_app=" + testAppA + "&target_principal=" + testPrincipalA + "&target_participant=" + testParticipantA
		rec := doAuthRequest(engine, target, bearer(tokenValue), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("cross app access forbidden", func(t *testing.T) {
		target := "/protected?target_app=" + testAppB
		rec := doAuthRequest(engine, target, bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", false)
	})

	t.Run("impersonating another principal forbidden", func(t *testing.T) {
		target := "/protected?target_principal=" + testPrincipalB
		rec := doAuthRequest(engine, target, bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", false)
	})

	t.Run("impersonating another participant forbidden", func(t *testing.T) {
		target := "/protected?target_participant=" + testParticipantB
		rec := doAuthRequest(engine, target, bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", false)
	})
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuthentication_MapsLookupFailuresWithoutLeakingInternals(t *testing.T) {
	t.Run("app lookup persistence failure returns 503", func(t *testing.T) {
		h := newAuthHarness(t, nil)
		h.lookup.appErr = fmt.Errorf("%w: db down", identitydomain.ErrPersistenceUnavailable)
		tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
		engine := h.engine(nil)

		rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
		body := assertErrorEnvelope(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", true)
		if msg, _ := body["message"].(string); strings.Contains(msg, "db down") || strings.Contains(rec.Body.String(), "db down") {
			t.Fatal("error response leaked persistence cause")
		}
		if h.handlerCalls != 0 {
			t.Fatalf("handler called %d times, want 0", h.handlerCalls)
		}
	})

	t.Run("principal lookup persistence failure returns 503", func(t *testing.T) {
		h := newAuthHarness(t, nil)
		h.lookup.principalErr = fmt.Errorf("%w: db down", identitydomain.ErrPersistenceUnavailable)
		tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
		engine := h.engine(nil)

		rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", true)
	})

	t.Run("participant lookup persistence failure returns 503", func(t *testing.T) {
		h := newAuthHarness(t, nil)
		h.participants.err = fmt.Errorf("%w: db down", identitydomain.ErrPersistenceUnavailable)
		tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
		engine := h.engine(nil)

		rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", true)
	})

	t.Run("unknown lookup failure returns 500 without cause", func(t *testing.T) {
		h := newAuthHarness(t, nil)
		h.lookup.appErr = errors.New("sensitive sql detail")
		tokenValue := h.issue(t, testAppA, testPrincipalA, identitydomain.ScopeIM)
		engine := h.engine(nil)

		rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
		assertErrorEnvelope(t, rec, http.StatusInternalServerError, "INTERNAL_ERROR", false)
		if strings.Contains(rec.Body.String(), "sensitive sql detail") {
			t.Fatal("error response leaked internal error cause")
		}
	})
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestAuthentication_RejectsInvalidConfiguration(t *testing.T) {
	valid := serviceidentity.AuthenticationDependencies{
		TokenVerifier:  &stubTokenVerifier{},
		Identities:     newFakeIdentityLookup(),
		Participants:   newFakeParticipantLookup(),
		AuditSink:      &recordingAuditSink{},
		RequiredScopes: []string{identitydomain.ScopeIM},
	}
	cases := []struct {
		name   string
		mutate func(*serviceidentity.AuthenticationDependencies)
	}{
		{name: "missing token verifier", mutate: func(d *serviceidentity.AuthenticationDependencies) { d.TokenVerifier = nil }},
		{name: "missing identity lookup", mutate: func(d *serviceidentity.AuthenticationDependencies) { d.Identities = nil }},
		{name: "invalid required scope", mutate: func(d *serviceidentity.AuthenticationDependencies) { d.RequiredScopes = []string{"IM"} }},
		{name: "empty required scope", mutate: func(d *serviceidentity.AuthenticationDependencies) { d.RequiredScopes = []string{""} }},
		{name: "duplicate required scope", mutate: func(d *serviceidentity.AuthenticationDependencies) { d.RequiredScopes = []string{"im", "im"} }},
		{name: "participant required without resolver", mutate: func(d *serviceidentity.AuthenticationDependencies) {
			d.RequireParticipant = true
			d.Participants = nil
		}},
		{name: "participant required without im scope", mutate: func(d *serviceidentity.AuthenticationDependencies) {
			d.RequireParticipant = true
			d.RequiredScopes = []string{"ai"}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps := valid
			tc.mutate(&deps)
			if _, err := serviceidentity.NewAuthenticationService(deps); err == nil {
				t.Fatal("NewAuthenticationService() error = nil, want configuration error")
			}
		})
	}

	t.Run("nil participants accepted when participant not required", func(t *testing.T) {
		deps := valid
		deps.RequireParticipant = false
		deps.Participants = nil
		deps.RequiredScopes = []string{"ai"}
		if _, err := serviceidentity.NewAuthenticationService(deps); err != nil {
			t.Fatalf("NewAuthenticationService() error = %v, want nil", err)
		}
	})
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestAuthentication_RejectsNilService(t *testing.T) {
	if _, err := identityhandler.Authentication(nil); err == nil {
		t.Fatal("Authentication(nil) error = nil, want configuration error")
	}
}

type stubTokenVerifier struct{}

func (s *stubTokenVerifier) Verify(context.Context, string) (identitydomain.TokenClaims, error) {
	return identitydomain.TokenClaims{}, identitydomain.ErrInvalidCredential
}

func validClaims(now time.Time, appID, subject string, scopes []string) map[string]any {
	return map[string]any{
		"iss":    "cairn",
		"aud":    "cairn-api",
		"sub":    subject,
		"app_id": appID,
		"scopes": scopes,
		"jti":    "test-token-id-123456",
		"iat":    now.Unix(),
		"exp":    now.Add(15 * time.Minute).Unix(),
	}
}

func forgeJWT(t *testing.T, header, claims map[string]any, key string) string {
	t.Helper()
	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	if key == "" {
		return signingInput + "."
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func tamperSignature(raw string) string {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return raw + "tampered"
	}
	sig := []byte(parts[2])
	if len(sig) == 0 {
		return raw + "tampered"
	}
	if sig[0] == 'A' {
		sig[0] = 'B'
	} else {
		sig[0] = 'A'
	}
	parts[2] = string(sig)
	return strings.Join(parts, ".")
}

func tamperPayloadAppID(raw, appID string) string {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return raw
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return raw
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return raw
	}
	claims["app_id"] = appID
	encoded, err := json.Marshal(claims)
	if err != nil {
		return raw
	}
	parts[1] = base64.RawURLEncoding.EncodeToString(encoded)
	return strings.Join(parts, ".")
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuthentication_EmitsIdentityAuthFailedAuditWithoutLeakingCredentials(t *testing.T) {
	h := newAuthHarness(t, nil)
	engine := h.engine(nil)

	tokenValue := h.issue(t, testAppA, testPrincipalA, "ai")
	parts := strings.Split(tokenValue, ".")
	if len(parts) != 3 {
		t.Fatalf("issued token structure = %q", tokenValue)
	}
	rec := doAuthRequest(engine, "/protected", bearer(tokenValue), nil)
	assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", false)

	entries := h.audit.entries(identitydomain.AuditEventAuthFailed)
	if len(entries) != 1 {
		t.Fatalf("identity_auth_failed audit count = %d, want 1", len(entries))
	}
	record := entries[0]
	if record.Result != identitydomain.AuditResultFailure {
		t.Errorf("audit result = %q, want failure", record.Result)
	}
	if record.Fields.AppID != testAppA || record.Fields.PrincipalID != testPrincipalA ||
		record.Fields.PrincipalType != identitydomain.PrincipalTypeHuman ||
		record.Fields.ErrorCode != "FORBIDDEN" {
		t.Errorf("audit fields = %+v", record.Fields)
	}
	if record.Fields.ParticipantID != "" {
		t.Errorf("audit must omit unresolved participant_id: %+v", record.Fields)
	}
	if len(record.Fields.Scopes) != 1 || record.Fields.Scopes[0] != "ai" {
		t.Errorf("audit scopes = %v, want [ai]", record.Fields.Scopes)
	}
	if record.StartedAt.IsZero() {
		t.Error("audit StartedAt is zero")
	}
	serialized := fmt.Sprintf("%+v", record)
	for _, forbidden := range []string{tokenValue, parts[2]} {
		if strings.Contains(serialized, forbidden) {
			t.Errorf("audit record leaked token material %q: %s", forbidden, serialized)
		}
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAuthentication_QueryCredentialRejectionDoesNotLogOrEchoMarker(t *testing.T) {
	const marker = "MARKER_QUERY_CREDENTIAL_123"
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	h := newAuthHarness(t, nil)
	h.logger = logger
	engine := h.engine(nil)

	rec := doAuthRequest(engine, "/protected?api_key="+marker, map[string][]string{
		"Authorization": {"Bearer " + marker},
		"X-API-Key":     {"cairn_ak_" + marker + "_secret"},
	}, strings.NewReader(`{"subject":"`+marker+`"}`))
	assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", false)

	entries := h.audit.entries(identitydomain.AuditEventAuthFailed)
	if len(entries) != 1 {
		t.Fatalf("identity_auth_failed audit count = %d, want 1", len(entries))
	}
	record := entries[0]
	if record.Fields.ErrorCode != "UNAUTHORIZED" || record.Result != identitydomain.AuditResultFailure {
		t.Fatalf("audit record = %+v", record)
	}
	if record.Fields.AppID != "" {
		t.Fatalf("unverified request must not report app_id: %+v", record.Fields)
	}
	logs := buf.String()
	if strings.Contains(logs, marker) {
		t.Fatalf("logs leaked query/header marker: %s", logs)
	}
	if strings.Contains(rec.Body.String(), marker) {
		t.Fatalf("response leaked marker: %s", rec.Body.String())
	}
}
