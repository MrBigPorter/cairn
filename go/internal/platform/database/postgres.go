package database

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
)

// Open creates a lazy GORM handle backed by pgxpool. The returned close
// function is idempotent and closes the GORM/sql.DB wrapper before the
// underlying pgxpool. Logging stays silent unless WithLogger is provided.
func Open(cfg config.DatabaseConfig, serviceName string, opts ...Option) (*gorm.DB, func(), error) {
	options := openOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	poolConfig, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, nil, errors.New("database: invalid connection configuration")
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
		return nil, nil, errors.New("database: pool creation failed")
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	var dbLogger gormlogger.Interface = gormlogger.Discard
	if options.logger != nil {
		dbLogger = newCtxLogger(options.logger, options.slowThreshold)
	}
	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: sqlDB,
	}), &gorm.Config{
		SkipDefaultTransaction:                   true,
		DisableAutomaticPing:                     true,
		DisableForeignKeyConstraintWhenMigrating: true,
		Logger:                                   dbLogger,
	})
	if err != nil {
		_ = sqlDB.Close()
		pool.Close()
		return nil, nil, errors.New("database: gorm initialization failed")
	}
	closeDB := newCloser(func() {
		_ = sqlDB.Close()
	}, pool.Close)
	return db, closeDB, nil
}

func newCloser(first, second func()) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			if first != nil {
				first()
			}
			if second != nil {
				second()
			}
		})
	}
}

func milliseconds(duration time.Duration) string {
	return strconv.FormatInt(duration.Milliseconds(), 10)
}

// SchemaProbe verifies database availability and migration state.
type SchemaProbe struct {
	db              *gorm.DB
	expectedVersion int
}

// NewSchemaProbe creates a readiness probe expecting expectedVersion.
func NewSchemaProbe(db *gorm.DB, expectedVersion int) *SchemaProbe {
	return &SchemaProbe{db: db, expectedVersion: expectedVersion}
}

// Check returns nil only when the database is reachable, schema_migrations is
// clean, and the applied version matches the expected version.
func (p *SchemaProbe) Check(ctx context.Context) error {
	if p == nil || p.db == nil {
		return ErrDatabaseUnavailable
	}
	var existsRow struct {
		Present bool `gorm:"column:present"`
	}
	result := p.db.WithContext(ctx).Raw(`SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_name = 'schema_migrations'
	) AS present`).Scan(&existsRow)
	if result.Error != nil {
		return ErrDatabaseUnavailable
	}
	if !existsRow.Present {
		return ErrSchemaNotInitialized
	}
	var migrationRow struct {
		Version int64 `gorm:"column:version"`
		Dirty   bool  `gorm:"column:dirty"`
	}
	result = p.db.WithContext(ctx).Raw(
		`SELECT version, dirty FROM schema_migrations LIMIT 1`,
	).Scan(&migrationRow)
	if result.Error != nil {
		return ErrDatabaseUnavailable
	}
	if result.RowsAffected == 0 {
		return ErrSchemaNotInitialized
	}
	if migrationRow.Dirty {
		return fmt.Errorf("%w: version %d", ErrSchemaDirty, migrationRow.Version)
	}
	if migrationRow.Version != int64(p.expectedVersion) {
		return fmt.Errorf("%w: expected %d, got %d", ErrSchemaVersionMismatch, p.expectedVersion, migrationRow.Version)
	}
	return nil
}
