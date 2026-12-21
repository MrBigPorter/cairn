package apperror

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestSpec_MatchesContracts(t *testing.T) {
	spec, ok := Spec(CodeNotFound)
	if !ok {
		t.Fatal("Spec(NOT_FOUND) not found")
	}
	if spec.HTTPStatus != http.StatusNotFound || spec.Retryable || spec.Message != "资源不存在" {
		t.Fatalf("unexpected spec: %+v", spec)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestFromError_MapsKnownErrors(t *testing.T) {
	if got := FromError(context.Canceled).Code; got != CodeCancelled {
		t.Errorf("context.Canceled code = %q, want %q", got, CodeCancelled)
	}
	if got := FromError(context.DeadlineExceeded).Code; got != CodeUpstreamTimeout {
		t.Errorf("context.DeadlineExceeded code = %q, want %q", got, CodeUpstreamTimeout)
	}
	wrapped := Wrap(CodeNotFound, errors.New("internal detail"))
	if got := FromError(wrapped).Code; got != CodeNotFound {
		t.Errorf("wrapped code = %q, want %q", got, CodeNotFound)
	}
	if got := FromError(errors.New("boom")).Code; got != CodeInternalError {
		t.Errorf("unknown error code = %q, want %q", got, CodeInternalError)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestWriteHTTP_UnifiedErrorEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteHTTP(rec, "req-123", New(CodeServiceUnavailable))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["code"] != string(CodeServiceUnavailable) {
		t.Errorf("code = %v", body["code"])
	}
	if body["request_id"] != "req-123" {
		t.Errorf("request_id = %v", body["request_id"])
	}
	if body["retryable"] != true {
		t.Errorf("retryable = %v, want true", body["retryable"])
	}
	if _, ok := body["details"]; ok {
		t.Errorf("details should be omitted when absent")
	}
	if _, ok := body["stack"]; ok {
		t.Errorf("response must not include stack")
	}
	for _, key := range []string{"code", "message", "request_id", "retryable"} {
		if _, ok := body[key]; !ok {
			t.Errorf("missing required envelope field %q", key)
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestWriteHTTP_IncludesDetailsWhenSet(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteHTTP(rec, "req-456", New(CodeServiceUnavailable).WithDetails(map[string]any{"status": "not_ready"}))

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	details, ok := body["details"].(map[string]any)
	if !ok || details["status"] != "not_ready" {
		t.Fatalf("details = %#v", body["details"])
	}
}

type guardedErrorWriter struct {
	header       http.Header
	status       int
	body         []byte
	written      bool
	writeHeaders int
}

func newGuardedErrorWriter() *guardedErrorWriter {
	return &guardedErrorWriter{header: make(http.Header)}
}

func (w *guardedErrorWriter) Header() http.Header { return w.header }

func (w *guardedErrorWriter) WriteHeader(status int) {
	w.writeHeaders++
	if w.written {
		return
	}
	w.status = status
	w.written = true
}

func (w *guardedErrorWriter) Write(p []byte) (int, error) {
	if !w.written {
		w.WriteHeader(http.StatusOK)
	}
	w.body = append(w.body, p...)
	return len(p), nil
}

func (w *guardedErrorWriter) Written() bool { return w.written }

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestWriteHTTP_DoesNotWriteSecondEnvelope(t *testing.T) {
	w := newGuardedErrorWriter()
	WriteHTTP(w, "req-1", New(CodeNotFound))
	WriteHTTP(w, "req-2", New(CodeInternalError))

	if w.status != http.StatusNotFound {
		t.Fatalf("status = %d, want first 404", w.status)
	}
	if w.writeHeaders != 1 {
		t.Fatalf("WriteHeader calls = %d, want 1", w.writeHeaders)
	}
	var body map[string]any
	if err := json.Unmarshal(w.body, &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["code"] != string(CodeNotFound) || body["request_id"] != "req-1" {
		t.Fatalf("second write replaced envelope: %v", body)
	}
}
