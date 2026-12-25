package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("LOG_LEVEL", "verbose")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:TEST_SECRET_MARKER_42@127.0.0.1:5432/cairn_gateway?sslmode=disable")

	var stderr bytes.Buffer
	code := Run(nil, &bytes.Buffer{}, &stderr)

	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "LOG_LEVEL") {
		t.Fatalf("stderr missing failing key: %s", stderr.String())
	}
	if strings.Contains(stderr.String(), "TEST_SECRET_MARKER_42") || strings.Contains(stderr.String(), "postgres://") {
		t.Fatalf("stderr leaked secret: %s", stderr.String())
	}
}

type readyProbeFunc func(ctx context.Context) error

func (f readyProbeFunc) Check(ctx context.Context) error { return f(ctx) }

func testGatewayConfig() config.Config {
	return config.Config{
		AppEnv:      "test",
		ServiceName: "gateway",
		Version:     "0.1.0",
		LogLevel:    "debug",
		HTTP: config.HTTPConfig{
			Addr:              "127.0.0.1:0",
			ReadHeaderTimeout: 2 * time.Second,
			ReadTimeout:       4 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       8 * time.Second,
			RequestTimeout:    4 * time.Second,
			MaxBodyBytes:      1 << 20,
			RateLimitRPS:      1000,
			RateLimitBurst:    1000,
		},
		Auth: config.AuthConfig{
			SigningKey:   "gateway-main-test-signing-key-32-bytes!!",
			SigningKeyID: "test-1",
			TokenTTL:     15 * time.Minute,
		},
		ReadinessTimeout: 2 * time.Second,
		ShutdownTimeout:  3 * time.Second,
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestBuildServerOptions_MountsTokenExchangeAndProtectedAuth(t *testing.T) {
	cfg := testGatewayConfig()
	opts, err := BuildServerOptions(cfg, nil)
	if err != nil {
		t.Fatalf("BuildServerOptions() error = %v", err)
	}
	if opts.TokenExchanger == nil {
		t.Fatal("BuildServerOptions() TokenExchanger is nil")
	}
	if opts.ProtectedAuth == nil {
		t.Fatal("BuildServerOptions() ProtectedAuth is nil")
	}

	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	srv, err := NewServerWithOptions(cfg, logger, readyProbeFunc(func(context.Context) error { return nil }), nil, opts)
	if err != nil {
		t.Fatalf("NewServerWithOptions() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/token", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST /v1/auth/token without key status = %d, want 401; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"code":"UNAUTHORIZED"`) {
		t.Fatalf("token route error body = %s, want UNAUTHORIZED envelope", rec.Body.String())
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: negative
func TestBuildServerOptions_RejectsInvalidAuthConfigurationWithoutLeakingSecrets(t *testing.T) {
	cfg := testGatewayConfig()
	cfg.Auth.SigningKey = "short-TEST_SECRET_MARKER"
	_, err := BuildServerOptions(cfg, nil)
	if err == nil {
		t.Fatal("BuildServerOptions() error = nil, want invalid auth configuration error")
	}
	if !strings.Contains(err.Error(), "signing key") {
		t.Fatalf("BuildServerOptions() error = %v, want signing key validation failure", err)
	}
	if strings.Contains(err.Error(), "TEST_SECRET_MARKER") {
		t.Fatalf("BuildServerOptions() error leaked secret: %v", err)
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: positive
func TestBuildServerOptions_MountsIMRoutesBehindProtectedAuth(t *testing.T) {
	cfg := testGatewayConfig()
	opts, err := BuildServerOptions(cfg, nil)
	if err != nil {
		t.Fatalf("BuildServerOptions() error = %v", err)
	}
	if len(opts.ProtectedRoutes) != 1 {
		t.Fatalf("BuildServerOptions() protected routes = %d, want 1 IM route registrar", len(opts.ProtectedRoutes))
	}

	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	srv, err := NewServerWithOptions(cfg, logger, readyProbeFunc(func(context.Context) error { return nil }), nil, opts)
	if err != nil {
		t.Fatalf("NewServerWithOptions() error = %v", err)
	}

	conversationID := "44444444-4444-4444-8444-444444444444"
	routes := []struct {
		name   string
		method string
		path   string
	}{
		{name: "create conversation", method: http.MethodPost, path: "/v1/im/conversations"},
		{name: "direct conversation", method: http.MethodPost, path: "/v1/im/conversations/direct"},
		{name: "list conversations", method: http.MethodGet, path: "/v1/im/conversations"},
		{name: "conversation detail", method: http.MethodGet, path: "/v1/im/conversations/" + conversationID},
		{name: "send message", method: http.MethodPost, path: "/v1/im/conversations/" + conversationID + "/messages"},
		{name: "message history", method: http.MethodGet, path: "/v1/im/conversations/" + conversationID + "/messages"},
		{name: "get capability policy", method: http.MethodGet, path: "/v1/im/capability-policy"},
		{name: "update capability policy", method: http.MethodPut, path: "/v1/im/capability-policy"},
	}
	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, nil)
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s without credentials status = %d, want 401; body=%s", route.method, route.path, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"code":"UNAUTHORIZED"`) {
				t.Fatalf("%s %s error body = %s, want UNAUTHORIZED envelope", route.method, route.path, rec.Body.String())
			}
		})
	}
}

