// Command tenured is the HTTP API server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/clock"
	"github.com/AlyEl-Halawany/tenure/backend/internal/config"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres"
	"github.com/AlyEl-Halawany/tenure/backend/internal/token"
	tenurehttp "github.com/AlyEl-Halawany/tenure/backend/internal/transport/http"
)

func main() {
	if err := run(); err != nil {
		// The logger may not exist yet, so a plain message is the honest
		// fallback here.
		println("tenured: " + err.Error())
		os.Exit(1)
	}
}

func run() error {
	verifyAudit := flag.Bool("verify-audit", false, "walk the audit hash chain, print the result and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := cfg.Logger()
	slog.SetDefault(logger)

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
	logger.Info("migrations applied")

	if *verifyAudit {
		status, err := db.VerifyAuditChain(startupCtx)
		if err != nil {
			return err
		}
		if !status.Intact() {
			return fmt.Errorf("audit chain broken at event %d: %s", status.BrokenAt, status.Reason)
		}
		logger.Info("audit chain intact", "events", status.Events)
		return nil
	}

	clk := clock.System{}
	tokens := token.NewIssuer(cfg.TokenSecret, cfg.AccessTokenTTL, nil)
	services := app.NewServices(app.Deps{
		Tx:     db,
		Store:  db.Store(),
		Clock:  clk,
		Tokens: tokens,
		Options: app.Options{
			AccessTokenTTL:  cfg.AccessTokenTTL,
			RefreshTokenTTL: cfg.RefreshTokenTTL,
		},
	})

	server := tenurehttp.NewServer(tenurehttp.Deps{
		Services:       services,
		Store:          db.Store(),
		Tx:             db,
		Clock:          clk,
		Logger:         logger,
		AllowedOrigins: cfg.AllowedOrigins,
		Readiness: func(ctx context.Context) error {
			return db.Pool().Ping(ctx)
		},
	})

	err = server.Run(ctx, cfg.HTTPAddr, cfg.ShutdownGrace)
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	logger.Info("shutdown complete")
	return nil
}
