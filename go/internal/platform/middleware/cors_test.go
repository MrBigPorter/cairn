package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCORS_AllowedOriginSetsHeadersWithoutCredentials(t *testing.T) {
	called := false
	engine := newTestEngine(CORS([]string{"https://app.example.com"}))
	engine.GET("/ok", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if !called || rec.Code != http.StatusOK {
		t.Fatalf("called=%v status=%d, want downstream 200", called, rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Expose-Headers"); !strings.Contains(got, "X-Request-Id") || !strings.Contains(got, "Retry-After") {
		t.Fatalf("Access-Control-Expose-Headers = %q, want X-Request-Id and Retry-After", got)
	}
	if got := rec.Header().Values("Access-Control-Allow-Credentials"); len(got) != 0 {
		t.Fatalf("Access-Control-Allow-Credentials must be unset, got %v", got)
	}
	if !strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Origin") {
		t.Fatalf("Vary = %v, want Origin", rec.Header().Values("Vary"))
	}
}

func TestCORS_DisallowedOriginGetsNoAllowHeader(t *testing.T) {
	engine := newTestEngine(CORS([]string{"https://app.example.com"}))
	engine.GET("/ok", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 from downstream", rec.Code)
	}
}

func TestCORS_PreflightShortCircuitsBeforeDownstream(t *testing.T) {
	called := false
	engine := newTestEngine(CORS([]string{"https://app.example.com"}))
	engine.Any("/v1/sessions", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodOptions, "/v1/sessions", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if called {
		t.Fatal("downstream handler must not run for allowed preflight")
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q", got)
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatalf("Access-Control-Allow-Methods = %q", rec.Header().Get("Access-Control-Allow-Methods"))
	}
	allowHeaders := rec.Header().Get("Access-Control-Allow-Headers")
	for _, want := range []string{"Authorization", "Content-Type", "Idempotency-Key", "X-API-Key", "X-Request-Id"} {
		if !strings.Contains(allowHeaders, want) {
			t.Fatalf("Access-Control-Allow-Headers = %q, missing %q", allowHeaders, want)
		}
	}
	if got := rec.Header().Values("Access-Control-Allow-Credentials"); len(got) != 0 {
		t.Fatalf("Access-Control-Allow-Credentials must be unset, got %v", got)
	}
}

func TestCORS_EmptyAllowlistDisablesCORSHeaders(t *testing.T) {
	engine := newTestEngine(CORS(nil))
	engine.GET("/ok", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
	}
	if len(rec.Header().Values("Vary")) != 0 {
		t.Fatalf("Vary = %v, want empty", rec.Header().Values("Vary"))
	}
}
