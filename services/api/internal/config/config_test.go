package config_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
)

func mapLookup(values map[string]string) config.LookupFunc {
	return func(key string) (string, bool) {
		v, ok := values[key]
		return v, ok
	}
}

func TestLoadFromLookupDefaults(t *testing.T) {
	cfg, err := config.LoadFromLookup(mapLookup(map[string]string{}))
	if err != nil {
		t.Fatalf("LoadFromLookup() unexpected error: %v", err)
	}

	if cfg.Env != "development" {
		t.Errorf("Env = %q, want %q", cfg.Env, "development")
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8080")
	}
	if cfg.HTTPReadTimeout != 5*time.Second {
		t.Errorf("HTTPReadTimeout = %v, want %v", cfg.HTTPReadTimeout, 5*time.Second)
	}
	if cfg.HTTPWriteTimeout != 10*time.Second {
		t.Errorf("HTTPWriteTimeout = %v, want %v", cfg.HTTPWriteTimeout, 10*time.Second)
	}
	if cfg.HTTPIdleTimeout != 60*time.Second {
		t.Errorf("HTTPIdleTimeout = %v, want %v", cfg.HTTPIdleTimeout, 60*time.Second)
	}
	if cfg.HTTPShutdownTimeout != 10*time.Second {
		t.Errorf("HTTPShutdownTimeout = %v, want %v", cfg.HTTPShutdownTimeout, 10*time.Second)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelInfo)
	}
}

func TestLoadFromLookupOverrides(t *testing.T) {
	cfg, err := config.LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":               "production",
		"HTTP_ADDR":             "127.0.0.1:9090",
		"HTTP_READ_TIMEOUT":     "3s",
		"HTTP_WRITE_TIMEOUT":    "15s",
		"HTTP_IDLE_TIMEOUT":     "120s",
		"HTTP_SHUTDOWN_TIMEOUT": "20s",
		"LOG_LEVEL":             "WARN",
	}))
	if err != nil {
		t.Fatalf("LoadFromLookup() unexpected error: %v", err)
	}

	if cfg.Env != "production" {
		t.Errorf("Env = %q, want %q", cfg.Env, "production")
	}
	if cfg.HTTPAddr != "127.0.0.1:9090" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:9090")
	}
	if cfg.HTTPReadTimeout != 3*time.Second {
		t.Errorf("HTTPReadTimeout = %v, want %v", cfg.HTTPReadTimeout, 3*time.Second)
	}
	if cfg.HTTPWriteTimeout != 15*time.Second {
		t.Errorf("HTTPWriteTimeout = %v, want %v", cfg.HTTPWriteTimeout, 15*time.Second)
	}
	if cfg.HTTPIdleTimeout != 120*time.Second {
		t.Errorf("HTTPIdleTimeout = %v, want %v", cfg.HTTPIdleTimeout, 120*time.Second)
	}
	if cfg.HTTPShutdownTimeout != 20*time.Second {
		t.Errorf("HTTPShutdownTimeout = %v, want %v", cfg.HTTPShutdownTimeout, 20*time.Second)
	}
	if cfg.LogLevel != slog.LevelWarn {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelWarn)
	}
}

func TestLoadFromLookupValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantKey string
	}{
		{
			name:    "invalid APP_ENV",
			env:     map[string]string{"APP_ENV": "invalid-env"},
			wantKey: "APP_ENV",
		},
		{
			name:    "empty APP_ENV",
			env:     map[string]string{"APP_ENV": "   "},
			wantKey: "APP_ENV",
		},
		{
			name:    "invalid HTTP_ADDR missing port",
			env:     map[string]string{"HTTP_ADDR": "localhost"},
			wantKey: "HTTP_ADDR",
		},
		{
			name:    "invalid HTTP_ADDR out of range port",
			env:     map[string]string{"HTTP_ADDR": ":70000"},
			wantKey: "HTTP_ADDR",
		},
		{
			name:    "invalid HTTP_ADDR empty port",
			env:     map[string]string{"HTTP_ADDR": ":"},
			wantKey: "HTTP_ADDR",
		},
		{
			name:    "invalid HTTP_READ_TIMEOUT non-duration",
			env:     map[string]string{"HTTP_READ_TIMEOUT": "abc"},
			wantKey: "HTTP_READ_TIMEOUT",
		},
		{
			name:    "invalid HTTP_READ_TIMEOUT non-positive",
			env:     map[string]string{"HTTP_READ_TIMEOUT": "0s"},
			wantKey: "HTTP_READ_TIMEOUT",
		},
		{
			name:    "invalid HTTP_WRITE_TIMEOUT negative",
			env:     map[string]string{"HTTP_WRITE_TIMEOUT": "-5s"},
			wantKey: "HTTP_WRITE_TIMEOUT",
		},
		{
			name:    "invalid HTTP_IDLE_TIMEOUT zero",
			env:     map[string]string{"HTTP_IDLE_TIMEOUT": "0s"},
			wantKey: "HTTP_IDLE_TIMEOUT",
		},
		{
			name:    "invalid HTTP_SHUTDOWN_TIMEOUT negative",
			env:     map[string]string{"HTTP_SHUTDOWN_TIMEOUT": "-1s"},
			wantKey: "HTTP_SHUTDOWN_TIMEOUT",
		},
		{
			name:    "invalid LOG_LEVEL",
			env:     map[string]string{"LOG_LEVEL": "verbose"},
			wantKey: "LOG_LEVEL",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.LoadFromLookup(mapLookup(tc.env))
			if err == nil {
				t.Fatalf("LoadFromLookup() expected error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantKey) {
				t.Errorf("error %q should reference %q", err.Error(), tc.wantKey)
			}
			for _, v := range tc.env {
				trimmed := strings.TrimSpace(v)
				if len(trimmed) > 1 && strings.Contains(err.Error(), trimmed) {
					t.Errorf("error %q must not expose raw env value %q", err.Error(), trimmed)
				}
			}
		})
	}
}

func TestLoadFromProcessEnv(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("HTTP_ADDR", "127.0.0.1:0")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.Env != "test" {
		t.Errorf("Env = %q, want %q", cfg.Env, "test")
	}
	if cfg.HTTPAddr != "127.0.0.1:0" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:0")
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelDebug)
	}
}
