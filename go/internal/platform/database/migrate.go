package database

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

func runMigration(databaseURL string, files fs.FS, action func(*migrate.Migrate) error) error {
	source, err := iofs.New(files, ".")
	if err != nil {
		return fmt.Errorf("create migration source: %w", err)
	}
	migrator, err := migrate.NewWithSourceInstance("iofs", source, databaseURL)
	if err != nil {
		return errors.New("connect migration runner failed")
	}
	runErr := action(migrator)
	sourceErr, dbErr := migrator.Close()
	runErr = normalizeMigrationError(runErr)
	if runErr != nil {
		return runErr
	}
	if sourceErr != nil {
		return fmt.Errorf("close migration source: %w", sourceErr)
	}
	if dbErr != nil {
		return errors.New("close migration database failed")
	}
	return nil
}

func normalizeMigrationError(err error) error {
	if err == nil || errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	return err
}

// MigrateUp applies all pending migrations from files.
func MigrateUp(databaseURL string, files fs.FS) error {
	return runMigration(databaseURL, files, func(m *migrate.Migrate) error {
		return m.Up()
	})
}

// MigrateDownSteps rolls back exactly steps migrations from files.
func MigrateDownSteps(databaseURL string, files fs.FS, steps int) error {
	if steps <= 0 {
		return errors.New("migration steps must be greater than zero")
	}
	return runMigration(databaseURL, files, func(m *migrate.Migrate) error {
		return m.Steps(-steps)
	})
}
