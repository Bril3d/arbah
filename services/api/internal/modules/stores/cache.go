package stores

import (
	"sync"
	"time"
)

type cachedResolution struct {
	value     PublicStoreResolution
	expiresAt time.Time
}

// ResolutionCache caches verified public domain resolutions in memory with bounded TTL
// and explicit invalidation by domain, store ID, or tenant ID.
type ResolutionCache struct {
	mu      sync.RWMutex
	entries map[string]cachedResolution
	ttl     time.Duration
	now     func() time.Time
}

// NewResolutionCache constructs a ResolutionCache using ttl and optional clock.
func NewResolutionCache(ttl time.Duration, clock func() time.Time) *ResolutionCache {
	if ttl <= 0 {
		ttl = time.Minute
	}
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &ResolutionCache{
		entries: make(map[string]cachedResolution),
		ttl:     ttl,
		now:     clock,
	}
}

// Get retrieves a non-expired cached resolution for normalizedDomain.
func (c *ResolutionCache) Get(normalizedDomain string) (PublicStoreResolution, bool) {
	if c == nil {
		return PublicStoreResolution{}, false
	}
	now := c.now()

	c.mu.RLock()
	entry, ok := c.entries[normalizedDomain]
	c.mu.RUnlock()
	if !ok {
		return PublicStoreResolution{}, false
	}
	if !now.Before(entry.expiresAt) {
		c.mu.Lock()
		if current, exists := c.entries[normalizedDomain]; exists && !now.Before(current.expiresAt) {
			delete(c.entries, normalizedDomain)
		}
		c.mu.Unlock()
		return PublicStoreResolution{}, false
	}
	return entry.value, true
}

// Set caches res under res.Domain for the configured TTL.
func (c *ResolutionCache) Set(res PublicStoreResolution) {
	if c == nil || res.Domain == "" {
		return
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.entries) > 4096 {
		for k, entry := range c.entries {
			if !now.Before(entry.expiresAt) {
				delete(c.entries, k)
			}
		}
	}

	c.entries[res.Domain] = cachedResolution{
		value:     res,
		expiresAt: now.Add(c.ttl),
	}
}

// InvalidateDomain evicts a single normalized domain entry.
func (c *ResolutionCache) InvalidateDomain(normalizedDomain string) {
	if c == nil || normalizedDomain == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, normalizedDomain)
	c.mu.Unlock()
}

// InvalidateStore evicts all cached domain entries belonging to storeID.
func (c *ResolutionCache) InvalidateStore(storeID string) {
	if c == nil || storeID == "" {
		return
	}
	c.mu.Lock()
	for domain, entry := range c.entries {
		if entry.value.StoreID == storeID {
			delete(c.entries, domain)
		}
	}
	c.mu.Unlock()
}

// InvalidateTenant evicts all cached domain entries belonging to tenantID.
func (c *ResolutionCache) InvalidateTenant(tenantID string) {
	if c == nil || tenantID == "" {
		return
	}
	c.mu.Lock()
	for domain, entry := range c.entries {
		if entry.value.TenantID == tenantID {
			delete(c.entries, domain)
		}
	}
	c.mu.Unlock()
}
