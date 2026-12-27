package cache

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	defaultDialTimeout  = 2 * time.Second
	defaultReadTimeout  = 500 * time.Millisecond
	defaultWriteTimeout = 500 * time.Millisecond
	defaultPoolSize     = 16
	defaultMinIdleConns = 2
	// Keep generation counters alive well beyond item TTLs so an idle counter doesn't flap unexpectedly.
	// If Redis evicts/restarts, counters reset to 0 and all data keys are also gone anyway.
	versionKeyTTL = 30 * 24 * time.Hour
)

// RedisConfig holds validated connection and pool settings for RedisCache.
type RedisConfig struct {
	URL          string
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
	MinIdleConns int
}

// RedisCache implements Cache backed by go-redis/v9.
type RedisCache struct {
	client *redis.Client
}

// NewRedisCache parses cfg.URL and constructs a Redis client pool without failing if Redis
// is temporarily unreachable at startup (callers may Ping separately to record health metrics).
func NewRedisCache(cfg RedisConfig) (*RedisCache, error) {
	rawURL := strings.TrimSpace(cfg.URL)
	if rawURL == "" {
		return nil, errors.New("cache: redis URL is required")
	}
	opts, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("cache: parse redis URL: %w", err)
	}

	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = defaultDialTimeout
	}
	if cfg.ReadTimeout <= 0 {
		cfg.ReadTimeout = defaultReadTimeout
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = defaultWriteTimeout
	}
	if cfg.PoolSize <= 0 {
		cfg.PoolSize = defaultPoolSize
	}
	if cfg.MinIdleConns < 0 {
		cfg.MinIdleConns = defaultMinIdleConns
	}
	if cfg.MinIdleConns > cfg.PoolSize {
		cfg.MinIdleConns = cfg.PoolSize
	}

	opts.DialTimeout = cfg.DialTimeout
	opts.ReadTimeout = cfg.ReadTimeout
	opts.WriteTimeout = cfg.WriteTimeout
	opts.PoolSize = cfg.PoolSize
	opts.MinIdleConns = cfg.MinIdleConns
	// Keep retry budgets tight so Redis outages fail fast to PostgreSQL.
	opts.MaxRetries = 1
	opts.MinRetryBackoff = 15 * time.Millisecond
	opts.MaxRetryBackoff = 50 * time.Millisecond

	return &RedisCache{client: redis.NewClient(opts)}, nil
}

// Get fetches raw cached bytes for key.
func (r *RedisCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if r == nil || r.client == nil {
		return nil, false, nil
	}
	val, err := r.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return val, true, nil
}

// Set stores raw bytes under key with ttl.
func (r *RedisCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if r == nil || r.client == nil || ttl <= 0 {
		return nil
	}
	return r.client.Set(ctx, key, val, ttl).Err()
}

// Delete removes explicit keys without using KEYS or SCAN.
func (r *RedisCache) Delete(ctx context.Context, keys ...string) error {
	if r == nil || r.client == nil || len(keys) == 0 {
		return nil
	}
	return r.client.Unlink(ctx, keys...).Err()
}

// GetVersion reads a numeric generation counter key (returning 0 when absent).
func (r *RedisCache) GetVersion(ctx context.Context, key string) (uint64, error) {
	if r == nil || r.client == nil {
		return 0, nil
	}
	raw, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0, nil
		}
		return 0, err
	}
	ver, parseErr := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if parseErr != nil {
		return 0, parseErr
	}
	return ver, nil
}

// IncrVersion atomically increments a store-scoped generation counter key and refreshes its TTL.
func (r *RedisCache) IncrVersion(ctx context.Context, key string) (uint64, error) {
	if r == nil || r.client == nil {
		return 0, nil
	}
	pipe := r.client.TxPipeline()
	incrCmd := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, versionKeyTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return uint64(incrCmd.Val()), nil
}

// Ping verifies connectivity to Redis.
func (r *RedisCache) Ping(ctx context.Context) error {
	if r == nil || r.client == nil {
		return errors.New("cache: redis client not initialized")
	}
	return r.client.Ping(ctx).Err()
}

// Enabled reports true because RedisCache is active.
func (r *RedisCache) Enabled() bool {
	return r != nil && r.client != nil
}

// Close closes the underlying Redis connection pool.
func (r *RedisCache) Close() error {
	if r == nil || r.client == nil {
		return nil
	}
	return r.client.Close()
}
