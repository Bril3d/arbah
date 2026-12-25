//go:build integration

package database_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func ensureTestMigrationsApplied(t *testing.T, ownerDB *database.DB) {
	t.Helper()

	migDir := filepath.Join("..", "..", "..", "migrations")
	if _, err := os.Stat(migDir); err != nil {
		t.Fatalf("migrations directory %q not accessible: %v", migDir, err)
	}

	sqlDB := stdlib.OpenDBFromPool(ownerDB.Pool())
	t.Cleanup(func() { _ = sqlDB.Close() })

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migDir))
	if err != nil {
		t.Fatalf("goose.NewProvider() failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("goose provider.Up() failed: %v", err)
	}

	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		t.Fatalf("goose GetDBVersion() failed: %v", err)
	}
	if version < 3 {
		t.Fatalf("expected migration version >= 3, got %d", version)
	}
}

func openOwnerAndRuntimeDBs(t *testing.T) (ownerDB, runtimeDB *database.DB) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ownerDB, err := database.New(ctx, mustTestMigrationConfig(t))
	if err != nil {
		t.Fatalf("open owner DB failed: %v", err)
	}
	t.Cleanup(ownerDB.Close)

	ensureTestMigrationsApplied(t, ownerDB)

	runtimeDB = openIntegrationDB(t)
	return ownerDB, runtimeDB
}

func assertPgErrCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected PostgreSQL error code %s, got nil", wantCode)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected *pgconn.PgError with code %s, got %T (%v)", wantCode, err, err)
	}
	if pgErr.Code != wantCode {
		t.Fatalf("PgError.Code = %s (%s), want %s", pgErr.Code, pgErr.Message, wantCode)
	}
}

