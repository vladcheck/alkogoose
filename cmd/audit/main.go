// Audit-service (ADR-0005): no HTTP. Consumes the orders topic (group
// gateway-audit) and archives every record into event_audit. Offset commit
// happens only after the insert is durable; redeliveries collapse on the
// (topic, partition, offset) unique key.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/svcboot"
)

var (
	errAuditNoDSN    = errors.New("audit: DATABASE_URL is required (event_audit table)")
	errAuditNoBroker = errors.New("audit: KAFKA_BROKERS is required")
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	err := run()
	if err != nil {
		slog.Error("audit failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.Default()
	dsn := svcboot.DSNFromEnv()
	if dsn == "" {
		return errAuditNoDSN
	}
	brokers, ordersTopic, _, groupID := svcboot.KafkaConfig()
	if len(brokers) == 0 {
		return errAuditNoBroker
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := svcboot.OpenAuditPool(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	repo := events.NewPostgresAuditRepo(pool)
	reader := events.NewKafkaReader(brokers, ordersTopic, groupID)
	defer func() {
		_ = reader.Close()
	}()
	logger.Info("audit consuming", "topic", ordersTopic, "group", groupID)

	return events.RunConsumer(ctx, reader, repo, logger)
}
