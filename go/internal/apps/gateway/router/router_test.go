package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/apps/gateway/router"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

type probeFunc func(context.Context) error

func (f probeFunc) Check(ctx context.Context) error { return f(ctx) }

func testConfig() config.Config {
	return config.Config{
		AppEnv:      "test",
		ServiceName: "gateway",
		Version:     "0.1.0",
		LogLevel:    "debug",
		HTTP: config.HTTPConfig{
			Addr:              "127.0.0.1:0",
			ReadHeaderTimeout: time.Second,
			ReadTimeout:       2 * time.Second,
			WriteTimeout:      2 * time.Second,
			IdleTimeout:       2 * time.Second,
			RequestTimeout:    time.Second,
			MaxBodyBytes:      1 << 20,
			RateLimitRPS:      1000,
			RateLimitBurst:    1000,
		},
		ReadinessTimeout: 500 * time.Millisecond,
		ShutdownTimeout:  time.Second,
	}
}

func newTestLogger(t *testing.T) (*gin.Engine, *bytes.Buffer, *middleware.RateLimiter) {
	t.Helper()
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	limiter, err := middleware.NewRateLimiter(1000, 1000)
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}
	t.Cleanup(limiter.Close)
	engine, err := router.New(router.Options{
		Config:      testConfig(),
		Logger:      logger,
		Probe:       probeFunc(func(context.Context) error { return nil }),
		RateLimiter: limiter,
	})
	if err != nil {
		t.Fatalf("router.New() error = %v", err)
	}
	return engine, &buf, limiter
}

func TestNew_ValidatesOptions(t *testing.T) {
	limiter, err := middleware.NewRateLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}
	defer limiter.Close()

	if _, err := router.New(router.Options{Config: testConfig()}); err == nil {
		t.Fatal("router.New() error = nil, want missing rate limiter validation")
	}
	if _, err := router.New(router.Options{
		Config:      testConfig(),
		RateLimiter: limiter,
		ProtectedRoutes: []func(*gin.RouterGroup){
			func(*gin.RouterGroup) {},
		},
	}); err == nil {
		t.Fatal("router.New() error = nil, want missing auth validation")
	}
}

