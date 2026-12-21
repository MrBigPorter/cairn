package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

func newTestEngine(mws ...gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(mws...)
	return engine
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestAccessLog_RecordsRequestContextAndStatus(t *testing.T) {
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := newTestEngine(Recovery(logger), RequestID, AccessLog(logger))
	engine.GET("/health", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-Request-Id", "req-log-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	entry := lastLogEntry(t, buf.Bytes())
	if entry["req_id"] != "req-log-1" {
		t.Errorf("req_id = %v, want req-log-1", entry["req_id"])
	}
	if entry["method"] != http.MethodGet || entry["path"] != "/health" {
		t.Errorf("method/path = %v/%v", entry["method"], entry["path"])
	}
	if entry["status"] != float64(http.StatusNoContent) {
		t.Errorf("status = %v, want 204", entry["status"])
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Errorf("missing duration_ms: %v", entry)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestRecovery_PanicReturnsSanitizedInternalError(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_PANIC_42"
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  &buf,
		Secrets: []string{marker},
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := newTestEngine(Recovery(logger), RequestID, AccessLog(logger))
	engine.GET("/panic", func(*gin.Context) {
		panic("boom " + marker)
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	req.Header.Set("X-Request-Id", "req-panic-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if rec.Header().Get("X-Request-Id") != "req-panic-1" {
		t.Fatalf("response request id = %q", rec.Header().Get("X-Request-Id"))
	}
	body := rec.Body.String()
	if strings.Contains(body, marker) || strings.Contains(body, "goroutine") || strings.Contains(body, "stack") {
		t.Fatalf("panic response leaked internals: %s", body)
	}
	var envelope map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("response is not JSON: %v", err)
	}
	if envelope["code"] != "INTERNAL_ERROR" || envelope["request_id"] != "req-panic-1" {
		t.Fatalf("unexpected error envelope: %v", envelope)
	}
	logs := buf.String()
	if strings.Contains(logs, marker) || strings.Contains(logs, "goroutine") {
		t.Fatalf("panic log leaked internals: %s", logs)
	}
	entry := lastLogEntry(t, buf.Bytes())
	if entry["req_id"] != "req-panic-1" || entry["status"] != float64(http.StatusInternalServerError) {
		t.Fatalf("panic log entry = %v", entry)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestRecovery_DoesNotWriteSecondResponseAfterHeadersSent(t *testing.T) {
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := newTestEngine(Recovery(logger), RequestID, AccessLog(logger))
	engine.GET("/partial", func(c *gin.Context) {
		c.Status(http.StatusAccepted)
		_, _ = c.Writer.Write([]byte(`{"partial":true}`))
		panic("late failure")
	})

	req := httptest.NewRequest(http.MethodGet, "/partial", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 from started response", rec.Code)
	}
	if rec.Body.String() != `{"partial":true}` {
		t.Fatalf("body was appended after panic: %q", rec.Body.String())
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestAccessLogAndRecovery_NeverLogHeadersBodyOrQueryCredentials(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_CREDENTIAL_MW_91"
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  &buf,
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := newTestEngine(Recovery(logger), RequestID, AccessLog(logger))
	engine.POST("/v1/auth/token", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	engine.GET("/panic", func(*gin.Context) {
		panic("internal failure " + marker)
	})

	for _, target := range []string{
		"/v1/auth/token?api_key=" + marker + "&access_token=" + marker,
		"/panic?token=" + marker,
	} {
		method := http.MethodPost
		if strings.HasSuffix(target, "/panic") || strings.Contains(target, "/panic?") {
			method = http.MethodGet
		}
		req := httptest.NewRequest(method, target, strings.NewReader(`{"subject":"`+marker+`"}`))
		req.Header.Set("Authorization", "Bearer "+marker)
		req.Header.Set("X-API-Key", "cairn_ak_"+marker+"_"+marker)
		req.Header.Set("X-Request-Id", "req-mw-marker")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		logs := buf.String()
		if strings.Contains(logs, marker) {
			t.Fatalf("logs for %s leaked credential marker: %s", target, logs)
		}
		if strings.Contains(rec.Body.String(), marker) || strings.Contains(rec.Header().Get("X-Request-Id"), marker) {
			t.Fatalf("response for %s leaked credential marker: headers=%v body=%s", target, rec.Header(), rec.Body.String())
		}
		entry := lastLogEntry(t, buf.Bytes())
		if entry["path"] == "/v1/auth/token" || entry["path"] == "/panic" || entry["path"] == "/health" {
			if _, ok := entry["query"]; ok {
				t.Fatalf("access log recorded query field: %v", entry)
			}
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestRecovery_SetsPanicMarkerAndSafeLogFields(t *testing.T) {
	logs := newTestLogBuffer(t)
	var marked bool
	engine := newTestEngine(func(c *gin.Context) {
		c.Next()
		_, marked = c.Get(panicMarkerKey)
	}, Recovery(logs.logger), RequestID)
	engine.GET("/panic-marker", func(*gin.Context) {
		panic("marker panic")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic-marker", nil)
	req.Header.Set("X-Request-Id", "req-panic-marker")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !marked {
		t.Fatal("panic marker was not set on gin context")
	}
	entry := lastLogEntry(t, logs.buf.Bytes())
	if entry["error_code"] != "INTERNAL_ERROR" || entry["error_type"] != "panic" {
		t.Fatalf("panic log lacks safe error fields: %v", entry)
	}
}

func lastLogEntry(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 0 || lines[len(lines)-1] == "" {
		t.Fatalf("no log lines: %q", string(raw))
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
		t.Fatalf("invalid log JSON %q: %v", lines[len(lines)-1], err)
	}
	return entry
}
