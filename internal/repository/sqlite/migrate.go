package sqlite

import (
	"database/sql"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	"github.com/golang-migrate/migrate/v4/source/file"
)

// RunMigrations executes database migrations from the specified directory
//
// This function:
//  1. Creates a migration source from the filesystem
//  2. Creates a database driver for SQLite
//  3. Runs all pending migrations (up direction)
//
// Parameters:
//   - db: Database connection
//   - migrationsPath: Path to directory containing migration files (e.g., "./migrations")
//
// Migration files should be named: {version}_{description}.up.sql and .down.sql
// Example: 000001_create_accounts_table.up.sql
//
// Returns error if migrations fail
func RunMigrations(db *sql.DB, migrationsPath string) error {
	// Create file source for migrations
	// This reads .sql files from the filesystem
	sourceInstance, err := (&file.File{}).Open(fmt.Sprintf("file://%s", migrationsPath))
	if err != nil {
		return fmt.Errorf("failed to open migrations source: %w", err)
	}

	// Create SQLite database driver
	// This allows the migrate library to execute SQL against our database
	driver, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	if err != nil {
		return fmt.Errorf("failed to create database driver: %w", err)
	}

	// Create migration instance
	m, err := migrate.NewWithInstance("file", sourceInstance, "sqlite", driver)
	if err != nil {
		return fmt.Errorf("failed to create migration instance: %w", err)
	}

	// Run all pending migrations
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	return nil
}
