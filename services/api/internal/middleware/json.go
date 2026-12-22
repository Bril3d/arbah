package middleware

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// WriteError writes the standard API JSON error envelope including request_id.
func WriteError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
		"request_id": RequestIDFromGin(c),
	})
}

// DecodeStrictJSON decodes a single JSON object from the request body, rejecting unknown fields,
// trailing tokens, and oversized payloads bounded by MaxBodyBytes.
func DecodeStrictJSON(c *gin.Context, dst any) bool {
	if c.Request.Body == nil {
		WriteError(c, http.StatusBadRequest, "invalid_json", "request body is required")
		return false
	}

	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if IsMaxBytesError(err) {
			WriteError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds size limit")
			return false
		}
		WriteError(c, http.StatusBadRequest, "invalid_json", "malformed or unsupported JSON payload")
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		WriteError(c, http.StatusBadRequest, "invalid_json", "request body must contain a single JSON object")
		return false
	}
	return true
}
