package database

import (
	"context"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txContextKey struct{}

// Executor is satisfied by both pgxpool.Pool and pgx.Tx.
type Executor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// TxManager runs callbacks in a PostgreSQL transaction and exposes the
// transaction through the callback context.
type TxManager struct {
	pool *pgxpool.Pool
}

// NewTxManager creates a transaction manager backed by pool.
func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// WithinTransaction begins a transaction, runs fn with a context carrying the
// transaction, commits on nil, and rolls back on error or panic. If the context
// already carries a transaction, fn joins it.
func (m *TxManager) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	if _, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok {
		return fn(ctx)
	}
	if m == nil || m.pool == nil {
		return fmt.Errorf("%w: begin transaction", ErrDatabaseUnavailable)
	}
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%w: begin transaction", ErrDatabaseUnavailable)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.Background())
		}
	}()
	txCtx := context.WithValue(ctx, txContextKey{}, tx)
	if err := fn(txCtx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%w: commit transaction", ErrDatabaseUnavailable)
	}
	committed = true
	return nil
}

// ExecutorFromContext returns the active transaction when ctx carries one,
// otherwise pool.
func ExecutorFromContext(ctx context.Context, pool *pgxpool.Pool) Executor {
	if tx, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok && tx != nil {
		return tx
	}
	if pool == nil {
		return nil
	}
	return pool
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID reports whether value is a canonical UUID string safe to cast to uuid.
func IsUUID(value string) bool {
	return uuidPattern.MatchString(value)
}
