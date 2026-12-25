// Package logging constructs structured JSON loggers backed by Go's standard log/slog package.
package logging

import (
	"io"
	"log/slog"
	"os"
)

const serviceName = "arbah-api"

// New returns a structured JSON logger configured with the given level and environment metadata.
func New(w io.Writer, level slog.Level, env string) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}

	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
	})

	return slog.New(handler).With(
		slog.String("service", serviceName),
		slog.String("env", env),
	)
}
