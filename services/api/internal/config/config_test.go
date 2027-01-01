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

func baseEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL": "postgres://arbah_dev_user:changeme@127.0.0.1:5432/arbah_dev?sslmode=disable",
	}
}

func TestLoadFromLookupDefaults(t *testing.T) {
	cfg, err := config.LoadFromLookup(mapLookup(baseEnv()))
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
	if cfg.Database.URL != baseEnv()["DATABASE_URL"] {
		t.Errorf("Database.URL = %q, want %q", cfg.Database.URL, baseEnv()["DATABASE_URL"])
	}
	if cfg.Database.MaxConns != 10 {
		t.Errorf("Database.MaxConns = %d, want 10", cfg.Database.MaxConns)
	}
	if cfg.Database.MinConns != 2 {
		t.Errorf("Database.MinConns = %d, want 2", cfg.Database.MinConns)
	}
	if cfg.Database.MaxConnLifetime != time.Hour {
		t.Errorf("Database.MaxConnLifetime = %v, want 1h", cfg.Database.MaxConnLifetime)
	}
	if cfg.Database.MaxConnIdleTime != 30*time.Minute {
		t.Errorf("Database.MaxConnIdleTime = %v, want 30m", cfg.Database.MaxConnIdleTime)
	}
	if cfg.Database.HealthCheckPeriod != time.Minute {
		t.Errorf("Database.HealthCheckPeriod = %v, want 1m", cfg.Database.HealthCheckPeriod)
	}
	if cfg.Auth.SessionCookieName != "arbah_session" {
		t.Errorf("Auth.SessionCookieName = %q, want arbah_session", cfg.Auth.SessionCookieName)
	}
	if cfg.Auth.SessionCookieSecure {
		t.Error("Auth.SessionCookieSecure = true in development, want false")
	}
	if cfg.Auth.SessionTTL != 24*time.Hour {
		t.Errorf("Auth.SessionTTL = %v, want 24h", cfg.Auth.SessionTTL)
	}
	if len(cfg.Auth.CSRFSecret) < 32 {
		t.Errorf("Auth.CSRFSecret length = %d, want >= 32", len(cfg.Auth.CSRFSecret))
	}
	if len(cfg.CORS.AllowedOrigins) != 3 {
		t.Errorf("CORS.AllowedOrigins = %v, want 3 default origins", cfg.CORS.AllowedOrigins)
	}
}

