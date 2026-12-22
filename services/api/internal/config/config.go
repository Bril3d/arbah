// Package config loads and validates typed API runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultEnv                 = "development"
	defaultHTTPAddr            = ":8080"
	defaultHTTPReadTimeout     = 5 * time.Second
	defaultHTTPWriteTimeout    = 10 * time.Second
	defaultHTTPIdleTimeout     = 60 * time.Second
	defaultHTTPShutdownTimeout = 10 * time.Second
	defaultLogLevel            = slog.LevelInfo

	defaultDBPoolMaxConns        int32 = 10
	defaultDBPoolMinConns        int32 = 2
	defaultDBPoolMaxConnLifetime       = time.Hour
	defaultDBPoolMaxConnIdleTime       = 30 * time.Minute
	defaultDBHealthCheckPeriod         = time.Minute
)

// LookupFunc resolves an environment variable by name, matching os.LookupEnv.
type LookupFunc func(string) (string, bool)

// DatabaseConfig holds validated PostgreSQL connection and pool settings.
type DatabaseConfig struct {
	URL               string
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration
}

// Config holds validated runtime settings for the API server.
type Config struct {
	Env                 string
	HTTPAddr            string
	HTTPReadTimeout     time.Duration
	HTTPWriteTimeout    time.Duration
	HTTPIdleTimeout     time.Duration
	HTTPShutdownTimeout time.Duration
	LogLevel            slog.Level
	Database            DatabaseConfig
}

// Load reads and validates configuration from process environment variables.
func Load() (Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

// LoadFromLookup reads and validates configuration using the provided lookup function.
func LoadFromLookup(lookup LookupFunc) (Config, error) {
	if lookup == nil {
		return Config{}, errors.New("config lookup function is required")
	}

	cfg := Config{
		Env:                 defaultEnv,
		HTTPAddr:            defaultHTTPAddr,
		HTTPReadTimeout:     defaultHTTPReadTimeout,
		HTTPWriteTimeout:    defaultHTTPWriteTimeout,
		HTTPIdleTimeout:     defaultHTTPIdleTimeout,
		HTTPShutdownTimeout: defaultHTTPShutdownTimeout,
		LogLevel:            defaultLogLevel,
		Database: DatabaseConfig{
			MaxConns:          defaultDBPoolMaxConns,
			MinConns:          defaultDBPoolMinConns,
			MaxConnLifetime:   defaultDBPoolMaxConnLifetime,
			MaxConnIdleTime:   defaultDBPoolMaxConnIdleTime,
			HealthCheckPeriod: defaultDBHealthCheckPeriod,
		},
	}

	var errs []error

	if raw, ok := lookup("APP_ENV"); ok {
		env, err := parseEnv(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Env = env
		}
	}

	if raw, ok := lookup("HTTP_ADDR"); ok {
		addr, err := parseHTTPAddr(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPAddr = addr
		}
	}

	if raw, ok := lookup("HTTP_READ_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_READ_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPReadTimeout = d
		}
	}

	if raw, ok := lookup("HTTP_WRITE_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_WRITE_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPWriteTimeout = d
		}
	}

	if raw, ok := lookup("HTTP_IDLE_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_IDLE_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPIdleTimeout = d
		}
	}

	if raw, ok := lookup("HTTP_SHUTDOWN_TIMEOUT"); ok {
		d, err := parsePositiveDuration("HTTP_SHUTDOWN_TIMEOUT", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTPShutdownTimeout = d
		}
	}

	if raw, ok := lookup("LOG_LEVEL"); ok {
		lvl, err := parseLogLevel(raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.LogLevel = lvl
		}
	}

	if raw, ok := lookup("DATABASE_URL"); !ok {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	} else if dbURL, err := parseDatabaseURL(raw); err != nil {
		errs = append(errs, err)
	} else {
		cfg.Database.URL = dbURL
	}

	if raw, ok := lookup("DB_POOL_MAX_CONNS"); ok {
		n, err := parseInt32Range("DB_POOL_MAX_CONNS", raw, 1, math.MaxInt32)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MaxConns = n
		}
	}

	if raw, ok := lookup("DB_POOL_MIN_CONNS"); ok {
		n, err := parseInt32Range("DB_POOL_MIN_CONNS", raw, 0, math.MaxInt32)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MinConns = n
		}
	}

	if cfg.Database.MinConns > cfg.Database.MaxConns {
		errs = append(errs, errors.New("DB_POOL_MIN_CONNS must not exceed DB_POOL_MAX_CONNS"))
	}

	if raw, ok := lookup("DB_POOL_MAX_CONN_LIFETIME"); ok {
		d, err := parsePositiveDuration("DB_POOL_MAX_CONN_LIFETIME", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MaxConnLifetime = d
		}
	}

	if raw, ok := lookup("DB_POOL_MAX_CONN_IDLE_TIME"); ok {
		d, err := parsePositiveDuration("DB_POOL_MAX_CONN_IDLE_TIME", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.MaxConnIdleTime = d
		}
	}

	if raw, ok := lookup("DB_HEALTH_CHECK_PERIOD"); ok {
		d, err := parsePositiveDuration("DB_HEALTH_CHECK_PERIOD", raw)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Database.HealthCheckPeriod = d
		}
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}

	return cfg, nil
}

func parseEnv(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "development", "test", "staging", "production":
		return v, nil
	default:
		return "", errors.New("APP_ENV must be one of development, test, staging, production")
	}
}

func parseHTTPAddr(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", errors.New("HTTP_ADDR must not be empty")
	}

	_, portStr, err := net.SplitHostPort(v)
	if err != nil {
		return "", errors.New("HTTP_ADDR must be a valid host:port address")
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port < 0 || port > 65535 {
		return "", errors.New("HTTP_ADDR must specify a valid port between 0 and 65535")
	}

	return v, nil
}

func parsePositiveDuration(name, raw string) (time.Duration, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return 0, fmt.Errorf("%s must not be empty", name)
	}

	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration", name)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", name)
	}

	return d, nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, errors.New("LOG_LEVEL must be one of debug, info, warn, error")
	}
}

func parseDatabaseURL(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", errors.New("DATABASE_URL must not be empty")
	}

	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", errors.New("DATABASE_URL must be a valid postgres:// or postgresql:// URL")
	}

	return v, nil
}

func parseInt32Range(name, raw string, minVal, maxVal int32) (int32, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return 0, fmt.Errorf("%s must not be empty", name)
	}

	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid integer", name)
	}
	if int32(n) < minVal || int32(n) > maxVal {
		return 0, fmt.Errorf("%s must be between %d and %d", name, minVal, maxVal)
	}

	return int32(n), nil
}
