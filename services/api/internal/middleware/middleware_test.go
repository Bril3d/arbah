package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestRequestIDMiddleware(t *testing.T) {
	r := gin.New()
	r.Use(middleware.RequestID())

	var seenInGin string
	var seenInCtx string
	r.GET("/probe", func(c *gin.Context) {
		seenInGin = middleware.RequestIDFromGin(c)
		seenInCtx = middleware.RequestIDFromContext(c.Request.Context())
		c.Status(http.StatusNoContent)
	})

	req1 := httptest.NewRequest(http.MethodGet, "/probe", nil)
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)

	id1 := rec1.Header().Get(middleware.RequestIDHeader)
	if id1 == "" {
		t.Fatal("expected non-empty X-Request-ID response header")
	}
	if seenInGin != id1 {
		t.Errorf("RequestIDFromGin = %q, want %q", seenInGin, id1)
	}
	if seenInCtx != id1 {
		t.Errorf("RequestIDFromContext = %q, want %q", seenInCtx, id1)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/probe", nil)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)

	id2 := rec2.Header().Get(middleware.RequestIDHeader)
	if id2 == "" {
		t.Fatal("expected non-empty X-Request-ID on second request")
	}
	if id1 == id2 {
		t.Errorf("expected unique request IDs across requests, both were %q", id1)
	}
}

func TestAccessLogMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	logger := logging.New(&logBuf, slog.LevelInfo, "test")

	r := gin.New()
	r.Use(middleware.RequestID(), middleware.AccessLog(logger))
	r.POST("/items/:id", func(c *gin.Context) {
		c.Status(http.StatusCreated)
	})

	body := strings.NewReader(`{"password":"super-secret-password","token":"tok_123"}`)
	req := httptest.NewRequest(http.MethodPost, "/items/42?secret=query-secret", body)
	req.Header.Set("Authorization", "Bearer super-secret-jwt")
	req.Header.Set("Cookie", "arbah_session=secret-cookie-value")

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}

	var logEntry map[string]any
	if err := json.Unmarshal(logBuf.Bytes(), &logEntry); err != nil {
		t.Fatalf("expected valid JSON access log, got error %v (raw: %q)", err, logBuf.String())
	}

	wantReqID := rec.Header().Get(middleware.RequestIDHeader)
	if logEntry["request_id"] != wantReqID {
		t.Errorf("log request_id = %v, want %q", logEntry["request_id"], wantReqID)
	}
	if logEntry["method"] != http.MethodPost {
		t.Errorf("log method = %v, want %q", logEntry["method"], http.MethodPost)
	}
	if logEntry["path"] != "/items/42" {
		t.Errorf("log path = %v, want %q", logEntry["path"], "/items/42")
	}
	if logEntry["route"] != "/items/:id" {
		t.Errorf("log route = %v, want %q", logEntry["route"], "/items/:id")
	}
	if status, ok := logEntry["status"].(float64); !ok || int(status) != http.StatusCreated {
		t.Errorf("log status = %v, want %d", logEntry["status"], http.StatusCreated)
	}
	if _, ok := logEntry["duration_ms"].(float64); !ok {
		t.Errorf("expected numeric duration_ms in log, got %T (%v)", logEntry["duration_ms"], logEntry["duration_ms"])
	}

	rawLog := logBuf.String()
	for _, sensitive := range []string{
		"super-secret-jwt",
		"secret-cookie-value",
		"super-secret-password",
		"query-secret",
	} {
		if strings.Contains(rawLog, sensitive) {
			t.Errorf("access log leaked sensitive value %q: %s", sensitive, rawLog)
		}
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	logger := logging.New(&logBuf, slog.LevelInfo, "test")

	r := gin.New()
	r.Use(middleware.RequestID(), middleware.AccessLog(logger), middleware.Recovery(logger))
	r.GET("/boom", func(c *gin.Context) {
		panic("database password leaked in panic")
	})

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json prefix", ct)
	}

	bodyStr := rec.Body.String()
	if strings.Contains(bodyStr, "database password leaked") || strings.Contains(bodyStr, "goroutine") {
		t.Fatalf("HTTP 500 body leaked internal panic details: %s", bodyStr)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("expected valid JSON error body, got %v (raw: %q)", err, bodyStr)
	}

	reqID := rec.Header().Get(middleware.RequestIDHeader)
	if resp["request_id"] != reqID {
		t.Errorf("response request_id = %v, want %q", resp["request_id"], reqID)
	}

	errObj, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object in response, got %T", resp["error"])
	}
	if errObj["code"] != "internal_error" {
		t.Errorf("error.code = %v, want %q", errObj["code"], "internal_error")
	}

	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected panic log and access log lines, got %d lines: %q", len(lines), logBuf.String())
	}

	var foundPanicLog bool
	for _, line := range lines {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid JSON log line %q: %v", line, err)
		}
		if entry["level"] == "ERROR" && entry["msg"] == "panic recovered" {
			foundPanicLog = true
			if entry["request_id"] != reqID {
				t.Errorf("panic log request_id = %v, want %q", entry["request_id"], reqID)
			}
		}
	}
	if !foundPanicLog {
		t.Fatalf("expected ERROR panic recovered log entry in %q", logBuf.String())
	}
}
