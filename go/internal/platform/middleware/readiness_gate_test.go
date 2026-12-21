package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type fakeReadinessChecker struct {
	err error
}

func (f fakeReadinessChecker) Check(context.Context) error {
	return f.err
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestReadinessGate_RejectsBusinessRequestsWhenNotReady(t *testing.T) {
	buf := newTestLogBuffer(t)
	engine := newTestEngine(RequestID, ReadinessGate(buf.logger, fakeReadinessChecker{err: errors.New("database unavailable")}, time.Second))
	engine.POST("/v1/sessions", func(*gin.Context) {
		t.Fatal("downstream handler must not be called when not ready")
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/sessions", nil)
	req.Header.Set("X-Request-Id", "req-not-ready-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var envelope map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if envelope["code"] != "SERVICE_UNAVAILABLE" || envelope["retryable"] != true {
		t.Fatalf("unexpected envelope: %v", envelope)
	}
	if envelope["request_id"] != "req-not-ready-1" {
		t.Fatalf("request_id = %v, want req-not-ready-1", envelope["request_id"])
	}
	if strings.Contains(buf.buf.String(), "database unavailable") {
		t.Fatalf("readiness log leaked raw cause: %s", buf.buf.String())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestReadinessGate_AllowsProbesAndBusinessRequestsWhenReady(t *testing.T) {
	tests := []struct {
		name       string
		checkerErr error
		path       string
	}{
		{name: "health always allowed", checkerErr: errors.New("not ready"), path: "/health"},
		{name: "ready allowed to report failure", checkerErr: errors.New("not ready"), path: "/ready"},
		{name: "business allowed when ready", path: "/v1/sessions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := newTestLogBuffer(t)
			called := false
			engine := newTestEngine(ReadinessGate(logs.logger, fakeReadinessChecker{err: tt.checkerErr}, time.Second))
			engine.GET(tt.path, func(c *gin.Context) {
				called = true
				c.Status(http.StatusOK)
			})
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if !called || rec.Code != http.StatusOK {
				t.Fatalf("called=%v status=%d, want downstream call with 200", called, rec.Code)
			}
		})
	}
}
