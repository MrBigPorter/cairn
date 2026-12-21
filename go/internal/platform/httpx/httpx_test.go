package httpx_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

const maxBindBodyBytes int64 = 1 << 20

type bindPayload struct {
	Name  string `json:"name" binding:"required,max=10"`
	Count int    `json:"count" binding:"required,min=1"`
}

func newTestEngine() *gin.Engine {
	engine := httpx.NewEngine()
	engine.Use(middleware.RequestID, middleware.BodyLimit(maxBindBodyBytes))
	engine.POST("/bind", func(c *gin.Context) {
		payload, err := httpx.BindJSON[bindPayload](c)
		if err != nil {
			httpx.WriteError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"name": payload.Name, "count": payload.Count})
	})
	engine.GET("/health", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	return engine
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestConfigure_SetsReleaseMode(t *testing.T) {
	httpx.Configure()
	if got := gin.Mode(); got != gin.ReleaseMode {
		t.Fatalf("gin.Mode() = %q, want release", got)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestBindJSON_AcceptsValidPayload(t *testing.T) {
	engine := newTestEngine()
	req := httptest.NewRequest(http.MethodPost, "/bind", strings.NewReader(`{"name":"alice","count":2}`))
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["name"] != "alice" || body["count"] != float64(2) {
		t.Fatalf("unexpected body: %v", body)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestBindJSON_RejectsUnknownAndMalformedPayloads(t *testing.T) {
	const secretMarker = "TEST_SECRET_MARKER_BIND_42"
	tests := []struct {
		name       string
		body       string
		wantFields []string
	}{
		{name: "unknown field", body: `{"name":"alice","count":2,"extra":"` + secretMarker + `"}`},
		{name: "malformed json", body: `{"name":`},
		{name: "empty body", body: ``},
		{name: "validation errors", body: `{"name":"` + secretMarker + `","count":0}`, wantFields: []string{"Count", "Name"}},
		{name: "too long name", body: `{"name":"abcdefghijk","count":1}`, wantFields: []string{"Name"}},
		{name: "trailing second value", body: `{"name":"alice","count":2} {"name":"bob","count":3}`},
		{name: "trailing garbage", body: `{"name":"alice","count":2} garbage`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := newTestEngine()
			req := httptest.NewRequest(http.MethodPost, "/bind", strings.NewReader(tt.body))
			req.Header.Set("X-Request-Id", "req-bind-1")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			raw := rec.Body.String()
			for _, forbidden := range []string{secretMarker, "validator", "json:", "cannot unmarshal", "Key:"} {
				if strings.Contains(raw, forbidden) {
					t.Fatalf("response leaked %q: %s", forbidden, raw)
				}
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			if body["code"] != "INVALID_REQUEST" || body["request_id"] != "req-bind-1" {
				t.Fatalf("unexpected envelope: %v", body)
			}
			if len(tt.wantFields) > 0 {
				details, ok := body["details"].(map[string]any)
				if !ok {
					t.Fatalf("missing details: %v", body)
				}
				rawFields, ok := details["fields"].([]any)
				if !ok || len(rawFields) != len(tt.wantFields) {
					t.Fatalf("details.fields = %v, want %v", details["fields"], tt.wantFields)
				}
				for i, want := range tt.wantFields {
					if rawFields[i] != want {
						t.Fatalf("details.fields = %v, want %v", rawFields, tt.wantFields)
					}
				}
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestEngine_MethodNotAllowedSetsAllowAndUnifiedEnvelope(t *testing.T) {
	engine := newTestEngine()
	req := httptest.NewRequest(http.MethodPost, "/health", nil)
	req.Header.Set("X-Request-Id", "req-405-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET" {
		t.Fatalf("Allow = %q, want GET", got)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["code"] != "METHOD_NOT_ALLOWED" || body["request_id"] != "req-405-1" {
		t.Fatalf("unexpected envelope: %v", body)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestEngine_NoRouteReturnsUnifiedEnvelope(t *testing.T) {
	engine := newTestEngine()
	req := httptest.NewRequest(http.MethodGet, "/missing", nil)
	req.Header.Set("X-Request-Id", "req-404-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["code"] != "NOT_FOUND" || body["request_id"] != "req-404-1" {
		t.Fatalf("unexpected envelope: %v", body)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestBindJSON_RejectsOversizedPayloadWithPayloadTooLarge(t *testing.T) {
	engine := newTestEngine()
	body := `{"name":"` + strings.Repeat("a", int(maxBindBodyBytes)) + `","count":1}`
	req := httptest.NewRequest(http.MethodPost, "/bind", strings.NewReader(body))
	req.Header.Set("X-Request-Id", "req-bind-413")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), strings.Repeat("a", 64)) {
		t.Fatal("413 response leaked request body content")
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if payload["code"] != "PAYLOAD_TOO_LARGE" || payload["request_id"] != "req-bind-413" {
		t.Fatalf("unexpected envelope: %v", payload)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestWriteError_LogsSafeFieldsForInternalErrors(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_HTTPX_42"
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := httpx.NewEngine()
	engine.Use(middleware.RequestID, middleware.AccessLog(logger))
	engine.GET("/fail", func(c *gin.Context) {
		httpx.WriteError(c, errors.New("boom "+marker))
	})

	req := httptest.NewRequest(http.MethodGet, "/fail", nil)
	req.Header.Set("X-Request-Id", "req-httpx-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(buf.String(), marker) {
		t.Fatalf("log leaked raw cause: %s", buf.String())
	}
	var entry map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var candidate map[string]any
		if err := json.Unmarshal([]byte(line), &candidate); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}
		if candidate["msg"] == "request_failed" {
			entry = candidate
		}
	}
	if entry == nil || entry["req_id"] != "req-httpx-1" || entry["error_code"] != "INTERNAL_ERROR" ||
		entry["error_type"] != "internal" || entry["path"] != "/fail" {
		t.Fatalf("unsafe or incomplete request_failed fields: %v; logs=%s", entry, buf.String())
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestWriteMappedError_PreservesRawErrorClassification(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_MAPPED_42"
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := httpx.NewEngine()
	engine.Use(middleware.RequestID, middleware.AccessLog(logger))
	engine.GET("/fail", func(c *gin.Context) {
		raw := errors.New("raw cause " + marker)
		httpx.WriteMappedError(c, raw, apperror.New(apperror.CodeServiceUnavailable))
	})

	req := httptest.NewRequest(http.MethodGet, "/fail", nil)
	req.Header.Set("X-Request-Id", "req-httpx-mapped")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if strings.Contains(buf.String(), marker) || strings.Contains(rec.Body.String(), marker) {
		t.Fatalf("mapped error leaked raw cause: log=%s body=%s", buf.String(), rec.Body.String())
	}
	var entry map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var candidate map[string]any
		if err := json.Unmarshal([]byte(line), &candidate); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}
		if candidate["msg"] == "request_failed" {
			entry = candidate
		}
	}
	if entry == nil || entry["error_code"] != "SERVICE_UNAVAILABLE" ||
		entry["error_type"] != "internal" || entry["req_id"] != "req-httpx-mapped" {
		t.Fatalf("mapped error log fields = %v; logs=%s", entry, buf.String())
	}
}
