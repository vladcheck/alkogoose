// Vibe-service (ADR-0005): recommendations, occasions, feedback.
// Owns the occasions/feedback tables, writes product vectors, and consumes
// the catalog topic (group vibe-indexer) to re-index products after admin
// writes. Reads products/stock/vectors from the shared database (phase 1).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/gateway"
	"github.com/vladcheck/alkogoose/internal/svcboot"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	err := run()
	if err != nil {
		slog.Error("vibe failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.Default()
	jwtSecret, err := svcboot.JWTSecret()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, closeStore, err := svcboot.OpenStore(ctx, svcboot.DSNFromEnv(), logger)
	if err != nil {
		return err
	}
	defer closeStore()
	srv := gateway.NewWithGroups(st, auth.NewManager(jwtSecret), "", gateway.GroupVibe)
	if teiURL := os.Getenv("VIBE_TEI_URL"); teiURL != "" {
		srv.VibeEmbedder = vibe.NewTEI(teiURL)
		logger.Info("vibe vector search enabled", "tei_url", strings.ReplaceAll(teiURL, "\n", ""))
	} else {
		logger.Info("vibe vector search disabled", "reason", "VIBE_TEI_URL empty")
	}
	baseURL := os.Getenv("VIBE_LLM_BASE_URL")
	key := os.Getenv("VIBE_LLM_API_KEY")
	model := os.Getenv("VIBE_LLM_MODEL")
	if baseURL != "" && key != "" && model != "" {
		srv.VibePicker = vibe.NewChatPicker(baseURL, key, model)
		logger.Info("vibe: LLM picker enabled")
	}
	// Backfill vectors when the table is empty (fresh volume); runs in the
	// background so boot never waits for TEI, retries ~5 min, failures log.
	go func() {
		n, err := srv.EnsureVibeIndexed(ctx, 20, 15*time.Second)
		switch {
		case err != nil:
			logger.Warn("vibe: backfill failed (dict-only until reindex)", "error", err)
		case n > 0:
			logger.Info("vibe: backfilled product vectors", "count", n)
		}
	}()
	brokers, _, catalogTopic, _ := svcboot.KafkaConfig()
	if len(brokers) > 0 {
		go func() {
			err := gateway.RunCatalogConsumer(
				ctx,
				srv,
				brokers,
				catalogTopic,
				events.GroupVibeIndexer,
				logger,
			)
			if err != nil {
				logger.Error("catalog consumer failed", "error", err)
				stop()
			}
		}()
	} else {
		logger.Info("vibe catalog consumer disabled", "reason", "KAFKA_BROKERS empty")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8084"
	}

	return svcboot.Serve(ctx, srv.Handler(), port, logger)
}
