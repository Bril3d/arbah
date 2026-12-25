package themes

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
)

type stubStoreResolver struct {
	fn func(ctx context.Context, host string) (stores.PublicStoreResolution, error)
}

func (s stubStoreResolver) ResolvePublicStore(ctx context.Context, host string) (stores.PublicStoreResolution, error) {
	return s.fn(ctx, host)
}

type stubThemeRepo struct {
	Repository
	resolveCalls atomic.Int32
	row          PublishedThemeLookupRow
}

func (r *stubThemeRepo) ResolvePublishedThemeByDomain(context.Context, string) (PublishedThemeLookupRow, error) {
	r.resolveCalls.Add(1)
	return r.row, nil
}

func (r *stubThemeRepo) PublishTheme(context.Context, middleware.StoreContext, ThemeKey, string, *int, bool, DefaultConfigBuilder) (StoredThemeConfig, StoredThemeSelection, error) {
	rev := 2
	now := time.Now().UTC()
	return StoredThemeConfig{
		ThemeKey:           ThemeKeyMoto,
		ThemeVersion:       "1.0.0",
		DraftConfigRaw:     json.RawMessage(`{}`),
		PublishedConfigRaw: json.RawMessage(`{}`),
		Revision:           rev,
		PublishedRevision:  &rev,
		PublishedAt:        &now,
	}, StoredThemeSelection{ActiveThemeKey: ThemeKeyMoto, Revision: 1}, nil
}

func TestResolvePublicThemeRedisCacheIsolationAndInvalidation(t *testing.T) {
	rev := 1
	storeA := "11111111-1111-1111-1111-111111111111"
	storeB := "22222222-2222-2222-2222-222222222222"

	resolver := stubStoreResolver{
		fn: func(_ context.Context, host string) (stores.PublicStoreResolution, error) {
			switch host {
			case "a.example.com":
				return stores.PublicStoreResolution{TenantID: "t1", StoreID: storeA, StoreName: "A", StoreSlug: "a", CurrencyCode: "TND", TimeZone: "Africa/Tunis", Domain: host}, nil
			case "b.example.com":
				return stores.PublicStoreResolution{TenantID: "t2", StoreID: storeB, StoreName: "B", StoreSlug: "b", CurrencyCode: "TND", TimeZone: "Africa/Tunis", Domain: host}, nil
			default:
				return stores.PublicStoreResolution{}, stores.ErrNotFound
			}
		},
	}

	repo := &stubThemeRepo{
		row: PublishedThemeLookupRow{
			StoreID:           storeA,
			StoreName:         "A",
			StoreSlug:         "a",
			CurrencyCode:      "TND",
			TimeZone:          "Africa/Tunis",
			Domain:            "a.example.com",
			ThemeKey:          ThemeKeyMoto,
			ThemeVersion:      "1.0.0",
			PublishedRevision: &rev,
		},
	}

	svc, err := NewService(repo, resolver, ServiceConfig{CacheTTL: time.Minute})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	mem := cache.NewMemoryCache(nil)
	svc.SetCache(cache.NewHelper(mem, "arbah", nil), 5*time.Minute)

	ctx := context.Background()
	// Miss then hit for store A.
	res1, etag1, err := svc.ResolvePublicTheme(ctx, "a.example.com")
	if err != nil || res1.StoreID != storeA || etag1 == "" {
		t.Fatalf("first resolve failed: res=%+v etag=%q err=%v", res1, etag1, err)
	}
	res2, etag2, err := svc.ResolvePublicTheme(ctx, "a.example.com")
	if err != nil || res2.StoreID != storeA || etag2 != etag1 {
		t.Fatalf("cached resolve mismatch: res=%+v etag=%q err=%v", res2, etag2, err)
	}
	if got := repo.resolveCalls.Load(); got != 1 {
		t.Fatalf("expected 1 DB call on cache hit, got %d", got)
	}

	// Unverified host must still fail closed.
	if _, _, err := svc.ResolvePublicTheme(ctx, "unknown.example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown domain, got %v", err)
	}

	// Store A invalidation bumps version -> next call reloads from DB.
	svc.InvalidateStoreCache(storeA)
	if _, _, err := svc.ResolvePublicTheme(ctx, "a.example.com"); err != nil {
		t.Fatalf("resolve after invalidation failed: %v", err)
	}
	if got := repo.resolveCalls.Load(); got != 2 {
		t.Fatalf("expected 2 DB calls after invalidation, got %d", got)
	}
}
