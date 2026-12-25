package middleware

import (
	"io"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// AccessLog logs structured metadata for each completed HTTP request without
// recording headers, cookies, query strings, or request bodies.
func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}

	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}

		durationMS := float64(time.Since(start).Nanoseconds()) / float64(time.Millisecond)

		logger.InfoContext(
			c.Request.Context(),
			"http request",
			slog.String("request_id", RequestIDFromGin(c)),
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.String("route", route),
			slog.Int("status", c.Writer.Status()),
			slog.Float64("duration_ms", durationMS),
		)
	}
}
