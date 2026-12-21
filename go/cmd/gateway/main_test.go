package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MrBigPorter/cairn/go/internal/gateway"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("LOG_LEVEL", "verbose")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:TEST_SECRET_MARKER_42@127.0.0.1:5432/cairn_gateway?sslmode=disable")

	var stderr bytes.Buffer
	code := run(nil, &stderr)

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
	opts, err := buildServerOptions(cfg, nil)
	if err != nil {
		t.Fatalf("buildServerOptions() error = %v", err)
	}
	if opts.TokenExchanger == nil {
		t.Fatal("buildServerOptions() TokenExchanger is nil")
	}
	if opts.ProtectedAuth == nil {
		t.Fatal("buildServerOptions() ProtectedAuth is nil")
	}

	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	srv, err := gateway.NewServerWithOptions(cfg, logger, readyProbeFunc(func(context.Context) error { return nil }), nil, opts)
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
	_, err := buildServerOptions(cfg, nil)
	if err == nil {
		t.Fatal("buildServerOptions() error = nil, want invalid auth configuration error")
	}
	if !strings.Contains(err.Error(), "signing key") {
		t.Fatalf("buildServerOptions() error = %v, want signing key validation failure", err)
	}
	if strings.Contains(err.Error(), "TEST_SECRET_MARKER") {
		t.Fatalf("buildServerOptions() error leaked secret: %v", err)
	}
}
