package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

const (
	validAPIKey = "cairn_ak_keyone_" + "ssssssssssssssssssssssssssssssssssssssss"
	validBody   = `{"provider":"joymini","issuer":"user","subject":"user-42","principal_type":"HUMAN","scopes":["im"],"profile":{"display_name":"Alice","avatar_url":"https://cdn.example.test/a.png"}}`
)

type stubExchanger struct {
	calls      int
	input      serviceidentity.ExchangeInput
	result     serviceidentity.ExchangeResult
	err        error
	rejections []error
}

func (s *stubExchanger) Exchange(_ context.Context, input serviceidentity.ExchangeInput) (serviceidentity.ExchangeResult, error) {
	s.calls++
	s.input = input
	return s.result, s.err
}

func (s *stubExchanger) RecordTokenExchangeRejection(_ context.Context, err error) {
	s.rejections = append(s.rejections, err)
}

func newTokenRouter(exchanger identityhandler.TokenExchanger) *gin.Engine {
	logger, err := logging.New(logging.Options{Level: "error", Format: "json", Service: "gateway", Output: io.Discard})
	if err != nil {
		panic(err)
	}
	return newTokenRouterWithLogger(exchanger, logger)
}

func newTokenRouterWithLogger(exchanger identityhandler.TokenExchanger, logger *slog.Logger) *gin.Engine {
	engine := httpx.NewEngine()
	engine.Use(middleware.Recovery(logger), middleware.RequestID, middleware.AccessLog(logger))
	identityhandler.NewTokenHandler(exchanger).Register(engine)
	return engine
}

func doRequest(engine *gin.Engine, method, target, body string, headers map[string][]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, rec.Body.String())
	}
	return body
}

func defaultHeaders(extra ...string) map[string][]string {
	headers := map[string][]string{
		"Content-Type": {"application/json"},
		"X-API-Key":    {validAPIKey},
	}
	for i := 0; i+1 < len(extra); i += 2 {
		headers[extra[i]] = []string{extra[i+1]}
	}
	return headers
}

