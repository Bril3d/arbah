// Package cache provides a disposable, tenant/store-scoped cache-aside abstraction
// backed by Redis in runtime deployments, with singleflight stampede protection,
// TTL jitter, canonical key hashing, and graceful fallback to PostgreSQL.
package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	// DefaultKeyPrefix namespaces all Arbah cache keys to avoid collisions on shared Redis instances.
	DefaultKeyPrefix = "arbah"
	// KeySchemaVersion bumps cache key structure cleanly on breaking payload changes.
	KeySchemaVersion = "v1"
	// DefaultJitterFraction adds ±10% jitter to TTLs to prevent synchronized expiry stampedes.
	DefaultJitterFraction = 0.10
	// DefaultLoaderTimeout bounds coalesced singleflight loader execution when detached from caller cancellation.
	DefaultLoaderTimeout = 10 * time.Second
	// DefaultWriteTimeout bounds best-effort cache population after a DB miss.
	DefaultWriteTimeout = 250 * time.Millisecond
)

var safeSegmentRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// ErrInvalidKey indicates a cache key prefix, scope, or store ID contains disallowed characters.
var ErrInvalidKey = errors.New("cache: invalid key segment")

// MetricsObserver receives low-cardinality cache telemetry events.
// Implementations must never record tenant IDs, store IDs, slugs, or raw keys as metric labels.
type MetricsObserver interface {
	ObserveCacheOutcome(cacheName, outcome string)
	ObserveCacheOpDuration(cacheName, op string, dur time.Duration)
	ObserveCacheInvalidation(cacheName string)
	SetCacheUp(up bool)
}

// Cache defines the disposable cache-aside interface.
// Callers must always treat PostgreSQL as authoritative and handle cache errors gracefully.
type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
	Delete(ctx context.Context, keys ...string) error
	GetVersion(ctx context.Context, key string) (uint64, error)
	IncrVersion(ctx context.Context, key string) (uint64, error)
	Ping(ctx context.Context) error
	Enabled() bool
	Close() error
}

// Helper wraps a Cache with a key prefix, singleflight coalescing, jittered TTLs, and optional metrics.
type Helper struct {
	cache    Cache
	prefix   string
	observer MetricsObserver
	sf       singleflight.Group
}

// NewHelper constructs a Helper around cache. A nil cache defaults to NoopCache.
func NewHelper(c Cache, prefix string, observer MetricsObserver) *Helper {
	if c == nil {
		c = NoopCache{}
	}
	p := normalizePrefix(prefix)
	return &Helper{
		cache:    c,
		prefix:   p,
		observer: observer,
	}
}

// Cache returns the underlying Cache implementation.
func (h *Helper) Cache() Cache {
	if h == nil || h.cache == nil {
		return NoopCache{}
	}
	return h.cache
}

// Prefix returns the normalized namespace prefix.
func (h *Helper) Prefix() string {
	if h == nil || h.prefix == "" {
		return DefaultKeyPrefix
	}
	return h.prefix
}

// Enabled reports whether caching is backed by an active cache store.
func (h *Helper) Enabled() bool {
	return h != nil && h.cache != nil && h.cache.Enabled()
}

// RecordOutcome emits a low-cardinality cache outcome metric if an observer is configured.
func (h *Helper) RecordOutcome(cacheName, outcome string) {
	if h != nil && h.observer != nil {
		h.observer.ObserveCacheOutcome(cacheName, outcome)
	}
}

// RecordInvalidation emits a low-cardinality invalidation metric if an observer is configured.
func (h *Helper) RecordInvalidation(cacheName string) {
	if h != nil && h.observer != nil {
		h.observer.ObserveCacheInvalidation(cacheName)
	}
}

// StoreVersionKey returns the O(1) generation counter key for a store-scoped cache namespace.
// Example: arbah:v1:store:<storeID>:ver:catalog
func StoreVersionKey(prefix, storeID, scope string) (string, error) {
	p := normalizePrefix(prefix)
	if !isSafeSegment(storeID) || !isSafeSegment(scope) {
		return "", ErrInvalidKey
	}
	return fmt.Sprintf("%s:%s:store:%s:ver:%s", p, KeySchemaVersion, storeID, scope), nil
}

// StoreDataKey builds a canonical, fixed-length key for one store-scoped cached payload.
// Arbitrary query strings, slugs, or filter strings are SHA-256 hashed to prevent key injection or bloat.
func StoreDataKey(prefix, storeID, scope string, version uint64, canonicalInput string) (string, error) {
	p := normalizePrefix(prefix)
	if !isSafeSegment(storeID) || !isSafeSegment(scope) {
		return "", ErrInvalidKey
	}
	sum := sha256.Sum256([]byte(canonicalInput))
	return fmt.Sprintf("%s:%s:store:%s:%s:g%d:%s", p, KeySchemaVersion, storeID, scope, version, hex.EncodeToString(sum[:16])), nil
}

// GetVersion returns the current store-scoped generation counter (defaulting to 0 on miss or error).
func (h *Helper) GetVersion(ctx context.Context, cacheName, storeID, scope string) (uint64, bool) {
	if !h.Enabled() {
		return 0, false
	}
	vk, err := StoreVersionKey(h.prefix, storeID, scope)
	if err != nil {
		return 0, false
	}
	start := time.Now()
	ver, err := h.cache.GetVersion(ctx, vk)
	if h.observer != nil {
		h.observer.ObserveCacheOpDuration(cacheName, "get", time.Since(start))
	}
	if err != nil {
		h.RecordOutcome(cacheName, "error")
		return 0, false
	}
	return ver, true
}

