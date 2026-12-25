package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/gin-gonic/gin"
)

type stubReadinessChecker struct {
	err error
}

func (s stubReadinessChecker) Ping(context.Context) error {
	return s.err
}

func testConfig() config.Config {
	return config.Config{
		Env:                 "test",
		HTTPAddr:            "127.0.0.1:0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    10 * time.Second,
		HTTPIdleTimeout:     30 * time.Second,
		HTTPShutdownTimeout: 2 * time.Second,
		LogLevel:            slog.LevelInfo,
	}
}

func TestHealthEndpoints(t *testing.T) {
	var logBuf bytes.Buffer
	logger := logging.New(&logBuf, slog.LevelInfo, "test")

	srv, err := server.New(testConfig(), logger, stubReadinessChecker{})
	if err != nil {
		t.Fatalf("server.New() unexpected error: %v", err)
	}

	tests := []struct {
		name      string
		path      string
		wantCheck string
	}{
		{name: "liveness", path: "/health/live", wantCheck: "live"},
		{name: "readiness", path: "/health/ready", wantCheck: "ready"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()

			srv.Handler().ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
			}

			ct := rec.Header().Get("Content-Type")
			if !strings.HasPrefix(ct, "application/json") {
				t.Errorf("GET %s Content-Type = %q, want application/json prefix", tc.path, ct)
			}

			reqID := rec.Header().Get(middleware.RequestIDHeader)
			if reqID == "" {
				t.Fatalf("GET %s missing %s response header", tc.path, middleware.RequestIDHeader)
			}

			var body server.HealthResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("GET %s invalid JSON response: %v (raw: %q)", tc.path, err, rec.Body.String())
			}

			if body.Status != "ok" {
				t.Errorf("status = %q, want %q", body.Status, "ok")
			}
			if body.Check != tc.wantCheck {
				t.Errorf("check = %q, want %q", body.Check, tc.wantCheck)
			}
			if body.Service != "arbah-api" {
				t.Errorf("service = %q, want %q", body.Service, "arbah-api")
			}
			if body.RequestID != reqID {
				t.Errorf("body.request_id = %q, want %q", body.RequestID, reqID)
			}
		})
	}
}

func TestNotFoundReturnsConsistentJSON(t *testing.T) {
	logger := logging.New(io.Discard, slog.LevelInfo, "test")

	srv, err := server.New(testConfig(), logger, stubReadinessChecker{})
	if err != nil {
		t.Fatalf("server.New() unexpected error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}

	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json prefix", ct)
	}

	var resp server.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON 404 body: %v", err)
	}
	if resp.Error.Code != "not_found" {
		t.Errorf("error.code = %q, want %q", resp.Error.Code, "not_found")
	}
	if resp.RequestID == "" {
		t.Error("expected non-empty request_id on 404 response")
	}
}

