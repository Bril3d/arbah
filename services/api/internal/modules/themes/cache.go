package themes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CachedPublicTheme holds a cached published storefront theme resolution and its ETag.
type CachedPublicTheme struct {
	Resolution         PublicThemeResolution
	ETag               string
	MetaHash           string
	LegacySettingsHash string
	ExpiresAt          time.Time
}

// ThemeCache caches public published theme resolutions keyed by store_id with bounded TTL
// and metadata freshness validation.
type ThemeCache struct {
	mu      sync.RWMutex
	entries map[string]CachedPublicTheme
	ttl     time.Duration
	now     func() time.Time
}

// NewThemeCache constructs a ThemeCache with bounded TTL and optional clock.
func NewThemeCache(ttl time.Duration, clock func() time.Time) *ThemeCache {
	if ttl <= 0 {
		ttl = time.Minute
	}
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &ThemeCache{
		entries: make(map[string]CachedPublicTheme),
		ttl:     ttl,
		now:     clock,
	}
}

// Get retrieves a fresh, non-expired cached public theme for storeID when store metadata
// and legacy public settings hashes still match the latest store resolution.
func (c *ThemeCache) Get(storeID, expectedMetaHash, expectedLegacyHash, expectedDomain string) (CachedPublicTheme, bool) {
	if c == nil || storeID == "" {
		return CachedPublicTheme{}, false
	}
	now := c.now()

	c.mu.RLock()
	entry, ok := c.entries[storeID]
	c.mu.RUnlock()
	if !ok {
		return CachedPublicTheme{}, false
	}
	if !now.Before(entry.ExpiresAt) ||
		entry.MetaHash != expectedMetaHash ||
		entry.LegacySettingsHash != expectedLegacyHash {
		c.mu.Lock()
		if current, exists := c.entries[storeID]; exists &&
			(!now.Before(current.ExpiresAt) || current.MetaHash != expectedMetaHash || current.LegacySettingsHash != expectedLegacyHash) {
			delete(c.entries, storeID)
		}
		c.mu.Unlock()
		return CachedPublicTheme{}, false
	}

	if expectedDomain != "" {
		entry.Resolution.Domain = expectedDomain
	}
	return entry, true
}

// Set stores a resolved published theme entry keyed by storeID.
func (c *ThemeCache) Set(storeID string, entry CachedPublicTheme) {
	if c == nil || storeID == "" {
		return
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.entries) > 4096 {
		for k, existing := range c.entries {
			if !now.Before(existing.ExpiresAt) {
				delete(c.entries, k)
			}
		}
	}

	entry.ExpiresAt = now.Add(c.ttl)
	c.entries[storeID] = entry
}

// InvalidateStore evicts the cached theme entry for storeID.
func (c *ThemeCache) InvalidateStore(storeID string) {
	if c == nil || storeID == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, storeID)
	c.mu.Unlock()
}

// ComputeStoreMetaHash hashes store presentation metadata for cache freshness & ETag generation.
func ComputeStoreMetaHash(storeName, storeSlug, currencyCode, timeZone string) string {
	h := sha256.New()
	_, _ = h.Write([]byte(storeName))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(storeSlug))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.TrimSpace(currencyCode)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(timeZone))
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// ComputeRawBytesHash hashes raw JSON bytes (e.g. legacy_public_settings) for freshness checks.
func ComputeRawBytesHash(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

// BuildPublicThemeETag formats the deterministic weak ETag for a published storefront theme.
func BuildPublicThemeETag(storeID string, themeKey ThemeKey, publishedRevision *int, metaHash string) string {
	revOrDefault := "default"
	if publishedRevision != nil && *publishedRevision > 0 {
		revOrDefault = strconv.Itoa(*publishedRevision)
	}
	return fmt.Sprintf(`W/"%s:%s:%s:%s"`, storeID, themeKey, revOrDefault, metaHash)
}

// ETagMatches evaluates HTTP If-None-Match against currentETag using weak ETag comparison.
func ETagMatches(ifNoneMatch, currentETag string) bool {
	header := strings.TrimSpace(ifNoneMatch)
	if header == "" || currentETag == "" {
		return false
	}
	if header == "*" {
		return true
	}
	normCurrent := strings.TrimPrefix(currentETag, "W/")
	for _, part := range strings.Split(header, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "*" {
			return true
		}
		if strings.TrimPrefix(candidate, "W/") == normCurrent {
			return true
		}
	}
	return false
}
