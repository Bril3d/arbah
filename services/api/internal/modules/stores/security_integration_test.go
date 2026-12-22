//go:build integration

package stores_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPublicDomainResolutionDatabaseSecurityIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 50)
	suffix := time.Now().UnixNano()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tenantID, _ := stores.NewUUIDv4()
	storeID, _ := stores.NewUUIDv4()
	verifiedDomain := fmt.Sprintf("sec-verified-%d.example.test", suffix)
	pendingDomain := fmt.Sprintf("sec-pending-%d.example.test", suffix)
	failedDomain := fmt.Sprintf("sec-failed-%d.example.test", suffix)

	t.Cleanup(func() {
		cleanupUsersAndTenants(t, env.ownerDB, []string{tenantID}, nil)
	})

	// Seed active tenant, active store, verified/pending/failed domains, and mixed public/private settings.
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.tenants (id, name, slug, status)
			VALUES ($1::uuid, 'Sec Tenant', $2, 'active')`,
			tenantID, fmt.Sprintf("sec-tenant-%d", suffix),
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.stores (id, tenant_id, name, slug, status, currency_code, time_zone)
			VALUES ($1::uuid, $2::uuid, 'Sec Store', 'sec-store', 'active', 'USD', 'UTC')`,
			storeID, tenantID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_settings (store_id, tenant_id, settings)
			VALUES ($1::uuid, $2::uuid, '{"public":{"theme":"classic"},"internal_secret":"top-secret-value","api_token":"tok_123"}'::jsonb)`,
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

	callLookup := func(domainArg any) (stores.PublicStoreResolution, bool, error) {
		tx, err := env.runtimeDB.Pool().BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			return stores.PublicStoreResolution{}, false, err
		}
		defer func() { _ = tx.Rollback(ctx) }()

		var res stores.PublicStoreResolution
		err = tx.QueryRow(ctx, `
			SELECT store_id::text, tenant_id::text, store_name, store_slug, currency_code, time_zone, domain, public_settings
			FROM public.resolve_verified_store_by_domain($1)`,
			domainArg,
		).Scan(
			&res.StoreID,
			&res.TenantID,
			&res.StoreName,
			&res.StoreSlug,
			&res.CurrencyCode,
			&res.TimeZone,
			&res.Domain,
			&res.PublicSettings,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return stores.PublicStoreResolution{}, false, nil
		}
		if err != nil {
			return stores.PublicStoreResolution{}, false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return stores.PublicStoreResolution{}, false, err
		}
		return res, true, nil
	}

	t.Run("1. authorized lookup of verified active domain succeeds and exposes only public settings", func(t *testing.T) {
		res, found, err := callLookup("  " + strings.ToUpper(verifiedDomain) + ". ")
		if err != nil {
			t.Fatalf("lookup failed: %v", err)
		}
		if !found {
			t.Fatal("expected verified domain to resolve")
		}
		if res.StoreID != storeID || res.TenantID != tenantID || res.Domain != verifiedDomain {
			t.Fatalf("unexpected resolution: %+v", res)
		}
		pubStr := string(res.PublicSettings)
		if !strings.Contains(pubStr, "classic") || strings.Contains(pubStr, "top-secret-value") || strings.Contains(pubStr, "tok_123") {
			t.Fatalf("unexpected public_settings exposure: %s", pubStr)
		}
		var parsed map[string]any
		if err := json.Unmarshal(res.PublicSettings, &parsed); err != nil || len(parsed) != 1 || parsed["theme"] != "classic" {
			t.Fatalf("expected only {\"theme\":\"classic\"}, got %s", pubStr)
		}
	})

	t.Run("2-3. unknown and unverified domains return no rows", func(t *testing.T) {
		for _, dom := range []string{
			fmt.Sprintf("nonexistent-%d.example.test", suffix),
			pendingDomain,
			failedDomain,
		} {
			if _, found, err := callLookup(dom); err != nil || found {
				t.Fatalf("lookup(%q) = found:%v err:%v, want (false, nil)", dom, found, err)
			}
		}
	})

	t.Run("4-5. suspended store and suspended tenant return no rows", func(t *testing.T) {
		if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'suspended' WHERE id = $1::uuid`, storeID); err != nil {
			t.Fatalf("suspend store: %v", err)
		}
		if _, found, err := callLookup(verifiedDomain); err != nil || found {
			t.Fatalf("suspended store lookup = found:%v err:%v, want (false, nil)", found, err)
		}
		_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'active' WHERE id = $1::uuid`, storeID)

		if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'suspended' WHERE id = $1::uuid`, tenantID); err != nil {
			t.Fatalf("suspend tenant: %v", err)
		}
		if _, found, err := callLookup(verifiedDomain); err != nil || found {
			t.Fatalf("suspended tenant lookup = found:%v err:%v, want (false, nil)", found, err)
		}
		_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'active' WHERE id = $1::uuid`, tenantID)
	})

	t.Run("6-7-13. malformed, SQL injection, NULL, control-char, and oversized inputs return no rows safely", func(t *testing.T) {
		malicious := []any{
			nil,
			"",
			"   ",
			"localhost",
			"https://" + verifiedDomain,
			verifiedDomain + "/admin",
			verifiedDomain + ":8080",
			"127.0.0.1",
			"*.example.test",
			verifiedDomain + "..",
			"-bad.example.test",
			"bad-.example.test",
			"shop.1234",
			verifiedDomain + "\n",
			"bücher.example",
			strings.Repeat("a", 250) + ".com",
			verifiedDomain + "' OR '1'='1",
			"'; DROP TABLE public.tenants; --",
			"' UNION SELECT id, id, name, slug, 'USD', 'UTC', 'x', '{}'::jsonb FROM public.tenants --",
			"%",
		}
		for _, input := range malicious {
			if _, found, err := callLookup(input); err != nil || found {
				t.Fatalf("malicious lookup(%v) = found:%v err:%v, want (false, nil)", input, found, err)
			}
		}

		// Confirm tenants table was untouched.
		var stillActive int
		if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.tenants WHERE id = $1::uuid`, tenantID).Scan(&stillActive); err != nil || stillActive != 1 {
			t.Fatalf("tenant existence check failed: count=%d err=%v", stillActive, err)
		}
	})

	t.Run("8. function metadata, owner, return signature, and non-object public settings handling", func(t *testing.T) {
		var owner, proconfig, resultCols string
		var secDef bool
		err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT r.rolname, p.prosecdef, COALESCE(array_to_string(p.proconfig, ','), ''), pg_get_function_result(p.oid)
			FROM pg_proc p
			JOIN pg_roles r ON r.oid = p.proowner
			JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = 'public' AND p.proname = 'resolve_verified_store_by_domain'`,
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
		for _, forbiddenCol := range []string{"verification_token_hash", "password_hash", "email", "user_id"} {
			if strings.Contains(resultCols, forbiddenCol) {
				t.Fatalf("function return signature contains forbidden field %q: %s", forbiddenCol, resultCols)
			}
		}

		// Non-object settings->'public' must degrade to {}.
		_, _ = env.ownerDB.Pool().Exec(ctx, `
			UPDATE public.store_settings SET settings = '{"public":["unexpected"],"secret":"x"}'::jsonb WHERE store_id = $1::uuid`, storeID)
		res, found, err := callLookup(verifiedDomain)
		if err != nil || !found {
			t.Fatalf("lookup after non-object public settings failed: found=%v err=%v", found, err)
		}
		if strings.TrimSpace(string(res.PublicSettings)) != "{}" {
			t.Fatalf("non-object public settings returned %s, want {}", string(res.PublicSettings))
		}
	})

	t.Run("9. RLS remains forced and lookup leaves no persistent tenant context", func(t *testing.T) {
		for _, tbl := range []string{"tenants", "stores", "store_memberships", "store_domains", "store_settings"} {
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
		}

		conn, err := env.runtimeDB.Pool().Acquire(ctx)
		if err != nil {
			t.Fatalf("acquire runtime conn: %v", err)
		}
		defer conn.Release()

		var dom string
		if err := conn.QueryRow(ctx, `SELECT domain FROM public.resolve_verified_store_by_domain($1)`, verifiedDomain).Scan(&dom); err != nil {
			t.Fatalf("direct call on runtime conn failed: %v", err)
		}

		var tid, sid, uid string
		if err := conn.QueryRow(ctx, `
			SELECT COALESCE(current_setting('app.current_tenant_id', true), ''),
			       COALESCE(current_setting('app.current_store_id', true), ''),
			       COALESCE(current_setting('app.current_user_id', true), '')`,
		).Scan(&tid, &sid, &uid); err != nil {
			t.Fatalf("inspect settings failed: %v", err)
		}
		if tid != "" || sid != "" || uid != "" {
			t.Fatalf("function left persistent session settings: tenant=%q store=%q user=%q", tid, sid, uid)
		}

		var directCount int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM public.store_domains`).Scan(&directCount); err != nil {
			t.Fatalf("direct SELECT store_domains failed: %v", err)
		}
		if directCount != 0 {
			t.Fatalf("direct SELECT store_domains without tenant context returned %d rows, want 0", directCount)
		}
	})

	t.Run("10-11. runtime role cannot execute unrelated privileged functions, modify function, or escalate roles", func(t *testing.T) {
		var pubExec bool
		if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT has_function_privilege('public', 'public.resolve_verified_store_by_domain(text)', 'EXECUTE')`).Scan(&pubExec); err != nil {
			t.Fatalf("check public execute failed: %v", err)
		}
		if pubExec {
			t.Fatal("PUBLIC must not have EXECUTE privilege on resolve_verified_store_by_domain")
		}

		var defACL string
		if err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT array_to_string(d.defaclacl, ',')
			FROM pg_default_acl d
			JOIN pg_roles r ON r.oid = d.defaclrole
			WHERE d.defaclobjtype = 'f' AND r.rolname = current_user`,
		).Scan(&defACL); err != nil {
			t.Fatalf("check pg_default_acl for functions failed: %v", err)
		}
		for _, entry := range strings.Split(defACL, ",") {
			if strings.HasPrefix(strings.TrimSpace(entry), "=") {
				t.Fatalf("default function ACL unexpectedly grants privileges to PUBLIC: %s", defACL)
			}
		}

		deniedStatements := []string{
			`SELECT pg_read_file('/etc/passwd')`,
			`SELECT * FROM public.goose_db_version`,
			`ALTER FUNCTION public.resolve_verified_store_by_domain(text) SECURITY INVOKER`,
			`CREATE OR REPLACE FUNCTION public.resolve_verified_store_by_domain(p_domain text) RETURNS TABLE (store_id uuid, tenant_id uuid, store_name text, store_slug text, currency_code char(3), time_zone text, domain text, public_settings jsonb) LANGUAGE sql AS 'SELECT NULL::uuid, NULL::uuid, NULL::text, NULL::text, NULL::char(3), NULL::text, NULL::text, NULL::jsonb'`,
			`DROP FUNCTION public.resolve_verified_store_by_domain(text)`,
			`SET ROLE arbah_test_user`,
		}
		for _, stmt := range deniedStatements {
			tx, err := env.runtimeDB.Pool().Begin(ctx)
			if err != nil {
				t.Fatalf("begin tx: %v", err)
			}
			_, execErr := tx.Exec(ctx, stmt)
			_ = tx.Rollback(ctx)
			if execErr == nil {
				t.Fatalf("expected permission error for statement: %s", stmt)
			}
		}

		// Verify arbah_app has no GRANT OPTION: attempting GRANT EXECUTE ... TO PUBLIC must leave PUBLIC privilege false.
		tx, err := env.runtimeDB.Pool().Begin(ctx)
		if err != nil {
			t.Fatalf("begin grant probe tx: %v", err)
		}
		_, _ = tx.Exec(ctx, `GRANT EXECUTE ON FUNCTION public.resolve_verified_store_by_domain(text) TO PUBLIC`)
		var pubExecAfter bool
		if err := tx.QueryRow(ctx, `SELECT has_function_privilege('public', 'public.resolve_verified_store_by_domain(text)', 'EXECUTE')`).Scan(&pubExecAfter); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("check public execute after grant probe failed: %v", err)
		}
		_ = tx.Rollback(ctx)
		if pubExecAfter {
			t.Fatal("runtime role unexpectedly granted EXECUTE to PUBLIC")
		}
	})

	t.Run("12. schema creation blocked and search_path / pg_temp shadowing cannot hijack lookup", func(t *testing.T) {
		var canCreate bool
		if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT has_schema_privilege('arbah_app', 'public', 'CREATE')`).Scan(&canCreate); err != nil {
			t.Fatalf("check schema CREATE privilege: %v", err)
		}
		if canCreate {
			t.Fatal("arbah_app must not have CREATE privilege on public schema")
		}

		for _, ddl := range []string{
			`CREATE TABLE public.shadow_domains (domain text)`,
			`CREATE FUNCTION public.shadow_fn() RETURNS int LANGUAGE sql AS 'SELECT 1'`,
		} {
			tx, err := env.runtimeDB.Pool().Begin(ctx)
			if err != nil {
				t.Fatalf("begin tx: %v", err)
			}
			_, execErr := tx.Exec(ctx, ddl)
			_ = tx.Rollback(ctx)
			if execErr == nil {
				t.Fatalf("expected permission denied for %s", ddl)
			}
		}

		// Create pg_temp shadowing table & lower() function and prepend pg_temp to caller search_path.
		tx, err := env.runtimeDB.Pool().Begin(ctx)
		if err != nil {
			t.Fatalf("begin pg_temp tx: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		if _, err := tx.Exec(ctx, `
			CREATE TEMP TABLE store_domains (
				tenant_id uuid, store_id uuid, domain text, verification_status text, is_primary boolean
			) ON COMMIT DROP;
			INSERT INTO pg_temp.store_domains VALUES (gen_random_uuid(), gen_random_uuid(), 'hijacked.example.test', 'verified', true);
			CREATE FUNCTION pg_temp.lower(t text) RETURNS text LANGUAGE sql AS 'SELECT ''hijacked.example.test''';
			SET LOCAL search_path = pg_temp, public;
		`); err != nil {
			t.Fatalf("setup pg_temp shadow objects: %v", err)
		}

		var gotStoreID, gotDomain string
		if err := tx.QueryRow(ctx, `SELECT store_id::text, domain FROM public.resolve_verified_store_by_domain($1)`, verifiedDomain).Scan(&gotStoreID, &gotDomain); err != nil {
			t.Fatalf("lookup under pg_temp shadow failed: %v", err)
		}
		if gotStoreID != storeID || gotDomain != verifiedDomain {
			t.Fatalf("pg_temp shadowing altered lookup result: store=%q domain=%q", gotStoreID, gotDomain)
		}

		var hijackedCount int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM public.resolve_verified_store_by_domain('hijacked.example.test')`).Scan(&hijackedCount); err != nil {
			t.Fatalf("hijacked domain probe failed: %v", err)
		}
		if hijackedCount != 0 {
			t.Fatalf("pg_temp table was resolved instead of public.store_domains")
		}
	})

	t.Run("14. unauthorized database role cannot execute resolve_verified_store_by_domain", func(t *testing.T) {
		unauthRole := fmt.Sprintf("arbah_unauth_probe_%d", suffix)
		if _, err := env.ownerDB.Pool().Exec(ctx, fmt.Sprintf(`CREATE ROLE %s NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS`, unauthRole)); err != nil {
			t.Fatalf("create unauth probe role: %v", err)
		}
		t.Cleanup(func() {
			cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cleanCancel()
			_, _ = env.ownerDB.Pool().Exec(cleanCtx, fmt.Sprintf(`REVOKE ALL ON SCHEMA public FROM %s`, unauthRole))
			_, _ = env.ownerDB.Pool().Exec(cleanCtx, fmt.Sprintf(`DROP ROLE IF EXISTS %s`, unauthRole))
		})

		if _, err := env.ownerDB.Pool().Exec(ctx, fmt.Sprintf(`GRANT USAGE ON SCHEMA public TO %s`, unauthRole)); err != nil {
			t.Fatalf("grant usage to probe role: %v", err)
		}

		var canExec bool
		if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT has_function_privilege($1, 'public.resolve_verified_store_by_domain(text)', 'EXECUTE')`, unauthRole).Scan(&canExec); err != nil {
			t.Fatalf("check has_function_privilege for unauth role: %v", err)
		}
		if canExec {
			t.Fatalf("unauthorized role %s unexpectedly has EXECUTE privilege", unauthRole)
		}

		tx, err := env.ownerDB.Pool().Begin(ctx)
		if err != nil {
			t.Fatalf("begin unauth probe tx: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL ROLE %s`, unauthRole)); err != nil {
			t.Fatalf("set local role failed: %v", err)
		}
		var dummy string
		err = tx.QueryRow(ctx, `SELECT domain FROM public.resolve_verified_store_by_domain($1)`, verifiedDomain).Scan(&dummy)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected SQLSTATE 42501 insufficient_privilege for unauthorized role, got %v", err)
		}
	})
}