// Req: 策略管理授权与租户隔离; IM 运行时、迁移与生产安全基线
// Type: negative
func TestBuildServerOptions_CapabilityPolicyRequiresIMAdminBehindProtectedAuth(t *testing.T) {
	cfg := testGatewayConfig()
	opts, err := BuildServerOptions(cfg, nil)
	if err != nil {
		t.Fatalf("BuildServerOptions() error = %v", err)
	}
	opts.ProtectedAuth = func(c *gin.Context) {
		c.Request = c.Request.WithContext(requestcontext.WithIdentity(c.Request.Context(), requestcontext.Identity{
			AppID:         "11111111-1111-4111-8111-111111111111",
			PrincipalID:   "22222222-2222-4222-8222-222222222222",
			PrincipalType: "HUMAN",
			Scopes:        []string{"im"},
			ParticipantID: "33333333-3333-4333-8333-333333333333",
		}))
		c.Next()
	}

	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	srv, err := NewServerWithOptions(cfg, logger, readyProbeFunc(func(context.Context) error { return nil }), nil, opts)
	if err != nil {
		t.Fatalf("NewServerWithOptions() error = %v", err)
	}

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		req := httptest.NewRequest(method, "/v1/im/capability-policy", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s /v1/im/capability-policy with im-only scope status = %d, want 403; body=%s", method, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"code":"FORBIDDEN"`) {
			t.Fatalf("%s capability policy error body = %s, want FORBIDDEN envelope", method, rec.Body.String())
		}
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: negative
func TestBuildServerOptions_IMRoutesReachWiredServiceWithoutLeakingCause(t *testing.T) {
	cfg := testGatewayConfig()
	opts, err := BuildServerOptions(cfg, nil)
	if err != nil {
		t.Fatalf("BuildServerOptions() error = %v", err)
	}
	opts.ProtectedAuth = func(c *gin.Context) {
		c.Request = c.Request.WithContext(requestcontext.WithIdentity(c.Request.Context(), requestcontext.Identity{
			AppID:         "11111111-1111-4111-8111-111111111111",
			PrincipalID:   "22222222-2222-4222-8222-222222222222",
			PrincipalType: "HUMAN",
			Scopes:        []string{"im"},
			ParticipantID: "33333333-3333-4333-8333-333333333333",
		}))
		c.Next()
	}

	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	srv, err := NewServerWithOptions(cfg, logger, readyProbeFunc(func(context.Context) error { return nil }), nil, opts)
	if err != nil {
		t.Fatalf("NewServerWithOptions() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/im/conversations", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /v1/im/conversations status = %d, want 503; body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"code":"SERVICE_UNAVAILABLE"`) {
		t.Fatalf("body = %s, want SERVICE_UNAVAILABLE envelope", body)
	}
	for _, marker := range []string{"list conversations", "database", "gorm", "postgres"} {
		if strings.Contains(strings.ToLower(body), marker) {
			t.Fatalf("response leaked internal persistence detail %q: %s", marker, body)
		}
	}
}
