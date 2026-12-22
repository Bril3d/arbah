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

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "api server exited with error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := logging.New(out, cfg.LogLevel, cfg.Env)

	srv, err := server.New(cfg, logger)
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
