//go:build integration

package stores_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/themes"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func TestStoreLocaleSettingsAndIsolationIntegration(t *testing.T) {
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
	domA := "locale-a-" + suffix + ".example.test"

	seed := func(sql string, args ...any) pgx.Row {
		return migConn.QueryRow(ctx, sql, args...)
	}
	if err := seed(`INSERT INTO public.tenants (name, slug, status) VALUES ($1, $2, 'active') RETURNING id::text`, "LocTA-"+suffix, "loc-ta-"+suffix).Scan(&tA); err != nil {
		t.Fatal(err)
	}
	if err := seed(`INSERT INTO public.tenants (name, slug, status) VALUES ($1, $2, 'active') RETURNING id::text`, "LocTB-"+suffix, "loc-tb-"+suffix).Scan(&tB); err != nil {
		t.Fatal(err)
	}
	if err := seed(`INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'StoreA', $2, 'active', 'TND', 'Africa/Tunis') RETURNING id::text`, tA, "store-a-"+suffix).Scan(&sA); err != nil {
		t.Fatal(err)
	}
	if err := seed(`INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'StoreB', $2, 'active', 'EUR', 'Europe/Paris') RETURNING id::text`, tB, "store-b-"+suffix).Scan(&sB); err != nil {
		t.Fatal(err)
	}
	if err := seed(`INSERT INTO public.users (email, name) VALUES ($1, 'UserA') RETURNING id::text`, "loc-ua-"+suffix+"@example.test").Scan(&uA); err != nil {
		t.Fatal(err)
	}
	if err := seed(`INSERT INTO public.users (email, name) VALUES ($1, 'UserB') RETURNING id::text`, "loc-ub-"+suffix+"@example.test").Scan(&uB); err != nil {
		t.Fatal(err)
	}
	if _, err := migConn.Exec(ctx, `INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role) VALUES ($1::uuid, $2::uuid, $3::uuid, 'owner'), ($4::uuid, $5::uuid, $6::uuid, 'owner')`, tA, sA, uA, tB, sB, uB); err != nil {
		t.Fatal(err)
	}
	if _, err := migConn.Exec(ctx, `INSERT INTO public.store_domains (tenant_id, store_id, domain, verification_status, is_primary, verified_at) VALUES ($1::uuid, $2::uuid, $3, 'verified', true, NOW())`, tA, sA, domA); err != nil {
		t.Fatal(err)
	}
	// Pre-seed sibling public setting key to prove jsonb_set preserves it.
	if _, err := migConn.Exec(ctx, `INSERT INTO public.store_settings (store_id, tenant_id, settings) VALUES ($1::uuid, $2::uuid, '{"public":{"brand_tagline":"KeepMe"},"private":{"secret":"Hidden"}}'::jsonb)`, sA, tA); err != nil {
		t.Fatal(err)
	}
	// Seed an explicitly published theme config so Store A passes the 00029 publish gate.
	pubThemeBytes, err := json.Marshal(themes.DefaultThemeConfig("moto", "StoreA", nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migConn.Exec(ctx, `INSERT INTO public.store_theme_configs (tenant_id, store_id, theme_key, theme_version, draft_config, published_config, revision, published_revision, published_at) VALUES ($1::uuid, $2::uuid, 'moto', '1.0.0', $3::jsonb, $3::jsonb, 1, 1, NOW())`, tA, sA, pubThemeBytes); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = migConn.Exec(context.Background(), `DELETE FROM public.tenants WHERE id = ANY($1::uuid[])`, []string{tA, tB})
		_, _ = migConn.Exec(context.Background(), `DELETE FROM public.users WHERE id = ANY($1::uuid[])`, []string{uA, uB})
	})

	storeRepo, _ := stores.NewPostgresRepository(db)
	storeSvc, _ := stores.NewService(storeRepo, nil, stores.ServiceConfig{})
	themeRepo, _ := themes.NewPostgresRepository(db)
	themeSvc, _ := themes.NewService(themeRepo, storeSvc, themes.ServiceConfig{})

	scA := middleware.StoreContext{TenantID: tA, StoreID: sA, UserID: uA, Role: "owner"}
	scB := middleware.StoreContext{TenantID: tB, StoreID: sB, UserID: uB, Role: "owner"}

	// Default for unconfigured Store B
	defB, err := storeSvc.GetStoreLocaleSettings(ctx, scB, sB)
	if err != nil {
		t.Fatalf("get default locale B: %v", err)
	}
	if defB.DefaultLocale != "en" || len(defB.EnabledLocales) != 3 || !defB.ShowLanguageSwitcher {
		t.Fatalf("unexpected default locale B: %+v", defB)
	}

	// Capture initial public theme ETag for Store A
	initialTheme, initialETag, err := themeSvc.ResolvePublicTheme(ctx, domA)
	if err != nil {
		t.Fatalf("resolve initial theme A: %v", err)
	}
	if initialTheme.Locale.DefaultLocale != "en" {
		t.Fatalf("expected initial theme locale en, got %+v", initialTheme.Locale)
	}

	// Update Store A locale to default=fr, enabled=[fr, ar]
	showTrue := true
	updatedA, err := storeSvc.UpdateStoreLocaleSettings(ctx, scA, sA, stores.UpdateLocaleSettingsInput{
		DefaultLocale:        "fr",
		EnabledLocales:       []string{"fr", "ar", "fr"},
		ShowLanguageSwitcher: &showTrue,
	})
	if err != nil {
		t.Fatalf("update locale A: %v", err)
	}
	if updatedA.DefaultLocale != "fr" || len(updatedA.EnabledLocales) != 2 {
		t.Fatalf("unexpected updated locale A: %+v", updatedA)
	}

	// Sibling public & private keys must be preserved!
	var rawSettings []byte
	if err := migConn.QueryRow(ctx, `SELECT settings FROM public.store_settings WHERE store_id = $1::uuid`, sA).Scan(&rawSettings); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	_ = json.Unmarshal(rawSettings, &parsed)
	pub := parsed["public"].(map[string]any)
	priv := parsed["private"].(map[string]any)
	if pub["brand_tagline"] != "KeepMe" || priv["secret"] != "Hidden" {
		t.Fatalf("sibling keys lost after locale update: %s", string(rawSettings))
	}

	// Public theme resolution reflects new locale AND produces a NEW ETag!
	afterTheme, afterETag, err := themeSvc.ResolvePublicTheme(ctx, domA)
	if err != nil {
		t.Fatalf("resolve updated theme A: %v", err)
	}
	if afterTheme.Locale.DefaultLocale != "fr" || len(afterTheme.Locale.EnabledLocales) != 2 {
		t.Fatalf("stale theme locale returned: %+v", afterTheme.Locale)
	}
	if afterETag == initialETag {
		t.Fatalf("expected ETag to change after locale update (both %q)", afterETag)
	}

	// Cross-tenant isolation: Store A cannot read/write Store B!
	if _, err := storeSvc.GetStoreLocaleSettings(ctx, scA, sB); !errors.Is(err, stores.ErrForbidden) {
		t.Fatalf("expected forbidden reading Store B from Store A, got %v", err)
	}
	if _, err := storeSvc.UpdateStoreLocaleSettings(ctx, scA, sB, stores.UpdateLocaleSettingsInput{
		DefaultLocale:  "ar",
		EnabledLocales: []string{"ar"},
	}); !errors.Is(err, stores.ErrForbidden) {
		t.Fatalf("expected forbidden updating Store B from Store A, got %v", err)
	}

	// Validation: default_locale not enabled rejected
	if _, err := storeSvc.UpdateStoreLocaleSettings(ctx, scA, sA, stores.UpdateLocaleSettingsInput{
		DefaultLocale:  "en",
		EnabledLocales: []string{"fr", "ar"},
	}); !errors.Is(err, stores.ErrInvalidInput) {
		t.Fatalf("expected invalid input when default disabled, got %v", err)
	}

	// Store B remains untouched
	stillB, _ := storeSvc.GetStoreLocaleSettings(ctx, scB, sB)
	if stillB.DefaultLocale != "en" {
		t.Fatalf("Store B mutated unexpectedly: %+v", stillB)
	}
}
