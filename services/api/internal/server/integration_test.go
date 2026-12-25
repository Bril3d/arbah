//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIntegrationServerReadinessWithPostgreSQL(t *testing.T) {
	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run server integration tests")
	}
	parsed, err := pgxpool.ParseConfig(testURL)
	if err != nil || !strings.Contains(strings.ToLower(parsed.ConnConfig.Database), "test") {
		t.Fatal("TEST_DATABASE_URL must point to a dedicated test database")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := database.New(ctx, database.Config{
		URL:               testURL,
		MaxConns:          5,
		MinConns:          1,
		MaxConnLifetime:   30 * time.Minute,
		MaxConnIdleTime:   10 * time.Minute,
		HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("database.New() failed: %v", err)
	}
	t.Cleanup(db.Close)

	logger := logging.New(io.Discard, slog.LevelInfo, "test")
	srv, err := server.New(testConfig(), logger, db)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}

	// Ready while DB is up.
	recOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("GET /health/ready status = %d, want %d", recOK.Code, http.StatusOK)
	}

	// Live must still return 200 and Ready must return 503 after pool closes.
	db.Close()

	recLive := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recLive, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if recLive.Code != http.StatusOK {
		t.Fatalf("GET /health/live after pool close = %d, want %d", recLive.Code, http.StatusOK)
	}

	recUnavailable := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recUnavailable, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if recUnavailable.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready after pool close = %d, want %d", recUnavailable.Code, http.StatusServiceUnavailable)
	}

	var body server.HealthResponse
	if err := json.Unmarshal(recUnavailable.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON 503 body: %v", err)
	}
	if body.Status != "unavailable" {
		t.Errorf("status = %q, want %q", body.Status, "unavailable")
	}
}
