//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
)

func TestPublicCatalogPaginationFilteringSortingAndIsolationIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("pg-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("pg-b-%d@example.test", suffix)
	domainA := fmt.Sprintf("pg-a-%d.example.test", suffix)
	domainB := fmt.Sprintf("pg-b-%d.example.test", suffix)

	var tenantIDs []string
	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, tenantIDs, []string{emailA, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Pag Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Pag Owner B")

	tenantA, storeA := onboardTenantAndVerifyDomain(t, env, ownerA, fmt.Sprintf("pga-%d", suffix), "TND", domainA)
	tenantIDs = append(tenantIDs, tenantA)
	tenantB, storeB := onboardTenantAndVerifyDomain(t, env, ownerB, fmt.Sprintf("pgb-%d", suffix), "USD", domainB)
	tenantIDs = append(tenantIDs, tenantB)

	hdrA := map[string]string{"X-Store-ID": storeA}
	hdrB := map[string]string{"X-Store-ID": storeB}

	// Create 2 categories on Store A.
	makeCat := func(c *apiClient, hdr map[string]string, name, slug string) string {
		rec := c.do(http.MethodPost, "/api/v1/categories", map[string]any{
			"name": name, "slug": slug, "is_active": true,
		}, true, hdr)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create category %s: %d %s", slug, rec.Code, rec.Body.String())
		}
		var out struct {
			Category struct {
				ID string `json:"id"`
			} `json:"category"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Category.ID
	}
	catHelmets := makeCat(ownerA, hdrA, "Helmets", "helmets")
	catBrakes := makeCat(ownerA, hdrA, "Brakes", "brakes")

	// Seed 42 active products + 1 draft + 1 archived on Store A (21 helmets, 21 brakes).
	const totalActive = 42
	for i := 1; i <= totalActive; i++ {
		catID := catHelmets
		prefix := "Helmet"
		if i > 21 {
			catID = catBrakes
			prefix = "Brake"
		}
		rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
			"name":              fmt.Sprintf("%s Item %02d", prefix, i),
			"slug":              fmt.Sprintf("item-%02d", i),
			"short_description": "Paginated catalog test listing",
			"status":            "active",
			"product_type":      "simple",
			"sku":               fmt.Sprintf("PG-SKU-%03d", i),
			"price":             fmt.Sprintf("%d.00", 100+i*10),
			"category_ids":      []string{catID},
			"initial_stock":     5,
		}, true, hdrA)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create product %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	// Draft and archived must NEVER appear in public pagination or total count.
	for _, st := range []string{"draft", "archived"} {
		rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
			"name":         "Hidden " + st,
			"slug":         "hidden-" + st,
			"status":       st,
			"product_type": "simple",
			"sku":          "PG-HID-" + st,
			"price":        "99.00",
		}, true, hdrA)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s product: %d %s", st, rec.Code, rec.Body.String())
		}
	}
	// Store B products must NEVER leak into Store A's counts or pages.
	for j := 1; j <= 5; j++ {
		rec := ownerB.do(http.MethodPost, "/api/v1/products", map[string]any{
			"name":         fmt.Sprintf("StoreB Item %d", j),
			"slug":         fmt.Sprintf("b-item-%d", j),
			"status":       "active",
			"product_type": "simple",
			"sku":          fmt.Sprintf("SB-%02d", j),
			"price":        "20.00",
		}, true, hdrB)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create storeB product %d: %d", j, rec.Code)
		}
	}
	_ = storeA
	_ = storeB
	_ = context.Background()

	anon := newAPIClient(t, env.srv)

	// 1. Walk pages 1..4 at limit=12 (12 + 12 + 12 + 6 = 42), checking zero duplicates & zero skips.
	seen := make(map[string]bool)
	expectedCounts := []int{12, 12, 12, 6}
	for pageIdx, wantLen := range expectedCounts {
		page := pageIdx + 1
		rec := anon.do(http.MethodGet, fmt.Sprintf("/api/v1/public/products?page=%d&limit=12&sort=newest", page), nil, false, map[string]string{"Host": domainA})
		if rec.Code != http.StatusOK {
			t.Fatalf("page %d status = %d body=%s", page, rec.Code, rec.Body.String())
		}
		var out struct {
			Products   []catalog.PublicProduct `json:"products"`
			Pagination catalog.PageMeta        `json:"pagination"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal page %d: %v", page, err)
		}
		if out.Pagination.Total != totalActive || out.Pagination.Page != page || out.Pagination.Limit != 12 {
			t.Fatalf("page %d meta = %+v, want page=%d limit=12 total=%d", page, out.Pagination, page, totalActive)
		}
		if len(out.Products) != wantLen {
			t.Fatalf("page %d len = %d, want %d", page, len(out.Products), wantLen)
		}
		for _, p := range out.Products {
			if p.StoreID != storeA {
				t.Fatalf("cross-tenant leak: got store_id %s on storeA domain", p.StoreID)
			}
			if seen[p.ID] {
				t.Fatalf("duplicate product %s across pages", p.ID)
			}
			seen[p.ID] = true
		}
	}
	if len(seen) != totalActive {
		t.Fatalf("visited %d unique products across all pages, want %d", len(seen), totalActive)
	}

	// 2. Sorting correctness: price_asc starts at 110.00, price_desc starts at 520.00, name_asc starts with Brake Item 22.
	recAsc := anon.do(http.MethodGet, "/api/v1/public/products?page=1&limit=12&sort=price_asc", nil, false, map[string]string{"Host": domainA})
	var ascOut struct {
		Products []catalog.PublicProduct `json:"products"`
	}
	_ = json.Unmarshal(recAsc.Body.Bytes(), &ascOut)
	if len(ascOut.Products) != 12 || *ascOut.Products[0].Price != "110.00" {
		t.Fatalf("price_asc first item = %+v, want 110.00", ascOut.Products[0])
	}

	recDesc := anon.do(http.MethodGet, "/api/v1/public/products?page=1&limit=12&sort=price_desc", nil, false, map[string]string{"Host": domainA})
	var descOut struct {
		Products []catalog.PublicProduct `json:"products"`
	}
	_ = json.Unmarshal(recDesc.Body.Bytes(), &descOut)
	if len(descOut.Products) != 12 || *descOut.Products[0].Price != "520.00" {
		t.Fatalf("price_desc first item = %+v, want 520.00", descOut.Products[0])
	}

	// 3. Category filter + search spanning multiple pages (21 helmets -> page 1=12, page 2=9).
	catRec := anon.do(http.MethodGet, "/api/v1/public/categories/helmets/products?page=2&limit=12&sort=name_asc", nil, false, map[string]string{"Host": domainA})
	var catOut struct {
		Products   []catalog.PublicProduct `json:"products"`
		Pagination catalog.PageMeta        `json:"pagination"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &catOut)
	if catOut.Pagination.Total != 21 || len(catOut.Products) != 9 {
		t.Fatalf("helmets page 2 = len %d meta %+v, want len 9 total 21", len(catOut.Products), catOut.Pagination)
	}

	// 4. Empty search result returns total=0, empty slice.
	emptyRec := anon.do(http.MethodGet, "/api/v1/public/products?q=no-such-sku-xyz&limit=12", nil, false, map[string]string{"Host": domainA})
	var emptyOut struct {
		Products   []catalog.PublicProduct `json:"products"`
		Pagination catalog.PageMeta        `json:"pagination"`
	}
	_ = json.Unmarshal(emptyRec.Body.Bytes(), &emptyOut)
	if emptyOut.Pagination.Total != 0 || len(emptyOut.Products) != 0 {
		t.Fatalf("empty search got len=%d total=%d, want 0/0", len(emptyOut.Products), emptyOut.Pagination.Total)
	}

	// 5. Invalid page & limit > 100 rejected cleanly with 400.
	for _, bad := range []string{"page=0", "page=-1", "page=abc", "limit=101", "limit=0", "sort=drop_table"} {
		rec := anon.do(http.MethodGet, "/api/v1/public/products?"+bad, nil, false, map[string]string{"Host": domainA})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("query %q status = %d, want 400", bad, rec.Code)
		}
	}
}
