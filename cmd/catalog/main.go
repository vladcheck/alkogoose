// Catalog-service (ADR-0005): products, shops, stock reads, uploads.
// Owns the products/shops/stock/uploads tables and publishes
// product.created/updated to the catalog topic after admin writes.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/gateway"
	"github.com/vladcheck/alkogoose/internal/svcboot"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	err := run()
	if err != nil {
		slog.Error("catalog failed", "error", err)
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
	svcboot.SeedCatalogDomain(st)
	srv := gateway.NewWithGroups(st, auth.NewManager(jwtSecret), "", gateway.GroupCatalog)
	brokers, _, catalogTopic, _ := svcboot.KafkaConfig()
	var pub events.CatalogPublisher = events.NoopCatalogPublisher{}
	if len(brokers) > 0 {
		kp := events.NewKafkaPublisher(brokers, catalogTopic)
		pub = kp
		defer func() {
			_ = kp.Close()
		}()
		logger.Info("catalog events enabled", "topic", catalogTopic)
	} else {
		logger.Info("catalog events disabled", "reason", "KAFKA_BROKERS empty")
	}
	srv.CatalogPub = pub
	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}

	return svcboot.Serve(ctx, srv.Handler(), port, logger)
}
