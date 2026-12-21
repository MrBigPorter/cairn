package middleware

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type countingReadCloser struct {
	reader io.Reader
	reads  int
}

func (c *countingReadCloser) Read(p []byte) (int, error) {
	c.reads++
	return c.reader.Read(p)
}

func (c *countingReadCloser) Close() error { return nil }

func TestBodyLimit_ReplacesBodyWithoutReadingItEarly(t *testing.T) {
	body := &countingReadCloser{reader: strings.NewReader("0123456789")}
	engine := newTestEngine(BodyLimit(4))
	engine.POST("/body", func(c *gin.Context) {
		if body.reads != 0 {
			t.Errorf("request body was read before handler: reads = %d", body.reads)
		}
		_, err := io.ReadAll(c.Request.Body)
		if err == nil {
			t.Error("reading oversized body succeeded, want MaxBytesError")
			return
		}
		var maxErr *http.MaxBytesError
		if !errors.As(err, &maxErr) {
			t.Errorf("read error = %v, want MaxBytesError", err)
		}
		c.Status(http.StatusRequestEntityTooLarge)
	})

	req := httptest.NewRequest(http.MethodPost, "/body", nil)
	req.Body = body
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want handler-mapped 413", rec.Code)
	}
}

func TestBodyLimit_AllowsBodyAtExactLimit(t *testing.T) {
	engine := newTestEngine(BodyLimit(4))
	engine.POST("/body", func(c *gin.Context) {
		payload, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Errorf("read exact-limit body: %v", err)
			return
		}
		if string(payload) != "1234" {
			t.Errorf("payload = %q, want 1234", payload)
		}
		c.Status(http.StatusNoContent)
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/body", strings.NewReader("1234")))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
}
