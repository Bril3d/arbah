// Package middleware provides foundational HTTP middleware for request correlation, access logging, and panic recovery.
package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

// RequestIDHeader is the HTTP header used to return the generated request ID.
const RequestIDHeader = "X-Request-ID"

const ginRequestIDKey = "arbah.request_id"

type requestIDContextKey struct{}

var fallbackSeq atomic.Uint64

// RequestID generates a unique request ID for each request, attaches it to the
// response header and request context, and makes it available to downstream handlers.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := generateRequestID()
		c.Writer.Header().Set(RequestIDHeader, id)
		c.Set(ginRequestIDKey, id)

		ctx := context.WithValue(c.Request.Context(), requestIDContextKey{}, id)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

// RequestIDFromContext returns the request ID stored in ctx, or an empty string if absent.
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, ok := ctx.Value(requestIDContextKey{}).(string)
	if !ok {
		return ""
	}
	return id
}

// RequestIDFromGin returns the request ID stored on the Gin context, or an empty string if absent.
func RequestIDFromGin(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if v, ok := c.Get(ginRequestIDKey); ok {
		if id, ok := v.(string); ok {
			return id
		}
	}
	return RequestIDFromContext(c.Request.Context())
}

func generateRequestID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("req-%d-%d", time.Now().UTC().UnixNano(), fallbackSeq.Add(1))
	}
	return hex.EncodeToString(buf[:])
}
