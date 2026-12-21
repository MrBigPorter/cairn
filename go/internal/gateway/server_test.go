package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

type probeFunc func(ctx context.Context) error

func (f probeFunc) Check(ctx context.Context) error { return f(ctx) }

func testConfig() config.Config {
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
		ReadinessTimeout: 2 * time.Second,
		ShutdownTimeout:  3 * time.Second,
	}
}

func testLogger(t *testing.T) *slog.Logger {
	t.Helper()
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	return logger
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestNewServer_ConfiguresHTTPServerTimeouts(t *testing.T) {
	cfg := testConfig()
	srv := NewServer(cfg, testLogger(t), probeFunc(func(context.Context) error { return nil }), nil)

	if srv.httpServer.ReadHeaderTimeout != cfg.HTTP.ReadHeaderTimeout ||
		srv.httpServer.ReadTimeout != cfg.HTTP.ReadTimeout ||
		srv.httpServer.WriteTimeout != cfg.HTTP.WriteTimeout ||
		srv.httpServer.IdleTimeout != cfg.HTTP.IdleTimeout {
		t.Fatalf("http.Server timeouts = header:%v read:%v write:%v idle:%v",
			srv.httpServer.ReadHeaderTimeout, srv.httpServer.ReadTimeout,
			srv.httpServer.WriteTimeout, srv.httpServer.IdleTimeout)
	}
	if srv.httpServer.Handler == nil {
		t.Fatal("http.Server.Handler is nil")
	}
	if srv.Handler() == nil {
		t.Fatal("Server.Handler() is nil")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestServer_GracefulShutdownDrainsInflightRequest(t *testing.T) {
	probeStarted := make(chan struct{})
	release := make(chan struct{})
	probe := probeFunc(func(context.Context) error {
		close(probeStarted)
		<-release
		return nil
	})
	cfg := testConfig()
	cfg.HTTP.ReadTimeout = 5 * time.Second
	cfg.HTTP.WriteTimeout = 5 * time.Second
	cfg.ReadinessTimeout = 5 * time.Second
	cfg.ShutdownTimeout = 3 * time.Second

	var resourcesClosed atomic.Bool
	srv := NewServer(cfg, testLogger(t), probe, func() { resourcesClosed.Store(true) })

	shutdownStarted := make(chan struct{})
	srv.httpServer.RegisterOnShutdown(func() { close(shutdownStarted) })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ctx, listener) }()

	client := &http.Client{Timeout: 5 * time.Second}
	respCh := make(chan *http.Response, 1)
	reqErrCh := make(chan error, 1)
	go func() {
		resp, err := client.Get("http://" + listener.Addr().String() + "/ready")
		if err != nil {
			reqErrCh <- err
			return
		}
		respCh <- resp
	}()

	select {
	case <-probeStarted:
	case err := <-reqErrCh:
		t.Fatalf("request failed before reaching handler: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for in-flight request")
	}

	cancel()
	select {
	case <-shutdownStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("Shutdown did not start after context cancellation")
	}

	select {
	case resp := <-respCh:
		_ = resp.Body.Close()
		t.Fatal("in-flight response completed before handler release; shutdown did not drain")
	default:
	}
	if resourcesClosed.Load() {
		t.Fatal("resources closed before in-flight request drained")
	}

	close(release)
	var resp *http.Response
	select {
	case resp = <-respCh:
	case err := <-reqErrCh:
		t.Fatalf("in-flight request failed during graceful shutdown: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight request did not complete")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	select {
	case err := <-serveErr:
		if err != nil {
			t.Fatalf("Serve() error = %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after shutdown")
	}
	if !resourcesClosed.Load() {
		t.Fatal("resources were not closed after shutdown")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestServer_ShutdownTimeoutCancelsInflightRequests(t *testing.T) {
	probeStarted := make(chan struct{})
	probeCanceled := make(chan struct{})
	probe := probeFunc(func(ctx context.Context) error {
		close(probeStarted)
		<-ctx.Done()
		close(probeCanceled)
		return ctx.Err()
	})
	cfg := testConfig()
	cfg.HTTP.ReadTimeout = 5 * time.Second
	cfg.HTTP.WriteTimeout = 5 * time.Second
	cfg.ReadinessTimeout = 5 * time.Second
	cfg.ShutdownTimeout = 50 * time.Millisecond

	var resourcesClosed atomic.Bool
	srv := NewServer(cfg, testLogger(t), probe, func() { resourcesClosed.Store(true) })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ctx, listener) }()

	client := &http.Client{Timeout: 5 * time.Second}
	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := client.Get("http://" + listener.Addr().String() + "/ready")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	select {
	case <-probeStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for in-flight request")
	}
	cancel()

	select {
	case err := <-serveErr:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Serve() error = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after shutdown timeout")
	}
	if !resourcesClosed.Load() {
		t.Fatal("resources were not closed after shutdown timeout")
	}
	select {
	case <-probeCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight handler context was not canceled on forced close")
	}
	select {
	case <-reqDone:
	case <-time.After(3 * time.Second):
		t.Fatal("client request did not finish after forced close")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestListenAndServe_ClosesResourcesOnListenError(t *testing.T) {
	cfg := testConfig()
	cfg.HTTP.Addr = "invalid-address-without-port"
	var resourcesClosed atomic.Bool
	srv := NewServer(cfg, testLogger(t), probeFunc(func(context.Context) error { return nil }), func() {
		resourcesClosed.Store(true)
	})
	if err := srv.ListenAndServe(context.Background()); err == nil {
		t.Fatal("ListenAndServe() succeeded with invalid address")
	}
	if !resourcesClosed.Load() {
		t.Fatal("resources were not closed after listen failure")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestNewServer_WiresMiddlewareInFixedOrder(t *testing.T) {
	t.Run("request id, access log, and panic recovery through production chain", func(t *testing.T) {
		var buf bytes.Buffer
		logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
		if err != nil {
			t.Fatalf("logging.New() error = %v", err)
		}
		srv := NewServer(testConfig(), logger, probeFunc(func(context.Context) error { return nil }), nil)
		engine, ok := srv.Handler().(*gin.Engine)
		if !ok {
			t.Fatalf("Server.Handler() type = %T, want *gin.Engine", srv.Handler())
		}
		engine.GET("/v1/ok", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		engine.GET("/v1/panic", func(*gin.Context) {
			panic("handler failure")
		})

		okReq := httptest.NewRequest(http.MethodGet, "/v1/ok", nil)
		okReq.Header.Set("X-Request-Id", "req-wire-ok")
		okRec := httptest.NewRecorder()
		engine.ServeHTTP(okRec, okReq)
		if okRec.Code != http.StatusOK {
			t.Fatalf("GET /v1/ok status = %d, want 200", okRec.Code)
		}
		if okRec.Header().Get("X-Request-Id") != "req-wire-ok" {
			t.Fatalf("GET /v1/ok X-Request-Id = %q", okRec.Header().Get("X-Request-Id"))
		}
		if line := findLogLine(buf.String(), `"msg":"request_completed"`, `"req_id":"req-wire-ok"`); line == "" {
			t.Fatalf("missing request_completed log for req-wire-ok: %s", buf.String())
		}

		panicReq := httptest.NewRequest(http.MethodGet, "/v1/panic", nil)
		panicReq.Header.Set("X-Request-Id", "req-wire-panic")
		panicRec := httptest.NewRecorder()
		engine.ServeHTTP(panicRec, panicReq)
		if panicRec.Code != http.StatusInternalServerError {
			t.Fatalf("GET /v1/panic status = %d, want 500", panicRec.Code)
		}
		if panicRec.Header().Get("X-Request-Id") != "req-wire-panic" {
			t.Fatalf("panic X-Request-Id = %q", panicRec.Header().Get("X-Request-Id"))
		}
		var envelope map[string]any
		if err := json.Unmarshal(panicRec.Body.Bytes(), &envelope); err != nil {
			t.Fatalf("panic response is not JSON: %v", err)
		}
		if envelope["code"] != "INTERNAL_ERROR" || envelope["request_id"] != "req-wire-panic" {
			t.Fatalf("panic envelope = %v", envelope)
		}
		if line := findLogLine(buf.String(), `"msg":"panic_recovered"`, `"req_id":"req-wire-panic"`); line == "" {
			t.Fatalf("missing panic_recovered log for req-wire-panic: %s", buf.String())
		}
		if line := findLogLine(buf.String(), `"msg":"request_completed"`, `"req_id":"req-wire-panic"`); line != "" {
			t.Fatalf("panic request must not log request_completed: %s", line)
		}
	})

	t.Run("readiness gate blocks business routes but not probes", func(t *testing.T) {
		var buf bytes.Buffer
		logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
		if err != nil {
			t.Fatalf("logging.New() error = %v", err)
		}
		srv := NewServer(testConfig(), logger, probeFunc(func(context.Context) error { return errors.New("database down") }), nil)
		engine, ok := srv.Handler().(*gin.Engine)
		if !ok {
			t.Fatalf("Server.Handler() type = %T, want *gin.Engine", srv.Handler())
		}
		called := false
		engine.GET("/v1/blocked", func(c *gin.Context) {
			called = true
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/v1/blocked", nil)
		req.Header.Set("X-Request-Id", "req-wire-blocked")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET /v1/blocked status = %d, want 503", rec.Code)
		}
		if called {
			t.Fatal("business handler ran while not ready")
		}
		if rec.Header().Get("X-Request-Id") != "req-wire-blocked" {
			t.Fatalf("blocked X-Request-Id = %q", rec.Header().Get("X-Request-Id"))
		}
		var envelope map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
			t.Fatalf("blocked response is not JSON: %v", err)
		}
		if envelope["code"] != "SERVICE_UNAVAILABLE" || envelope["request_id"] != "req-wire-blocked" {
			t.Fatalf("blocked envelope = %v", envelope)
		}

		healthRec := httptest.NewRecorder()
		engine.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if healthRec.Code != http.StatusOK {
			t.Fatalf("GET /health status = %d, want 200 while not ready", healthRec.Code)
		}
	})
}

func findLogLine(logs string, substrings ...string) string {
	for _, line := range strings.Split(logs, "\n") {
		matched := true
		for _, sub := range substrings {
			if !strings.Contains(line, sub) {
				matched = false
				break
			}
		}
		if matched {
			return line
		}
	}
	return ""
}
