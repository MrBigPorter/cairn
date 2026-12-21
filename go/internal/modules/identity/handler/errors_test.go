package handler_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

// Req: 平台访问令牌换发
// Type: negative
func TestErrorFor_MapsIdentityErrorsToContractCodes(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantCode  apperror.Code
		retryable bool
	}{
		{name: "invalid input", err: identitydomain.ErrInvalidIdentityInput, wantCode: apperror.CodeInvalidRequest},
		{name: "wrapped invalid input", err: fmt.Errorf("%w: detail", identitydomain.ErrInvalidIdentityInput), wantCode: apperror.CodeInvalidRequest},
		{name: "invalid credential", err: identitydomain.ErrInvalidCredential, wantCode: apperror.CodeUnauthorized},
		{name: "wrapped invalid credential", err: fmt.Errorf("%w: bad signature", identitydomain.ErrInvalidCredential), wantCode: apperror.CodeUnauthorized},
		{name: "credential disabled", err: identitydomain.ErrCredentialDisabled, wantCode: apperror.CodeUnauthorized},
		{name: "forbidden", err: identitydomain.ErrForbidden, wantCode: apperror.CodeForbidden},
		{name: "scope not allowed", err: identitydomain.ErrScopeNotAllowed, wantCode: apperror.CodeForbidden},
		{name: "source not allowed", err: identitydomain.ErrIdentitySourceNotAllowed, wantCode: apperror.CodeForbidden},
		{name: "not found", err: identitydomain.ErrNotFound, wantCode: apperror.CodeNotFound},
		{name: "persistence unavailable", err: identitydomain.ErrPersistenceUnavailable, wantCode: apperror.CodeServiceUnavailable, retryable: true},
		{name: "wrapped persistence unavailable", err: fmt.Errorf("%w: commit", identitydomain.ErrPersistenceUnavailable), wantCode: apperror.CodeServiceUnavailable, retryable: true},
		{name: "unknown error", err: errors.New("unexpected sensitive detail"), wantCode: apperror.CodeInternalError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appErr := identityhandler.ErrorFor(tc.err)
			if appErr.Code != tc.wantCode {
				t.Fatalf("Code = %q, want %q", appErr.Code, tc.wantCode)
			}
			spec, ok := apperror.Spec(appErr.Code)
			if !ok || spec.Retryable != tc.retryable {
				t.Fatalf("retryable = %v, want %v", spec.Retryable, tc.retryable)
			}
		})
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestErrorFor_PreservesExistingAppError(t *testing.T) {
	original := apperror.New(apperror.CodeInvalidRequest).WithDetails(map[string]any{"fields": []string{"Scopes"}})
	got := identityhandler.ErrorFor(fmt.Errorf("wrapped: %w", original))
	if got != original {
		t.Fatalf("identityhandler.ErrorFor() did not preserve existing app error")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestWriteError_LogsSafeFieldsForInternalErrors(t *testing.T) {
	const marker = "TEST_SECRET_MARKER_CAUSE_42"
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(middleware.RequestID, middleware.AccessLog(logger))
	engine.GET("/fail", func(c *gin.Context) {
		identityhandler.WriteError(c, errors.New("boom "+marker))
	})

	req := httptest.NewRequest(http.MethodGet, "/fail", nil)
	req.Header.Set("X-Request-Id", "req-internal-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	var envelope map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if envelope["code"] != "INTERNAL_ERROR" || envelope["request_id"] != "req-internal-1" {
		t.Fatalf("unexpected envelope: %v", envelope)
	}
	logs := buf.String()
	if strings.Contains(logs, marker) {
		t.Fatalf("log leaked raw cause: %s", logs)
	}
	var entry map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		var candidate map[string]any
		if err := json.Unmarshal([]byte(line), &candidate); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}
		if candidate["msg"] == "request_failed" {
			entry = candidate
		}
	}
	if entry == nil {
		t.Fatalf("missing request_failed log: %s", logs)
	}
	if entry["req_id"] != "req-internal-1" ||
		entry["error_code"] != "INTERNAL_ERROR" ||
		entry["status"] != float64(http.StatusInternalServerError) ||
		entry["method"] != http.MethodGet ||
		entry["path"] != "/fail" ||
		entry["error_type"] != "internal" {
		t.Fatalf("unsafe or incomplete request_failed fields: %v", entry)
	}
}
