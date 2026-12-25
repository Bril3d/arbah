//go:build integration

package cache

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestRedisCacheIntegration(t *testing.T) {
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL not set")
	}

	rc, err := NewRedisCache(RedisConfig{URL: redisURL})
	if err != nil {
		t.Fatalf("NewRedisCache: %v", err)
	}
	defer func() { _ = rc.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rc.Ping(ctx); err != nil {
		t.Fatalf("redis ping failed: %v", err)
	}

	prefix := "arbah-it"
	h := NewHelper(rc, prefix, nil)
	storeA := "11111111-1111-1111-1111-111111111111"
	storeB := "22222222-2222-2222-2222-222222222222"

	vkA, err := StoreVersionKey(prefix, storeA, "catalog")
	if err != nil {
		t.Fatalf("StoreVersionKey A: %v", err)
	}
	vkB, err := StoreVersionKey(prefix, storeB, "catalog")
	if err != nil {
		t.Fatalf("StoreVersionKey B: %v", err)
	}
	_ = rc.Delete(ctx, vkA, vkB)
	defer func() { _ = rc.Delete(ctx, vkA, vkB) }()

	keyA, _ := StoreDataKey(prefix, storeA, "catalog", 0, "p1")
	keyB, _ := StoreDataKey(prefix, storeB, "catalog", 0, "p1")
	defer func() { _ = rc.Delete(ctx, keyA, keyB) }()

	if err := rc.Set(ctx, keyA, []byte(`{"name":"store-a"}`), 2*time.Second); err != nil {
		t.Fatalf("Set A: %v", err)
	}
	if err := rc.Set(ctx, keyB, []byte(`{"name":"store-b"}`), 2*time.Second); err != nil {
		t.Fatalf("Set B: %v", err)
	}

	rawA, hitA, err := rc.Get(ctx, keyA)
	if err != nil || !hitA || string(rawA) != `{"name":"store-a"}` {
		t.Fatalf("unexpected Get A: raw=%q hit=%v err=%v", string(rawA), hitA, err)
	}

	// Store A invalidation bumps only A's version.
	if err := h.BumpVersion(ctx, "catalog", storeA, "catalog"); err != nil {
		t.Fatalf("BumpVersion A: %v", err)
	}
	verA, _ := h.GetVersion(ctx, "catalog", storeA, "catalog")
	verB, _ := h.GetVersion(ctx, "catalog", storeB, "catalog")
	if verA != 1 || verB != 0 {
		t.Fatalf("expected verA=1 verB=0, got verA=%d verB=%d", verA, verB)
	}

	// Wait for expiration.
	time.Sleep(2200 * time.Millisecond)
	_, hitAfterExp, err := rc.Get(ctx, keyA)
	if err != nil || hitAfterExp {
		t.Fatalf("expected keyA expired, got hit=%v err=%v", hitAfterExp, err)
	}
}