func TestLoadFromLookupOverrides(t *testing.T) {
	cfg, err := config.LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":                          "production",
		"HTTP_ADDR":                        "127.0.0.1:9090",
		"HTTP_READ_TIMEOUT":                "3s",
		"HTTP_WRITE_TIMEOUT":               "15s",
		"HTTP_IDLE_TIMEOUT":                "120s",
		"HTTP_SHUTDOWN_TIMEOUT":            "20s",
		"LOG_LEVEL":                        "WARN",
		"DATABASE_URL":                     "postgresql://app:secret@127.0.0.1:5432/arbah?sslmode=disable",
		"DB_POOL_MAX_CONNS":                "25",
		"DB_POOL_MIN_CONNS":                "5",
		"DB_POOL_MAX_CONN_LIFETIME":        "45m",
		"DB_POOL_MAX_CONN_IDLE_TIME":       "10m",
		"DB_HEALTH_CHECK_PERIOD":           "30s",
		"SESSION_COOKIE_NAME":              "custom_sess",
		"SESSION_COOKIE_SECURE":            "true",
		"SESSION_TTL":                      "12h",
		"SESSION_ACTIVITY_UPDATE_INTERVAL": "2m",
		"CSRF_COOKIE_NAME":                 "custom_csrf",
		"CSRF_SECRET":                      "12345678901234567890123456789012",
		"API_CORS_ALLOWED_ORIGINS":         "https://shop.example.com, https://admin.example.com",
		"AUTH_RATE_LIMIT_PER_MINUTE":       "20",
		"AUTH_RATE_LIMIT_BURST":            "8",
		"S3_PROVIDER":                      "r2",
		"S3_ENDPOINT":                      "https://acct.r2.cloudflarestorage.com",
		"S3_BUCKET":                        "arbah-prod-media",
		"S3_ACCESS_KEY_ID":                 "prod-key",
		"S3_SECRET_ACCESS_KEY":             "prod-secret",
		"MAIL_PROVIDER":                    "smtp",
		"MAIL_FROM_ADDRESS":                "no-reply@arbah.tn",
		"MAIL_BASE_URL":                    "https://admin.arbah.tn",
		"SMTP_HOST":                        "smtp.example.com",
		"SMTP_PORT":                        "587",
		"SMTP_TLS_MODE":                    "starttls",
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
	if cfg.Database.MaxConns != 25 {
		t.Errorf("Database.MaxConns = %d, want 25", cfg.Database.MaxConns)
	}
	if cfg.Database.MinConns != 5 {
		t.Errorf("Database.MinConns = %d, want 5", cfg.Database.MinConns)
	}
	if cfg.Database.MaxConnLifetime != 45*time.Minute {
		t.Errorf("Database.MaxConnLifetime = %v, want 45m", cfg.Database.MaxConnLifetime)
	}
	if cfg.Database.MaxConnIdleTime != 10*time.Minute {
		t.Errorf("Database.MaxConnIdleTime = %v, want 10m", cfg.Database.MaxConnIdleTime)
	}
	if cfg.Database.HealthCheckPeriod != 30*time.Second {
		t.Errorf("Database.HealthCheckPeriod = %v, want 30s", cfg.Database.HealthCheckPeriod)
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
			env:     map[string]string{"LOG_LEVEL": "verbose", "DATABASE_URL": baseEnv()["DATABASE_URL"]},
			wantKey: "LOG_LEVEL",
		},
		{
			name:    "missing DATABASE_URL",
			env:     map[string]string{},
			wantKey: "DATABASE_URL",
		},
		{
			name:    "invalid DATABASE_URL scheme",
			env:     map[string]string{"DATABASE_URL": "mysql://user:secret-pass@localhost:3306/db"},
			wantKey: "DATABASE_URL",
		},
		{
			name:    "invalid DB_POOL_MAX_CONNS zero",
			env:     map[string]string{"DATABASE_URL": baseEnv()["DATABASE_URL"], "DB_POOL_MAX_CONNS": "0"},
			wantKey: "DB_POOL_MAX_CONNS",
		},
		{
			name:    "invalid DB_POOL_MIN_CONNS negative",
			env:     map[string]string{"DATABASE_URL": baseEnv()["DATABASE_URL"], "DB_POOL_MIN_CONNS": "-1"},
			wantKey: "DB_POOL_MIN_CONNS",
		},
		{
			name:    "invalid DB_POOL_MIN_CONNS greater than max",
			env:     map[string]string{"DATABASE_URL": baseEnv()["DATABASE_URL"], "DB_POOL_MAX_CONNS": "4", "DB_POOL_MIN_CONNS": "5"},
			wantKey: "DB_POOL_MIN_CONNS",
		},
		{
			name:    "invalid DB_POOL_MAX_CONN_LIFETIME zero",
			env:     map[string]string{"DATABASE_URL": baseEnv()["DATABASE_URL"], "DB_POOL_MAX_CONN_LIFETIME": "0s"},
			wantKey: "DB_POOL_MAX_CONN_LIFETIME",
		},
		{
			name:    "invalid DB_POOL_MAX_CONN_IDLE_TIME negative",
			env:     map[string]string{"DATABASE_URL": baseEnv()["DATABASE_URL"], "DB_POOL_MAX_CONN_IDLE_TIME": "-1m"},
			wantKey: "DB_POOL_MAX_CONN_IDLE_TIME",
		},
		{
			name:    "invalid DB_HEALTH_CHECK_PERIOD invalid",
			env:     map[string]string{"DATABASE_URL": baseEnv()["DATABASE_URL"], "DB_HEALTH_CHECK_PERIOD": "not-a-duration"},
			wantKey: "DB_HEALTH_CHECK_PERIOD",
		},
		{
			name:    "production requires SESSION_COOKIE_SECURE true",
			env:     map[string]string{"APP_ENV": "production", "SESSION_COOKIE_SECURE": "false", "CSRF_SECRET": "12345678901234567890123456789012"},
			wantKey: "SESSION_COOKIE_SECURE",
		},
		{
			name:    "production requires CSRF_SECRET",
			env:     map[string]string{"APP_ENV": "production"},
			wantKey: "CSRF_SECRET",
		},
		{
			name:    "short CSRF_SECRET rejected",
			env:     map[string]string{"CSRF_SECRET": "too-short-secret-value"},
			wantKey: "CSRF_SECRET",
		},
		{
			name:    "wildcard CORS origin rejected",
			env:     map[string]string{"API_CORS_ALLOWED_ORIGINS": "*"},
			wantKey: "API_CORS_ALLOWED_ORIGINS",
		},
		{
			name:    "invalid CORS origin scheme rejected",
			env:     map[string]string{"API_CORS_ALLOWED_ORIGINS": "ftp://bad.example.com"},
			wantKey: "API_CORS_ALLOWED_ORIGINS",
		},
		{
			name:    "invalid AUTH_RATE_LIMIT_PER_MINUTE",
			env:     map[string]string{"AUTH_RATE_LIMIT_PER_MINUTE": "0"},
			wantKey: "AUTH_RATE_LIMIT_PER_MINUTE",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			envMap := tc.env
			if tc.name != "missing DATABASE_URL" && tc.wantKey != "DATABASE_URL" {
				if _, ok := envMap["DATABASE_URL"]; !ok {
					merged := baseEnv()
					for k, v := range envMap {
						merged[k] = v
					}
					envMap = merged
				}
			}
			_, err := config.LoadFromLookup(mapLookup(envMap))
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
	t.Setenv("DATABASE_URL", baseEnv()["DATABASE_URL"])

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

func TestLoadTrustedProxiesAndDomains(t *testing.T) {
	t.Run("parses valid TRUSTED_PROXIES and domain overrides", func(t *testing.T) {
		env := baseEnv()
		env["TRUSTED_PROXIES"] = "127.0.0.1, ::1, 10.0.0.0/8"
		env["DOMAIN_VERIFICATION_TTL"] = "48h"
		env["PUBLIC_RESOLUTION_CACHE_TTL"] = "2m"
		env["DOMAIN_VERIFY_RATE_LIMIT_PER_MINUTE"] = "20"
		env["DOMAIN_VERIFY_RATE_LIMIT_BURST"] = "10"

		cfg, err := config.LoadFromLookup(mapLookup(env))
		if err != nil {
			t.Fatalf("LoadFromLookup() error: %v", err)
		}
		if len(cfg.TrustedProxies) != 3 {
			t.Fatalf("TrustedProxies = %v, want 3 entries", cfg.TrustedProxies)
		}
		if cfg.Domains.VerificationTTL != 48*time.Hour {
			t.Errorf("VerificationTTL = %v, want 48h", cfg.Domains.VerificationTTL)
		}
		if cfg.Domains.PublicResolutionCacheTTL != 2*time.Minute {
			t.Errorf("PublicResolutionCacheTTL = %v, want 2m", cfg.Domains.PublicResolutionCacheTTL)
		}
		if cfg.Domains.VerifyRateLimitPerMinute != 20 || cfg.Domains.VerifyRateLimitBurst != 10 {
			t.Errorf("VerifyRateLimit = (%d, %d), want (20, 10)", cfg.Domains.VerifyRateLimitPerMinute, cfg.Domains.VerifyRateLimitBurst)
		}
	})

	t.Run("rejects invalid TRUSTED_PROXIES", func(t *testing.T) {
		env := baseEnv()
		env["TRUSTED_PROXIES"] = "not-an-ip"

		if _, err := config.LoadFromLookup(mapLookup(env)); err == nil {
			t.Fatal("expected error for invalid TRUSTED_PROXIES")
		}
	})
}

func TestLoadStorageConfig(t *testing.T) {
	t.Run("loads MinIO and Cloudflare R2 storage settings", func(t *testing.T) {
		env := baseEnv()
		env["S3_PROVIDER"] = "r2"
		env["S3_ENDPOINT"] = "https://acct.r2.cloudflarestorage.com/"
		env["S3_BUCKET"] = "arbah-media"
		env["S3_ACCESS_KEY_ID"] = "key"
		env["S3_SECRET_ACCESS_KEY"] = "secret"
		env["S3_PRESIGN_TTL"] = "10m"
		env["MEDIA_MAX_FILE_SIZE_BYTES"] = "5242880"

		cfg, err := config.LoadFromLookup(mapLookup(env))
		if err != nil {
			t.Fatalf("LoadFromLookup() error: %v", err)
		}
		if !cfg.Storage.IsConfigured() {
			t.Fatal("expected Storage.IsConfigured() to be true")
		}
		if cfg.Storage.Region != "auto" || cfg.Storage.UsePathStyle {
			t.Errorf("expected R2 defaults (region=auto, pathStyle=false), got (%q, %v)", cfg.Storage.Region, cfg.Storage.UsePathStyle)
		}
		if cfg.Storage.Endpoint != "https://acct.r2.cloudflarestorage.com" {
			t.Errorf("Endpoint = %q", cfg.Storage.Endpoint)
		}
		if cfg.Storage.PresignTTL != 10*time.Minute || cfg.Storage.MaxFileSizeBytes != 5242880 {
			t.Errorf("unexpected PresignTTL/MaxFileSizeBytes: %+v", cfg.Storage)
		}
	})

	t.Run("requires S3 storage credentials in production", func(t *testing.T) {
		env := baseEnv()
		env["APP_ENV"] = "production"
		env["SESSION_COOKIE_SECURE"] = "true"
		env["CSRF_SECRET"] = strings.Repeat("a", 32)

		if _, err := config.LoadFromLookup(mapLookup(env)); err == nil || !strings.Contains(err.Error(), "S3_ENDPOINT") {
			t.Fatalf("expected S3_ENDPOINT error in production, got %v", err)
		}
	})
}

func TestLoadCartConfig(t *testing.T) {
	t.Run("loads defaults and overrides for cart cookie and expiration", func(t *testing.T) {
		env := baseEnv()
		env["CART_COOKIE_NAME"] = "custom_cart"
		env["CART_TTL"] = "72h"
		env["CART_CLEANUP_RETENTION"] = "24h"

		cfg, err := config.LoadFromLookup(mapLookup(env))
		if err != nil {
			t.Fatalf("LoadFromLookup() error: %v", err)
		}
		if cfg.Cart.CookieName != "custom_cart" {
			t.Errorf("CookieName = %q, want custom_cart", cfg.Cart.CookieName)
		}
		if cfg.Cart.TTL != 72*time.Hour {
			t.Errorf("TTL = %v, want 72h", cfg.Cart.TTL)
		}
		if cfg.Cart.CleanupRetention != 24*time.Hour {
			t.Errorf("CleanupRetention = %v, want 24h", cfg.Cart.CleanupRetention)
		}
	})

	t.Run("requires CART_COOKIE_SECURE in production and validates CART_TTL", func(t *testing.T) {
		env := baseEnv()
		env["APP_ENV"] = "production"
		env["SESSION_COOKIE_SECURE"] = "true"
		env["CART_COOKIE_SECURE"] = "false"
		env["CSRF_SECRET"] = strings.Repeat("a", 32)
		env["S3_ENDPOINT"] = "https://acct.r2.cloudflarestorage.com"
		env["S3_BUCKET"] = "arbah-media"
		env["S3_ACCESS_KEY_ID"] = "key"
		env["S3_SECRET_ACCESS_KEY"] = "secret"
		env["MAIL_PROVIDER"] = "smtp"
		env["MAIL_FROM_ADDRESS"] = "no-reply@arbah.tn"
		env["MAIL_BASE_URL"] = "https://admin.arbah.tn"
		env["SMTP_HOST"] = "smtp.example.com"
		env["SMTP_TLS_MODE"] = "starttls"

		if _, err := config.LoadFromLookup(mapLookup(env)); err == nil || !strings.Contains(err.Error(), "CART_COOKIE_SECURE") {
			t.Fatalf("expected CART_COOKIE_SECURE error, got %v", err)
		}

		env["CART_COOKIE_SECURE"] = "true"
		env["CART_TTL"] = "10s"
		if _, err := config.LoadFromLookup(mapLookup(env)); err == nil || !strings.Contains(err.Error(), "CART_TTL") {
			t.Fatalf("expected CART_TTL error, got %v", err)
		}
	})
}

func TestLoadOrderConfig(t *testing.T) {
	env := baseEnv()
	env["ORDERS_LOOKUP_RATE_LIMIT_PER_MINUTE"] = "40"
	env["ORDERS_LOOKUP_RATE_LIMIT_BURST"] = "15"

	cfg, err := config.LoadFromLookup(mapLookup(env))
	if err != nil {
		t.Fatalf("LoadFromLookup() error: %v", err)
	}
	if cfg.Orders.LookupRateLimitPerMinute != 40 || cfg.Orders.LookupRateLimitBurst != 15 {
		t.Errorf("Orders rate limit = (%d, %d), want (40, 15)", cfg.Orders.LookupRateLimitPerMinute, cfg.Orders.LookupRateLimitBurst)
	}
}

func TestLoadMailConfig(t *testing.T) {
	t.Run("defaults to disabled in development", func(t *testing.T) {
		cfg, err := config.LoadFromLookup(mapLookup(baseEnv()))
		if err != nil {
			t.Fatalf("LoadFromLookup() error: %v", err)
		}
		if cfg.Mail.Provider != "disabled" {
			t.Errorf("Mail.Provider = %q, want disabled", cfg.Mail.Provider)
		}
		if cfg.Mail.SMTPTLSMode != "none" {
			t.Errorf("Mail.SMTPTLSMode = %q, want none in dev", cfg.Mail.SMTPTLSMode)
		}
	})

	t.Run("fails fast in production without smtp, tls, and https base url", func(t *testing.T) {
		env := baseEnv()
		env["APP_ENV"] = "production"
		env["SESSION_COOKIE_SECURE"] = "true"
		env["CSRF_SECRET"] = strings.Repeat("a", 32)
		env["S3_ENDPOINT"] = "https://acct.r2.cloudflarestorage.com"
		env["S3_BUCKET"] = "arbah-media"
		env["S3_ACCESS_KEY_ID"] = "key"
		env["S3_SECRET_ACCESS_KEY"] = "secret"

		_, err := config.LoadFromLookup(mapLookup(env))
		if err == nil || !strings.Contains(err.Error(), "MAIL_PROVIDER") || !strings.Contains(err.Error(), "MAIL_BASE_URL") {
			t.Fatalf("expected production mail validation errors, got %v", err)
		}

		env["MAIL_PROVIDER"] = "smtp"
		env["SMTP_HOST"] = "smtp.example.com"
		env["SMTP_TLS_MODE"] = "none"
		env["MAIL_BASE_URL"] = "http://admin.arbah.tn"
		_, err = config.LoadFromLookup(mapLookup(env))
		if err == nil || !strings.Contains(err.Error(), "SMTP_TLS_MODE") || !strings.Contains(err.Error(), "MAIL_BASE_URL") {
			t.Fatalf("expected tls and https errors, got %v", err)
		}

		env["SMTP_TLS_MODE"] = "starttls"
		env["MAIL_BASE_URL"] = "https://admin.arbah.tn"
		cfg, err := config.LoadFromLookup(mapLookup(env))
		if err != nil {
			t.Fatalf("expected valid production mail config, got %v", err)
		}
		if cfg.Mail.Provider != "smtp" || cfg.Mail.SMTPPort != 587 {
			t.Errorf("unexpected mail config: %+v", cfg.Mail)
		}
	})

	t.Run("rejects invalid MAIL_PROVIDER and missing SMTP_HOST", func(t *testing.T) {
		env := baseEnv()
		env["MAIL_PROVIDER"] = "magic"
		if _, err := config.LoadFromLookup(mapLookup(env)); err == nil || !strings.Contains(err.Error(), "MAIL_PROVIDER") {
			t.Fatalf("expected MAIL_PROVIDER error, got %v", err)
		}
		env["MAIL_PROVIDER"] = "smtp"
		if _, err := config.LoadFromLookup(mapLookup(env)); err == nil || !strings.Contains(err.Error(), "SMTP_HOST") {
			t.Fatalf("expected SMTP_HOST error, got %v", err)
		}
	})

	t.Run("allows MAIL_PROVIDER=disabled in staging for API while keeping CSRF and S3 required", func(t *testing.T) {
		env := baseEnv()
		env["APP_ENV"] = "staging"
		env["SESSION_COOKIE_SECURE"] = "true"
		env["CART_COOKIE_SECURE"] = "true"
		env["CSRF_SECRET"] = strings.Repeat("s", 32)
		env["S3_ENDPOINT"] = "http://minio:9000"
		env["S3_BUCKET"] = "arbah-staging-media"
		env["S3_ACCESS_KEY_ID"] = "key"
		env["S3_SECRET_ACCESS_KEY"] = "secret"
		env["MAIL_PROVIDER"] = "disabled"

		cfg, err := config.LoadFromLookup(mapLookup(env))
		if err != nil {
			t.Fatalf("expected valid staging API config with disabled mail, got %v", err)
		}
		if cfg.Env != "staging" || cfg.Mail.Provider != "disabled" {
			t.Errorf("unexpected staging config: env=%q mail=%q", cfg.Env, cfg.Mail.Provider)
		}

		delete(env, "CSRF_SECRET")
		if _, err := config.LoadFromLookup(mapLookup(env)); err == nil || !strings.Contains(err.Error(), "CSRF_SECRET") {
			t.Fatalf("expected CSRF_SECRET error in staging API config, got %v", err)
		}
	})

	t.Run("worker config skips SMTP and CSRF requirements in production and staging while requiring S3", func(t *testing.T) {
		for _, appEnv := range []string{"production", "staging"} {
			env := baseEnv()
			env["APP_ENV"] = appEnv
			env["S3_ENDPOINT"] = "http://minio:9000"
			env["S3_BUCKET"] = "arbah-media"
			env["S3_ACCESS_KEY_ID"] = "key"
			env["S3_SECRET_ACCESS_KEY"] = "secret"

			cfg, err := config.LoadFromLookupWithOptions(mapLookup(env), config.WorkerLoadOptions())
			if err != nil {
				t.Fatalf("expected valid worker config in %s without SMTP/CSRF, got %v", appEnv, err)
			}
			if cfg.Env != appEnv {
				t.Errorf("Env = %q, want %q", cfg.Env, appEnv)
			}

			delete(env, "S3_BUCKET")
			if _, err := config.LoadFromLookupWithOptions(mapLookup(env), config.WorkerLoadOptions()); err == nil || !strings.Contains(err.Error(), "S3_BUCKET") {
				t.Fatalf("expected S3_BUCKET error for worker in %s, got %v", appEnv, err)
			}
		}
	})
}
