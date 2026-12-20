package database

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
)

// NewPool creates a lazy PostgreSQL connection pool with session timeouts and
// application_name applied to every connection.
func NewPool(cfg config.DatabaseConfig, serviceName string) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, errors.New("database: invalid connection configuration")
	}
	if cfg.MaxConns > 0 {
		poolConfig.MaxConns = cfg.MaxConns
	}
	if cfg.MinConns > 0 {
		poolConfig.MinConns = cfg.MinConns
	}
	if cfg.ConnMaxLifetime > 0 {
		poolConfig.MaxConnLifetime = cfg.ConnMaxLifetime
	}
	if cfg.ConnectTimeout > 0 {
		poolConfig.ConnConfig.ConnectTimeout = cfg.ConnectTimeout
	}
	if poolConfig.ConnConfig.RuntimeParams == nil {
		poolConfig.ConnConfig.RuntimeParams = map[string]string{}
	}
	if cfg.StatementTimeout > 0 {
		poolConfig.ConnConfig.RuntimeParams["statement_timeout"] = milliseconds(cfg.StatementTimeout)
	}
	if cfg.LockTimeout > 0 {
		poolConfig.ConnConfig.RuntimeParams["lock_timeout"] = milliseconds(cfg.LockTimeout)
	}
	if cfg.IdleTransactionTimeout > 0 {
		poolConfig.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = milliseconds(cfg.IdleTransactionTimeout)
	}
	if serviceName != "" {
		poolConfig.ConnConfig.RuntimeParams["application_name"] = serviceName
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		return nil, errors.New("database: pool creation failed")
	}
	return pool, nil
}

func milliseconds(duration time.Duration) string {
	return strconv.FormatInt(duration.Milliseconds(), 10)
}

// SchemaProbe verifies database availability and migration state.
type SchemaProbe struct {
	pool            *pgxpool.Pool
	expectedVersion int
}

// NewSchemaProbe creates a readiness probe expecting expectedVersion.
func NewSchemaProbe(pool *pgxpool.Pool, expectedVersion int) *SchemaProbe {
	return &SchemaProbe{pool: pool, expectedVersion: expectedVersion}
}

// Check returns nil only when the database is reachable, schema_migrations is
// clean, and the applied version matches the expected version.
func (p *SchemaProbe) Check(ctx context.Context) error {
	if p == nil || p.pool == nil {
		return ErrDatabaseUnavailable
	}
	var tableExists bool
	if err := p.pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_name = 'schema_migrations'
	)`).Scan(&tableExists); err != nil {
		return ErrDatabaseUnavailable
	}
	if !tableExists {
		return ErrSchemaNotInitialized
	}
	var version int64
	var dirty bool
	if err := p.pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSchemaNotInitialized
		}
		return ErrDatabaseUnavailable
	}
	if dirty {
		return fmt.Errorf("%w: version %d", ErrSchemaDirty, version)
	}
	if version != int64(p.expectedVersion) {
		return fmt.Errorf("%w: expected %d, got %d", ErrSchemaVersionMismatch, p.expectedVersion, version)
	}
	return nil
}
