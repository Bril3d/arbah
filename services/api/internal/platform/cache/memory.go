package cache

import (
	"context"
	"sync"
	"time"
)

type memEntry struct {
	data      []byte
	expiresAt time.Time
}

// MemoryCache is a thread-safe in-memory Cache implementation intended for deterministic
// unit tests without requiring a running Redis instance.
type MemoryCache struct {
	mu       sync.RWMutex
	entries  map[string]memEntry
	versions map[string]uint64
	now      func() time.Time
}

// NewMemoryCache constructs a MemoryCache with an optional clock function.
func NewMemoryCache(clock func() time.Time) *MemoryCache {
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &MemoryCache{
		entries:  make(map[string]memEntry),
		versions: make(map[string]uint64),
		now:      clock,
	}
}

func (m *MemoryCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	now := m.now()
	m.mu.RLock()
	e, ok := m.entries[key]
	m.mu.RUnlock()
	if !ok {
		return nil, false, nil
	}
	if !now.Before(e.expiresAt) {
		m.mu.Lock()
		delete(m.entries, key)
		m.mu.Unlock()
		return nil, false, nil
	}
	cp := make([]byte, len(e.data))
	copy(cp, e.data)
	return cp, true, nil
}

func (m *MemoryCache) Set(_ context.Context, key string, val []byte, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	cp := make([]byte, len(val))
	copy(cp, val)
	m.mu.Lock()
	m.entries[key] = memEntry{data: cp, expiresAt: m.now().Add(ttl)}
	m.mu.Unlock()
	return nil
}

func (m *MemoryCache) Delete(_ context.Context, keys ...string) error {
	m.mu.Lock()
	for _, k := range keys {
		delete(m.entries, k)
	}
	m.mu.Unlock()
	return nil
}

func (m *MemoryCache) GetVersion(_ context.Context, key string) (uint64, error) {
	m.mu.RLock()
	v := m.versions[key]
	m.mu.RUnlock()
	return v, nil
}

func (m *MemoryCache) IncrVersion(_ context.Context, key string) (uint64, error) {
	m.mu.Lock()
	m.versions[key]++
	v := m.versions[key]
	m.mu.Unlock()
	return v, nil
}

func (m *MemoryCache) Ping(context.Context) error { return nil }
func (m *MemoryCache) Enabled() bool              { return true }
func (m *MemoryCache) Close() error               { return nil }
