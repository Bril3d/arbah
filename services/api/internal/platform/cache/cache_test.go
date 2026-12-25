package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type failingCache struct {
	err error
}

func (f failingCache) Get(context.Context, string) ([]byte, bool, error) { return nil, false, f.err }
func (f failingCache) Set(context.Context, string, []byte, time.Duration) error {
	return f.err
}
func (f failingCache) Delete(context.Context, ...string) error            { return f.err }
func (f failingCache) GetVersion(context.Context, string) (uint64, error) { return 0, f.err }
func (f failingCache) IncrVersion(context.Context, string) (uint64, error) {
	return 0, f.err
}
func (f failingCache) Ping(context.Context) error { return f.err }
func (f failingCache) Enabled() bool              { return true }
func (f failingCache) Close() error               { return nil }

type samplePayload struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestStoreKeysIsolationAndCanonicalization(t *testing.T) {
	k1, err := StoreDataKey("arbah", "store-a", "catalog", 0, "page=1&sort=newest")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	k2, err := StoreDataKey("arbah", "store-b", "catalog", 0, "page=1&sort=newest")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if k1 == k2 {
		t.Fatalf("expected different keys for different stores, both %q", k1)
	}

	kGen1, err := StoreDataKey("arbah", "store-a", "catalog", 1, "page=1&sort=newest")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if k1 == kGen1 {
		t.Fatalf("expected generation bump to change key")
	}

	// Reject untrusted colons or whitespace in storeID/scope segments.
	if _, err := StoreVersionKey("arbah", "store-a:evil", "catalog"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey for colon in storeID, got %v", err)
	}
	if _, err := StoreDataKey("arbah", "store-a", "bad scope", 0, "x"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey for space in scope, got %v", err)
	}
}

func TestGetOrLoadHitMissExpirationAndInvalidation(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	mem := NewMemoryCache(func() time.Time { return now })
	h := NewHelper(mem, "arbah", nil)
	ctx := context.Background()

	var loads atomic.Int32
	loader := func(context.Context) (samplePayload, error) {
		n := loads.Add(1)
		return samplePayload{Name: "helmet", Count: int(n)}, nil
	}

	ver0, ok := h.GetVersion(ctx, "catalog", "store-1", "catalog")
	if !ok || ver0 != 0 {
		t.Fatalf("expected version 0, got %d ok=%v", ver0, ok)
	}
	key0, _ := StoreDataKey("arbah", "store-1", "catalog", ver0, "product:full-face")

	val, hit, err := GetOrLoad(ctx, h, "catalog", key0, time.Minute, false, loader)
	if err != nil || hit || val.Count != 1 {
		t.Fatalf("expected miss count=1, got val=%+v hit=%v err=%v", val, hit, err)
	}

	val2, hit2, err := GetOrLoad(ctx, h, "catalog", key0, time.Minute, false, loader)
	if err != nil || !hit2 || val2.Count != 1 {
		t.Fatalf("expected hit count=1, got val=%+v hit=%v err=%v", val2, hit2, err)
	}

	// Bump generation -> old cached value is unreachable without scanning keys.
	if err := h.BumpVersion(ctx, "catalog", "store-1", "catalog"); err != nil {
		t.Fatalf("bump version failed: %v", err)
	}
	ver1, _ := h.GetVersion(ctx, "catalog", "store-1", "catalog")
	key1, _ := StoreDataKey("arbah", "store-1", "catalog", ver1, "product:full-face")
	val3, hit3, err := GetOrLoad(ctx, h, "catalog", key1, time.Minute, false, loader)
	if err != nil || hit3 || val3.Count != 2 {
		t.Fatalf("expected miss after invalidation count=2, got val=%+v hit=%v err=%v", val3, hit3, err)
	}

	// Expiration reloads cleanly.
	now = now.Add(2 * time.Minute)
	val4, hit4, err := GetOrLoad(ctx, h, "catalog", key1, time.Minute, false, loader)
	if err != nil || hit4 || val4.Count != 3 {
		t.Fatalf("expected miss after expiration count=3, got val=%+v hit=%v err=%v", val4, hit4, err)
	}
}

func TestGetOrLoadFallbackOnRedisError(t *testing.T) {
	h := NewHelper(failingCache{err: errors.New("connection refused")}, "arbah", nil)
	ctx := context.Background()

	var loads atomic.Int32
	val, hit, err := GetOrLoad(ctx, h, "catalog", "arbah:v1:store:s1:catalog:g0:abc", time.Minute, false, func(context.Context) (samplePayload, error) {
		loads.Add(1)
		return samplePayload{Name: "pg-fallback", Count: 42}, nil
	})
	if err != nil || hit || val.Count != 42 || loads.Load() != 1 {
		t.Fatalf("expected graceful fallback to loader, got val=%+v hit=%v loads=%d err=%v", val, hit, loads.Load(), err)
	}
}

func TestGetOrLoadSingleflightCoalescesConcurrentMisses(t *testing.T) {
	mem := NewMemoryCache(nil)
	h := NewHelper(mem, "arbah", nil)
	ctx := context.Background()

	var loads atomic.Int32
	gate := make(chan struct{})
	var wg sync.WaitGroup
	const callers = 12

	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			val, _, err := GetOrLoad(ctx, h, "catalog", "arbah:v1:store:s1:catalog:g0:hot", time.Minute, false, func(context.Context) (samplePayload, error) {
				n := loads.Add(1)
				<-gate
				return samplePayload{Name: "hot", Count: int(n)}, nil
			})
			if err != nil || val.Count != 1 {
				t.Errorf("unexpected result: val=%+v err=%v", val, err)
			}
		}()
	}

	time.Sleep(30 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := loads.Load(); got != 1 {
		t.Fatalf("expected singleflight to execute loader once, got %d", got)
	}
}

func TestJitterTTLBounds(t *testing.T) {
	base := 60 * time.Second
	for i := 0; i < 100; i++ {
		d := JitterTTL(base, 0.10)
		if d < 54*time.Second || d > 66*time.Second {
			t.Fatalf("jittered TTL %v out of expected [54s, 66s] range", d)
		}
	}
}
