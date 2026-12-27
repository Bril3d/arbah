//go:build integration

package analytics_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/analytics"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type testEnv struct {
	ownerDB   *database.DB
	runtimeDB *database.DB
	srv       *server.Server
}

func openTestEnv(t *testing.T) *testEnv {
	t.Helper()
	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if testURL == "" || migURL == "" {
		t.Fatal("TEST_DATABASE_URL and TEST_MIGRATION_DATABASE_URL must be set")
	}
	for _, u := range []string{testURL, migURL} {
		parsed, err := pgxpool.ParseConfig(u)
		if err != nil || !strings.Contains(strings.ToLower(parsed.ConnConfig.Database), "test") {
			t.Fatalf("refusing non-test database URL: %q", u)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ownerDB, err := database.New(ctx, database.Config{
		URL: migURL, MaxConns: 4, MinConns: 1,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open ownerDB: %v", err)
	}
	t.Cleanup(ownerDB.Close)

	sqlDB := stdlib.OpenDBFromPool(ownerDB.Pool())
	t.Cleanup(func() { _ = sqlDB.Close() })
	migDir := filepath.Join("..", "..", "..", "migrations")
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migDir))
	if err != nil {
		t.Fatalf("goose provider: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	runtimeDB, err := database.New(ctx, database.Config{
		URL: testURL, MaxConns: 12, MinConns: 2,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open runtimeDB: %v", err)
	}
	t.Cleanup(runtimeDB.Close)

	// Confirm restricted runtime role and FORCE RLS across analytics source tables.
	var superuser, bypassRLS bool
	if err := runtimeDB.Pool().QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&superuser, &bypassRLS); err != nil {
		t.Fatalf("role check: %v", err)
	}
	if superuser || bypassRLS {
		t.Fatalf("runtime role must not bypass RLS: superuser=%v bypassrls=%v", superuser, bypassRLS)
	}
	for _, tbl := range []string{"orders", "order_items", "payments", "inventory_items", "products", "order_status_history", "payment_events"} {
		var rls, force bool
		if err := ownerDB.Pool().QueryRow(ctx, `
			SELECT relrowsecurity, relforcerowsecurity FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relname = $1`, tbl).Scan(&rls, &force); err != nil {
			t.Fatalf("check RLS for %s: %v", tbl, err)
		}
		if !rls || !force {
			t.Fatalf("table %s must have ENABLE and FORCE RLS (got rls=%v force=%v)", tbl, rls, force)
		}
	}

	idRepo, err := identity.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("idRepo: %v", err)
	}
	idSvc, err := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL:            24 * time.Hour,
		SessionActivityWindow: 5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("idSvc: %v", err)
	}
	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "test-secret-0123456789abcdef0123456789", false, 24*time.Hour, []string{"http://localhost:5173"})
	authHandler, err := identity.NewHandler(idSvc, identity.HandlerConfig{
		SessionCookieName: "arbah_session", SessionCookieSecure: false, SessionTTL: 24 * time.Hour,
	}, csrfMgr, middleware.NewRateLimiter(1000, 1000))
	if err != nil {
		t.Fatalf("authHandler: %v", err)
	}

	anRepo, err := analytics.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("anRepo: %v", err)
	}
	fixedNow := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	anSvc, err := analytics.NewService(anRepo, analytics.WithClock(func() time.Time { return fixedNow }))
	if err != nil {
		t.Fatalf("anSvc: %v", err)
	}
	anHandler, err := analytics.NewHandler(anSvc, idSvc, idSvc, "arbah_session")
	if err != nil {
		t.Fatalf("anHandler: %v", err)
	}

	srv, err := server.New(
		config.Config{
			Env: "test", HTTPAddr: ":0",
			HTTPReadTimeout: 5 * time.Second, HTTPWriteTimeout: 10 * time.Second,
			HTTPIdleTimeout: 30 * time.Second, HTTPShutdownTimeout: 5 * time.Second,
			CORS:           config.CORSConfig{AllowedOrigins: []string{"http://localhost:5173"}},
			TrustedProxies: []string{"127.0.0.1"},
		},
		logging.New(io.Discard, slog.LevelError, "test"),
		runtimeDB,
		server.WithV1Routes(authHandler),
		server.WithV1Routes(anHandler),
	)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	return &testEnv{ownerDB: ownerDB, runtimeDB: runtimeDB, srv: srv}
}

func shaHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestAnalyticsStoreWideIsolationAccuracyAndRLS(t *testing.T) {
	env := openTestEnv(t)
	ctx := context.Background()
	suf := fmt.Sprintf("%d", time.Now().UnixNano())

	var tenantA, storeA, tenantB, storeB, emptyTenant, emptyStore string
	var userA, userStaffA, userB, userEmpty string
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := env.ownerDB.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec failed: %v\nsql: %s", err, sql)
		}
	}
	mustQueryID := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := env.ownerDB.Pool().QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("queryID failed: %v\nsql: %s", err, sql)
		}
		return id
	}

	tenantA = mustQueryID(`INSERT INTO public.tenants (name, slug) VALUES ($1, $2) RETURNING id::text`, "Tenant A", "an-ta-"+suf)
	storeA = mustQueryID(`INSERT INTO public.stores (tenant_id, name, slug, currency_code, time_zone) VALUES ($1::uuid, 'Store A', 'sa', 'TND', 'Africa/Tunis') RETURNING id::text`, tenantA)
	tenantB = mustQueryID(`INSERT INTO public.tenants (name, slug) VALUES ($1, $2) RETURNING id::text`, "Tenant B", "an-tb-"+suf)
	storeB = mustQueryID(`INSERT INTO public.stores (tenant_id, name, slug, currency_code, time_zone) VALUES ($1::uuid, 'Store B', 'sb', 'USD', 'UTC') RETURNING id::text`, tenantB)
	emptyTenant = mustQueryID(`INSERT INTO public.tenants (name, slug) VALUES ($1, $2) RETURNING id::text`, "Empty T", "an-te-"+suf)
	emptyStore = mustQueryID(`INSERT INTO public.stores (tenant_id, name, slug, currency_code, time_zone) VALUES ($1::uuid, 'Empty S', 'se', 'TND', 'UTC') RETURNING id::text`, emptyTenant)

	userA = mustQueryID(`INSERT INTO public.users (email, name) VALUES ($1, 'Owner A') RETURNING id::text`, "an-owner-a-"+suf+"@example.com")
	userStaffA = mustQueryID(`INSERT INTO public.users (email, name) VALUES ($1, 'Staff A') RETURNING id::text`, "an-staff-a-"+suf+"@example.com")
	userB = mustQueryID(`INSERT INTO public.users (email, name) VALUES ($1, 'Owner B') RETURNING id::text`, "an-owner-b-"+suf+"@example.com")
	userEmpty = mustQueryID(`INSERT INTO public.users (email, name) VALUES ($1, 'Owner E') RETURNING id::text`, "an-owner-e-"+suf+"@example.com")

	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		tx, err := env.ownerDB.Pool().Begin(c)
		if err == nil {
			_, _ = tx.Exec(c, `ALTER TABLE public.payment_transactions DISABLE TRIGGER trg_payment_transactions_immutability`)
			_, _ = tx.Exec(c, `DELETE FROM public.payment_transactions WHERE tenant_id IN ($1::uuid,$2::uuid,$3::uuid)`, tenantA, tenantB, emptyTenant)
			_, _ = tx.Exec(c, `ALTER TABLE public.payment_transactions ENABLE TRIGGER trg_payment_transactions_immutability`)
			_, _ = tx.Exec(c, `DELETE FROM public.stores WHERE tenant_id IN ($1::uuid,$2::uuid,$3::uuid)`, tenantA, tenantB, emptyTenant)
			_, _ = tx.Exec(c, `DELETE FROM public.tenants WHERE id IN ($1::uuid,$2::uuid,$3::uuid)`, tenantA, tenantB, emptyTenant)
			_, _ = tx.Exec(c, `DELETE FROM public.users WHERE id IN ($1::uuid,$2::uuid,$3::uuid,$4::uuid)`, userA, userStaffA, userB, userEmpty)
			_ = tx.Commit(c)
		}
	})

	mustExec(`INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role) VALUES
		($1::uuid, $2::uuid, $3::uuid, 'owner'),
		($1::uuid, $2::uuid, $4::uuid, 'staff'),
		($5::uuid, $6::uuid, $7::uuid, 'owner'),
		($8::uuid, $9::uuid, $10::uuid, 'owner')`,
		tenantA, storeA, userA, userStaffA, tenantB, storeB, userB, emptyTenant, emptyStore, userEmpty)

	// Sessions
	tokA, tokStaffA, tokB, tokEmpty := "tok-a-"+suf, "tok-staff-"+suf, "tok-b-"+suf, "tok-empty-"+suf
	for _, s := range []struct{ uid, tok string }{{userA, tokA}, {userStaffA, tokStaffA}, {userB, tokB}, {userEmpty, tokEmpty}} {
		mustExec(`INSERT INTO public.sessions (user_id, token_hash, expires_at) VALUES ($1::uuid, $2, NOW() + interval '1 day')`, s.uid, shaHex(s.tok))
	}

	// Products & Inventory for Store A (simple + variable + archived + deleted-after-order)
	prodKeep := mustQueryID(`INSERT INTO public.products (tenant_id, store_id, name, slug, status, product_type, sku, price, currency_code) VALUES ($1::uuid, $2::uuid, 'Pulse Jacket', 'pulse-jacket', 'active', 'simple', 'PJ-1', 100.00, 'TND') RETURNING id::text`, tenantA, storeA)
	mustExec(`INSERT INTO public.inventory_items (tenant_id, store_id, product_id, stock_quantity, reserved_quantity, track_inventory) VALUES ($1::uuid, $2::uuid, $3::uuid, 4, 1, TRUE)`, tenantA, storeA, prodKeep) // avail 3 -> low_stock

	prodVar := mustQueryID(`INSERT INTO public.products (tenant_id, store_id, name, slug, status, product_type, currency_code) VALUES ($1::uuid, $2::uuid, 'Cargo Pant', 'cargo-pant', 'active', 'variable', 'TND') RETURNING id::text`, tenantA, storeA)
	varLow := mustQueryID(`INSERT INTO public.product_variants (tenant_id, store_id, product_id, sku, price, currency_code, status, options, option_signature) VALUES ($1::uuid, $2::uuid, $3::uuid, 'CP-S', 80.00, 'TND', 'active', '{"Size":"S"}'::jsonb, 'size=s') RETURNING id::text`, tenantA, storeA, prodVar)
	varOOS := mustQueryID(`INSERT INTO public.product_variants (tenant_id, store_id, product_id, sku, price, currency_code, status, options, option_signature) VALUES ($1::uuid, $2::uuid, $3::uuid, 'CP-M', 80.00, 'TND', 'active', '{"Size":"M"}'::jsonb, 'size=m') RETURNING id::text`, tenantA, storeA, prodVar)
	varArch := mustQueryID(`INSERT INTO public.product_variants (tenant_id, store_id, product_id, sku, price, currency_code, status, options, option_signature) VALUES ($1::uuid, $2::uuid, $3::uuid, 'CP-OLD', 80.00, 'TND', 'archived', '{"Size":"XL"}'::jsonb, 'size=xl') RETURNING id::text`, tenantA, storeA, prodVar)
	mustExec(`INSERT INTO public.inventory_items (tenant_id, store_id, product_id, variant_id, stock_quantity, reserved_quantity, track_inventory) VALUES
		($1::uuid,$2::uuid,$3::uuid,$4::uuid,2,0,TRUE),
		($1::uuid,$2::uuid,$3::uuid,$5::uuid,1,1,TRUE),
		($1::uuid,$2::uuid,$3::uuid,$6::uuid,0,0,TRUE)`, tenantA, storeA, prodVar, varLow, varOOS, varArch)

	// Extra low-stock product beyond normal page=1 limit=2 check
	for i := 1; i <= 3; i++ {
		pid := mustQueryID(`INSERT INTO public.products (tenant_id, store_id, name, slug, status, product_type, sku, price, currency_code) VALUES ($1::uuid, $2::uuid, $3, $4, 'active', 'simple', $5, 50.00, 'TND') RETURNING id::text`,
			tenantA, storeA, fmt.Sprintf("Extra Item %d", i), fmt.Sprintf("extra-%d", i), fmt.Sprintf("EX-%d", i))
		mustExec(`INSERT INTO public.inventory_items (tenant_id, store_id, product_id, stock_quantity, reserved_quantity, track_inventory) VALUES ($1::uuid,$2::uuid,$3::uuid,5,0,TRUE)`, tenantA, storeA, pid)
	}

	// Deleted product to verify historical snapshot preservation
	prodDel := mustQueryID(`INSERT INTO public.products (tenant_id, store_id, name, slug, status, product_type, sku, price, currency_code) VALUES ($1::uuid, $2::uuid, 'Deleted Tee', 'deleted-tee', 'active', 'simple', 'DEL-1', 40.00, 'TND') RETURNING id::text`, tenantA, storeA)

	// Helper to insert order + cart + items + payment + status history directly in ownerDB
	insertOrder := func(tenID, stID, num, orderStatus, payStatus, payMethod string, subtotal, discount, shipping, grand, refunded string, createdAt time.Time, items []struct {
		pid, name, sku, unit, line, disc string
		qty                              int
	}) string {
		cartID := mustQueryID(`INSERT INTO public.carts (tenant_id, store_id, token_hash, status, currency_code, expires_at) VALUES ($1::uuid,$2::uuid,$3,'converted','TND',NOW()+interval '1 day') RETURNING id::text`,
			tenID, stID, shaHex(tenID+stID+num+suf))
		oid := mustQueryID(`INSERT INTO public.orders (
			tenant_id, store_id, cart_id, order_number, customer_name, customer_email, customer_phone,
			currency_code, subtotal, discount_total, tax_total, shipping_total, grand_total,
			order_status, payment_status, guest_access_token_hash, created_at
		) VALUES ($1::uuid,$2::uuid,$3::uuid,$4,'Buyer','buyer@example.com','+21620000000','TND',$5::numeric,$6::numeric,0,$7::numeric,$8::numeric,$9,$10,$11,$12) RETURNING id::text`,
			tenID, stID, cartID, num, subtotal, discount, shipping, grand, orderStatus, payStatus, shaHex("g-"+tenID+num+suf), createdAt)
		for _, it := range items {
			mustExec(`INSERT INTO public.order_items (tenant_id, store_id, order_id, product_id, product_name, sku, unit_price, currency_code, quantity, line_subtotal, discount_amount) VALUES ($1::uuid,$2::uuid,$3::uuid,NULLIF($4,'')::uuid,$5,$6,$7::numeric,'TND',$8,$9::numeric,$10::numeric)`,
				tenID, stID, oid, it.pid, it.name, it.sku, it.unit, it.qty, it.line, it.disc)
		}
		if payMethod != "" {
			pStatus := "pending"
			switch payStatus {
			case "paid":
				pStatus = "paid"
			case "partially_refunded":
				pStatus = "partially_refunded"
			case "refunded":
				pStatus = "refunded"
			}
			pid := mustQueryID(`INSERT INTO public.payments (tenant_id, store_id, order_id, provider, payment_method, amount, refunded_amount, currency_code, status, created_at)
				VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$4,$5::numeric,$6::numeric,'TND',$7,$8) RETURNING id::text`,
				tenID, stID, oid, payMethod, grand, refunded, pStatus, createdAt)
			mustExec(`INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, created_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5)`,
				tenID, stID, pid, pStatus, createdAt)
		}
		mustExec(`INSERT INTO public.order_status_history (tenant_id, store_id, order_id, actor_type, event_type, new_order_status, created_at) VALUES ($1::uuid,$2::uuid,$3::uuid,'customer','created',$4,$5)`,
			tenID, stID, oid, orderStatus, createdAt)
		return oid
	}

	// Store A current window: [2026-12-20, 2026-12-27] Tunis local
	// 1. Paid order on Dec 25: subtotal 200, discount 20, ship 8, grand 188, refunded 0 -> collected 188
	insertOrder(tenantA, storeA, "ORD-A1", "delivered", "paid", "cod", "200.00", "20.00", "8.00", "188.00", "0.00",
		time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodKeep, "Pulse Jacket", "PJ-1", "100.00", "200.00", "20.00", 2},
		})
	// 2. Unpaid COD confirmed order on Dec 25: subtotal 80, grand 88 -> pending_cod 88, collected 0!
	insertOrder(tenantA, storeA, "ORD-A2", "confirmed", "pending", "cod", "80.00", "0.00", "8.00", "88.00", "0.00",
		time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodVar, "Cargo Pant", "CP-S", "80.00", "80.00", "0.00", 1},
		})
	// 3. Cancelled order on Dec 26: grand 50 -> excluded from gross_sales, counted in cancelled_value!
	insertOrder(tenantA, storeA, "ORD-A3", "cancelled", "unpaid", "", "50.00", "0.00", "0.00", "50.00", "0.00",
		time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodKeep, "Pulse Jacket", "PJ-1", "50.00", "50.00", "0.00", 1},
		})
	// 4. Order with product that will be deleted on Dec 26: paid partially refunded (40 - 10 = 30 collected, 10 refunded)
	insertOrder(tenantA, storeA, "ORD-A4", "delivered", "partially_refunded", "cod", "40.00", "0.00", "0.00", "40.00", "10.00",
		time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodDel, "Deleted Tee", "DEL-1", "40.00", "40.00", "0.00", 1},
		})
	// Now delete prodDel so order_items.product_id becomes NULL!
	mustExec(`DELETE FROM public.products WHERE id = $1::uuid`, prodDel)

	// Store A previous window order (Dec 14): grand 100 paid
	insertOrder(tenantA, storeA, "ORD-A-PREV", "delivered", "paid", "cod", "100.00", "0.00", "0.00", "100.00", "0.00",
		time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodKeep, "Pulse Jacket", "PJ-1", "100.00", "100.00", "0.00", 1},
		})

	// Store B giant order on Dec 25 ($9999) -> MUST NEVER appear in Store A!
	insertOrder(tenantB, storeB, "ORD-B1", "delivered", "paid", "cod", "9999.00", "0.00", "0.00", "9999.00", "0.00",
		time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{"", "Secret B Product", "SEC-B", "9999.00", "9999.00", "0.00", 1},
		})

	doGet := func(path, tok, stID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(middleware.StoreIDHeader, stID)
		if tok != "" {
			req.AddCookie(&http.Cookie{Name: "arbah_session", Value: tok})
		}
		rec := httptest.NewRecorder()
		env.srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	// 1. Staff forbidden (403), unauth (401), cross-store attempt by Owner A -> 403
	if rec := doGet("/api/v1/admin/analytics/overview", "", storeA); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth = %d, want 401", rec.Code)
	}
	if rec := doGet("/api/v1/admin/analytics/overview", tokStaffA, storeA); rec.Code != http.StatusForbidden {
		t.Fatalf("staff = %d, want 403", rec.Code)
	}
	if rec := doGet("/api/v1/admin/analytics/overview", tokA, storeB); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-store = %d, want 403", rec.Code)
	}

	// 2. Overview exact figures & previous-period comparison for Store A
	ovRec := doGet("/api/v1/admin/analytics/overview?from=2026-12-20&to=2026-12-27&compare=true", tokA, storeA)
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overview failed: %d %s", ovRec.Code, ovRec.Body.String())
	}
	var ov analytics.OverviewResponse
	if err := json.Unmarshal(ovRec.Body.Bytes(), &ov); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	// Non-cancelled: ORD-A1 (188) + ORD-A2 (88) + ORD-A4 (40) = 316.00; Collected = 188 + (40-10) = 218.00; Pending COD = 88.00; Refunded = 10.00; Cancelled = 50.00; Units = 2+1+1 = 4
	if ov.Metrics.GrossSales != "316.00" || ov.Metrics.CollectedRevenue != "218.00" ||
		ov.Metrics.PendingCODAmount != "88.00" || ov.Metrics.RefundedAmount != "10.00" ||
		ov.Metrics.CancelledValue != "50.00" || ov.Metrics.UnitsSold != 4 ||
		ov.Metrics.TotalOrders != 4 || ov.Metrics.QualifyingOrders != 3 || ov.Metrics.CancelledOrders != 1 {
		t.Fatalf("unexpected overview metrics: %+v", ov.Metrics)
	}
	// Previous range [2026-12-12, 2026-12-19] has ORD-A-PREV = 100.00 -> delta +216.00, +216.00%
	if ov.Comparisons == nil || ov.Comparisons.GrossSales.Previous != "100.00" ||
		ov.Comparisons.GrossSales.Delta != "216.00" || ov.Comparisons.GrossSales.ChangePercent == nil || *ov.Comparisons.GrossSales.ChangePercent != "216.00" {
		t.Fatalf("unexpected comparisons: %+v", ov.Comparisons)
	}
	// Inventory: Tracked (prodKeep + varLow + varOOS + 3 extra = 6; archived varArch excluded!), LowStock=5 (3+2+5+5+5), OOS=1 (varOOS avail 0)
	if ov.Inventory.TrackedItems != 6 || ov.Inventory.LowStockCount != 5 || ov.Inventory.OutOfStockCount != 1 {
		t.Fatalf("unexpected inventory summary: %+v", ov.Inventory)
	}

	// 3. Revenue zero-filled daily time series (8 days: Dec 20..Dec 27)
	revRec := doGet("/api/v1/admin/analytics/revenue?from=2026-12-20&to=2026-12-27&granularity=day", tokA, storeA)
	if revRec.Code != http.StatusOK {
		t.Fatalf("revenue failed: %d %s", revRec.Code, revRec.Body.String())
	}
	var rev analytics.RevenueSeriesResponse
	_ = json.Unmarshal(revRec.Body.Bytes(), &rev)
	if len(rev.Points) != 8 {
		t.Fatalf("expected 8 zero-filled daily buckets, got %d", len(rev.Points))
	}
	if rev.Points[0].GrossSales != "0.00" || rev.Points[5].GrossSales != "276.00" || rev.Points[5].CollectedRevenue != "188.00" || rev.Points[5].PendingCODAmount != "88.00" {
		t.Fatalf("unexpected revenue points: %+v", rev.Points)
	}

	// 4. Product performance preserves deleted product snapshot & never leaks Store B
	prodRec := doGet("/api/v1/admin/analytics/products?from=2026-12-20&to=2026-12-27&sort=revenue&limit=10", tokA, storeA)
	if prodRec.Code != http.StatusOK || strings.Contains(prodRec.Body.String(), "Secret B Product") {
		t.Fatalf("products failed or leaked B: %d %s", prodRec.Code, prodRec.Body.String())
	}
	var pr analytics.ProductPerformanceResponse
	_ = json.Unmarshal(prodRec.Body.Bytes(), &pr)
	if pr.Pagination.Total != 3 || pr.Items[0].ProductName != "Pulse Jacket" || pr.Items[0].NetItemSales != "180.00" {
		t.Fatalf("unexpected product rankings: %+v", pr)
	}
	foundDeleted := false
	for _, it := range pr.Items {
		if it.SKU == "DEL-1" && it.ProductDeleted && it.ProductID == nil {
			foundDeleted = true
		}
	}
	if !foundDeleted {
		t.Fatalf("expected deleted product snapshot DEL-1 in rankings: %+v", pr.Items)
	}

	// 5. Inventory alerts pagination returns items beyond page 1 (6 alerts total)
	invRec := doGet("/api/v1/admin/analytics/inventory?low_stock_threshold=5&filter=all&page=2&limit=2", tokA, storeA)
	if invRec.Code != http.StatusOK {
		t.Fatalf("inventory page 2 failed: %d %s", invRec.Code, invRec.Body.String())
	}
	var invResp analytics.InventoryAnalyticsResponse
	_ = json.Unmarshal(invRec.Body.Bytes(), &invResp)
	if invResp.Pagination.Total != 6 || len(invResp.Items) != 2 {
		t.Fatalf("expected paginated total=6 len=2, got %+v", invResp)
	}

	// 6. Empty store returns exact zero aggregates & nil change_percent
	empRec := doGet("/api/v1/admin/analytics/overview?from=2026-12-20&to=2026-12-27&compare=true", tokEmpty, emptyStore)
	if empRec.Code != http.StatusOK {
		t.Fatalf("empty overview failed: %d %s", empRec.Code, empRec.Body.String())
	}
	var emp analytics.OverviewResponse
	_ = json.Unmarshal(empRec.Body.Bytes(), &emp)
	if emp.Metrics.GrossSales != "0.00" || emp.Metrics.AverageOrderValue != "0.00" || emp.Comparisons.GrossSales.ChangePercent != nil {
		t.Fatalf("unexpected empty store metrics: %+v", emp)
	}

	// 7. Recent activity contains persisted events and NEVER leaks customer email/phone
	actRec := doGet("/api/v1/admin/analytics/recent-activity?limit=10", tokA, storeA)
	if actRec.Code != http.StatusOK || strings.Contains(actRec.Body.String(), "buyer@example.com") || strings.Contains(actRec.Body.String(), "+21620000000") {
		t.Fatalf("recent-activity failed or leaked PII: %d %s", actRec.Code, actRec.Body.String())
	}

	// 8. Validation errors (invalid dates, excessive limit)
	if rec := doGet("/api/v1/admin/analytics/products?limit=500", tokA, storeA); rec.Code != http.StatusBadRequest {
		t.Fatalf("limit=500 returned %d, want 400", rec.Code)
	}
	if rec := doGet("/api/v1/admin/analytics/revenue?from=2026-12-27&to=2026-12-20", tokA, storeA); rec.Code != http.StatusBadRequest {
		t.Fatalf("reversed range returned %d, want 400", rec.Code)
	}

	// 9. ANL-002 & ANL-004 regression tests:
	//    - Paid order CANCELLED without refund: must retain cash in amount_paid/net_cash_retained/collected_revenue AND report outstanding_refund_amount!
	//    - Failed payment followed by successful retry: payment-method breakdown must NOT double-count!
	//    - Fully refunded order: amount_paid=60, amount_refunded=60, net_cash_retained=0.
	oidPaidCancel := insertOrder(tenantA, storeA, "ORD-A5-PC", "cancelled", "paid", "cod", "120.00", "0.00", "0.00", "120.00", "0.00",
		time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodKeep, "Pulse Jacket", "PJ-1", "120.00", "120.00", "0.00", 1},
		})
	mustExec(`UPDATE public.orders SET refund_required = TRUE WHERE id = $1::uuid`, oidPaidCancel)

	oidFullRef := insertOrder(tenantA, storeA, "ORD-A6-FR", "cancelled", "refunded", "cod", "60.00", "0.00", "0.00", "60.00", "60.00",
		time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodKeep, "Pulse Jacket", "PJ-1", "60.00", "60.00", "0.00", 1},
		})
	_ = oidFullRef

	oidRetry := insertOrder(tenantA, storeA, "ORD-A7-RT", "confirmed", "paid", "card", "70.00", "0.00", "0.00", "70.00", "0.00",
		time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC),
		[]struct {
			pid, name, sku, unit, line, disc string
			qty                              int
		}{
			{prodKeep, "Pulse Jacket", "PJ-1", "70.00", "70.00", "0.00", 1},
		})
	// Add a prior FAILED payment attempt of 70.00 on the same order -> must NOT double-count!
	mustExec(`INSERT INTO public.payments (tenant_id, store_id, order_id, provider, payment_method, amount, refunded_amount, currency_code, status, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'card', 'card', 70.00, 0.00, 'TND', 'failed', '2026-12-27T09:55:00Z')`, tenantA, storeA, oidRetry)

	ov2Rec := doGet("/api/v1/admin/analytics/overview?from=2026-12-27&to=2026-12-27&compare=false", tokA, storeA)
	if ov2Rec.Code != http.StatusOK {
		t.Fatalf("dec27 overview failed: %d %s", ov2Rec.Code, ov2Rec.Body.String())
	}
	var ov2 analytics.OverviewResponse
	_ = json.Unmarshal(ov2Rec.Body.Bytes(), &ov2)
	// GrossSales excludes cancelled ORD-A5 & ORD-A6 -> only ORD-A7 (70.00)
	// AmountPaid includes ORD-A5 (120) + ORD-A6 (60) + ORD-A7 (70) = 250.00 (excludes failed 70!)
	// AmountRefunded = 60.00 (ORD-A6)
	// NetCashRetained = CollectedRevenue = 190.00 (120 + 0 + 70)
	// OutstandingRefundAmount = 120.00 (ORD-A5 cancelled paid without refund)
	// CancelledValue = 180.00 (120 + 60)
	if ov2.Metrics.GrossSales != "70.00" ||
		ov2.Metrics.AmountPaid != "250.00" ||
		ov2.Metrics.AmountRefunded != "60.00" ||
		ov2.Metrics.NetCashRetained != "190.00" ||
		ov2.Metrics.CollectedRevenue != "190.00" ||
		ov2.Metrics.OutstandingRefundAmount != "120.00" ||
		ov2.Metrics.CancelledValue != "180.00" {
		t.Fatalf("ANL-002 financial truth-table mismatch on Dec 27: %+v", ov2.Metrics)
	}

	// Verify payment-method breakdown does NOT double-count the failed card retry!
	ord2Rec := doGet("/api/v1/admin/analytics/orders?from=2026-12-27&to=2026-12-27&granularity=hour", tokA, storeA)
	if ord2Rec.Code != http.StatusOK {
		t.Fatalf("dec27 orders analytics failed: %d %s", ord2Rec.Code, ord2Rec.Body.String())
	}
	var ord2 analytics.OrderAnalyticsResponse
	_ = json.Unmarshal(ord2Rec.Body.Bytes(), &ord2)
	if len(ord2.Trends) != 24 {
		t.Fatalf("expected 24 hourly buckets on ordinary day, got %d", len(ord2.Trends))
	}
	foundCard := false
	for _, pm := range ord2.ByPaymentMethod {
		if pm.PaymentMethod == "card" {
			foundCard = true
			if pm.Count != 1 || pm.Amount != "70.00" {
				t.Fatalf("ANL-004 payment retry double-counted: %+v", pm)
			}
		}
	}
	if !foundCard {
		t.Fatalf("expected card payment method bucket, got %+v", ord2.ByPaymentMethod)
	}

	// Verify Cash-Flow Analytics buckets strictly by occurred_at (NOT order creation date!),
	// excludes failed/pending entries from cash totals, and honestly flags pre-ledger paid payments.
	// ORD-A1 was placed Dec 25 (188.00 paid, NO ledger row -> legacy_paid_payments_without_ledger > 0).
	// Place a new historical order Dec 10 with COD collection on Dec 25 (100.00), refund Dec 27 (30.00),
	// fee Dec 25 (2.00), reversal Dec 27 (10.00), failed collection Dec 25 (100.00), pending refund Dec 27 (5.00).
	tunisLoc, _ := time.LoadLocation("Africa/Tunis")
	dec10 := time.Date(2026, 12, 10, 12, 0, 0, 0, tunisLoc)
	dec25Pay := time.Date(2026, 12, 25, 14, 0, 0, 0, tunisLoc)
	dec27Ref := time.Date(2026, 12, 27, 16, 0, 0, 0, tunisLoc)
	oidCF := insertOrder(tenantA, storeA, "ORD-CF-1", "delivered", "partially_refunded", "cod", "100.00", "0.00", "0.00", "100.00", "30.00", dec10, nil)
	var pidCF string
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.payments WHERE order_id = $1::uuid`, oidCF).Scan(&pidCF); err != nil {
		t.Fatalf("lookup cf payment failed: %v", err)
	}
	var collCFID string
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id, transaction_type, status, direction,
			amount, currency_code, provider, idempotency_key, occurred_at
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'collection', 'succeeded', 'inflow', 100.00, 'TND', 'cod', 'cf-coll-1', $5)
		RETURNING id::text`, tenantA, storeA, pidCF, oidCF, dec25Pay).Scan(&collCFID); err != nil {
		t.Fatalf("insert cf collection failed: %v", err)
	}
	mustExec(`
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id, transaction_type, status, direction,
			amount, currency_code, provider, idempotency_key, occurred_at
		) VALUES
		($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'collection', 'failed', 'inflow', 100.00, 'TND', 'cod', 'cf-fail-1', $5),
		($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'fee', 'succeeded', 'outflow', 2.00, 'TND', 'cod', 'cf-fee-1', $5),
		($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'refund', 'succeeded', 'outflow', 30.00, 'TND', 'cod', 'cf-ref-1', $6),
		($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'refund', 'pending', 'outflow', 5.00, 'TND', 'cod', 'cf-pref-1', $6)`,
		tenantA, storeA, pidCF, oidCF, dec25Pay, dec27Ref)
	mustExec(`
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id, transaction_type, status, direction,
			amount, currency_code, provider, idempotency_key, related_transaction_id, reason, occurred_at
		) VALUES
		($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'reversal', 'succeeded', 'outflow', 10.00, 'TND', 'cod', 'cf-rev-1', $5::uuid, 'chargeback', $6)`,
		tenantA, storeA, pidCF, oidCF, collCFID, dec27Ref)

	// Verify cancelled paid order that is FULLY REVERSED yields outstanding_refund_obligations == 0.00!
	oidRevCancel := insertOrder(tenantA, storeA, "ORD-CF-REVC", "cancelled", "paid", "cod", "90.00", "0.00", "0.00", "90.00", "0.00", dec25Pay, nil)
	mustExec(`UPDATE public.orders SET refund_required = TRUE WHERE id = $1::uuid`, oidRevCancel)
	var pidRevCancel, collRevCancel string
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.payments WHERE order_id = $1::uuid`, oidRevCancel).Scan(&pidRevCancel); err != nil {
		t.Fatalf("lookup rev-cancel payment failed: %v", err)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id, transaction_type, status, direction,
			amount, currency_code, provider, idempotency_key, occurred_at
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'collection', 'succeeded', 'inflow', 90.00, 'TND', 'cod', 'cf-rc-coll', $5)
		RETURNING id::text`, tenantA, storeA, pidRevCancel, oidRevCancel, dec25Pay).Scan(&collRevCancel); err != nil {
		t.Fatalf("insert rev-cancel collection failed: %v", err)
	}
	mustExec(`
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id, transaction_type, status, direction,
			amount, currency_code, provider, idempotency_key, related_transaction_id, reason, occurred_at
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'reversal', 'succeeded', 'outflow', 90.00, 'TND', 'cod', 'cf-rc-rev', $5::uuid, 'full reversal', $6)`,
		tenantA, storeA, pidRevCancel, oidRevCancel, collRevCancel, dec27Ref)

	// Query ONLY Dec 25..Dec 27: MUST contain Dec 25 collections (100+90=190.00) and Dec 27 refund (30.00) + reversals (10+90=100.00)!
	cfRec := doGet("/api/v1/admin/analytics/cash-flow?from=2026-12-25&to=2026-12-27&granularity=day", tokA, storeA)
	if cfRec.Code != http.StatusOK {
		t.Fatalf("cash-flow analytics failed: %d %s", cfRec.Code, cfRec.Body.String())
	}
	var cf analytics.CashFlowResponse
	if err := json.Unmarshal(cfRec.Body.Bytes(), &cf); err != nil {
		t.Fatalf("decode cash-flow failed: %v", err)
	}
	if cf.Summary.CollectionsTotal != "190.00" ||
		cf.Summary.RefundsTotal != "30.00" ||
		cf.Summary.ReversalsTotal != "100.00" ||
		cf.Summary.FeesTotal != "2.00" ||
		cf.Summary.NetCashRetained != "58.00" ||
		cf.Summary.PendingRefundsTotal != "5.00" ||
		cf.Summary.PendingReversalsTotal != "0.00" ||
		cf.Summary.OutstandingRefundObligations != "120.00" ||
		cf.Summary.FailedCollectionCount != 1 ||
		!cf.Summary.HasPreLedgerPayments ||
		cf.Summary.LegacyPaidPaymentsNoLedger < 1 ||
		len(cf.Points) != 3 {
		t.Fatalf("cash-flow summary mismatch: %+v points=%d", cf.Summary, len(cf.Points))
	}
	// Dec 10 alone must have 0.00 collections (collection occurred on Dec 25!).
	cf10Rec := doGet("/api/v1/admin/analytics/cash-flow?from=2026-12-10&to=2026-12-10&granularity=day", tokA, storeA)
	var cf10 analytics.CashFlowResponse
	_ = json.Unmarshal(cf10Rec.Body.Bytes(), &cf10)
	if cf10.Summary.CollectionsTotal != "0.00" || cf10.Summary.NetCashRetained != "0.00" {
		t.Fatalf("Dec 10 cash-flow should be 0.00 (money moved Dec 25), got %+v", cf10.Summary)
	}
	// Cross-store isolation: Store B must not see Store A cash-flow.
	cfBRec := doGet("/api/v1/admin/analytics/cash-flow?from=2026-12-25&to=2026-12-27&granularity=day", tokB, storeB)
	var cfB analytics.CashFlowResponse
	_ = json.Unmarshal(cfBRec.Body.Bytes(), &cfB)
	if cfB.Summary.CollectionsTotal != "0.00" || cfB.Summary.NetCashRetained != "0.00" {
		t.Fatalf("Store B leaked Store A cash-flow: %+v", cfB.Summary)
	}
}