// BumpVersion increments the O(1) store-scoped generation counter so all keys for that store
// and scope become unreachable without calling Redis KEYS or SCAN.
// Must be called strictly AFTER the underlying PostgreSQL transaction commits.
func (h *Helper) BumpVersion(ctx context.Context, cacheName, storeID, scope string) error {
	if !h.Enabled() {
		return nil
	}
	vk, err := StoreVersionKey(h.prefix, storeID, scope)
	if err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), DefaultWriteTimeout)
	defer cancel()

	start := time.Now()
	_, err = h.cache.IncrVersion(writeCtx, vk)
	if h.observer != nil {
		h.observer.ObserveCacheOpDuration(cacheName, "incr_version", time.Since(start))
	}
	h.RecordInvalidation(cacheName)
	if err != nil {
		h.RecordOutcome(cacheName, "error")
		return err
	}
	return nil
}

// DeleteKeys performs a best-effort direct key deletion with bounded timeout.
func (h *Helper) DeleteKeys(ctx context.Context, cacheName string, keys ...string) error {
	if !h.Enabled() || len(keys) == 0 {
		return nil
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), DefaultWriteTimeout)
	defer cancel()

	start := time.Now()
	err := h.cache.Delete(writeCtx, keys...)
	if h.observer != nil {
		h.observer.ObserveCacheOpDuration(cacheName, "delete", time.Since(start))
	}
	h.RecordInvalidation(cacheName)
	if err != nil {
		h.RecordOutcome(cacheName, "error")
		return err
	}
	return nil
}

// GetOrLoad executes cache-aside JSON loading with singleflight stampede protection,
// TTL jitter, and automatic graceful fallback to loader when Redis is disabled or unavailable.
//
// When skipCache is true, loader executes directly without touching Redis.
func GetOrLoad[T any](
	ctx context.Context,
	h *Helper,
	cacheName string,
	key string,
	ttl time.Duration,
	skipCache bool,
	loader func(ctx context.Context) (T, error),
) (T, bool, error) {
	var zero T
	if h == nil || !h.Enabled() || skipCache || key == "" || ttl <= 0 {
		if h != nil && h.Enabled() && skipCache {
			h.RecordOutcome(cacheName, "bypass")
		}
		val, err := loader(ctx)
		return val, false, err
	}

	// 1. Fast cache lookup.
	start := time.Now()
	raw, hit, err := h.cache.Get(ctx, key)
	if h.observer != nil {
		h.observer.ObserveCacheOpDuration(cacheName, "get", time.Since(start))
	}
	if err != nil {
		h.RecordOutcome(cacheName, "error")
		val, loadErr := loader(ctx)
		return val, false, loadErr
	}
	if hit {
		var decoded T
		if unmarshalErr := json.Unmarshal(raw, &decoded); unmarshalErr == nil {
			h.RecordOutcome(cacheName, "hit")
			return decoded, true, nil
		}
		// Corrupt payload: treat as miss and refresh from PostgreSQL.
		h.RecordOutcome(cacheName, "error")
	}

	h.RecordOutcome(cacheName, "miss")

	// 2. Coalesce concurrent cache misses per key inside this process.
	resCh := h.sf.DoChan(key, func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), DefaultLoaderTimeout)
		defer cancel()

		val, loadErr := loader(loadCtx)
		if loadErr != nil {
			return zero, loadErr
		}

		encoded, marshalErr := json.Marshal(val)
		if marshalErr == nil {
			writeCtx, wCancel := context.WithTimeout(context.WithoutCancel(ctx), DefaultWriteTimeout)
			wStart := time.Now()
			_ = h.cache.Set(writeCtx, key, encoded, JitterTTL(ttl, DefaultJitterFraction))
			if h.observer != nil {
				h.observer.ObserveCacheOpDuration(cacheName, "set", time.Since(wStart))
			}
			wCancel()
		}
		return val, nil
	})

	select {
	case res := <-resCh:
		if res.Err != nil {
			return zero, false, res.Err
		}
		return res.Val.(T), false, nil
	case <-ctx.Done():
		return zero, false, ctx.Err()
	}
}

// JitterTTL applies symmetric random jitter in [-fraction, +fraction] around base.
func JitterTTL(base time.Duration, fraction float64) time.Duration {
	if base <= 0 {
		return 0
	}
	if fraction <= 0 {
		return base
	}
	if fraction > 0.5 {
		fraction = 0.5
	}
	delta := (rand.Float64()*2 - 1) * fraction
	jittered := time.Duration(float64(base) * (1 + delta))
	if jittered < time.Second {
		if base < time.Second {
			return base
		}
		return time.Second
	}
	return jittered
}

func normalizePrefix(raw string) string {
	p := strings.TrimSpace(raw)
	p = strings.Trim(p, ":")
	if p == "" || !isSafeSegment(p) {
		return DefaultKeyPrefix
	}
	return p
}

func isSafeSegment(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	return safeSegmentRe.MatchString(s)
}

// NoopCache disables caching cleanly without conditional branching at call sites.
type NoopCache struct{}

func (NoopCache) Get(context.Context, string) ([]byte, bool, error) { return nil, false, nil }
func (NoopCache) Set(context.Context, string, []byte, time.Duration) error {
	return nil
}
func (NoopCache) Delete(context.Context, ...string) error            { return nil }
func (NoopCache) GetVersion(context.Context, string) (uint64, error) { return 0, nil }
func (NoopCache) IncrVersion(context.Context, string) (uint64, error) {
	return 0, nil
}
func (NoopCache) Ping(context.Context) error { return nil }
func (NoopCache) Enabled() bool              { return false }
func (NoopCache) Close() error               { return nil }
