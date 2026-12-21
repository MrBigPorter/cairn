package middleware

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/gin-gonic/gin"
)

var requestIDTestPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestRequestID_PreservesValidClientID(t *testing.T) {
	var gotID string
	engine := newTestEngine(RequestID)
	engine.GET("/health", func(c *gin.Context) {
		gotID = RequestIDFromContext(c.Request.Context())
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-Request-Id", "client.req-123")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if gotID != "client.req-123" {
		t.Fatalf("context request id = %q, want client.req-123", gotID)
	}
	if rec.Header().Get("X-Request-Id") != "client.req-123" {
		t.Fatalf("response header = %q", rec.Header().Get("X-Request-Id"))
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestRequestID_ReplacesMissingOrInvalidClientID(t *testing.T) {
	tests := []struct {
		name   string
		header string
	}{
		{name: "missing"},
		{name: "too long", header: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		{name: "bad characters", header: "req id with spaces"},
		{name: "header injection", header: "req\r\nX-Evil: 1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotID string
			engine := newTestEngine(RequestID)
			engine.GET("/health", func(c *gin.Context) {
				gotID = RequestIDFromContext(c.Request.Context())
				c.Status(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			if tt.header != "" {
				req.Header.Set("X-Request-Id", tt.header)
			}
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)

			if len(gotID) != 16 || !requestIDTestPattern.MatchString(gotID) {
				t.Fatalf("generated request id = %q, want 16 safe chars", gotID)
			}
			if rec.Header().Get("X-Request-Id") != gotID {
				t.Fatalf("response header = %q, want %q", rec.Header().Get("X-Request-Id"), gotID)
			}
		})
	}
}
