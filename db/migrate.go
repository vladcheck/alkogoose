// Package db owns the embedded SQL migrations and their goose runner.
//
// Migration files live in db/migrations as single annotated files
// (000N_name.sql with -- +goose Up / -- +goose Down sections); adding 0005
// requires touching only that directory. Applied versions are tracked in
// the goose_db_version table, so re-running up on a migrated database is a
// clean no-op and failures surface immediately with a hard error.
//
// Backfill for databases created before goose (plain psql-applied 0001..0004
// with no goose_db_version rows): stamp the history before first use, e.g.
// INSERT INTO goose_db_version(version_id, is_applied) VALUES
// (1,true),(2,true),(3,true),(4,true); — otherwise up would re-apply 0001
// and fail on the existing tables.
package db

import (
	"database/sql"
	"embed"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var files embed.FS

// migrationsDir is the embedded-FS subdirectory goose collects versions from.
const migrationsDir = "migrations"

// MigrateUp applies all pending migrations in order. No-op on a current
// database. Fail-hard: any error aborts the boot path that called it.
func MigrateUp(connStr string) error {
	return run(connStr, func(conn *sql.DB) error {
		return goose.Up(conn, migrationsDir)
	})
}

// MigrateDown rolls the schema back to zero (disaster recovery only: all
// tables drop). Never runs as part of normal boot or deploy.
func MigrateDown(connStr string) error {
	return run(connStr, func(conn *sql.DB) error {
		return goose.DownTo(conn, migrationsDir, 0)
	})
}

func run(connStr string, fn func(*sql.DB) error) error {
	goose.SetDialect("postgres")
	goose.SetBaseFS(files)
	conn, err := sql.Open("pgx", connStr)
	if err != nil {
		return fmt.Errorf("db: open: %w", err)
	}
	defer conn.Close()
	if err := fn(conn); err != nil {
		return fmt.Errorf("db: migrate: %w", err)
	}
	return nil
}
