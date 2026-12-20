package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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
	var buf = newTestLogBuffer(t)
	handler := ReadinessGate(buf.logger, fakeReadinessChecker{err: errors.New("database unavailable")}, time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("downstream handler must not be called when not ready")
	}))
	handler = RequestID(handler)

	req := httptest.NewRequest(http.MethodPost, "/v1/sessions", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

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
	if envelope["request_id"] == "" {
		t.Fatalf("missing request_id: %v", envelope)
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
			gate := ReadinessGate(logs.logger, fakeReadinessChecker{err: tt.checkerErr}, time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			}))
			rec := httptest.NewRecorder()
			gate.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if !called || rec.Code != http.StatusOK {
				t.Fatalf("called=%v status=%d, want downstream call with 200", called, rec.Code)
			}
		})
	}
}
