// Order-service (ADR-0005): carts, orders, payments, webhooks.
// Owns the carts/orders/payments/outbox tables and runs the outbox relay
// that publishes order.created/paid/cancelled to the orders topic.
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
		slog.Error("orders failed", "error", err)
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
	srv := gateway.NewWithGroups(
		st,
		auth.NewManager(jwtSecret),
		os.Getenv("WEBHOOK_SECRET"),
		gateway.GroupOrders,
	)
	brokers, ordersTopic, _, _ := svcboot.KafkaConfig()
	var pub events.Publisher = events.NoopPublisher{}
	if len(brokers) > 0 {
		kp := events.NewKafkaPublisher(brokers, ordersTopic)
		pub = kp
		defer func() {
			_ = kp.Close()
		}()
		logger.Info("order events enabled", "topic", ordersTopic)
	} else {
		logger.Info("order events disabled", "reason", "KAFKA_BROKERS empty")
	}
	// Relay failures are retried inside RunRelay and never stop serving.
	go func() {
		_ = events.RunRelay(ctx, st, pub, logger)
	}()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8083"
	}

	return svcboot.Serve(ctx, srv.Handler(), port, logger)
}
