// Package database owns PostgreSQL pool creation, readiness probes, and
// migration execution for the gateway service.
package database

import "errors"

var (
	// ErrDatabaseUnavailable means the database could not be queried.
	ErrDatabaseUnavailable = errors.New("database unavailable")
	// ErrSchemaNotInitialized means schema_migrations is missing or empty.
	ErrSchemaNotInitialized = errors.New("schema not initialized")
	// ErrSchemaDirty means a migration failed and requires operator recovery.
	ErrSchemaDirty = errors.New("schema migration dirty")
	// ErrSchemaVersionMismatch means the applied version differs from the binary.
	ErrSchemaVersionMismatch = errors.New("schema version mismatch")
)
