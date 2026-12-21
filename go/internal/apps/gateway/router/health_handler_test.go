package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/apps/gateway/router"

	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

type healthProbeFunc func(ctx context.Context) error

func (f healthProbeFunc) Check(ctx context.Context) error { return f(ctx) }

type testGateway struct {
	handler http.Handler
	logs    *bytes.Buffer
}

func newTestGateway(t *testing.T, probe middleware.ReadinessChecker, readinessTimeout time.Duration, secrets ...string) testGateway {
	t.Helper()
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  &buf,
		Secrets: secrets,
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	if readinessTimeout <= 0 {
		readinessTimeout = time.Second
	}
	engine := httpx.NewEngine()
	engine.Use(
		middleware.Recovery(logger),
		middleware.RequestID,
		middleware.AccessLog(logger),
		middleware.ReadinessGate(logger, probe, readinessTimeout),
	)
	router.NewHealthHandler("gateway", "0.1.0", probe, readinessTimeout).Register(engine)
	engine.Any("/v1/business", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	return testGateway{handler: engine, logs: &buf}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestHealth_ReturnsLivenessWithoutDependencies(t *testing.T) {
	probeCalled := false
	gw := newTestGateway(t, healthProbeFunc(func(context.Context) error {
		probeCalled = true
		return errors.New("database down")
	}), time.Second)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-Request-Id", "req-health-1")
	rec := httptest.NewRecorder()
	gw.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if probeCalled {
		t.Fatal("/health must not check dependencies")
	}
	if rec.Header().Get("X-Request-Id") != "req-health-1" {
		t.Fatalf("response request id = %q", rec.Header().Get("X-Request-Id"))
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["status"] != "ok" || body["service"] != "gateway" || body["version"] != "0.1.0" {
		t.Fatalf("unexpected health body: %v", body)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestReady_ReturnsReadyWhenProbePasses(t *testing.T) {
	gw := newTestGateway(t, healthProbeFunc(func(context.Context) error { return nil }), time.Second)

	rec := httptest.NewRecorder()
	gw.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["status"] != "ready" || body["service"] != "gateway" || body["version"] != "0.1.0" {
		t.Fatalf("unexpected ready body: %v", body)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestReady_ConcurrentRequestsShareNoMutableState(t *testing.T) {
	logger, err := logging.New(logging.Options{
		Level:   "info",
		Format:  "json",
		Service: "gateway",
		Output:  io.Discard,
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := httpx.NewEngine()
	engine.Use(
		middleware.Recovery(logger),
		middleware.RequestID,
		middleware.AccessLog(logger),
		middleware.ReadinessGate(logger, healthProbeFunc(func(context.Context) error { return nil }), time.Second),
	)
	router.NewHealthHandler("gateway", "0.1.0", healthProbeFunc(func(context.Context) error { return nil }), time.Second).Register(engine)
	chain := http.Handler(engine)

	const workers = 50
	var wg sync.WaitGroup
	errs := make(chan string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			chain.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
			if rec.Code != http.StatusOK {
				errs <- rec.Body.String()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for body := range errs {
		t.Fatalf("concurrent /ready returned non-200: %s", body)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestReady_RedactsProbeFailure(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_READY_42"
	dsn := "postgres://cairn_runtime:" + marker + "@db.internal:5432/cairn_gateway?sslmode=require"
	gw := newTestGateway(t, healthProbeFunc(func(context.Context) error {
		return errors.New("database unavailable: " + dsn)
	}), time.Second, marker, dsn)

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	req.Header.Set("X-Request-Id", "req-ready-1")
	rec := httptest.NewRecorder()
	gw.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	bodyRaw := rec.Body.String()
	for _, forbidden := range []string{marker, dsn, "postgres://", "stack"} {
		if strings.Contains(bodyRaw, forbidden) {
			t.Fatalf("ready response leaked %q: %s", forbidden, bodyRaw)
		}
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["code"] != "SERVICE_UNAVAILABLE" || body["request_id"] != "req-ready-1" || body["retryable"] != true {
		t.Fatalf("unexpected envelope: %v", body)
	}
	details, ok := body["details"].(map[string]any)
	if !ok || details["status"] != "not_ready" {
		t.Fatalf("details = %v", body["details"])
	}
	logs := gw.logs.String()
	for _, forbidden := range []string{marker, dsn} {
		if strings.Contains(logs, forbidden) {
			t.Fatalf("logs leaked %q: %s", forbidden, logs)
		}
	}
	if !strings.Contains(logs, "readiness_check_failed") {
		t.Fatalf("missing sanitized readiness log: %s", logs)
	}
	line := logLineContaining(t, logs, "readiness_check_failed")
	if got := strings.Count(line, `"req_id"`); got != 1 {
		t.Fatalf("readiness log req_id count = %d, want 1: %s", got, line)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestReady_BoundsSlowProbe(t *testing.T) {
	gw := newTestGateway(t, healthProbeFunc(func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}), 25*time.Millisecond)

	start := time.Now()
	rec := httptest.NewRecorder()
	gw.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	elapsed := time.Since(start)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if elapsed > time.Second {
		t.Fatalf("slow probe not bounded: elapsed = %v", elapsed)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestBusinessRequest_Returns503WhenNotReadyWithoutSideEffects(t *testing.T) {
	gw := newTestGateway(t, healthProbeFunc(func(context.Context) error {
		return errors.New("schema dirty")
	}), time.Second)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/business", nil)
	req.Header.Set("X-Request-Id", "req-biz-1")
	gw.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["code"] != "SERVICE_UNAVAILABLE" || body["request_id"] != "req-biz-1" {
		t.Fatalf("unexpected envelope: %v", body)
	}
	if strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatal("business handler executed while not ready")
	}
	line := logLineContaining(t, gw.logs.String(), "readiness_gate_rejected")
	if got := strings.Count(line, `"req_id"`); got != 1 {
		t.Fatalf("gate log req_id count = %d, want 1: %s", got, line)
	}
}

func logLineContaining(t *testing.T, logs, substring string) string {
	t.Helper()
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, substring) {
			return line
		}
	}
	t.Fatalf("log line containing %q not found in: %s", substring, logs)
	return ""
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestHealth_RejectsUnsupportedMethodAndUnknownPath(t *testing.T) {
	gw := newTestGateway(t, healthProbeFunc(func(context.Context) error { return nil }), time.Second)

	tests := []struct {
		method     string
		path       string
		wantStatus int
		wantCode   string
	}{
		{method: http.MethodPost, path: "/health", wantStatus: http.StatusMethodNotAllowed, wantCode: "METHOD_NOT_ALLOWED"},
		{method: http.MethodPost, path: "/ready", wantStatus: http.StatusMethodNotAllowed, wantCode: "METHOD_NOT_ALLOWED"},
		{method: http.MethodGet, path: "/not-found", wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		gw.handler.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
		if rec.Code != tt.wantStatus {
			t.Errorf("%s %s status = %d, want %d", tt.method, tt.path, rec.Code, tt.wantStatus)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if body["code"] != tt.wantCode && !strings.Contains(rec.Body.String(), tt.wantCode) {
			t.Errorf("%s %s code = %v, want %s", tt.method, tt.path, body["code"], tt.wantCode)
		}
		if tt.wantStatus == http.StatusMethodNotAllowed && rec.Header().Get("Allow") != "GET" {
			t.Errorf("%s %s Allow = %q, want GET", tt.method, tt.path, rec.Header().Get("Allow"))
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestEngine_RejectsTrailingSlashWithoutRedirect(t *testing.T) {
	gw := newTestGateway(t, healthProbeFunc(func(context.Context) error { return nil }), time.Second)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "health trailing slash", method: http.MethodGet, path: "/health/"},
		{name: "ready trailing slash", method: http.MethodGet, path: "/ready/"},
		{name: "double slash", method: http.MethodGet, path: "//health"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			gw.handler.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s status = %d, want 404 (no redirect)", tt.method, tt.path, rec.Code)
			}
			if loc := rec.Header().Get("Location"); loc != "" {
				t.Fatalf("%s %s Location = %q, want none", tt.method, tt.path, loc)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			if body["code"] != "NOT_FOUND" {
				t.Fatalf("code = %v, want NOT_FOUND", body["code"])
			}
		})
	}
}
