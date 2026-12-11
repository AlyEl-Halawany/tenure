// Command worker runs the background jobs: hold expiry, waitlist promotion and
// notification delivery.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AlyEl-Halawany/tenure/backend/internal/clock"
	"github.com/AlyEl-Halawany/tenure/backend/internal/config"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres"
	"github.com/AlyEl-Halawany/tenure/backend/internal/push"
	"github.com/AlyEl-Halawany/tenure/backend/internal/worker"
)

func main() {
	if err := run(); err != nil {
		println("worker: " + err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := cfg.Logger()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	startupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	db, err := postgres.Open(startupCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := db.Migrate(startupCtx); err != nil {
		return err
	}

	var sender push.Sender = &push.LogSender{Logger: logger}
	if cfg.PushProvider == "expo" {
		sender = push.NewExpoSender(nil)
	}

	w := worker.New(db, db.Store(), clock.System{}, sender, logger, worker.Config{
		Interval:    cfg.WorkerInterval,
		Batch:       cfg.WorkerBatch,
		MaxAttempts: cfg.WorkerMaxAttempts,
		BaseBackoff: cfg.WorkerBaseBackoff,
	})
	return w.Run(ctx)
}
