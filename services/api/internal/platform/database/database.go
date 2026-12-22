// Package database manages the PostgreSQL pgxpool connection pool lifecycle and connectivity validation.
package database

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultConnectTimeout   = 5 * time.Second
	defaultPingTimeout      = 5 * time.Second
	defaultReadinessTimeout = 2 * time.Second
)

// Config holds PostgreSQL connection and pool settings.
type Config struct {
	URL               string
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration
}

// DB wraps a pgxpool.Pool with explicit initialization, bounded ping checks, and clean shutdown.
type DB struct {
	pool *pgxpool.Pool
}

// BuildPoolConfig parses and validates cfg into a configured *pgxpool.Config without exposing credentials.
func BuildPoolConfig(cfg Config) (*pgxpool.Config, error) {
	rawURL := strings.TrimSpace(cfg.URL)
	if rawURL == "" {
		return nil, errors.New("database: DATABASE_URL must not be empty")
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Host == "" || (parsedURL.Scheme != "postgres" && parsedURL.Scheme != "postgresql") {
		return nil, errors.New("database: invalid DATABASE_URL")
	}

	if cfg.MaxConns < 1 {
		return nil, errors.New("database: max connections must be at least 1")
	}
	if cfg.MinConns < 0 {
		return nil, errors.New("database: min connections must be non-negative")
	}
	if cfg.MinConns > cfg.MaxConns {
		return nil, errors.New("database: min connections cannot exceed max connections")
	}
	if cfg.MaxConnLifetime <= 0 {
		return nil, errors.New("database: max connection lifetime must be greater than zero")
	}
	if cfg.MaxConnIdleTime <= 0 {
		return nil, errors.New("database: max connection idle time must be greater than zero")
	}
	if cfg.HealthCheckPeriod <= 0 {
		return nil, errors.New("database: health check period must be greater than zero")
	}

	poolCfg, err := pgxpool.ParseConfig(rawURL)
	if err != nil {
		return nil, errors.New("database: invalid DATABASE_URL parameters")
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolCfg.HealthCheckPeriod = cfg.HealthCheckPeriod
	if poolCfg.ConnConfig.ConnectTimeout == 0 || poolCfg.ConnConfig.ConnectTimeout > defaultConnectTimeout {
		poolCfg.ConnConfig.ConnectTimeout = defaultConnectTimeout
	}

	return poolCfg, nil
}

// New initializes a pgxpool connection pool and validates PostgreSQL connectivity with a bounded ping.
func New(ctx context.Context, cfg Config) (*DB, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	poolCfg, err := BuildPoolConfig(cfg)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, errors.New("database: failed to create connection pool")
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultPingTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database: initial connectivity check failed: %w", err)
	}

	return &DB{pool: pool}, nil
}

// Ping verifies PostgreSQL connectivity using ctx (applying a bounded timeout if ctx has no deadline).
func (db *DB) Ping(ctx context.Context) error {
	if db == nil || db.pool == nil {
		return errors.New("database: connection pool is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultReadinessTimeout)
		defer cancel()
	}

	if err := db.pool.Ping(ctx); err != nil {
		return fmt.Errorf("database: ping failed: %w", err)
	}
	return nil
}

// Pool returns the underlying *pgxpool.Pool for database operations.
func (db *DB) Pool() *pgxpool.Pool {
	if db == nil {
		return nil
	}
	return db.pool
}

// Close releases all pooled PostgreSQL connections and stops background pool workers.
func (db *DB) Close() {
	if db == nil || db.pool == nil {
		return
	}
	db.pool.Close()
}
