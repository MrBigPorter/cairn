package im

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

// Req: 消息请求幂等
// Type: positive
func TestErrorCode_Valid(t *testing.T) {
	cases := []struct {
		name string
		code ErrorCode
		want bool
	}{
		{name: "invalid request", code: ErrorCodeInvalidRequest, want: true},
		{name: "forbidden", code: ErrorCodeForbidden, want: true},
		{name: "not found", code: ErrorCodeNotFound, want: true},
		{name: "conflict", code: ErrorCodeConflict, want: true},
		{name: "service unavailable", code: ErrorCodeServiceUnavailable, want: true},
		{name: "cancelled", code: ErrorCodeCancelled, want: true},
		{name: "upstream timeout", code: ErrorCodeUpstreamTimeout, want: true},
		{name: "internal", code: ErrorCodeInternal, want: true},
		{name: "lowercase", code: "not_found", want: false},
		{name: "unknown", code: "TEAPOT", want: false},
		{name: "empty", code: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.code.Valid(); got != tc.want {
				t.Fatalf("%q.Valid() = %v, want %v", tc.code, got, tc.want)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: adversarial
func TestDomainError_SentinelsWrappingAndRedaction(t *testing.T) {
	cases := []struct {
		name     string
		code     ErrorCode
		sentinel *DomainError
	}{
		{name: "invalid request", code: ErrorCodeInvalidRequest, sentinel: ErrInvalidRequest},
		{name: "forbidden", code: ErrorCodeForbidden, sentinel: ErrForbidden},
		{name: "not found", code: ErrorCodeNotFound, sentinel: ErrNotFound},
		{name: "conflict", code: ErrorCodeConflict, sentinel: ErrConflict},
		{name: "service unavailable", code: ErrorCodeServiceUnavailable, sentinel: ErrServiceUnavailable},
		{name: "cancelled", code: ErrorCodeCancelled, sentinel: ErrCancelled},
		{name: "upstream timeout", code: ErrorCodeUpstreamTimeout, sentinel: ErrUpstreamTimeout},
		{name: "internal", code: ErrorCodeInternal, sentinel: ErrInternal},
	}
	sensitiveCause := errors.New("database detail: secret-body and raw-idempotency-key")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := NewDomainError(tc.code, sensitiveCause)
			if got := err.Code(); got != tc.code {
				t.Fatalf("Code() = %q, want %q", got, tc.code)
			}
			if err.Error() == "" {
				t.Fatal("Error() must not be empty")
			}
			if strings.Contains(err.Error(), "secret-body") || strings.Contains(err.Error(), "database detail") {
				t.Fatalf("Error() leaked cause detail: %q", err.Error())
			}
			if !errors.Is(err, tc.sentinel) {
				t.Fatalf("errors.Is(err, sentinel) = false for code %q", tc.code)
			}
			if !errors.Is(err, sensitiveCause) {
				t.Fatal("errors.Is(err, cause) = false; wrapped cause must remain inspectable")
			}
			for _, other := range cases {
				if other.code == tc.code {
					continue
				}
				if errors.Is(err, other.sentinel) {
					t.Fatalf("errors.Is(err, %s sentinel) = true, want false", other.code)
				}
			}
			wrapped := fmt.Errorf("operation failed: %w", err)
			if !errors.Is(wrapped, tc.sentinel) {
				t.Fatal("wrapped error lost domain sentinel")
			}
			code, ok := CodeOf(wrapped)
			if !ok || code != tc.code {
				t.Fatalf("CodeOf(wrapped) = %q, %v; want %q, true", code, ok, tc.code)
			}
		})
	}

	if code, ok := CodeOf(nil); ok || code != "" {
		t.Fatalf("CodeOf(nil) = %q, %v; want empty, false", code, ok)
	}
	if code, ok := CodeOf(io.EOF); ok || code != "" {
		t.Fatalf("CodeOf(non-domain error) = %q, %v; want empty, false", code, ok)
	}
	if got := NewDomainError(ErrorCode("BOGUS"), io.EOF).Code(); got != ErrorCodeInternal {
		t.Fatalf("NewDomainError(unknown code).Code() = %q, want %q", got, ErrorCodeInternal)
	}
}
