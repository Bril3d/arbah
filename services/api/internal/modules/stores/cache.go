package stores

import (
	"sync"
	"time"
)

type cachedResolution struct {
	value     PublicStoreResolution
	expiresAt time.Time
}

const defaultNegativeCacheTTL = 10 * time.Second

// ResolutionCache caches verified public domain resolutions (and short-TTL negative misses)
// in memory with bounded capacity and explicit invalidation by domain, store ID, or tenant ID.
type ResolutionCache struct {
	mu         sync.RWMutex
	entries    map[string]cachedResolution
	negEntries map[string]time.Time
	ttl        time.Duration
	negTTL     time.Duration
	now        func() time.Time
}

// NewResolutionCache constructs a ResolutionCache using ttl and optional clock.
func NewResolutionCache(ttl time.Duration, clock func() time.Time) *ResolutionCache {
	if ttl <= 0 {
		ttl = time.Minute
	}
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	negTTL := defaultNegativeCacheTTL
	if ttl < negTTL {
		negTTL = ttl
	}
	return &ResolutionCache{
		entries:    make(map[string]cachedResolution),
		negEntries: make(map[string]time.Time),
		ttl:        ttl,
		negTTL:     negTTL,
		now:        clock,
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

// IsNegativeCached reports whether normalizedDomain recently returned not found (AUD-007).
func (c *ResolutionCache) IsNegativeCached(normalizedDomain string) bool {
	if c == nil || normalizedDomain == "" {
		return false
	}
	now := c.now()
	c.mu.RLock()
	exp, ok := c.negEntries[normalizedDomain]
	c.mu.RUnlock()
	if !ok {
		return false
	}
	if !now.Before(exp) {
		c.mu.Lock()
		if cur, exists := c.negEntries[normalizedDomain]; exists && !now.Before(cur) {
			delete(c.negEntries, normalizedDomain)
		}
		c.mu.Unlock()
		return false
	}
	return true
}

// SetNotFound caches a short-TTL negative lookup result to prevent random-Host DB floods (AUD-007).
func (c *ResolutionCache) SetNotFound(normalizedDomain string) {
	if c == nil || normalizedDomain == "" {
		return
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.negEntries) > 4096 {
		for k, exp := range c.negEntries {
			if !now.Before(exp) {
				delete(c.negEntries, k)
			}
		}
		if len(c.negEntries) > 4096 {
			// Hard cap under high-cardinality attacks.
			return
		}
	}
	c.negEntries[normalizedDomain] = now.Add(c.negTTL)
}

// Set caches res under res.Domain for the configured TTL and clears any negative entry.
func (c *ResolutionCache) Set(res PublicStoreResolution) {
	if c == nil || res.Domain == "" {
		return
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.negEntries, res.Domain)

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

// InvalidateDomain evicts a single normalized domain entry (both positive and negative).
func (c *ResolutionCache) InvalidateDomain(normalizedDomain string) {
	if c == nil || normalizedDomain == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, normalizedDomain)
	delete(c.negEntries, normalizedDomain)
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
