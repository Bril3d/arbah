package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
)

type panicErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type panicErrorResponse struct {
	Error     panicErrorDetail `json:"error"`
	RequestID string           `json:"request_id,omitempty"`
}

// Recovery catches panics in downstream handlers, logs the panic and stack trace
// internally with the request ID, and returns a generic HTTP 500 JSON response.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}

	return func(c *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			reqID := RequestIDFromGin(c)
			logger.ErrorContext(
				c.Request.Context(),
				"panic recovered",
				slog.String("request_id", reqID),
				slog.String("method", c.Request.Method),
				slog.String("path", c.Request.URL.Path),
				slog.Any("panic", recovered),
				slog.String("stack", string(debug.Stack())),
			)

			if c.Writer.Written() {
				c.AbortWithStatus(http.StatusInternalServerError)
				return
			}

			c.AbortWithStatusJSON(http.StatusInternalServerError, panicErrorResponse{
				Error: panicErrorDetail{
					Code:    "internal_error",
					Message: "internal server error",
				},
				RequestID: reqID,
			})
		}()

		c.Next()
	}
}
