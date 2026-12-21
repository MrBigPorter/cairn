package database

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"gorm.io/gorm"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestResolve_NilFallbackReturnsUnavailable(t *testing.T) {
	db, err := Resolve(context.Background(), nil)
	if !errors.Is(err, ErrDatabaseUnavailable) {
		t.Fatalf("Resolve() error = %v, want ErrDatabaseUnavailable", err)
	}
	if db != nil {
		t.Fatalf("Resolve() db = %v, want nil", db)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestIsNotFound_MatchesWrappedSentinelOnly(t *testing.T) {
	if !IsNotFound(gorm.ErrRecordNotFound) {
		t.Fatal("IsNotFound(ErrRecordNotFound) = false, want true")
	}
	if !IsNotFound(fmt.Errorf("lookup: %w", gorm.ErrRecordNotFound)) {
		t.Fatal("IsNotFound(wrapped ErrRecordNotFound) = false, want true")
	}
	if IsNotFound(errors.New("other")) || IsNotFound(nil) {
		t.Fatal("IsNotFound matched unrelated error")
	}
}
