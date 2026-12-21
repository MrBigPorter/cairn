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

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

func TestTimeout_DeadlineExceededReturnsUnified504AndPropagatesContext(t *testing.T) {
	logs := newTestLogBuffer(t)
	engine := newTestEngine(RequestID, Timeout(logs.logger, 20*time.Millisecond))

	var observedErr error
	engine.GET("/slow", func(c *gin.Context) {
		if _, ok := c.Request.Context().Deadline(); !ok {
			t.Error("handler context has no deadline")
		}
		<-c.Request.Context().Done()
		observedErr = c.Request.Context().Err()
	})

	req := httptest.NewRequest(http.MethodGet, "/slow", nil)
	req.Header.Set("X-Request-Id", "req-timeout-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", rec.Code)
	}
	if !isContextError(observedErr, context.DeadlineExceeded) {
		t.Fatalf("handler context error = %v, want DeadlineExceeded", observedErr)
	}
	var envelope map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if envelope["code"] != string(apperror.CodeUpstreamTimeout) ||
		envelope["request_id"] != "req-timeout-1" ||
		envelope["retryable"] != true {
		t.Fatalf("unexpected timeout envelope: %v", envelope)
	}
	if strings.Contains(rec.Body.String(), "context deadline exceeded") {
		t.Fatalf("response leaked internal cause: %s", rec.Body.String())
	}
	entry := lastLogEntry(t, logs.buf.Bytes())
	if entry["req_id"] != "req-timeout-1" ||
		entry["error_code"] != string(apperror.CodeUpstreamTimeout) ||
		entry["status"] != float64(http.StatusGatewayTimeout) ||
		entry["method"] != http.MethodGet ||
		entry["path"] != "/slow" ||
		entry["error_type"] != "deadline_exceeded" {
		t.Fatalf("unexpected timeout log entry: %v", entry)
	}
	if strings.Contains(logs.buf.String(), "context deadline exceeded") {
		t.Fatalf("timeout log leaked raw cause: %s", logs.buf.String())
	}
}

func TestTimeout_ClientCancellationDoesNotWriteResponse(t *testing.T) {
	logs := newTestLogBuffer(t)
	engine := newTestEngine(RequestID, Timeout(logs.logger, time.Second))

	var observedErr error
	engine.GET("/cancelled", func(c *gin.Context) {
		observedErr = c.Request.Context().Err()
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/cancelled", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if !isContextError(observedErr, context.Canceled) {
		t.Fatalf("handler context error = %v, want Canceled", observedErr)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("response body = %q, want empty", rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "" {
		t.Fatalf("Content-Type = %q, want unset", rec.Header().Get("Content-Type"))
	}
}

func TestTimeout_DoesNotWriteSecondResponseAfterHeadersSent(t *testing.T) {
	logs := newTestLogBuffer(t)
	engine := newTestEngine(Timeout(logs.logger, 20*time.Millisecond))
	engine.GET("/partial", func(c *gin.Context) {
		c.Status(http.StatusAccepted)
		_, _ = c.Writer.Write([]byte(`{"partial":true}`))
		<-c.Request.Context().Done()
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/partial", nil))

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 from started response", rec.Code)
	}
	if rec.Body.String() != `{"partial":true}` {
		t.Fatalf("body = %q, want original partial body only", rec.Body.String())
	}
}

func isContextError(err, target error) bool {
	return errors.Is(err, target)
}
