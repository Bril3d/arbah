//go:build integration

package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func TestCatalogTranslationsPersistenceAndIsolationIntegration(t *testing.T) {
	appURL := os.Getenv("TEST_DATABASE_URL")
	migURL := os.Getenv("TEST_MIGRATION_DATABASE_URL")
	if appURL == "" || migURL == "" {
		t.Skip("TEST_DATABASE_URL and TEST_MIGRATION_DATABASE_URL required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := database.New(ctx, database.Config{
		URL:               appURL,
		MaxConns:          5,
		MinConns:          1,
		MaxConnLifetime:   5 * time.Minute,
		MaxConnIdleTime:   time.Minute,
		HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("connect app db: %v", err)
	}
	defer db.Close()

	migConn, err := pgx.Connect(ctx, migURL)
	if err != nil {
		t.Fatalf("connect mig db: %v", err)
	}
	defer migConn.Close(ctx)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var tA, tB, sA, sB, uA, uB string
	if err := migConn.QueryRow(ctx, `INSERT INTO public.tenants (name, slug, status) VALUES ($1, $2, 'active') RETURNING id::text`, "TrTA-"+suffix, "tr-ta-"+suffix).Scan(&tA); err != nil {
		t.Fatal(err)
	}
	if err := migConn.QueryRow(ctx, `INSERT INTO public.tenants (name, slug, status) VALUES ($1, $2, 'active') RETURNING id::text`, "TrTB-"+suffix, "tr-tb-"+suffix).Scan(&tB); err != nil {
		t.Fatal(err)
	}
	if err := migConn.QueryRow(ctx, `INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'TrSA', $2, 'active', 'TND', 'Africa/Tunis') RETURNING id::text`, tA, "tr-sa-"+suffix).Scan(&sA); err != nil {
		t.Fatal(err)
	}
	if err := migConn.QueryRow(ctx, `INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'TrSB', $2, 'active', 'EUR', 'Europe/Paris') RETURNING id::text`, tB, "tr-sb-"+suffix).Scan(&sB); err != nil {
		t.Fatal(err)
	}
	if err := migConn.QueryRow(ctx, `INSERT INTO public.users (email, name) VALUES ($1, 'TrUA') RETURNING id::text`, "tr-ua-"+suffix+"@example.test").Scan(&uA); err != nil {
		t.Fatal(err)
	}
	if err := migConn.QueryRow(ctx, `INSERT INTO public.users (email, name) VALUES ($1, 'TrUB') RETURNING id::text`, "tr-ub-"+suffix+"@example.test").Scan(&uB); err != nil {
		t.Fatal(err)
	}
	if _, err := migConn.Exec(ctx, `INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role) VALUES ($1::uuid, $2::uuid, $3::uuid, 'owner'), ($4::uuid, $5::uuid, $6::uuid, 'owner')`, tA, sA, uA, tB, sB, uB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = migConn.Exec(context.Background(), `DELETE FROM public.tenants WHERE id = ANY($1::uuid[])`, []string{tA, tB})
		_, _ = migConn.Exec(context.Background(), `DELETE FROM public.users WHERE id = ANY($1::uuid[])`, []string{uA, uB})
	})

	storeRepo, _ := stores.NewPostgresRepository(db)
	storeSvc, _ := stores.NewService(storeRepo, nil, stores.ServiceConfig{})
	catRepo, _ := catalog.NewPostgresRepository(db)
	catSvc, _ := catalog.NewService(catRepo, storeSvc)

	scA := middleware.StoreContext{TenantID: tA, StoreID: sA, UserID: uA, Role: "owner"}
	scB := middleware.StoreContext{TenantID: tB, StoreID: sB, UserID: uB, Role: "owner"}

	catA, err := catSvc.CreateCategory(ctx, scA, catalog.CreateCategoryInput{
		Name: "Helmets", Slug: "helmets-" + suffix, Description: "Original desc",
	})
	if err != nil {
		t.Fatalf("create cat A: %v", err)
	}
	skuA := "HLM-" + suffix
	priceA := "199.90"
	prodA, err := catSvc.CreateProduct(ctx, scA, catalog.CreateProductInput{
		Name: "Carbon Helmet", Slug: "carbon-helmet-" + suffix, Description: "Lightweight helmet",
		Status: "active", ProductType: "simple", SKU: &skuA, Price: &priceA, InitialStock: 5,
	})
	if err != nil {
		t.Fatalf("create prod A: %v", err)
	}

	// Partial translation save for category
	catTr, err := catSvc.UpdateCategoryTranslations(ctx, scA, catA.ID, map[string]catalog.CategoryTranslation{
		"fr": {Name: "Casques"},
		"ar": {Name: "خوذات", Description: "خوذات حماية"},
	})
	if err != nil {
		t.Fatalf("update cat translations: %v", err)
	}
	if catTr["fr"].Name != "Casques" || catTr["ar"].Name != "خوذات" {
		t.Fatalf("unexpected cat translations: %+v", catTr)
	}

	// Partial translation save for product — must NEVER alter SKU, price, or stock!
	prodTr, err := catSvc.UpdateProductTranslations(ctx, scA, prodA.ID, map[string]catalog.ProductTranslation{
		"fr": {Name: "Casque carbone", SEOTitle: "Casque carbone léger"},
		"ar": {Name: "خوذة كربون"},
	})
	if err != nil {
		t.Fatalf("update prod translations: %v", err)
	}
	if prodTr["fr"].Name != "Casque carbone" || prodTr["ar"].Name != "خوذة كربون" {
		t.Fatalf("unexpected prod translations: %+v", prodTr)
	}

	// Verify unrelated product fields untouched
	reloaded, err := catSvc.GetProduct(ctx, scA, prodA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Name != "Carbon Helmet" || *reloaded.SKU != skuA || *reloaded.Price != priceA {
		t.Fatalf("translation update mutated base product fields: %+v", reloaded)
	}

	// Verify public catalog reads expose translations cleanly
	tcA := database.TenantContext{TenantID: tA, StoreID: sA}
	pubCats, err := catRepo.ListPublicCategories(ctx, tcA)
	if err != nil || len(pubCats) == 0 || pubCats[0].Translations["ar"].Name != "خوذات" {
		t.Fatalf("public categories missing translations: err=%v cats=%+v", err, pubCats)
	}
	pubProd, err := catRepo.GetPublicProductBySlug(ctx, tcA, prodA.Slug)
	if err != nil || pubProd.Translations["fr"].Name != "Casque carbone" {
		t.Fatalf("public product missing translations: err=%v prod=%+v", err, pubProd)
	}

	// Verify concurrent partial PATCH updates to different locales do NOT overwrite each other (FOR UPDATE merge)!
	errCh := make(chan error, 2)
	go func() {
		_, e := catSvc.UpdateProductTranslations(ctx, scA, prodA.ID, map[string]catalog.ProductTranslation{
			"en": {Name: "Carbon Helmet EN", Description: "English desc"},
		})
		errCh <- e
	}()
	go func() {
		_, e := catSvc.UpdateProductTranslations(ctx, scA, prodA.ID, map[string]catalog.ProductTranslation{
			"ar": {Name: "خوذة كربون محدثة", Description: "وصف عربي"},
		})
		errCh <- e
	}()
	for i := 0; i < 2; i++ {
		if e := <-errCh; e != nil {
			t.Fatalf("concurrent translation update failed: %v", e)
		}
	}
	afterConcurrent, err := catSvc.GetProductTranslations(ctx, scA, prodA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterConcurrent["en"].Name != "Carbon Helmet EN" || afterConcurrent["ar"].Name != "خوذة كربون محدثة" || afterConcurrent["fr"].Name != "Casque carbone" {
		t.Fatalf("concurrent merge lost a locale update: %+v", afterConcurrent)
	}

	// Verify explicitly passing an empty locale removes ONLY that locale while preserving others.
	afterClear, err := catSvc.UpdateProductTranslations(ctx, scA, prodA.ID, map[string]catalog.ProductTranslation{
		"en": {},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := afterClear["en"]; exists {
		t.Fatalf("expected en cleared, got %+v", afterClear)
	}
	if afterClear["ar"].Name != "خوذة كربون محدثة" || afterClear["fr"].Name != "Casque carbone" {
		t.Fatalf("clearing en erased other locales: %+v", afterClear)
	}

	// Cross-tenant isolation (FORCE RLS): Store B cannot read or mutate Store A's translations!
	if _, err := catSvc.GetProductTranslations(ctx, scB, prodA.ID); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant product translations read, got %v", err)
	}
	if _, err := catSvc.UpdateProductTranslations(ctx, scB, prodA.ID, map[string]catalog.ProductTranslation{
		"ar": {Name: "اختراق"},
	}); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant product translations write, got %v", err)
	}
	if _, err := catSvc.UpdateCategoryTranslations(ctx, scB, catA.ID, map[string]catalog.CategoryTranslation{
		"ar": {Name: "اختراق"},
	}); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant category translations write, got %v", err)
	}
}