func TestIntegrationRoleAndRLSSafety(t *testing.T) {
	_, runtimeDB := openOwnerAndRuntimeDBs(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var currentRole string
	var rolSuper, rolBypassRLS, rolCreateRole, rolCreateDB bool
	err := runtimeDB.Pool().QueryRow(ctx, `
		SELECT current_user, rolsuper, rolbypassrls, rolcreaterole, rolcreatedb
		FROM pg_roles
		WHERE rolname = current_user
	`).Scan(&currentRole, &rolSuper, &rolBypassRLS, &rolCreateRole, &rolCreateDB)
	if err != nil {
		t.Fatalf("query current role privileges failed: %v", err)
	}

	if rolSuper {
		t.Fatalf("runtime role %q must NOT be superuser", currentRole)
	}
	if rolBypassRLS {
		t.Fatalf("runtime role %q must NOT have BYPASSRLS", currentRole)
	}
	if rolCreateRole || rolCreateDB {
		t.Fatalf("runtime role %q must NOT have CREATEROLE or CREATEDB", currentRole)
	}

	// Confirm the runtime role does not own any tables and FORCE RLS is enabled on tenant-owned tables.
	rows, err := runtimeDB.Pool().Query(ctx, `
		SELECT t.tablename, t.tableowner, c.relrowsecurity, c.relforcerowsecurity
		FROM pg_tables t
		JOIN pg_class c ON c.relname = t.tablename
		JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = t.schemaname
		WHERE t.schemaname = 'public'
		  AND t.tablename IN ('tenants', 'users', 'stores', 'store_memberships', 'store_domains', 'store_settings')
		ORDER BY t.tablename
	`)
	if err != nil {
		t.Fatalf("query pg_tables/pg_class failed: %v", err)
	}
	defer rows.Close()

	checked := 0
	for rows.Next() {
		var tableName, owner string
		var rlsEnabled, rlsForced bool
		if err := rows.Scan(&tableName, &owner, &rlsEnabled, &rlsForced); err != nil {
			t.Fatalf("scan table metadata failed: %v", err)
		}
		checked++
		if owner == currentRole || owner == "arbah_app" {
			t.Fatalf("table %q is owned by runtime role %q", tableName, owner)
		}
		if tableName != "users" && (!rlsEnabled || !rlsForced) {
			t.Fatalf("tenant table %q must have RLS enabled and forced (enabled=%v, forced=%v)", tableName, rlsEnabled, rlsForced)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate table metadata failed: %v", err)
	}
	if checked != 6 {
		t.Fatalf("expected metadata for 6 tables, got %d", checked)
	}

	// Confirm runtime role cannot create tables or disable RLS.
	if _, err := runtimeDB.Pool().Exec(ctx, "CREATE TABLE should_fail_unprivileged (id INT)"); err == nil {
		t.Fatal("runtime role should not be able to CREATE TABLE in public schema")
	}
	if _, err := runtimeDB.Pool().Exec(ctx, "ALTER TABLE tenants DISABLE ROW LEVEL SECURITY"); err == nil {
		t.Fatal("runtime role should not be able to alter RLS on tenants")
	}
}

func TestIntegrationMultiTenantSchemaConstraints(t *testing.T) {
	ownerDB, runtimeDB := openOwnerAndRuntimeDBs(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	suffix := time.Now().UnixNano()
	tenantAID := fmt.Sprintf("10000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	tenantBID := fmt.Sprintf("20000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	missingTenantID := "30000000-0000-4000-8000-000000000099"
	storeAID := fmt.Sprintf("40000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeBID := fmt.Sprintf("50000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	userID := fmt.Sprintf("60000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_settings WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_domains WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_memberships WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM stores WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM tenants WHERE id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM users WHERE id = $1", userID)
	})

	// Seed Tenant A, Tenant B, and a user.
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants (id, name, slug) VALUES ($1, $2, $3)", tenantAID, "Acme A", fmt.Sprintf("acme-a-%d", suffix)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO users (id, email, name) VALUES ($1, $2, $3)", userID, fmt.Sprintf("alice-%d@example.test", suffix), "Alice"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO stores (id, tenant_id, name, slug, currency_code, time_zone) VALUES ($1, $2, $3, $4, $5, $6)", storeAID, tenantAID, "Main Store", "main", "USD", "UTC")
		return err
	}); err != nil {
		t.Fatalf("seed Tenant A failed: %v", err)
	}

	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants (id, name, slug) VALUES ($1, $2, $3)", tenantBID, "Beta B", fmt.Sprintf("beta-b-%d", suffix)); err != nil {
			return err
		}
		// Same store slug ("main") across a DIFFERENT tenant must succeed.
		_, err := tx.Exec(ctx, "INSERT INTO stores (id, tenant_id, name, slug, currency_code, time_zone) VALUES ($1, $2, $3, $4, $5, $6)", storeBID, tenantBID, "Beta Main", "main", "EUR", "UTC")
		return err
	}); err != nil {
		t.Fatalf("seed Tenant B failed: %v", err)
	}

	// Duplicate tenant slug must be rejected.
	err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: missingTenantID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO tenants (id, name, slug) VALUES ($1, $2, $3)", missingTenantID, "Dup", fmt.Sprintf("acme-a-%d", suffix))
		return err
	})
	assertPgErrCode(t, err, "23505")

	// Foreign key prevents store for non-existent tenant.
	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: missingTenantID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO stores (tenant_id, name, slug, currency_code) VALUES ($1, $2, $3, $4)", missingTenantID, "Orphan", "orphan", "USD")
		return err
	})
	assertPgErrCode(t, err, "23503")

	// Duplicate store slug within the same tenant must be rejected.
	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO stores (tenant_id, name, slug, currency_code) VALUES ($1, $2, $3, $4)", tenantAID, "Duplicate Main", "main", "USD")
		return err
	})
	assertPgErrCode(t, err, "23505")

	// Global domain uniqueness across tenants must reject duplicate domain.
	sharedDomain := fmt.Sprintf("shop-%d.example.test", suffix)
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, StoreID: storeAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_domains (tenant_id, store_id, domain, verification_status, is_primary) VALUES ($1, $2, $3, 'verified', true)", tenantAID, storeAID, sharedDomain)
		return err
	}); err != nil {
		t.Fatalf("insert Tenant A domain failed: %v", err)
	}

	// AUD-004: Pending unverified claim by Tenant B is allowed (anti-squatting),
	// while a second VERIFIED row for the same domain must be rejected with 23505.
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID, StoreID: storeBID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_domains (tenant_id, store_id, domain, verification_status, is_primary) VALUES ($1, $2, $3, 'pending', false)", tenantBID, storeBID, sharedDomain)
		return err
	}); err != nil {
		t.Fatalf("expected unverified pending claim for Tenant B to be allowed under partial unique index, got: %v", err)
	}

	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID, StoreID: storeBID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_domains (tenant_id, store_id, domain, verification_status, is_primary) VALUES ($1, $2, $3, 'verified', true)", tenantBID, storeBID, sharedDomain)
		return err
	})
	assertPgErrCode(t, err, "23505")

	// Membership constraints: invalid user FK, invalid role check, duplicate membership, cross-tenant store FK mismatch.
	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, StoreID: storeAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'owner')", tenantAID, storeAID, "99999999-0000-4000-8000-000000000099")
		return err
	})
	assertPgErrCode(t, err, "23503")

	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, StoreID: storeAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'superadmin')", tenantAID, storeAID, userID)
		return err
	})
	assertPgErrCode(t, err, "23514")

	// Cross-tenant composite FK (Tenant A's tenant_id paired with Tenant B's store_id) must fail FK constraint.
	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'owner')", tenantAID, storeBID, userID)
		return err
	})
	assertPgErrCode(t, err, "23503")

	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, StoreID: storeAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'owner')", tenantAID, storeAID, userID)
		return err
	}); err != nil {
		t.Fatalf("insert valid membership failed: %v", err)
	}

	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, StoreID: storeAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'admin')", tenantAID, storeAID, userID)
		return err
	})
	assertPgErrCode(t, err, "23505")
}

