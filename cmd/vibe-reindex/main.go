// Command vibe-reindex embeds the whole catalog into product_embeddings
// (batch) for hybrid vibe search. It runs migrations first so the
// pgvector extension and table exist, then upserts one vector per product.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}

func run() int {
	fs := flag.NewFlagSet("vibe-reindex", flag.ContinueOnError)
	dbURL := fs.String("db", envOr("DATABASE_URL", ""), "postgres DSN (or DATABASE_URL)")
	teiURL := fs.String(
		"tei",
		envOr("VIBE_TEI_URL", "http://localhost:18081"),
		"TEI base URL (or VIBE_TEI_URL)",
	)
	batch := fs.Int("batch", 32, "embeddings per TEI request")
	err := fs.Parse(os.Args[1:])
	if err != nil {
		return 2
	}
	if *dbURL == "" {
		slog.Error("--db or DATABASE_URL is required")

		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	err = db.MigrateUp(*dbURL)
	if err != nil {
		slog.Error("migrate failed", "error", err)

		return 1
	}
	st, err := store.NewPostgres(ctx, *dbURL)
	if err != nil {
		slog.Error("connect failed", "error", err)

		return 1
	}
	defer st.Close()
	n, err := vibe.ReindexCatalog(ctx, vibe.NewTEI(*teiURL), st, st, *batch)
	if err != nil {
		slog.Error("reindex failed", "error", err)

		return 1
	}
	slog.Info("indexed products", "count", n)

	return 0
}

func main() {
	os.Exit(run())
}
