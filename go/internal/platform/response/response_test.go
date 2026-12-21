package response

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

type guardResponseWriter struct {
	header       http.Header
	status       int
	body         bytes.Buffer
	written      bool
	writeHeaders int
	writeCalls   int
}

func newGuardResponseWriter() *guardResponseWriter {
	return &guardResponseWriter{header: make(http.Header)}
}

func (w *guardResponseWriter) Header() http.Header { return w.header }

func (w *guardResponseWriter) WriteHeader(status int) {
	w.writeHeaders++
	if w.written {
		return
	}
	w.status = status
	w.written = true
}

func (w *guardResponseWriter) Write(p []byte) (int, error) {
	w.writeCalls++
	if w.written && w.status == 0 {
		return 0, nil
	}
	if !w.written {
		w.WriteHeader(http.StatusOK)
	}
	return w.body.Write(p)
}

func (w *guardResponseWriter) Written() bool { return w.written }

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestWriteJSON_WritesStatusHeaderAndBody(t *testing.T) {
	w := newGuardResponseWriter()
	WriteJSON(w, http.StatusCreated, map[string]any{"ok": true})

	if w.status != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.status)
	}
	if got := w.header.Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	var body map[string]any
	if err := json.Unmarshal(w.body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON body: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("body = %v", body)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestWriteJSON_DoesNotWriteTwice(t *testing.T) {
	w := newGuardResponseWriter()
	WriteJSON(w, http.StatusOK, map[string]any{"first": true})
	WriteJSON(w, http.StatusInternalServerError, map[string]any{"second": true})

	if w.status != http.StatusOK {
		t.Fatalf("status = %d, want first 200", w.status)
	}
	if got := w.body.String(); got != `{"first":true}` {
		t.Fatalf("body = %q, want first payload only", got)
	}
	if w.writeHeaders != 1 || w.writeCalls != 1 {
		t.Fatalf("write calls = header:%d body:%d, want 1 each", w.writeHeaders, w.writeCalls)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestWriteNoContent_Writes204WithoutBody(t *testing.T) {
	w := newGuardResponseWriter()
	WriteNoContent(w)
	if w.status != http.StatusNoContent || w.body.Len() != 0 {
		t.Fatalf("status=%d body=%q, want 204 empty", w.status, w.body.String())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestWriteNoContent_DoesNotOverwriteStartedResponse(t *testing.T) {
	w := newGuardResponseWriter()
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	WriteNoContent(w)
	if w.status != http.StatusOK || w.body.String() != `{"ok":true}` {
		t.Fatalf("status=%d body=%q, want first response preserved", w.status, w.body.String())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestOKWrites200JSON(t *testing.T) {
	w := newGuardResponseWriter()
	OK(w, map[string]string{"status": "ok"})

	if w.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.status)
	}
	if got := w.header.Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := w.body.String(); got != `{"status":"ok"}` {
		t.Fatalf("body = %q", got)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestCreatedWrites201JSON(t *testing.T) {
	w := newGuardResponseWriter()
	Created(w, map[string]string{"id": "c1"})

	if w.status != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.status)
	}
	if got := w.body.String(); got != `{"id":"c1"}` {
		t.Fatalf("body = %q", got)
	}
}
