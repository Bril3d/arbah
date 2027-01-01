//go:build integration

package themes_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/themes"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPublicPublishedThemeResolutionDatabaseSecurityIntegration(t *testing.T) {
	env := openIntegrationEnv(t, nil)
	suffix := time.Now().UnixNano()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tenantID, _ := stores.NewUUIDv4()
	storeID, _ := stores.NewUUIDv4()
	verifiedDomain := fmt.Sprintf("theme-sec-verified-%d.example.test", suffix)
	pendingDomain := fmt.Sprintf("theme-sec-pending-%d.example.test", suffix)
	failedDomain := fmt.Sprintf("theme-sec-failed-%d.example.test", suffix)

	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, []string{tenantID}, nil)
	})

	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.tenants (id, name, slug, status)
			VALUES ($1::uuid, 'Theme Sec Tenant', $2, 'active')`,
			tenantID, fmt.Sprintf("theme-sec-tenant-%d", suffix),
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.stores (id, tenant_id, name, slug, status, currency_code, time_zone)
			VALUES ($1::uuid, $2::uuid, 'Theme Sec Store', 'theme-sec-store', 'active', 'USD', 'UTC')`,
			storeID, tenantID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_settings (store_id, tenant_id, settings)
			VALUES ($1::uuid, $2::uuid, '{"public":{"announcement":"Legacy Note"},"internal_secret":"top-secret-theme-val"}'::jsonb)`,
			storeID, tenantID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_domains (tenant_id, store_id, domain, verification_status, is_primary, verified_at)
			VALUES
				($1::uuid, $2::uuid, $3, 'verified', TRUE, NOW()),
				($1::uuid, $2::uuid, $4, 'pending', FALSE, NULL),
				($1::uuid, $2::uuid, $5, 'failed', FALSE, NULL)`,
			tenantID, storeID, verifiedDomain, pendingDomain, failedDomain,
		); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("seed tenant data failed: %v", err)
	}

	callLookup := func(domainArg any) (themes.PublishedThemeLookupRow, bool, error) {
		tx, err := env.runtimeDB.Pool().BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			return themes.PublishedThemeLookupRow{}, false, err
		}
		defer func() { _ = tx.Rollback(ctx) }()

		var row themes.PublishedThemeLookupRow
		var keyStr string
		err = tx.QueryRow(ctx, `
			SELECT store_id::text, tenant_id::text, store_name, store_slug, currency_code,
			       time_zone, domain, theme_key, theme_version, published_revision,
			       published_at, published_config, legacy_public_settings
			FROM public.resolve_published_store_theme_by_domain($1)`,
			domainArg,
		).Scan(
			&row.StoreID,
			&row.TenantID,
			&row.StoreName,
			&row.StoreSlug,
			&row.CurrencyCode,
			&row.TimeZone,
			&row.Domain,
			&keyStr,
			&row.ThemeVersion,
			&row.PublishedRevision,
			&row.PublishedAt,
			&row.PublishedConfigRaw,
			&row.LegacyPublicSettings,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return themes.PublishedThemeLookupRow{}, false, nil
		}
		if err != nil {
			return themes.PublishedThemeLookupRow{}, false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return themes.PublishedThemeLookupRow{}, false, err
		}
		row.ThemeKey = themes.ThemeKey(keyStr)
		return row, true, nil
	}

	t.Run("1. active verified store without published theme row fails closed (not found)", func(t *testing.T) {
		_, found, err := callLookup("  " + strings.ToUpper(verifiedDomain) + ". ")
		if err != nil {
			t.Fatalf("lookup failed: %v", err)
		}
		if found {
			t.Fatal("expected verified domain without published store_theme_configs row to return zero rows")
		}
	})

	t.Run("2. unpublished draft_config is NEVER projected, and published_config excludes draft edits", func(t *testing.T) {
		if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID}, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO public.store_theme_configs (tenant_id, store_id, theme_key, theme_version, draft_config, published_config, revision)
				VALUES ($1::uuid, $2::uuid, 'moto', '1.0.0', '{"draft_secret":"UNPUBLISHED_DRAFT_ONLY"}'::jsonb, NULL, 1)`,
				tenantID, storeID,
			)
			return err
		}); err != nil {
			t.Fatalf("insert draft-only config: %v", err)
		}

		_, found, err := callLookup(verifiedDomain)
		if err != nil {
			t.Fatalf("lookup with unpublished draft failed: %v", err)
		}
		if found {
			t.Fatal("unpublished draft must NOT resolve publicly")
		}

		// Now publish v1 and keep a different v2 draft.
		if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID}, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				UPDATE public.store_theme_configs
				SET draft_config = '{"marker":"DRAFT_V2_SECRET"}'::jsonb,
				    published_config = '{"marker":"PUBLISHED_V1_SAFE"}'::jsonb,
				    revision = 2,
				    published_revision = 1,
				    published_at = NOW()
				WHERE store_id = $1::uuid AND theme_key = 'moto'`,
				storeID,
			)
			return err
		}); err != nil {
			t.Fatalf("update draft + published config: %v", err)
		}

		row, found, err := callLookup(verifiedDomain)
		if err != nil || !found {
			t.Fatalf("lookup with published config failed: found=%v err=%v", found, err)
		}
		var parsed map[string]string
		if err := json.Unmarshal(row.PublishedConfigRaw, &parsed); err != nil {
			t.Fatalf("unmarshal published_config: %v", err)
		}
		if parsed["marker"] != "PUBLISHED_V1_SAFE" || strings.Contains(string(row.PublishedConfigRaw), "DRAFT_V2_SECRET") {
			t.Fatalf("unexpected published_config: %s", string(row.PublishedConfigRaw))
		}
	})

	t.Run("3. unknown, unverified domains and suspended store/tenant return no rows", func(t *testing.T) {
		for _, dom := range []string{
			fmt.Sprintf("missing-%d.example.test", suffix),
			pendingDomain,
			failedDomain,
		} {
			if _, found, err := callLookup(dom); err != nil || found {
				t.Fatalf("lookup(%q) = found:%v err:%v, want (false, nil)", dom, found, err)
			}
		}

		_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'suspended' WHERE id = $1::uuid`, storeID)
		if _, found, err := callLookup(verifiedDomain); err != nil || found {
			t.Fatalf("suspended store lookup = found:%v err:%v, want (false, nil)", found, err)
		}
		_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'active' WHERE id = $1::uuid`, storeID)

		_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'suspended' WHERE id = $1::uuid`, tenantID)
		if _, found, err := callLookup(verifiedDomain); err != nil || found {
			t.Fatalf("suspended tenant lookup = found:%v err:%v, want (false, nil)", found, err)
		}
		_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'active' WHERE id = $1::uuid`, tenantID)
	})

	t.Run("4. malformed, SQL injection, NULL, control-char inputs return no rows safely", func(t *testing.T) {
		malicious := []any{
			nil, "", "   ", "localhost", "https://" + verifiedDomain,
			verifiedDomain + ":8080", "127.0.0.1", verifiedDomain + "\n",
			strings.Repeat("a", 250) + ".com",
			verifiedDomain + "' OR '1'='1",
			"'; DROP TABLE public.store_theme_configs; --",
		}
		for _, input := range malicious {
			if _, found, err := callLookup(input); err != nil || found {
				t.Fatalf("malicious lookup(%v) = found:%v err:%v, want (false, nil)", input, found, err)
			}
		}
	})

	t.Run("5. function security metadata and return columns exclude draft_config and secrets", func(t *testing.T) {
		var owner, proconfig, resultCols string
		var secDef bool
		err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT r.rolname, p.prosecdef, COALESCE(array_to_string(p.proconfig, ','), ''), pg_get_function_result(p.oid)
			FROM pg_proc p
			JOIN pg_roles r ON r.oid = p.proowner
			JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = 'public' AND p.proname = 'resolve_published_store_theme_by_domain'`,
		).Scan(&owner, &secDef, &proconfig, &resultCols)
		if err != nil {
			t.Fatalf("inspect pg_proc failed: %v", err)
		}
		if owner == "arbah_app" || owner == "arbah_test_app" || !secDef {
			t.Fatalf("unexpected function owner=%q secDef=%v", owner, secDef)
		}
		if proconfig != "search_path=pg_catalog, pg_temp" {
			t.Fatalf("proconfig = %q, want search_path=pg_catalog, pg_temp", proconfig)
		}
		for _, forbiddenCol := range []string{"draft_config", "exchange_code_hash", "preview_token_hash", "password_hash", "email", "user_id"} {
			if strings.Contains(resultCols, forbiddenCol) {
				t.Fatalf("function return signature contains forbidden field %q: %s", forbiddenCol, resultCols)
			}
		}
	})

	t.Run("6. forced RLS on all theme tables and zero session state leakage", func(t *testing.T) {
		for _, tbl := range []string{"store_theme_selections", "store_theme_configs", "store_theme_preview_sessions"} {
			var rls, forceRLS bool
			if err := env.ownerDB.Pool().QueryRow(ctx, `
				SELECT c.relrowsecurity, c.relforcerowsecurity
				FROM pg_class c
				JOIN pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = 'public' AND c.relname = $1`, tbl).Scan(&rls, &forceRLS); err != nil {
				t.Fatalf("check RLS on %s: %v", tbl, err)
			}
			if !rls || !forceRLS {
				t.Fatalf("table %s missing forced RLS (rls=%v, force=%v)", tbl, rls, forceRLS)
			}

			var directCount int
			if err := env.runtimeDB.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM public."+tbl).Scan(&directCount); err != nil {
				t.Fatalf("direct SELECT %s failed: %v", tbl, err)
			}
			if directCount != 0 {
				t.Fatalf("direct SELECT %s without tenant context returned %d rows, want 0", tbl, directCount)
			}
		}

		// Ensure a published config exists for direct-call & pg_temp probes in subtests 6 and 7.
		if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID}, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				UPDATE public.store_theme_configs
				SET published_config = '{"marker":"PUBLISHED_V1_SAFE"}'::jsonb,
				    published_revision = 1,
				    published_at = NOW()
				WHERE store_id = $1::uuid AND theme_key = 'moto'`,
				storeID,
			)
			return err
		}); err != nil {
			t.Fatalf("re-publish config for subtest 6/7: %v", err)
		}

		conn, err := env.runtimeDB.Pool().Acquire(ctx)
		if err != nil {
			t.Fatalf("acquire runtime conn: %v", err)
		}
		defer conn.Release()

		var dom string
		if err := conn.QueryRow(ctx, `SELECT domain FROM public.resolve_published_store_theme_by_domain($1)`, verifiedDomain).Scan(&dom); err != nil {
			t.Fatalf("direct call failed: %v", err)
		}
		var tid, sid, uid string
		_ = conn.QueryRow(ctx, `
			SELECT COALESCE(current_setting('app.current_tenant_id', true), ''),
			       COALESCE(current_setting('app.current_store_id', true), ''),
			       COALESCE(current_setting('app.current_user_id', true), '')`,
		).Scan(&tid, &sid, &uid)
		if tid != "" || sid != "" || uid != "" {
			t.Fatalf("function left persistent session settings: tenant=%q store=%q user=%q", tid, sid, uid)
		}
	})

	t.Run("7. PUBLIC revoked, unauthorized role blocked, pg_temp shadowing cannot hijack", func(t *testing.T) {
		var pubExec bool
		if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT has_function_privilege('public', 'public.resolve_published_store_theme_by_domain(text)', 'EXECUTE')`).Scan(&pubExec); err != nil {
			t.Fatalf("check public execute failed: %v", err)
		}
		if pubExec {
			t.Fatal("PUBLIC must not have EXECUTE privilege on resolve_published_store_theme_by_domain")
		}

		unauthRole := fmt.Sprintf("arbah_theme_unauth_%d", suffix)
		if _, err := env.ownerDB.Pool().Exec(ctx, fmt.Sprintf(`CREATE ROLE %s NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS`, unauthRole)); err != nil {
			t.Fatalf("create unauth role: %v", err)
		}
		t.Cleanup(func() {
			cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cleanCancel()
			_, _ = env.ownerDB.Pool().Exec(cleanCtx, fmt.Sprintf(`REVOKE ALL ON SCHEMA public FROM %s`, unauthRole))
			_, _ = env.ownerDB.Pool().Exec(cleanCtx, fmt.Sprintf(`DROP ROLE IF EXISTS %s`, unauthRole))
		})
		_, _ = env.ownerDB.Pool().Exec(ctx, fmt.Sprintf(`GRANT USAGE ON SCHEMA public TO %s`, unauthRole))

		tx, err := env.ownerDB.Pool().Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL ROLE %s`, unauthRole)); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("set local role: %v", err)
		}
		var dummy string
		err = tx.QueryRow(ctx, `SELECT domain FROM public.resolve_published_store_theme_by_domain($1)`, verifiedDomain).Scan(&dummy)
		_ = tx.Rollback(ctx)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected SQLSTATE 42501 for unauthorized role, got %v", err)
		}

		// pg_temp shadow probe
		shadowTx, err := env.runtimeDB.Pool().Begin(ctx)
		if err != nil {
			t.Fatalf("begin shadow tx: %v", err)
		}
		defer func() { _ = shadowTx.Rollback(ctx) }()
		if _, err := shadowTx.Exec(ctx, `
			CREATE TEMP TABLE store_theme_configs (tenant_id uuid, store_id uuid, theme_key text, theme_version text, published_revision int, published_at timestamptz, published_config jsonb) ON COMMIT DROP;
			CREATE FUNCTION pg_temp.lower(t text) RETURNS text LANGUAGE sql AS 'SELECT ''hijacked.example.test''';
			SET LOCAL search_path = pg_temp, public;
		`); err != nil {
			t.Fatalf("setup pg_temp shadow: %v", err)
		}
		var gotStoreID, gotDomain string
		if err := shadowTx.QueryRow(ctx, `SELECT store_id::text, domain FROM public.resolve_published_store_theme_by_domain($1)`, verifiedDomain).Scan(&gotStoreID, &gotDomain); err != nil {
			t.Fatalf("lookup under pg_temp shadow failed: %v", err)
		}
		if gotStoreID != storeID || gotDomain != verifiedDomain {
			t.Fatalf("pg_temp shadow altered result: store=%q domain=%q", gotStoreID, gotDomain)
		}
	})
}
