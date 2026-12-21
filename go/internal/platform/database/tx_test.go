package database

import (
	"context"
	"errors"
	"testing"
)

type fakeSQLStateError struct {
	state string
}

func (e fakeSQLStateError) Error() string    { return "fake database error" }
func (e fakeSQLStateError) SQLState() string { return e.state }

// Req: 会话基础与单聊唯一性
// Type: positive
func TestSQLState_ReadsSQLStateWithoutDriverDependency(t *testing.T) {
	if got := SQLState(fakeSQLStateError{state: "23505"}); got != "23505" {
		t.Fatalf("SQLState() = %q, want 23505", got)
	}
	wrapped := errors.Join(errors.New("outer"), fakeSQLStateError{state: "23503"})
	if got := SQLState(wrapped); got != "23503" {
		t.Fatalf("SQLState(wrapped) = %q, want 23503", got)
	}
	if got := SQLState(nil); got != "" {
		t.Fatalf("SQLState(nil) = %q, want empty", got)
	}
	if got := SQLState(errors.New("plain")); got != "" {
		t.Fatalf("SQLState(plain) = %q, want empty", got)
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestWithinTransaction_NilDBIsUnavailable(t *testing.T) {
	err := WithinTransaction(context.Background(), nil, func(context.Context) error { return nil })
	if !errors.Is(err, ErrDatabaseUnavailable) {
		t.Fatalf("WithinTransaction(nil) = %v, want ErrDatabaseUnavailable", err)
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestFromContext_NilFallbackReturnsNil(t *testing.T) {
	if got := FromContext(context.Background(), nil); got != nil {
		t.Fatalf("FromContext(nil fallback) = %v, want nil", got)
	}
}