func issuedResult() serviceidentity.ExchangeResult {
	return serviceidentity.ExchangeResult{
		Token: identitydomain.IssuedToken{
			AccessToken: "issued-platform-token",
			TokenType:   identitydomain.TokenTypeBearer,
			ExpiresIn:   900,
			Scopes:      []string{identitydomain.ScopeIM},
		},
		AppID:         "11111111-1111-4111-8111-111111111111",
		APIKeyID:      "key-1",
		PrincipalID:   "principal-1",
		ParticipantID: "participant-1",
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestTokenHandler_SuccessReturnsTokenResponseAndNoStore(t *testing.T) {
	fake := &stubExchanger{result: issuedResult()}
	engine := newTokenRouter(fake)
	rec := doRequest(engine, http.MethodPost, "/v1/auth/token", validBody, defaultHeaders("X-Request-Id", "req-token-ok"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if strings.Contains(rec.Body.String(), validAPIKey) {
		t.Fatal("response echoed API key")
	}
	body := decodeBody(t, rec)
	if len(body) != 4 {
		t.Fatalf("response fields = %v, want exactly access_token/token_type/expires_in/scopes", body)
	}
	if body["access_token"] != "issued-platform-token" || body["token_type"] != "Bearer" || body["expires_in"] != float64(900) {
		t.Fatalf("unexpected response body: %v", body)
	}
	scopes, ok := body["scopes"].([]any)
	if !ok || len(scopes) != 1 || scopes[0] != "im" {
		t.Fatalf("scopes = %v, want [im]", body["scopes"])
	}

	if fake.calls != 1 {
		t.Fatalf("exchanger calls = %d, want 1", fake.calls)
	}
	if fake.input.APIKey != validAPIKey || fake.input.Provider != "joymini" || fake.input.Issuer != "user" || fake.input.Subject != "user-42" {
		t.Fatalf("exchanger input identity = %+v", fake.input)
	}
	if fake.input.PrincipalType != identitydomain.PrincipalTypeHuman || len(fake.input.Scopes) != 1 || fake.input.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("exchanger input type/scopes = %+v", fake.input)
	}
	if fake.input.Profile.DisplayName == nil || *fake.input.Profile.DisplayName != "Alice" ||
		fake.input.Profile.AvatarURL == nil || *fake.input.Profile.AvatarURL != "https://cdn.example.test/a.png" {
		t.Fatalf("exchanger input profile = %+v", fake.input.Profile)
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestTokenHandler_AllowsOptionalProfileOmitted(t *testing.T) {
	fake := &stubExchanger{result: issuedResult()}
	engine := newTokenRouter(fake)
	body := `{"provider":"joymini","issuer":"user","subject":"user-42","principal_type":"HUMAN","scopes":["im"]}`
	rec := doRequest(engine, http.MethodPost, "/v1/auth/token", body, defaultHeaders())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.calls != 1 || fake.input.Profile.DisplayName != nil || fake.input.Profile.AvatarURL != nil {
		t.Fatalf("profile = %+v, want nil fields", fake.input.Profile)
	}
}

// Req: 平台访问令牌换发
// Type: negative
func TestTokenHandler_RejectsStrictJSONViolations(t *testing.T) {
	const marker = "SECRET_MARKER_TOKEN_BODY_91"
	cases := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{"provider":`},
		{name: "empty body", body: ``},
		{name: "null body", body: `null`},
		{name: "unknown top-level field", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":"HUMAN","scopes":["im"],"extra":"` + marker + `"}`},
		{name: "unknown profile field", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":"HUMAN","scopes":["im"],"profile":{"display_name":"A","extra":"` + marker + `"}}`},
		{name: "missing provider", body: `{"issuer":"user","subject":"u","principal_type":"HUMAN","scopes":["im"]}`},
		{name: "missing issuer", body: `{"provider":"joymini","subject":"u","principal_type":"HUMAN","scopes":["im"]}`},
		{name: "missing subject", body: `{"provider":"joymini","issuer":"user","principal_type":"HUMAN","scopes":["im"]}`},
		{name: "missing principal type", body: `{"provider":"joymini","issuer":"user","subject":"u","scopes":["im"]}`},
		{name: "missing scopes", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":"HUMAN"}`},
		{name: "empty scopes", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":"HUMAN","scopes":[]}`},
		{name: "null scopes", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":"HUMAN","scopes":null}`},
		{name: "wrong scopes type", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":"HUMAN","scopes":"im"}`},
		{name: "wrong principal type type", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":1,"scopes":["im"]}`},
		{name: "wrong profile type", body: `{"provider":"joymini","issuer":"user","subject":"u","principal_type":"HUMAN","scopes":["im"],"profile":"Alice"}`},
		{name: "trailing second value", body: validBody + ` {"provider":"joymini"}`},
		{name: "trailing garbage", body: validBody + ` trailing`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &stubExchanger{result: issuedResult()}
			engine := newTokenRouter(fake)
			headers := defaultHeaders("X-Request-Id", "req-bad-json")
			rec := doRequest(engine, http.MethodPost, "/v1/auth/token", tc.body, headers)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			raw := rec.Body.String()
			for _, forbidden := range []string{marker, validAPIKey, "json:", "validator", "cannot unmarshal", "Key:"} {
				if strings.Contains(raw, forbidden) {
					t.Fatalf("response leaked %q: %s", forbidden, raw)
				}
			}
			body := decodeBody(t, rec)
			if body["code"] != "INVALID_REQUEST" || body["request_id"] != "req-bad-json" {
				t.Fatalf("unexpected error envelope: %v", body)
			}
			if fake.calls != 0 {
				t.Fatalf("exchanger called %d times for invalid JSON request", fake.calls)
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestTokenHandler_RejectsCredentialMixingAndQueryCredentials(t *testing.T) {
	jwtLike := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJl"
	cases := []struct {
		name   string
		target string
		header map[string][]string
	}{
		{name: "missing api key", target: "/v1/auth/token", header: map[string][]string{"Content-Type": {"application/json"}}},
		{name: "authorization bearer only", target: "/v1/auth/token", header: map[string][]string{"Content-Type": {"application/json"}, "Authorization": {"Bearer " + jwtLike}}},
		{name: "api key plus authorization", target: "/v1/auth/token", header: map[string][]string{"Content-Type": {"application/json"}, "X-API-Key": {validAPIKey}, "Authorization": {"Bearer " + jwtLike}}},
		{name: "empty api key", target: "/v1/auth/token", header: map[string][]string{"Content-Type": {"application/json"}, "X-API-Key": {""}}},
		{name: "duplicate api key headers", target: "/v1/auth/token", header: map[string][]string{"Content-Type": {"application/json"}, "X-API-Key": {validAPIKey, validAPIKey}}},
		{name: "query api_key", target: "/v1/auth/token?api_key=" + validAPIKey, header: defaultHeaders()},
		{name: "query access_token", target: "/v1/auth/token?access_token=" + jwtLike, header: defaultHeaders()},
		{name: "query credential value under arbitrary name", target: "/v1/auth/token?redirect=" + validAPIKey, header: defaultHeaders()},
		{name: "query bearer value under arbitrary name", target: "/v1/auth/token?next=Bearer%20" + jwtLike, header: defaultHeaders()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &stubExchanger{result: issuedResult()}
			engine := newTokenRouter(fake)
			rec := doRequest(engine, http.MethodPost, tc.target, validBody, tc.header)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401: %s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			raw := rec.Body.String()
			for _, forbidden := range []string{validAPIKey, jwtLike, "Bearer "} {
				if strings.Contains(raw, forbidden) {
					t.Fatalf("response leaked credential %q: %s", forbidden, raw)
				}
			}
			body := decodeBody(t, rec)
			if body["code"] != "UNAUTHORIZED" {
				t.Fatalf("code = %v, want UNAUTHORIZED", body["code"])
			}
			if fake.calls != 0 {
				t.Fatalf("exchanger called %d times for rejected credential", fake.calls)
			}
		})
	}
}

// Req: 平台访问令牌换发
// Type: negative
func TestTokenHandler_MapsServiceErrorsWithoutLeakingDetails(t *testing.T) {
	const marker = "SENSITIVE_INTERNAL_DETAIL_71"
	cases := []struct {
		name      string
		err       error
		wantHTTP  int
		wantCode  apperror.Code
		retryable bool
	}{
		{name: "invalid input", err: fmt.Errorf("%w: %s", identitydomain.ErrInvalidIdentityInput, marker), wantHTTP: http.StatusBadRequest, wantCode: apperror.CodeInvalidRequest},
		{name: "invalid credential", err: fmt.Errorf("%w: %s", identitydomain.ErrInvalidCredential, marker), wantHTTP: http.StatusUnauthorized, wantCode: apperror.CodeUnauthorized},
		{name: "credential disabled", err: fmt.Errorf("%w: %s", identitydomain.ErrCredentialDisabled, marker), wantHTTP: http.StatusUnauthorized, wantCode: apperror.CodeUnauthorized},
		{name: "forbidden", err: fmt.Errorf("%w: %s", identitydomain.ErrForbidden, marker), wantHTTP: http.StatusForbidden, wantCode: apperror.CodeForbidden},
		{name: "scope not allowed", err: fmt.Errorf("%w: %s", identitydomain.ErrScopeNotAllowed, marker), wantHTTP: http.StatusForbidden, wantCode: apperror.CodeForbidden},
		{name: "source not allowed", err: fmt.Errorf("%w: %s", identitydomain.ErrIdentitySourceNotAllowed, marker), wantHTTP: http.StatusForbidden, wantCode: apperror.CodeForbidden},
		{name: "persistence unavailable", err: fmt.Errorf("%w: %s", identitydomain.ErrPersistenceUnavailable, marker), wantHTTP: http.StatusServiceUnavailable, wantCode: apperror.CodeServiceUnavailable, retryable: true},
		{name: "unknown error", err: errors.New(marker), wantHTTP: http.StatusInternalServerError, wantCode: apperror.CodeInternalError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &stubExchanger{err: tc.err}
			engine := newTokenRouter(fake)
			headers := defaultHeaders("X-Request-Id", "req-err-map")
			rec := doRequest(engine, http.MethodPost, "/v1/auth/token", validBody, headers)

			if rec.Code != tc.wantHTTP {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantHTTP, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if strings.Contains(rec.Body.String(), marker) || strings.Contains(rec.Body.String(), validAPIKey) {
				t.Fatalf("response leaked internal detail: %s", rec.Body.String())
			}
			body := decodeBody(t, rec)
			if body["code"] != string(tc.wantCode) || body["request_id"] != "req-err-map" {
				t.Fatalf("envelope = %v, want code %s request_id req-err-map", body, tc.wantCode)
			}
			if body["retryable"] != tc.retryable {
				t.Fatalf("retryable = %v, want %v", body["retryable"], tc.retryable)
			}
			if fake.calls != 1 {
				t.Fatalf("exchanger calls = %d, want 1", fake.calls)
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestTokenHandler_RecordsProtocolRejectionAuditForCredentialAndJSONFailures(t *testing.T) {
	const marker = "MARKER_PROTOCOL_REJECTION_123"
	cases := []struct {
		name       string
		target     string
		body       string
		headers    map[string][]string
		wantCode   apperror.Code
		wantDetail string
	}{
		{
			name:       "missing api key",
			target:     "/v1/auth/token",
			body:       validBody,
			headers:    map[string][]string{"Content-Type": {"application/json"}},
			wantCode:   apperror.CodeUnauthorized,
			wantDetail: validAPIKey,
		},
		{
			name:       "query credential",
			target:     "/v1/auth/token?api_key=" + validAPIKey,
			body:       validBody,
			headers:    defaultHeaders(),
			wantCode:   apperror.CodeUnauthorized,
			wantDetail: validAPIKey,
		},
		{
			name:       "malformed json",
			target:     "/v1/auth/token",
			body:       "{\"provider\":\"" + marker + "\"",
			headers:    defaultHeaders(),
			wantCode:   apperror.CodeInvalidRequest,
			wantDetail: marker,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &stubExchanger{result: issuedResult()}
			engine := newTokenRouter(fake)
			rec := doRequest(engine, http.MethodPost, tc.target, tc.body, tc.headers)
			if rec.Code < 400 {
				t.Fatalf("status = %d, want rejection", rec.Code)
			}
			if fake.calls != 0 {
				t.Fatalf("exchanger called %d times, want 0", fake.calls)
			}
			if len(fake.rejections) != 1 {
				t.Fatalf("recorded rejections = %d, want 1", len(fake.rejections))
			}
			if got := identityhandler.ErrorFor(fake.rejections[0]).Code; got != tc.wantCode {
				t.Fatalf("recorded rejection code = %q, want %q (err=%v)", got, tc.wantCode, fake.rejections[0])
			}
			if strings.Contains(rec.Body.String(), tc.wantDetail) {
				t.Fatalf("response leaked rejected input %q: %s", tc.wantDetail, rec.Body.String())
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestTokenHandler_SuccessDoesNotEmitProtocolRejectionAudit(t *testing.T) {
	fake := &stubExchanger{result: issuedResult()}
	engine := newTokenRouter(fake)
	rec := doRequest(engine, http.MethodPost, "/v1/auth/token", validBody, defaultHeaders("X-Request-Id", "req-no-reject"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(fake.rejections) != 0 {
		t.Fatalf("protocol rejection recorded on success: %d", len(fake.rejections))
	}
	if fake.calls != 1 {
		t.Fatalf("exchanger calls = %d, want 1", fake.calls)
	}
}

// Req: 运行时、迁移与生产安全基线
// Type: negative
func TestTokenHandler_RejectsUnsupportedMethod(t *testing.T) {
	fake := &stubExchanger{result: issuedResult()}
	engine := newTokenRouter(fake)
	rec := doRequest(engine, http.MethodGet, "/v1/auth/token", "", defaultHeaders("X-Request-Id", "req-method"))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["code"] != "METHOD_NOT_ALLOWED" {
		t.Fatalf("code = %v, want METHOD_NOT_ALLOWED", body["code"])
	}
	if fake.calls != 0 {
		t.Fatalf("exchanger called %d times for GET", fake.calls)
	}
}