func TestGracefulShutdownDrainsInFlightRequest(t *testing.T) {
	logger := logging.New(io.Discard, slog.LevelInfo, "test")
	cfg := testConfig()
	cfg.HTTPShutdownTimeout = 2 * time.Second

	srv, err := server.New(cfg, logger, stubReadinessChecker{})
	if err != nil {
		t.Fatalf("server.New() unexpected error: %v", err)
	}

	inFlightStarted := make(chan struct{})
	releaseInFlight := make(chan struct{})

	srv.Engine().GET("/slow-test", func(c *gin.Context) {
		close(inFlightStarted)
		<-releaseInFlight
		c.JSON(http.StatusOK, gin.H{"done": true})
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- srv.Serve(ctx, ln)
	}()

	client := &http.Client{Timeout: 3 * time.Second}
	respCh := make(chan *http.Response, 1)
	reqErrCh := make(chan error, 1)
	go func() {
		resp, err := client.Get("http://" + ln.Addr().String() + "/slow-test")
		if err != nil {
			reqErrCh <- err
			return
		}
		respCh <- resp
	}()

	<-inFlightStarted

	// Trigger graceful shutdown while the /slow-test request is still active.
	cancel()

	select {
	case err := <-serveErrCh:
		t.Fatalf("server exited prematurely before in-flight request completed (err=%v)", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(releaseInFlight)

	select {
	case err := <-reqErrCh:
		t.Fatalf("in-flight HTTP request failed during graceful shutdown: %v", err)
	case resp := <-respCh:
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("in-flight response status = %d, want %d", resp.StatusCode, http.StatusOK)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for in-flight HTTP response")
	}

	select {
	case err := <-serveErrCh:
		if err != nil {
			t.Fatalf("Serve() returned error after graceful shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Serve() to finish after graceful shutdown")
	}
}

func TestServerConfiguresHTTPTimeoutsAndBindErrors(t *testing.T) {
	logger := logging.New(io.Discard, slog.LevelInfo, "test")
	cfg := testConfig()
	cfg.HTTPReadTimeout = 7 * time.Second
	cfg.HTTPWriteTimeout = 13 * time.Second
	cfg.HTTPIdleTimeout = 45 * time.Second

	srv, err := server.New(cfg, logger, stubReadinessChecker{})
	if err != nil {
		t.Fatalf("server.New() unexpected error: %v", err)
	}

	if srv.Addr() != cfg.HTTPAddr {
		t.Errorf("Addr() = %q, want %q", srv.Addr(), cfg.HTTPAddr)
	}
	readTimeout, writeTimeout, idleTimeout := srv.Timeouts()
	if readTimeout != 7*time.Second || writeTimeout != 13*time.Second || idleTimeout != 45*time.Second {
		t.Errorf("Timeouts() = (%v, %v, %v), want (7s, 13s, 45s)", readTimeout, writeTimeout, idleTimeout)
	}

	// Verify Run fails clearly when the target port is already occupied.
	occupiedLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}
	defer occupiedLn.Close()

	cfg.HTTPAddr = occupiedLn.Addr().String()
	busySrv, err := server.New(cfg, logger, stubReadinessChecker{})
	if err != nil {
		t.Fatalf("server.New() unexpected error: %v", err)
	}

	err = busySrv.Run(context.Background())
	if err == nil {
		t.Fatal("expected Run() to fail when address is already in use")
	}
}

func TestHealthReadyReturns503WhenDatabaseUnavailable(t *testing.T) {
	var logBuf bytes.Buffer
	logger := logging.New(&logBuf, slog.LevelInfo, "test")

	const leakedDBDetail = "postgres://user:secret-pass@internal-host:5432/arbah"
	srv, err := server.New(testConfig(), logger, stubReadinessChecker{
		err: errors.New(leakedDBDetail),
	})
	if err != nil {
		t.Fatalf("server.New() unexpected error: %v", err)
	}

	// /health/live must still return 200 even when PostgreSQL is unavailable.
	liveReq := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	liveRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(liveRec, liveReq)
	if liveRec.Code != http.StatusOK {
		t.Fatalf("GET /health/live status = %d, want %d", liveRec.Code, http.StatusOK)
	}

	// /health/ready must return 503 without exposing database errors or connection strings.
	readyReq := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	readyRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(readyRec, readyReq)
	if readyRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready status = %d, want %d", readyRec.Code, http.StatusServiceUnavailable)
	}

	ct := readyRec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json prefix", ct)
	}

	reqID := readyRec.Header().Get(middleware.RequestIDHeader)
	if reqID == "" {
		t.Fatalf("missing %s header on 503 response", middleware.RequestIDHeader)
	}

	if strings.Contains(readyRec.Body.String(), "secret-pass") || strings.Contains(readyRec.Body.String(), "internal-host") {
		t.Fatalf("503 response leaked internal database detail: %s", readyRec.Body.String())
	}

	var body server.HealthResponse
	if err := json.Unmarshal(readyRec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON 503 body: %v", err)
	}
	if body.Status != "unavailable" {
		t.Errorf("status = %q, want %q", body.Status, "unavailable")
	}
	if body.Check != "ready" {
		t.Errorf("check = %q, want %q", body.Check, "ready")
	}
	if body.RequestID != reqID {
		t.Errorf("request_id = %q, want %q", body.RequestID, reqID)
	}

	// Also verify nil readiness checker fails closed with 503.
	nilSrv, err := server.New(testConfig(), logger, nil)
	if err != nil {
		t.Fatalf("server.New(nil) unexpected error: %v", err)
	}
	nilRec := httptest.NewRecorder()
	nilSrv.Handler().ServeHTTP(nilRec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if nilRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready with nil checker status = %d, want %d", nilRec.Code, http.StatusServiceUnavailable)
	}
}