func TestIntegrationTenantAndStoreRLSIsolation(t *testing.T) {
	ownerDB, _ := openOwnerAndRuntimeDBs(t)

	// Force a single-connection runtime pool so we prove zero context leakage across pooled queries.
	singleConnCfg := mustTestDatabaseConfig(t)
	singleConnCfg.MaxConns = 1
	singleConnCfg.MinConns = 1

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	runtimeDB, err := database.New(ctx, singleConnCfg)
	if err != nil {
		t.Fatalf("open single-conn runtime pool failed: %v", err)
	}
	t.Cleanup(runtimeDB.Close)

	suffix := time.Now().UnixNano()
	tenantAID := fmt.Sprintf("11000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	tenantBID := fmt.Sprintf("22000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeA1ID := fmt.Sprintf("41000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeA2ID := fmt.Sprintf("42000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeB1ID := fmt.Sprintf("51000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	userAID := fmt.Sprintf("61000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	userBID := fmt.Sprintf("62000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_settings WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_domains WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_memberships WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM stores WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM tenants WHERE id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM users WHERE id IN ($1, $2)", userAID, userBID)
	})

	// Seed Tenant A (with Store A1 and Store A2) and Tenant B (with Store B1) using restricted runtime role.
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants (id, name, slug) VALUES ($1, 'Tenant A', $2)", tenantAID, fmt.Sprintf("tenant-a-%d", suffix)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO users (id, email, name) VALUES ($1, $2, 'User A')", userAID, fmt.Sprintf("user-a-%d@example.test", suffix)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO stores (id, tenant_id, name, slug, currency_code) VALUES ($1, $2, 'Store A1', 'store-a1', 'USD'), ($3, $2, 'Store A2', 'store-a2', 'USD')", storeA1ID, tenantAID, storeA2ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'owner')", tenantAID, storeA1ID, userAID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO store_domains (tenant_id, store_id, domain, verification_status, is_primary) VALUES ($1, $2, $3, 'verified', true), ($1, $4, $5, 'verified', true)", tenantAID, storeA1ID, fmt.Sprintf("a1-%d.example.test", suffix), storeA2ID, fmt.Sprintf("a2-%d.example.test", suffix)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO store_settings (store_id, tenant_id, settings) VALUES ($1, $2, '{\"theme\":\"light\"}'), ($3, $2, '{\"theme\":\"dark\"}')", storeA1ID, tenantAID, storeA2ID)
		return err
	}); err != nil {
		t.Fatalf("seed Tenant A failed: %v", err)
	}

	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID, UserID: userBID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants (id, name, slug) VALUES ($1, 'Tenant B', $2)", tenantBID, fmt.Sprintf("tenant-b-%d", suffix)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO users (id, email, name) VALUES ($1, $2, 'User B')", userBID, fmt.Sprintf("user-b-%d@example.test", suffix)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO stores (id, tenant_id, name, slug, currency_code) VALUES ($1, $2, 'Store B1', 'store-b1', 'EUR')", storeB1ID, tenantBID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'owner')", tenantBID, storeB1ID, userBID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO store_domains (tenant_id, store_id, domain, verification_status, is_primary) VALUES ($1, $2, $3, 'verified', true)", tenantBID, storeB1ID, fmt.Sprintf("b1-%d.example.test", suffix)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO store_settings (store_id, tenant_id, settings) VALUES ($1, $2, '{\"theme\":\"secret-b\"}')", storeB1ID, tenantBID)
		return err
	}); err != nil {
		t.Fatalf("seed Tenant B failed: %v", err)
	}

	// 1. Queries without tenant context fail closed (0 rows visible, inserts rejected).
	for _, table := range []string{"tenants", "stores", "store_memberships", "store_domains", "store_settings"} {
		var count int
		if err := runtimeDB.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
			t.Fatalf("unscoped SELECT COUNT(*) FROM %s failed: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("unscoped SELECT FROM %s returned %d rows, expected fail-closed 0", table, count)
		}
	}
	_, err = runtimeDB.Pool().Exec(ctx, "INSERT INTO tenants (name, slug) VALUES ('NoCtx', $1)", fmt.Sprintf("noctx-%d", suffix))
	assertPgErrCode(t, err, "42501")

	// 2. Tenant A cannot read, insert, update, or delete Tenant B's records.
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID}, func(ctx context.Context, tx pgx.Tx) error {
		var tenantCount, storeCount, domainCount, settingsCount, membershipCount int
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM tenants").Scan(&tenantCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM stores").Scan(&storeCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM store_domains").Scan(&domainCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM store_settings").Scan(&settingsCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM store_memberships").Scan(&membershipCount); err != nil {
			return err
		}
		if tenantCount != 1 || storeCount != 2 || domainCount != 2 || settingsCount != 2 || membershipCount != 1 {
			t.Fatalf("Tenant A counts = (tenants:%d stores:%d domains:%d settings:%d memberships:%d), want (1,2,2,2,1)",
				tenantCount, storeCount, domainCount, settingsCount, membershipCount)
		}

		// Guessing Tenant B IDs for update or delete affects 0 rows.
		tag, err := tx.Exec(ctx, "UPDATE stores SET name = 'hijacked' WHERE id = $1", storeB1ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Fatalf("Tenant A updated %d rows of Tenant B store", tag.RowsAffected())
		}
		tag, err = tx.Exec(ctx, "DELETE FROM store_domains WHERE tenant_id = $1", tenantBID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Fatalf("Tenant A deleted %d rows of Tenant B domains", tag.RowsAffected())
		}
		tag, err = tx.Exec(ctx, "DELETE FROM store_settings WHERE store_id = $1", storeB1ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Fatalf("Tenant A deleted %d rows of Tenant B settings", tag.RowsAffected())
		}
		tag, err = tx.Exec(ctx, "UPDATE tenants SET name = 'hijacked' WHERE id = $1", tenantBID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Fatalf("Tenant A updated %d rows of Tenant B tenant", tag.RowsAffected())
		}
		return nil
	}); err != nil {
		t.Fatalf("Tenant A read/update/delete isolation test failed: %v", err)
	}

	// Tenant A cannot insert records for Tenant B (rejected by RLS WITH CHECK 42501).
	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO stores (tenant_id, name, slug, currency_code) VALUES ($1, 'Rogue', 'rogue', 'USD')", tenantBID)
		return err
	})
	assertPgErrCode(t, err, "42501")

	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_domains (tenant_id, store_id, domain) VALUES ($1, $2, $3)", tenantBID, storeB1ID, fmt.Sprintf("rogue-%d.example.test", suffix))
		return err
	})
	assertPgErrCode(t, err, "42501")

	// 3. Store-level restriction: Store A1 context cannot read or modify Store A2 records.
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID, StoreID: storeA1ID}, func(ctx context.Context, tx pgx.Tx) error {
		var storeCount, domainCount, settingsCount int
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM stores").Scan(&storeCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM store_domains").Scan(&domainCount); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM store_settings").Scan(&settingsCount); err != nil {
			return err
		}
		if storeCount != 1 || domainCount != 1 || settingsCount != 1 {
			t.Fatalf("Store A1 scoped counts = (%d,%d,%d), want (1,1,1)", storeCount, domainCount, settingsCount)
		}
		tag, err := tx.Exec(ctx, "UPDATE store_settings SET settings = '{\"theme\":\"x\"}' WHERE store_id = $1", storeA2ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Fatalf("Store A1 context updated %d rows of Store A2 settings", tag.RowsAffected())
		}
		return nil
	}); err != nil {
		t.Fatalf("store-level isolation check failed: %v", err)
	}

	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID, StoreID: storeA1ID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO store_domains (tenant_id, store_id, domain) VALUES ($1, $2, $3)", tenantAID, storeA2ID, fmt.Sprintf("cross-store-%d.example.test", suffix))
		return err
	})
	assertPgErrCode(t, err, "42501")

	// 4. Rolled-back transaction & panicked transaction never leak tenant context into the single pooled connection.
	intentionalErr := errors.New("intentional rollback")
	err = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID, StoreID: storeA1ID}, func(ctx context.Context, tx pgx.Tx) error {
		var curTenant string
		if err := tx.QueryRow(ctx, "SELECT current_setting('app.current_tenant_id', true)").Scan(&curTenant); err != nil {
			return err
		}
		if curTenant != tenantAID {
			t.Fatalf("inside tx current_tenant_id = %q, want %q", curTenant, tenantAID)
		}
		return intentionalErr
	})
	if !errors.Is(err, intentionalErr) {
		t.Fatalf("expected intentionalErr, got %v", err)
	}

	// Verify panic inside WithTenantTx rolls back and re-panics without leaking tenant context.
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic to propagate from WithTenantTx")
			}
		}()
		_ = runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, UserID: userAID, StoreID: storeA1ID}, func(context.Context, pgx.Tx) error {
			panic("simulated handler panic")
		})
	}()

	// Now query the exact same single pooled connection outside WithTenantTx.
	var leakedTenant, leakedUser, leakedStore string
	var leakedStores int
	if err := runtimeDB.Pool().QueryRow(ctx, `
		SELECT
			COALESCE(current_setting('app.current_tenant_id', true), ''),
			COALESCE(current_setting('app.current_user_id', true), ''),
			COALESCE(current_setting('app.current_store_id', true), ''),
			(SELECT COUNT(*) FROM stores)
	`).Scan(&leakedTenant, &leakedUser, &leakedStore, &leakedStores); err != nil {
		t.Fatalf("post-rollback leak probe failed: %v", err)
	}
	if leakedTenant != "" || leakedUser != "" || leakedStore != "" || leakedStores != 0 {
		t.Fatalf("pooled connection leaked context after rollback/panic: tenant=%q user=%q store=%q stores=%d",
			leakedTenant, leakedUser, leakedStore, leakedStores)
	}

	// Finally switch to Tenant B on the same pooled connection and confirm Tenant B's own data is intact and isolated.
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID, UserID: userBID}, func(ctx context.Context, tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, "SELECT name FROM stores").Scan(&name); err != nil {
			return err
		}
		if name != "Store B1" {
			t.Fatalf("Tenant B store name = %q, want 'Store B1'", name)
		}
		return nil
	}); err != nil {
		t.Fatalf("Tenant B check failed: %v", err)
	}
}
