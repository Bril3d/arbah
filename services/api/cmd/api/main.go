// Command api starts the Arbah multi-tenant commerce HTTP API server.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
)

const dbStartupTimeout = 5 * time.Second

type dbResource interface {
	server.ReadinessChecker
	Close()
}

type dbOpener func(ctx context.Context, cfg config.DatabaseConfig) (dbResource, error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "api server exited with error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer) error {
	return runWithDBOpener(ctx, out, openPostgresPool)
}

func runWithDBOpener(ctx context.Context, out io.Writer, openDB dbOpener) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := logging.New(out, cfg.LogLevel, cfg.Env)

	dbInitCtx, cancelDBInit := context.WithTimeout(ctx, dbStartupTimeout)
	defer cancelDBInit()

	db, err := openDB(dbInitCtx, cfg.Database)
	if err != nil {
		logger.Error("failed to initialize postgresql pool", slog.String("error", err.Error()))
		return err
	}
	defer func() {
		db.Close()
		logger.Info("postgresql pool closed")
	}()

	logger.Info("postgresql pool connected")

	srv, err := server.New(cfg, logger, db)
	if err != nil {
		logger.Error("failed to initialize http server", slog.Any("error", err))
		return err
	}

	if err := srv.Run(ctx); err != nil {
		logger.Error("http server terminated with error", slog.Any("error", err))
		return err
	}

	return nil
}

func openPostgresPool(ctx context.Context, cfg config.DatabaseConfig) (dbResource, error) {
	return database.New(ctx, database.Config{
		URL:               cfg.URL,
		MaxConns:          cfg.MaxConns,
		MinConns:          cfg.MinConns,
		MaxConnLifetime:   cfg.MaxConnLifetime,
		MaxConnIdleTime:   cfg.MaxConnIdleTime,
		HealthCheckPeriod: cfg.HealthCheckPeriod,
	})
}
