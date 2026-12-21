package requestid

import (
	"context"
	"testing"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestContextRoundTrip(t *testing.T) {
	ctx := WithContext(context.Background(), "req-ctx-1")
	if got := FromContext(ctx); got != "req-ctx-1" {
		t.Fatalf("FromContext() = %q, want req-ctx-1", got)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestFromContext_EmptyOrNilReturnsEmpty(t *testing.T) {
	if got := FromContext(context.Background()); got != "" {
		t.Fatalf("FromContext(background) = %q, want empty", got)
	}
	if got := FromContext(nil); got != "" {
		t.Fatalf("FromContext(nil) = %q, want empty", got)
	}
}