func TestRouter_FixedMiddlewareOrder(t *testing.T) {
	t.Run("CORS preflight runs before rate limit", func(t *testing.T) {
		cfg := testConfig()
		cfg.HTTP.CORSAllowedOrigins = []string{"https://app.example.com"}
		limiter, err := middleware.NewRateLimiter(0.001, 1)
		if err != nil {
			t.Fatalf("NewRateLimiter() error = %v", err)
		}
		defer limiter.Close()
		engine, err := router.New(router.Options{
			Config:      cfg,
			Logger:      newDiscardLogger(t),
			Probe:       probeFunc(func(context.Context) error { return nil }),
			RateLimiter: limiter,
		})
		if err != nil {
			t.Fatalf("router.New() error = %v", err)
		}
		first := httptest.NewRecorder()
		engine.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/health", nil))
		if first.Code != http.StatusOK {
			t.Fatalf("first GET /health status = %d, want 200", first.Code)
		}
		limited := httptest.NewRecorder()
		engine.ServeHTTP(limited, httptest.NewRequest(http.MethodGet, "/health", nil))
		if limited.Code != http.StatusTooManyRequests {
			t.Fatalf("second GET /health status = %d, want 429", limited.Code)
		}
		preflight := httptest.NewRequest(http.MethodOptions, "/v1/auth/token", nil)
		preflight.Header.Set("Origin", "https://app.example.com")
		preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, preflight)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("preflight status = %d, want 204", rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
			t.Fatalf("Access-Control-Allow-Origin = %q", rec.Header().Get("Access-Control-Allow-Origin"))
		}
	})

	t.Run("timeout runs before handler and produces unified 504", func(t *testing.T) {
		cfg := testConfig()
		cfg.HTTP.RequestTimeout = 20 * time.Millisecond
		limiter, err := middleware.NewRateLimiter(1000, 1000)
		if err != nil {
			t.Fatalf("NewRateLimiter() error = %v", err)
		}
		defer limiter.Close()
		engine, err := router.New(router.Options{
			Config:      cfg,
			Logger:      newDiscardLogger(t),
			Probe:       probeFunc(func(context.Context) error { return nil }),
			RateLimiter: limiter,
		})
		if err != nil {
			t.Fatalf("router.New() error = %v", err)
		}
		engine.GET("/slow", func(c *gin.Context) {
			<-c.Request.Context().Done()
		})
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/slow", nil))
		if rec.Code != http.StatusGatewayTimeout {
			t.Fatalf("status = %d, want 504", rec.Code)
		}
		var envelope map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if envelope["code"] != "UPSTREAM_TIMEOUT" {
			t.Fatalf("code = %v, want UPSTREAM_TIMEOUT", envelope["code"])
		}
	})

	t.Run("body limit runs before handler and maps to 413", func(t *testing.T) {
		cfg := testConfig()
		cfg.HTTP.MaxBodyBytes = 16
		limiter, err := middleware.NewRateLimiter(1000, 1000)
		if err != nil {
			t.Fatalf("NewRateLimiter() error = %v", err)
		}
		defer limiter.Close()
		engine, err := router.New(router.Options{
			Config:      cfg,
			Logger:      newDiscardLogger(t),
			Probe:       probeFunc(func(context.Context) error { return nil }),
			RateLimiter: limiter,
		})
		if err != nil {
			t.Fatalf("router.New() error = %v", err)
		}
		engine.POST("/echo", func(c *gin.Context) {
			type payload struct {
				Name string `json:"name"`
			}
			if _, err := httpx.BindJSON[payload](c); err != nil {
				httpx.WriteError(c, err)
				return
			}
			c.Status(http.StatusOK)
		})
		req := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(`{"name":"012345678901234567890123"}`))
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("readiness gate runs before auth", func(t *testing.T) {
		limiter, err := middleware.NewRateLimiter(1000, 1000)
		if err != nil {
			t.Fatalf("NewRateLimiter() error = %v", err)
		}
		defer limiter.Close()
		authCalls := 0
		engine, err := router.New(router.Options{
			Config:      testConfig(),
			Logger:      newDiscardLogger(t),
			Probe:       probeFunc(func(context.Context) error { return errors.New("database down") }),
			RateLimiter: limiter,
			ProtectedAuth: func(c *gin.Context) {
				authCalls++
				c.Next()
			},
			ProtectedRoutes: []func(*gin.RouterGroup){
				func(group *gin.RouterGroup) {
					group.GET("/v1/protected", func(c *gin.Context) { c.Status(http.StatusOK) })
				},
			},
		})
		if err != nil {
			t.Fatalf("router.New() error = %v", err)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/protected", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
		if authCalls != 0 {
			t.Fatalf("authCalls = %d, want 0", authCalls)
		}
	})
}

func TestRouter_RequestIDLoggingAndPanicRecovery(t *testing.T) {
	engine, logs, _ := newTestLogger(t)
	engine.GET("/panic", func(*gin.Context) { panic("boom") })
	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	req.Header.Set("X-Request-Id", "req-router-panic")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if rec.Header().Get("X-Request-Id") != "req-router-panic" {
		t.Fatalf("X-Request-Id = %q", rec.Header().Get("X-Request-Id"))
	}
	if !strings.Contains(logs.String(), `"msg":"panic_recovered"`) ||
		!strings.Contains(logs.String(), `"req_id":"req-router-panic"`) {
		t.Fatalf("missing panic log with req_id: %s", logs.String())
	}
}

func newDiscardLogger(t *testing.T) *slog.Logger {
	t.Helper()
	logger, err := logging.New(logging.Options{Level: "error", Format: "json", Service: "gateway", Output: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	return logger
}
