package catalog

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

type stubCatalogResolver struct{}

func (stubCatalogResolver) ResolvePublicStore(_ context.Context, host string) (stores.PublicStoreResolution, error) {
	if host == "a.example.com" {
		return stores.PublicStoreResolution{TenantID: "t1", StoreID: "11111111-1111-1111-1111-111111111111", Domain: host}, nil
	}
	return stores.PublicStoreResolution{TenantID: "t2", StoreID: "22222222-2222-2222-2222-222222222222", Domain: host}, nil
}

type stubCatalogRepo struct {
	Repository
	listCalls atomic.Int32
	catCalls  atomic.Int32
}

func (r *stubCatalogRepo) ListPublicProducts(_ context.Context, tc database.TenantContext, _ ProductFilter) ([]PublicProduct, PageMeta, error) {
	r.listCalls.Add(1)
	return []PublicProduct{{ID: tc.StoreID, Name: "Prod-" + tc.StoreID}}, PageMeta{Page: 1, Limit: 20, Total: 1}, nil
}

func (r *stubCatalogRepo) ListPublicCategories(_ context.Context, tc database.TenantContext) ([]PublicCategory, error) {
	r.catCalls.Add(1)
	return []PublicCategory{{ID: tc.StoreID, Name: "Cat-" + tc.StoreID}}, nil
}

func (r *stubCatalogRepo) ArchiveProduct(context.Context, middleware.StoreContext, string) error {
	return nil
}

func TestCatalogPublicCachingIsolationBypassAndInvalidation(t *testing.T) {
	repo := &stubCatalogRepo{}
	svc, err := NewService(repo, stubCatalogResolver{})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	svc.SetCache(cache.NewHelper(cache.NewMemoryCache(nil), "arbah", nil), CacheTTLs{
		CategoriesTTL:    time.Minute,
		ProductDetailTTL: time.Minute,
		ProductListTTL:   time.Minute,
	})

	ctx := context.Background()

	// Store A list miss then hit.
	itemsA1, _, err := svc.ListPublicProducts(ctx, "a.example.com", ProductFilter{Page: 1, Limit: 20})
	if err != nil || len(itemsA1) != 1 {
		t.Fatalf("list A1 failed: %v", err)
	}
	itemsA2, _, err := svc.ListPublicProducts(ctx, "a.example.com", ProductFilter{Page: 1, Limit: 20})
	if err != nil || len(itemsA2) != 1 || repo.listCalls.Load() != 1 {
		t.Fatalf("expected cache hit on A2 (calls=%d err=%v)", repo.listCalls.Load(), err)
	}

	// Store B gets its own isolated entry.
	itemsB, _, err := svc.ListPublicProducts(ctx, "b.example.com", ProductFilter{Page: 1, Limit: 20})
	if err != nil || itemsB[0].ID == itemsA1[0].ID || repo.listCalls.Load() != 2 {
		t.Fatalf("expected isolated store B cache entry, got %+v calls=%d", itemsB, repo.listCalls.Load())
	}

	// Deep pagination & long search strings bypass Redis cache.
	if _, _, err := svc.ListPublicProducts(ctx, "a.example.com", ProductFilter{Page: 11, Limit: 20}); err != nil {
		t.Fatalf("deep page failed: %v", err)
	}
	if _, _, err := svc.ListPublicProducts(ctx, "a.example.com", ProductFilter{Page: 11, Limit: 20}); err != nil {
		t.Fatalf("deep page 2 failed: %v", err)
	}
	if _, _, err := svc.ListPublicProducts(ctx, "a.example.com", ProductFilter{Page: 1, Limit: 20, Search: strings.Repeat("x", 80)}); err != nil {
		t.Fatalf("long search failed: %v", err)
	}
	if got := repo.listCalls.Load(); got != 5 {
		t.Fatalf("expected 5 DB calls after bypasses, got %d", got)
	}

	// Post-commit mutation on store A invalidates store A only.
	err = svc.ArchiveProduct(ctx, middleware.StoreContext{
		TenantID: "t1",
		StoreID:  "11111111-1111-1111-1111-111111111111",
	}, "33333333-3333-3333-3333-333333333333")
	if err != nil {
		t.Fatalf("ArchiveProduct: %v", err)
	}
	if _, _, err := svc.ListPublicProducts(ctx, "a.example.com", ProductFilter{Page: 1, Limit: 20}); err != nil {
		t.Fatalf("list A after archive: %v", err)
	}
	if _, _, err := svc.ListPublicProducts(ctx, "b.example.com", ProductFilter{Page: 1, Limit: 20}); err != nil {
		t.Fatalf("list B after archive: %v", err)
	}
	if got := repo.listCalls.Load(); got != 6 {
		t.Fatalf("expected store A reload (6) and store B still cached, got %d", got)
	}
}
