package logging_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
)

func TestNewStructuredJSONLogger(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.New(&buf, slog.LevelInfo, "test")

	logger.Debug("debug ignored")
	if buf.Len() != 0 {
		t.Fatalf("expected debug log to be filtered at info level, got %q", buf.String())
	}

	logger.Info("server started", slog.String("addr", ":8080"))

	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("expected valid JSON log line, got error: %v (raw: %q)", err, buf.String())
	}

	if record["msg"] != "server started" {
		t.Errorf("msg = %v, want %q", record["msg"], "server started")
	}
	if record["level"] != "INFO" {
		t.Errorf("level = %v, want %q", record["level"], "INFO")
	}
	if record["service"] != "arbah-api" {
		t.Errorf("service = %v, want %q", record["service"], "arbah-api")
	}
	if record["env"] != "test" {
		t.Errorf("env = %v, want %q", record["env"], "test")
	}
	if record["addr"] != ":8080" {
		t.Errorf("addr = %v, want %q", record["addr"], ":8080")
	}
}
