// Command migrate applies or rolls back the embedded goose migrations.
//
// Usage: go run ./cmd/migrate up|down|stamp [version]
//
// Connection: DATABASE_URL wins; when empty, the pgx driver falls back to
// the standard PG* environment (PGHOST, PGPORT, PGUSER, PGPASSWORD,
// PGDATABASE, PGSSLMODE). At least one source must be configured.
//
//   - up:    apply all pending migrations in order (no-op when current).
//   - down:  roll the schema back to zero (disaster recovery only).
//   - stamp [version]: record versions 1..version as applied without
//     running migration DDL (backfill for pre-goose databases that already
//     carry the schema); defaults to the latest embedded version.
//     Re-running is a no-op.
//
// Fail-hard with a non-zero exit on any error; safe for CI and deploy hooks.
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/vladcheck/alkogoose/db"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	err := run()
	if err != nil {
		slog.Error("migrate failed", "error", err)
		os.Exit(1)
	}
}

var (
	errEmptyDSN = errors.New(
		"DATABASE_URL is empty (or set PGHOST/PGPORT/PGUSER/PGPASSWORD/PGDATABASE)",
	)
	errUsage          = errors.New("usage: migrate up|down|stamp [version]")
	errUsageUp        = errors.New("usage: migrate up")
	errUsageDown      = errors.New("usage: migrate down")
	errInvalidVersion = errors.New("want a positive integer")
	errUnknownCommand = errors.New("want up|down|stamp")
)

func dsnFromEnv() (string, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	for _, k := range []string{"PGHOST", "PGPORT", "PGUSER", "PGPASSWORD", "PGDATABASE"} {
		if os.Getenv(k) != "" {
			// Empty DSN: the pgx driver picks up the PG* environment itself.
			return "", nil
		}
	}

	return "", errEmptyDSN
}

func run() error {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		return errUsage
	}
	dsn, err := dsnFromEnv()
	if err != nil {
		return err
	}
	switch os.Args[1] {
	case "up":
		if len(os.Args) != 2 {
			return errUsageUp
		}

		return db.MigrateUp(dsn)
	case "down":
		if len(os.Args) != 2 {
			return errUsageDown
		}

		return db.MigrateDown(dsn)
	case "stamp":
		var upTo int64
		if len(os.Args) == 3 {
			v, err := strconv.ParseInt(os.Args[2], 10, 64)
			if err != nil || v <= 0 {
				return fmt.Errorf("invalid version %q: %w", os.Args[2], errInvalidVersion)
			}
			upTo = v
		}

		return db.Stamp(dsn, upTo)
	default:
		return fmt.Errorf("unknown command %q: %w", os.Args[1], errUnknownCommand)
	}
}
