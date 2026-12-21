package database

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"gorm.io/gorm"
)

type txContextKey struct{}

// WithinTransaction begins a GORM transaction, runs fn with a context carrying
// the transaction, commits on nil, and rolls back on error or panic. If the
// context already carries a transaction, fn joins it.
func WithinTransaction(ctx context.Context, db *gorm.DB, fn func(context.Context) error) error {
	if tx, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok && tx != nil {
		return fn(ctx)
	}
	if db == nil {
		return fmt.Errorf("%w: begin transaction", ErrDatabaseUnavailable)
	}
	tx := db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return fmt.Errorf("%w: begin transaction", ErrDatabaseUnavailable)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback().Error
		}
	}()
	txCtx := context.WithValue(ctx, txContextKey{}, tx)
	if err := fn(txCtx); err != nil {
		return err
	}
	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("%w: commit transaction", ErrDatabaseUnavailable)
	}
	committed = true
	return nil
}

// FromContext returns the active transaction bound to ctx when present,
// otherwise fallback bound to ctx.
func FromContext(ctx context.Context, fallback *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok && tx != nil {
		return tx.WithContext(ctx)
	}
	if fallback == nil {
		return nil
	}
	return fallback.WithContext(ctx)
}

// Resolve returns the active transaction bound to ctx when present, otherwise
// fallback bound to ctx. It returns ErrDatabaseUnavailable when neither exists.
func Resolve(ctx context.Context, fallback *gorm.DB) (*gorm.DB, error) {
	db := FromContext(ctx, fallback)
	if db == nil {
		return nil, ErrDatabaseUnavailable
	}
	return db, nil
}

// IsNotFound reports whether err is GORM's record-not-found sentinel.
func IsNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

// SQLState extracts a PostgreSQL SQLSTATE code from err without tying callers
// to a driver package.
func SQLState(err error) string {
	if err == nil {
		return ""
	}
	var stateErr interface{ SQLState() string }
	if errors.As(err, &stateErr) {
		return stateErr.SQLState()
	}
	return ""
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID reports whether value is a canonical UUID string safe to cast to uuid.
func IsUUID(value string) bool {
	return uuidPattern.MatchString(value)
}
