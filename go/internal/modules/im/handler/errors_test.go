package handler_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: negative
func TestHandler_ErrorForMapsDomainAndPlatformErrors(t *testing.T) {
	existing := apperror.New(apperror.CodeUnauthorized).WithDetails(map[string]any{"fields": []string{"token"}})
	domainWithCause := imdomain.NewDomainError(imdomain.ErrorCodeConflict, errors.New("secret cause"))
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   apperror.Code
	}{
		{name: "nil maps to internal", err: nil, wantStatus: http.StatusInternalServerError, wantCode: apperror.CodeInternalError},
		{name: "existing apperror preserved", err: fmt.Errorf("wrap: %w", existing), wantStatus: http.StatusUnauthorized, wantCode: apperror.CodeUnauthorized},
		{name: "domain invalid request", err: imdomain.ErrInvalidRequest, wantStatus: http.StatusBadRequest, wantCode: apperror.CodeInvalidRequest},
		{name: "domain forbidden", err: imdomain.ErrForbidden, wantStatus: http.StatusForbidden, wantCode: apperror.CodeForbidden},
		{name: "domain not found", err: imdomain.ErrNotFound, wantStatus: http.StatusNotFound, wantCode: apperror.CodeNotFound},
		{name: "domain conflict wrapped", err: fmt.Errorf("op: %w", domainWithCause), wantStatus: http.StatusConflict, wantCode: apperror.CodeConflict},
		{name: "domain unavailable", err: imdomain.ErrServiceUnavailable, wantStatus: http.StatusServiceUnavailable, wantCode: apperror.CodeServiceUnavailable},
		{name: "domain cancelled", err: imdomain.ErrCancelled, wantStatus: 499, wantCode: apperror.CodeCancelled},
		{name: "domain timeout", err: imdomain.ErrUpstreamTimeout, wantStatus: http.StatusGatewayTimeout, wantCode: apperror.CodeUpstreamTimeout},
		{name: "domain internal", err: imdomain.ErrInternal, wantStatus: http.StatusInternalServerError, wantCode: apperror.CodeInternalError},
		{name: "context cancelled", err: context.Canceled, wantStatus: 499, wantCode: apperror.CodeCancelled},
		{name: "context deadline", err: context.DeadlineExceeded, wantStatus: http.StatusGatewayTimeout, wantCode: apperror.CodeUpstreamTimeout},
		{name: "unknown error", err: errors.New("secret sql failure"), wantStatus: http.StatusInternalServerError, wantCode: apperror.CodeInternalError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := imhandler.ErrorFor(tc.err)
			if got == nil {
				t.Fatal("ErrorFor() = nil")
			}
			if got.HTTPStatus() != tc.wantStatus || got.Code != tc.wantCode {
				t.Fatalf("ErrorFor() = %s/%d, want %s/%d", got.Code, got.HTTPStatus(), tc.wantCode, tc.wantStatus)
			}
		})
	}
	got := imhandler.ErrorFor(fmt.Errorf("wrap: %w", existing))
	if got != existing {
		t.Fatalf("ErrorFor() did not preserve existing apperror pointer")
	}
}
