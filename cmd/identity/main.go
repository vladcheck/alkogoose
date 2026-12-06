// Identity-service (ADR-0005): auth, profiles, addresses, admin users.
// Owns the users/profiles/addresses tables; the only process that rotates
// refresh tokens (access JWTs stay stateless and verify everywhere).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/gateway"
	"github.com/vladcheck/alkogoose/internal/svcboot"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	err := run()
	if err != nil {
		slog.Error("identity failed", "error", err)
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
	svcboot.SeedIdentityDomain(st)
	srv := gateway.NewWithGroups(st, auth.NewManager(jwtSecret), "", gateway.GroupIdentity)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	return svcboot.Serve(ctx, srv.Handler(), port, logger)
}
