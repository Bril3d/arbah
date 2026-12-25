//go:build integration

package orders_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/cart"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/inventory"
	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/tenants"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type mockDNSResolver struct {
	mu      sync.RWMutex
	records map[string][]string
}

func newMockDNSResolver() *mockDNSResolver {
	return &mockDNSResolver{records: make(map[string][]string)}
}

func (m *mockDNSResolver) SetTXT(name string, values ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records[strings.ToLower(name)] = append([]string(nil), values...)
}

func (m *mockDNSResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	recs, ok := m.records[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("no TXT records for %s", name)
	}
	return append([]string(nil), recs...), nil
}

type integrationEnv struct {
	ownerDB   *database.DB
	runtimeDB *database.DB
	srv       *server.Server
	dns       *mockDNSResolver
}

func openIntegrationEnv(t *testing.T, lookupLimitPerMin, lookupBurst int) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run orders integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run orders integration tests")
	}

	for _, u := range []string{testURL, migURL} {
		parsed, err := pgxpool.ParseConfig(u)
		if err != nil || !strings.Contains(strings.ToLower(parsed.ConnConfig.Database), "test") {
			t.Fatalf("refusing to run integration tests against non-test database %q", u)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ownerDB, err := database.New(ctx, database.Config{
		URL: migURL, MaxConns: 4, MinConns: 1,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open ownerDB failed: %v", err)
	}
	t.Cleanup(ownerDB.Close)

	migDir := filepath.Join("..", "..", "..", "migrations")
	sqlDB := stdlib.OpenDBFromPool(ownerDB.Pool())
	t.Cleanup(func() { _ = sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migDir))
	if err != nil {
		t.Fatalf("goose.NewProvider() failed: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("goose Up() failed: %v", err)
	}

	runtimeDB, err := database.New(ctx, database.Config{
		URL: testURL, MaxConns: 16, MinConns: 2,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open runtimeDB failed: %v", err)
	}
	t.Cleanup(runtimeDB.Close)

	var superuser, bypassRLS bool
	if err := runtimeDB.Pool().QueryRow(ctx, `
		SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&superuser, &bypassRLS); err != nil {
		t.Fatalf("inspect runtime role failed: %v", err)
	}
	if superuser || bypassRLS {
		t.Fatalf("runtime DB role must be restricted: rolsuper=%v rolbypassrls=%v", superuser, bypassRLS)
	}

	idRepo, err := identity.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("identity repo failed: %v", err)
	}
	idSvc, err := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL:            24 * time.Hour,
		SessionActivityWindow: 5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("identity service failed: %v", err)
	}
	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "integration-test-csrf-secret-0123456789abcdef", false, 24*time.Hour, []string{"http://localhost:5173"})
	authLimiter := middleware.NewRateLimiter(1000, 1000)
	authHandler, err := identity.NewHandler(idSvc, identity.HandlerConfig{
		SessionCookieName:   "arbah_session",
		SessionCookieSecure: false,
		SessionTTL:          24 * time.Hour,
	}, csrfMgr, authLimiter)
	if err != nil {
		t.Fatalf("identity handler failed: %v", err)
	}

	tenantsRepo, err := tenants.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("tenants repo failed: %v", err)
	}
	tenantsSvc, err := tenants.NewService(tenantsRepo)
	if err != nil {
		t.Fatalf("tenants service failed: %v", err)
	}
	tenantsHandler, err := tenants.NewHandler(tenantsSvc, idSvc, csrfMgr, "arbah_session")
	if err != nil {
		t.Fatalf("tenants handler failed: %v", err)
	}

	storesRepo, err := stores.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("stores repo failed: %v", err)
	}
	dnsResolver := newMockDNSResolver()
	storesSvc, err := stores.NewService(storesRepo, dnsResolver, stores.ServiceConfig{
		VerificationTTL: 24 * time.Hour,
		CacheTTL:        30 * time.Second,
	})
	if err != nil {
		t.Fatalf("stores service failed: %v", err)
	}
	storesHandler, err := stores.NewHandler(storesSvc, idSvc, idSvc, csrfMgr, middleware.NewRateLimiter(1000, 1000), stores.HandlerConfig{
		SessionCookieName: "arbah_session",
		TrustedProxies:    []string{"127.0.0.1"},
	})
	if err != nil {
		t.Fatalf("stores handler failed: %v", err)
	}

	catalogRepo, err := catalog.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("catalog repo failed: %v", err)
	}
	catalogSvc, err := catalog.NewService(catalogRepo, storesSvc)
	if err != nil {
		t.Fatalf("catalog service failed: %v", err)
	}
	catalogHandler, err := catalog.NewHandler(catalogSvc, idSvc, idSvc, csrfMgr, catalog.HandlerConfig{
		SessionCookieName: "arbah_session",
		TrustedProxies:    []string{"127.0.0.1"},
	})
	if err != nil {
		t.Fatalf("catalog handler failed: %v", err)
	}

	inventoryRepo, err := inventory.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("inventory repo failed: %v", err)
	}
	inventorySvc, err := inventory.NewService(inventoryRepo)
	if err != nil {
		t.Fatalf("inventory service failed: %v", err)
	}
	inventoryHandler, err := inventory.NewHandler(inventorySvc, idSvc, idSvc, csrfMgr, "arbah_session")
	if err != nil {
		t.Fatalf("inventory handler failed: %v", err)
	}

	cartRepo, err := cart.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("cart repo failed: %v", err)
	}
	cartSvc, err := cart.NewService(cartRepo, storesSvc, cart.ServiceConfig{
		CartTTL: 24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("cart service failed: %v", err)
	}
	cartHandler, err := cart.NewHandler(cartSvc, cart.HandlerConfig{
		CartCookieName:          "arbah_cart",
		CartCookieSecure:        false,
		CartTTL:                 24 * time.Hour,
		TrustedProxies:          []string{"127.0.0.1"},
		CartRateLimitPerMinute:  1000,
		CartRateLimitBurst:      200,
		DiscountRateLimitPerMin: 1000,
		DiscountRateLimitBurst:  200,
	})
	if err != nil {
		t.Fatalf("cart handler failed: %v", err)
	}

	ordersRepo, err := orders.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("orders repo failed: %v", err)
	}
	ordersSvc, err := orders.NewService(ordersRepo, storesSvc, orders.ServiceConfig{
		Publisher: orders.NewLoggingEventPublisher(logging.New(io.Discard, slog.LevelError, "test")),
	})
	if err != nil {
		t.Fatalf("orders service failed: %v", err)
	}
	ordersHandler, err := orders.NewHandler(
		ordersSvc,
		idSvc,
		idSvc,
		csrfMgr,
		middleware.NewRateLimiter(lookupLimitPerMin, lookupBurst),
		orders.HandlerConfig{
			SessionCookieName:        "arbah_session",
			CartCookieName:           "arbah_cart",
			CartCookieSecure:         false,
			TrustedProxies:           []string{"127.0.0.1"},
			CreateRateLimitPerMinute: 1000,
			CreateRateLimitBurst:     200,
		},
	)
	if err != nil {
		t.Fatalf("orders handler failed: %v", err)
	}

	cfg := config.Config{
		Env:                 "test",
		HTTPAddr:            ":0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    10 * time.Second,
		HTTPIdleTimeout:     30 * time.Second,
		HTTPShutdownTimeout: 5 * time.Second,
		CORS:                config.CORSConfig{AllowedOrigins: []string{"http://localhost:5173"}},
		TrustedProxies:      []string{"127.0.0.1"},
	}
	srv, err := server.New(
		cfg,
		logging.New(io.Discard, slog.LevelError, "test"),
		runtimeDB,
		server.WithV1Routes(authHandler),
		server.WithV1Routes(tenantsHandler),
		server.WithV1Routes(storesHandler),
		server.WithV1Routes(catalogHandler),
		server.WithV1Routes(inventoryHandler),
		server.WithV1Routes(cartHandler),
		server.WithV1Routes(ordersHandler),
	)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}

	return &integrationEnv{
		ownerDB:   ownerDB,
		runtimeDB: runtimeDB,
		srv:       srv,
		dns:       dnsResolver,
	}
}

type apiClient struct {
	t       *testing.T
	srv     *server.Server
	cookies map[string]*http.Cookie
	csrf    string
}

func newAPIClient(t *testing.T, srv *server.Server) *apiClient {
	return &apiClient{t: t, srv: srv, cookies: make(map[string]*http.Cookie)}
}

func (c *apiClient) do(method, path string, body any, withCSRF bool, headers map[string]string) *httptest.ResponseRecorder {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body failed: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.RemoteAddr = "127.0.0.1:43000"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	if withCSRF && c.csrf != "" {
		req.Header.Set(middleware.CSRFHeader, c.csrf)
	}
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	c.srv.Handler().ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.MaxAge < 0 || ck.Value == "" {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck
		}
		if ck.Name == "arbah_csrf" && ck.Value != "" {
			c.csrf = ck.Value
		}
	}
	return rec
}

func (c *apiClient) registerAndLogin(email, name, password string) string {
	rec := c.do(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email": email, "name": name, "password": password,
	}, false, nil)
	if rec.Code != http.StatusCreated {
		c.t.Fatalf("register %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	var out struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)

	loginRec := c.do(http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": email, "password": password,
	}, false, nil)
	if loginRec.Code != http.StatusOK {
		c.t.Fatalf("login %s failed: %d %s", email, loginRec.Code, loginRec.Body.String())
	}
	return out.User.ID
}

func (c *apiClient) onboardTenant(tenantName, tenantSlug, storeName, storeSlug, currency string) (tenantID, storeID string) {
	rec := c.do(http.MethodPost, "/api/v1/tenants", map[string]any{
		"tenant_name":   tenantName,
		"tenant_slug":   tenantSlug,
		"store_name":    storeName,
		"store_slug":    storeSlug,
		"currency_code": currency,
		"time_zone":     "UTC",
	}, true, nil)
	if rec.Code != http.StatusCreated {
		c.t.Fatalf("onboard tenant failed: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Tenant.ID, out.Store.ID
}

func (c *apiClient) registerAndVerifyDomain(storeID, domain string, dns *mockDNSResolver) {
	rec := c.do(http.MethodPost, "/api/v1/stores/"+storeID+"/domains", map[string]any{
		"domain": domain,
	}, true, map[string]string{middleware.StoreIDHeader: storeID})
	if rec.Code != http.StatusCreated {
		c.t.Fatalf("register domain %s failed: %d %s", domain, rec.Code, rec.Body.String())
	}
	var out struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	dns.SetTXT(out.Challenge.TXTRecordName, out.Challenge.TXTRecordValue)

	vRec := c.do(http.MethodPost, "/api/v1/stores/"+storeID+"/domains/"+out.Domain.ID+"/verify", nil, true, map[string]string{
		middleware.StoreIDHeader: storeID,
	})
	if vRec.Code != http.StatusOK {
		c.t.Fatalf("verify domain %s failed: %d %s", domain, vRec.Code, vRec.Body.String())
	}
}

func validCheckoutPayload() map[string]any {
	return map[string]any{
		"customer_name":  "Jane Doe",
		"customer_email": "jane@example.com",
		"customer_phone": "+1-555-0199",
		"customer_note":  "Leave at front desk",
		"shipping_address": map[string]any{
			"full_name":    "Jane Doe",
			"phone":        "+1-555-0199",
			"line1":        "123 Market St",
			"line2":        "Suite 4B",
			"city":         "Austin",
			"state_region": "TX",
			"postal_code":  "78701",
			"country_code": "US",
			"instructions": "Ring bell twice",
		},
		"billing_same_as_shipping": true,
	}
}

func TestOrdersCreationSnapshotsIdempotencyPriceAndCancellationIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 1000, 1000)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	owner := newAPIClient(t, env.srv)
	ownerEmail := fmt.Sprintf("ord-owner-%s@example.com", suffix)
	ownerUID := owner.registerAndLogin(ownerEmail, "Order Owner", "StrongPass#1234")
	tenantID, storeID := owner.onboardTenant("Order Co", "ord-co-"+suffix, "Order Shop", "ord-shop", "USD")

	staff := newAPIClient(t, env.srv)
	staffEmail := fmt.Sprintf("ord-staff-%s@example.com", suffix)
	staffUID := staff.registerAndLogin(staffEmail, "Order Staff", "StrongPass#1234")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tenantID)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE id IN ($1::uuid, $2::uuid)`, ownerUID, staffUID)
	})

	hdr := map[string]string{middleware.StoreIDHeader: storeID}
	inviteRec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/members", map[string]any{
		"email": staffEmail, "role": "staff",
	}, true, hdr)
	if inviteRec.Code != http.StatusAccepted {
		t.Fatalf("invite staff member failed: %d %s", inviteRec.Code, inviteRec.Body.String())
	}
	var inviteOut struct {
		InviteToken string `json:"invite_token"`
	}
	_ = json.Unmarshal(inviteRec.Body.Bytes(), &inviteOut)
	if accRec := staff.do(http.MethodPost, "/api/v1/invitations/accept", map[string]any{
		"token": inviteOut.InviteToken,
	}, true, nil); accRec.Code != http.StatusOK {
		t.Fatalf("accept staff invite failed: %d %s", accRec.Code, accRec.Body.String())
	}

	domain := fmt.Sprintf("orders-%s.example", suffix)
	env.dns.SetTXT("unused", "unused")
	owner.registerAndVerifyDomain(storeID, domain, env.dns)

	createProduct := func(payload map[string]any) string {
		rec := owner.do(http.MethodPost, "/api/v1/products", payload, true, hdr)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create product failed: %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Product catalog.Product `json:"product"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Product.ID
	}

	simpleID := createProduct(map[string]any{
		"name": "Canvas Tote", "slug": "canvas-tote", "status": "active",
		"product_type": "simple", "sku": "TOTE-1", "price": "20.00", "initial_stock": 5,
	})
	varProdID := createProduct(map[string]any{
		"name": "Trail Shoe", "slug": "trail-shoe", "status": "active", "product_type": "variable",
	})
	varRec := owner.do(http.MethodPost, "/api/v1/products/"+varProdID+"/variants", map[string]any{
		"sku": "SHOE-42-BLK", "price": "75.00", "options": map[string]string{"Color": "Black", "Size": "42"}, "initial_stock": 4,
	}, true, hdr)
	if varRec.Code != http.StatusCreated {
		t.Fatalf("create variant failed: %d %s", varRec.Code, varRec.Body.String())
	}
	var varOut struct {
		Variant catalog.ProductVariant `json:"variant"`
	}
	_ = json.Unmarshal(varRec.Body.Bytes(), &varOut)
	variantID := varOut.Variant.ID

	// Guest populates cart at initial price $20.00 + $75.00.
	hostHdr := map[string]string{"Host": domain}
	guest := newAPIClient(t, env.srv)
	if rec := guest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": simpleID, "quantity": 2}, false, hostHdr); rec.Code != http.StatusOK {
		t.Fatalf("add simple failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := guest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": varProdID, "variant_id": variantID, "quantity": 1}, false, hostHdr); rec.Code != http.StatusOK {
		t.Fatalf("add variant failed: %d %s", rec.Code, rec.Body.String())
	}
	cartToken := guest.cookies["arbah_cart"].Value

	// 1. Price change BETWEEN cart addition and order creation -> checkout MUST use new authoritative price ($25.00)!
	if rec := owner.do(http.MethodPatch, "/api/v1/products/"+simpleID, map[string]any{"name": "Heavy Canvas Tote", "price": "25.00"}, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("price update failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Submit order with Idempotency-Key.
	checkoutHeaders := map[string]string{"Host": domain, "Idempotency-Key": "checkout-key-001"}
	createOrd := guest.do(http.MethodPost, "/api/v1/public/orders", validCheckoutPayload(), false, checkoutHeaders)
	if createOrd.Code != http.StatusCreated {
		t.Fatalf("POST /public/orders failed: %d %s", createOrd.Code, createOrd.Body.String())
	}
	var ordCreated struct {
		Order            orders.PublicOrder `json:"order"`
		GuestAccessToken string             `json:"guest_access_token"`
	}
	_ = json.Unmarshal(createOrd.Body.Bytes(), &ordCreated)

	if ordCreated.Order.OrderNumber != "ORD-000001" || ordCreated.GuestAccessToken == "" {
		t.Fatalf("unexpected order confirmation: %+v token=%q", ordCreated.Order, ordCreated.GuestAccessToken)
	}
	// 2 * 25.00 + 1 * 75.00 = 125.00
	if ordCreated.Order.Subtotal != "125.00" || ordCreated.Order.GrandTotal != "125.00" ||
		ordCreated.Order.OrderStatus != orders.OrderStatusPending ||
		ordCreated.Order.PaymentStatus != orders.PaymentStatusUnpaid ||
		ordCreated.Order.FulfillmentStatus != orders.FulfillmentStatusUnfulfilled {
		t.Fatalf("unexpected totals/statuses: %+v", ordCreated.Order)
	}
	if _, stillSet := guest.cookies["arbah_cart"]; stillSet {
		t.Fatal("expected converted arbah_cart cookie to be cleared")
	}

	// 3. Idempotent replay with same cookie + same Idempotency-Key returns 200 without duplicating order or stock reservation!
	guest.cookies["arbah_cart"] = &http.Cookie{Name: "arbah_cart", Value: cartToken}
	replayOrd := guest.do(http.MethodPost, "/api/v1/public/orders", validCheckoutPayload(), false, checkoutHeaders)
	if replayOrd.Code != http.StatusOK {
		t.Fatalf("idempotent replay status = %d, want 200 (%s)", replayOrd.Code, replayOrd.Body.String())
	}
	var replayOut struct {
		Order               orders.PublicOrder `json:"order"`
		IdempotencyReplayed bool               `json:"idempotency_replayed"`
		GuestAccessToken    string             `json:"guest_access_token"`
	}
	_ = json.Unmarshal(replayOrd.Body.Bytes(), &replayOut)
	if !replayOut.IdempotencyReplayed || replayOut.Order.OrderNumber != "ORD-000001" || replayOut.GuestAccessToken != "" {
		t.Fatalf("unexpected idempotency replay payload: %+v", replayOut)
	}

	// Reusing Idempotency-Key with mismatched payload must return 409 idempotency_conflict.
	guest.cookies["arbah_cart"] = &http.Cookie{Name: "arbah_cart", Value: cartToken}
	badPayload := validCheckoutPayload()
	badPayload["customer_name"] = "Changed Name"
	if rec := guest.do(http.MethodPost, "/api/v1/public/orders", badPayload, false, checkoutHeaders); rec.Code != http.StatusConflict {
		t.Fatalf("mismatched idempotency key returned %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// Duplicate order submission from converted cart WITHOUT same Idempotency-Key returns 409 conflict.
	guest.cookies["arbah_cart"] = &http.Cookie{Name: "arbah_cart", Value: cartToken}
	if rec := guest.do(http.MethodPost, "/api/v1/public/orders", validCheckoutPayload(), false, map[string]string{
		"Host": domain, "Idempotency-Key": "different-key-002",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate submission from converted cart returned %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// 4. Verify inventory reserved (stock unchanged: 5, reserved: 2, avail: 3) + movement recorded and readable via inventory API!
	invRec := owner.do(http.MethodGet, "/api/v1/products/"+simpleID+"/inventory", nil, false, hdr)
	if invRec.Code != http.StatusOK {
		t.Fatalf("GET inventory failed: %d", invRec.Code)
	}
	var invOut struct {
		Items []inventory.InventoryItem `json:"items"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &invOut)
	if invOut.Items[0].StockQuantity != 5 || invOut.Items[0].ReservedQuantity != 2 || invOut.Items[0].AvailableQuantity != 3 {
		t.Fatalf("expected stock=5 reserved=2 available=3, got %+v", invOut.Items[0])
	}
	movRec := owner.do(http.MethodGet, "/api/v1/products/"+simpleID+"/inventory/movements", nil, false, hdr)
	if movRec.Code != http.StatusOK || !strings.Contains(movRec.Body.String(), `"movement_type":"reserve"`) {
		t.Fatalf("expected guest reserve movement in inventory movements, got code=%d body=%s", movRec.Code, movRec.Body.String())
	}

	// 5. Verify guest token is stored hashed ONLY and guest lookup endpoints work securely without leaking tokens.
	sum := sha256.Sum256([]byte(ordCreated.GuestAccessToken))
	expectedHash := hex.EncodeToString(sum[:])
	var dbOrderID, dbTokenHash, dbCartStatus string
	ctx := context.Background()
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		SELECT o.id::text, o.guest_access_token_hash, c.status
		FROM public.orders o INNER JOIN public.carts c ON c.id = o.cart_id
		WHERE o.store_id = $1::uuid AND o.order_number = 'ORD-000001'`, storeID).Scan(&dbOrderID, &dbTokenHash, &dbCartStatus); err != nil {
		t.Fatalf("query order/cart state failed: %v", err)
	}
	if dbTokenHash != expectedHash || dbTokenHash == ordCreated.GuestAccessToken || dbCartStatus != "converted" {
		t.Fatalf("unexpected tokenHash/cartStatus: %q vs %q, cart=%q", dbTokenHash, expectedHash, dbCartStatus)
	}

	lookupGood := guest.do(http.MethodPost, "/api/v1/public/orders/lookup", map[string]any{
		"order_number": "ORD-000001", "access_token": ordCreated.GuestAccessToken,
	}, false, hostHdr)
	if lookupGood.Code != http.StatusOK || strings.Contains(lookupGood.Body.String(), tenantID) {
		t.Fatalf("guest lookup failed or leaked tenant_id: code=%d body=%s", lookupGood.Code, lookupGood.Body.String())
	}
	getByHdr := guest.do(http.MethodGet, "/api/v1/public/orders/ORD-000001/status", nil, false, map[string]string{
		"Host": domain, "X-Order-Access-Token": ordCreated.GuestAccessToken,
	})
	if getByHdr.Code != http.StatusOK {
		t.Fatalf("guest status GET failed: %d %s", getByHdr.Code, getByHdr.Body.String())
	}

	// Wrong token vs nonexistent order number MUST return indistinguishable 404 errors!
	wrongTokRec := guest.do(http.MethodPost, "/api/v1/public/orders/lookup", map[string]any{
		"order_number": "ORD-000001", "access_token": "wrong-token",
	}, false, hostHdr)
	unknownOrdRec := guest.do(http.MethodPost, "/api/v1/public/orders/lookup", map[string]any{
		"order_number": "ORD-999999", "access_token": ordCreated.GuestAccessToken,
	}, false, hostHdr)
	if wrongTokRec.Code != http.StatusNotFound || unknownOrdRec.Code != http.StatusNotFound || wrongTokRec.Body.String() != unknownOrdRec.Body.String() {
		// Compare error code/message ignoring dynamic request_id.
		var e1, e2 struct {
			Error map[string]string `json:"error"`
		}
		_ = json.Unmarshal(wrongTokRec.Body.Bytes(), &e1)
		_ = json.Unmarshal(unknownOrdRec.Body.Bytes(), &e2)
		if wrongTokRec.Code != http.StatusNotFound || unknownOrdRec.Code != http.StatusNotFound || e1.Error["message"] != e2.Error["message"] {
			t.Fatalf("distinguishable lookup errors: %d/%s vs %d/%s", wrongTokRec.Code, wrongTokRec.Body.String(), unknownOrdRec.Code, unknownOrdRec.Body.String())
		}
	}

	// 6. Verify immutable order snapshots survive subsequent catalog price/name edits AND product deletion!
	if rec := owner.do(http.MethodPatch, "/api/v1/products/"+simpleID, map[string]any{"name": "Renamed Later", "price": "99.99"}, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("post-order product edit failed: %d", rec.Code)
	}
	if _, err := env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.products WHERE id = $1::uuid`, simpleID); err != nil {
		t.Fatalf("delete simple product to verify ON DELETE SET NULL(product_id) snapshot preservation failed: %v", err)
	}
	snapRec := staff.do(http.MethodGet, "/api/v1/orders/"+dbOrderID, nil, false, hdr)
	if snapRec.Code != http.StatusOK {
		t.Fatalf("staff GET order failed: %d %s", snapRec.Code, snapRec.Body.String())
	}
	var snapOut struct {
		Order orders.Order `json:"order"`
	}
	_ = json.Unmarshal(snapRec.Body.Bytes(), &snapOut)
	var simpleSnap *orders.OrderItem
	for i := range snapOut.Order.Items {
		if snapOut.Order.Items[i].SKU == "TOTE-1" {
			simpleSnap = &snapOut.Order.Items[i]
			break
		}
	}
	if simpleSnap == nil || simpleSnap.ProductName != "Heavy Canvas Tote" || simpleSnap.UnitPrice != "25.00" || simpleSnap.ProductID != nil {
		t.Fatalf("expected immutable snapshot with nulled product_id, got %+v", snapOut.Order.Items)
	}

	// 7. Lifecycle transitions + RBAC + Payment/Order separation + Cancellation & exact-once reservation release.
	// Staff CAN confirm & update fulfillment info, CANNOT cancel (403) and CANNOT jump pending->delivered (409).
	if rec := staff.do(http.MethodPatch, "/api/v1/orders/"+dbOrderID+"/status", map[string]any{
		"order_status": "delivered",
	}, true, hdr); rec.Code != http.StatusConflict {
		t.Fatalf("invalid jump pending->delivered returned %d, want 409", rec.Code)
	}
	if rec := staff.do(http.MethodPatch, "/api/v1/orders/"+dbOrderID+"/status", map[string]any{
		"order_status": "confirmed", "tracking_number": "TRK-100", "shipping_carrier": "DHL", "reason": "Confirmed warehouse stock",
	}, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("staff confirm failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := staff.do(http.MethodPost, "/api/v1/orders/"+dbOrderID+"/cancel", map[string]any{"reason": "staff try"}, true, hdr); rec.Code != http.StatusForbidden {
		t.Fatalf("staff cancel returned %d, want 403", rec.Code)
	}

	// Simulate paid order in DB and verify cancellation sets refund_required=true WITHOUT setting payment_status='refunded',
	// releases variant reservation ONCE, and blocks repeat cancellation (409).
	if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.orders SET payment_status = 'paid' WHERE id = $1::uuid`, dbOrderID); err != nil {
		t.Fatalf("mark paid failed: %v", err)
	}
	cancel1 := owner.do(http.MethodPost, "/api/v1/orders/"+dbOrderID+"/cancel", map[string]any{"reason": "Customer requested cancellation"}, true, hdr)
	if cancel1.Code != http.StatusOK {
		t.Fatalf("owner cancel failed: %d %s", cancel1.Code, cancel1.Body.String())
	}
	var cancelOut struct {
		Order orders.Order `json:"order"`
	}
	_ = json.Unmarshal(cancel1.Body.Bytes(), &cancelOut)
	if cancelOut.Order.OrderStatus != orders.OrderStatusCancelled || !cancelOut.Order.RefundRequired || cancelOut.Order.PaymentStatus != orders.PaymentStatusPaid {
		t.Fatalf("expected cancelled + refund_required=true + payment_status=paid, got %+v", cancelOut.Order)
	}

	// Variant reserved_quantity must now be 0 (avail=4).
	var varStock, varReserved int
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT stock_quantity, reserved_quantity FROM public.inventory_items WHERE variant_id = $1::uuid`, variantID).Scan(&varStock, &varReserved)
	if varStock != 4 || varReserved != 0 {
		t.Fatalf("expected variant reservation released (stock=4 reserved=0), got (%d, %d)", varStock, varReserved)
	}

	// Repeat cancellation rejected cleanly & cannot release twice; terminal status blocks further PATCH updates.
	if rec := owner.do(http.MethodPost, "/api/v1/orders/"+dbOrderID+"/cancel", map[string]any{"reason": "repeat"}, true, hdr); rec.Code != http.StatusConflict {
		t.Fatalf("repeat cancel returned %d, want 409", rec.Code)
	}
	// Also test listing/filtering orders, retrieving history, and full valid lifecycle through delivered.
	listRec := staff.do(http.MethodGet, "/api/v1/orders?order_status=cancelled&q=ORD-000001", nil, false, hdr)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"ORD-000001"`) {
		t.Fatalf("list filtered orders failed: %d %s", listRec.Code, listRec.Body.String())
	}
	histRec := staff.do(http.MethodGet, "/api/v1/orders/"+dbOrderID+"/history", nil, false, hdr)
	if histRec.Code != http.StatusOK || !strings.Contains(histRec.Body.String(), `"event_type":"cancelled"`) {
		t.Fatalf("order history failed: %d %s", histRec.Code, histRec.Body.String())
	}

	// Fresh order to verify valid progression: pending -> processing -> shipped -> delivered (payment_status stays unpaid).
	guest2 := newAPIClient(t, env.srv)
	_ = guest2.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": varProdID, "variant_id": variantID, "quantity": 1}, false, hostHdr)
	ord2Rec := guest2.do(http.MethodPost, "/api/v1/public/orders", validCheckoutPayload(), false, hostHdr)
	if ord2Rec.Code != http.StatusCreated {
		t.Fatalf("second order creation failed: %d %s", ord2Rec.Code, ord2Rec.Body.String())
	}
	var ord2ID string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.orders WHERE store_id = $1::uuid AND order_number = 'ORD-000002'`, storeID).Scan(&ord2ID)
	for _, step := range []map[string]any{
		{"order_status": "processing"},
		{"order_status": "shipped", "fulfillment_status": "fulfilled", "tracking_number": "TRK-200"},
		{"order_status": "delivered"},
	} {
		r := staff.do(http.MethodPatch, "/api/v1/orders/"+ord2ID+"/status", step, true, hdr)
		if r.Code != http.StatusOK {
			t.Fatalf("lifecycle step %v failed: %d %s", step, r.Code, r.Body.String())
		}
	}
	var finalPay string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT payment_status FROM public.orders WHERE id = $1::uuid`, ord2ID).Scan(&finalPay)
	if finalPay != "unpaid" {
		t.Fatalf("expected payment_status to stay unpaid across delivery, got %q", finalPay)
	}
	if rec := owner.do(http.MethodPost, "/api/v1/orders/"+ord2ID+"/cancel", map[string]any{"reason": "late cancel"}, true, hdr); rec.Code != http.StatusConflict {
		t.Fatalf("cancelling delivered order returned %d, want 409", rec.Code)
	}
}

func TestOrdersConcurrencyRollbackIsolationAndRLSIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 1000, 1000)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	ownerA := newAPIClient(t, env.srv)
	uidA := ownerA.registerAndLogin(fmt.Sprintf("ord-a-%s@example.com", suffix), "Owner A", "StrongPass#1234")
	tenantA, storeA1 := ownerA.onboardTenant("Ord Tenant A", "ord-ta-"+suffix, "Store A1", "ord-sa1", "USD")

	// Second store in same tenant A.
	sA2Rec := ownerA.do(http.MethodPost, "/api/v1/tenants/"+tenantA+"/stores", map[string]any{
		"name": "Store A2", "slug": "ord-sa2", "currency_code": "USD", "time_zone": "UTC",
	}, true, nil)
	if sA2Rec.Code != http.StatusCreated {
		t.Fatalf("create store A2 failed: %d", sA2Rec.Code)
	}
	var sA2Out struct {
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(sA2Rec.Body.Bytes(), &sA2Out)
	storeA2 := sA2Out.Store.ID

	ownerB := newAPIClient(t, env.srv)
	uidB := ownerB.registerAndLogin(fmt.Sprintf("ord-b-%s@example.com", suffix), "Owner B", "StrongPass#1234")
	tenantB, _ := ownerB.onboardTenant("Ord Tenant B", "ord-tb-"+suffix, "Store B1", "ord-sb1", "USD")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE id IN ($1::uuid, $2::uuid)`, uidA, uidB)
	})

	domA1 := fmt.Sprintf("ord-a1-%s.example", suffix)
	domA2 := fmt.Sprintf("ord-a2-%s.example", suffix)
	ownerA.registerAndVerifyDomain(storeA1, domA1, env.dns)
	ownerA.registerAndVerifyDomain(storeA2, domA2, env.dns)

	hdrA1 := map[string]string{middleware.StoreIDHeader: storeA1}
	createProd := func(slug, sku string, stock int) string {
		rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
			"name": slug, "slug": slug, "status": "active",
			"product_type": "simple", "sku": sku, "price": "30.00", "initial_stock": stock,
		}, true, hdrA1)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create product failed: %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Product catalog.Product `json:"product"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Product.ID
	}

	limitedID := createProd("limited-watch", "WATCH-1", 3)
	inStockID := createProd("watch-strap", "STRAP-1", 10)
	scarceID := createProd("scarce-box", "BOX-1", 1)

	// 1. Atomic rollback test: cart has 1 inStockID + 1 scarceID, then scarceID stock drops to 0 before checkout.
	// Checkout MUST roll back inStockID reservation (reserved stays 0), leave zero order row, and keep cart active.
	hostA1 := map[string]string{"Host": domA1}
	rbGuest := newAPIClient(t, env.srv)
	_ = rbGuest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": inStockID, "quantity": 2}, false, hostA1)
	_ = rbGuest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": scarceID, "quantity": 1}, false, hostA1)
	if rec := ownerA.do(http.MethodPost, "/api/v1/products/"+scarceID+"/inventory/adjustments", map[string]any{
		"delta": -1, "reason": "damaged",
	}, true, hdrA1); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("adjust scarce stock failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := rbGuest.do(http.MethodPost, "/api/v1/public/orders", validCheckoutPayload(), false, hostA1); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 insufficient_stock rollback, got %d (%s)", rec.Code, rec.Body.String())
	}
	ctx := context.Background()
	var reservedCheck, ordersCheck int
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT reserved_quantity FROM public.inventory_items WHERE product_id = $1::uuid`, inStockID).Scan(&reservedCheck)
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.orders WHERE store_id = $1::uuid`, storeA1).Scan(&ordersCheck)
	if reservedCheck != 0 || ordersCheck != 0 {
		t.Fatalf("rollback leaked state: reserved=%d orders=%d", reservedCheck, ordersCheck)
	}

	// 2. Concurrency test: 5 separate shoppers with separate carts concurrently checkout qty=1 when stock=3 ->
	// strictly 3 succeed (201), 2 fail (409 insufficient_stock), reserved_quantity=3, available=0, zero oversell!
	const buyers = 5
	buyerClients := make([]*apiClient, buyers)
	for i := 0; i < buyers; i++ {
		bc := newAPIClient(t, env.srv)
		if rec := bc.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": limitedID, "quantity": 1}, false, hostA1); rec.Code != http.StatusOK {
			t.Fatalf("buyer %d add to cart failed: %d", i, rec.Code)
		}
		buyerClients[i] = bc
	}

	var createdCnt, conflictCnt, otherCnt atomic.Int32
	var winningOrderNumber, winningToken string
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < buyers; i++ {
		wg.Add(1)
		go func(bc *apiClient) {
			defer wg.Done()
			rec := bc.do(http.MethodPost, "/api/v1/public/orders", validCheckoutPayload(), false, hostA1)
			switch rec.Code {
			case http.StatusCreated:
				createdCnt.Add(1)
				var out struct {
					Order            orders.PublicOrder `json:"order"`
					GuestAccessToken string             `json:"guest_access_token"`
				}
				_ = json.Unmarshal(rec.Body.Bytes(), &out)
				mu.Lock()
				if winningOrderNumber == "" {
					winningOrderNumber = out.Order.OrderNumber
					winningToken = out.GuestAccessToken
				}
				mu.Unlock()
			case http.StatusConflict:
				conflictCnt.Add(1)
			default:
				otherCnt.Add(1)
			}
		}(buyerClients[i])
	}
	wg.Wait()

	if otherCnt.Load() != 0 || createdCnt.Load() != 3 || conflictCnt.Load() != 2 {
		t.Fatalf("concurrent orders = (created=%d conflict=%d other=%d), want (3, 2, 0)", createdCnt.Load(), conflictCnt.Load(), otherCnt.Load())
	}
	var finalStock, finalReserved, finalAvail int
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT stock_quantity, reserved_quantity, available_quantity FROM public.inventory_items WHERE product_id = $1::uuid`, limitedID).Scan(&finalStock, &finalReserved, &finalAvail)
	if finalStock != 3 || finalReserved != 3 || finalAvail != 0 {
		t.Fatalf("expected final stock=3 reserved=3 avail=0, got (%d, %d, %d)", finalStock, finalReserved, finalAvail)
	}

	// 3. Cross-store & Cross-tenant isolation (admin & guest lookup).
	var firstOrderID string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.orders WHERE store_id = $1::uuid AND order_number = $2`, storeA1, winningOrderNumber).Scan(&firstOrderID)

	if rec := ownerA.do(http.MethodGet, "/api/v1/orders/"+firstOrderID, nil, false, map[string]string{middleware.StoreIDHeader: storeA2}); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-store GET order returned %d, want 404", rec.Code)
	}
	if rec := ownerB.do(http.MethodGet, "/api/v1/orders/"+firstOrderID, nil, false, hdrA1); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant GET order returned %d, want 403", rec.Code)
	}
	if rec := newAPIClient(t, env.srv).do(http.MethodPost, "/api/v1/public/orders/lookup", map[string]any{
		"order_number": winningOrderNumber, "access_token": winningToken,
	}, false, map[string]string{"Host": domA2}); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-store guest lookup returned %d, want 404", rec.Code)
	}

	// 4. Verify FORCE RLS on all 6 order tables & fail-closed unscoped runtimeDB reads.
	for _, tbl := range []string{"store_order_sequences", "orders", "order_items", "order_addresses", "order_status_history", "inventory_reservations"} {
		var rlsEnabled, forceRLS bool
		if err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE relname = $1`, tbl).Scan(&rlsEnabled, &forceRLS); err != nil {
			t.Fatalf("inspect pg_class %s failed: %v", tbl, err)
		}
		if !rlsEnabled || !forceRLS {
			t.Fatalf("table %s missing RLS: enabled=%v force=%v", tbl, rlsEnabled, forceRLS)
		}
		var cnt int
		if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.`+tbl).Scan(&cnt); err != nil {
			t.Fatalf("unscoped select %s failed unexpectedly: %v", tbl, err)
		}
		if cnt != 0 {
			t.Fatalf("expected 0 visible rows in %s without tenant RLS context, got %d", tbl, cnt)
		}
	}

	// 5. Duplicate reservation prevention at DB constraint level & rollback on failed WithTenantTx.
	var itemID, invItemID string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.order_items WHERE order_id = $1::uuid LIMIT 1`, firstOrderID).Scan(&itemID)
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.inventory_items WHERE product_id = $1::uuid`, limitedID).Scan(&invItemID)
	dupErr := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantA, StoreID: storeA1}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO public.inventory_reservations (tenant_id, store_id, order_id, order_item_id, inventory_item_id, product_id, quantity, status)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6::uuid, 1, 'reserved')`,
			tenantA, storeA1, firstOrderID, itemID, invItemID, limitedID,
		)
		return err
	})
	if dupErr == nil {
		t.Fatal("expected duplicate inventory_reservations insert for same order_item_id to fail unique constraint")
	}

	// Concurrent cancel race: only one succeeds and releases 1 reserved unit; second fails 409.
	var cancelOK, cancelConflict atomic.Int32
	var cwg sync.WaitGroup
	for i := 0; i < 2; i++ {
		cwg.Add(1)
		go func() {
			defer cwg.Done()
			cRec := ownerA.do(http.MethodPost, "/api/v1/orders/"+firstOrderID+"/cancel", map[string]any{"reason": "concurrent cancel"}, true, hdrA1)
			switch cRec.Code {
			case http.StatusOK:
				cancelOK.Add(1)
			case http.StatusConflict:
				cancelConflict.Add(1)
			}
		}()
	}
	cwg.Wait()
	if cancelOK.Load() != 1 || cancelConflict.Load() != 1 {
		t.Fatalf("concurrent cancel = (ok=%d conflict=%d), want (1, 1)", cancelOK.Load(), cancelConflict.Load())
	}
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT reserved_quantity FROM public.inventory_items WHERE product_id = $1::uuid`, limitedID).Scan(&finalReserved)
	if finalReserved != 2 {
		t.Fatalf("expected reserved_quantity=2 after single release, got %d", finalReserved)
	}
	if !errors.Is(nil, nil) {
		t.Fatal("unreachable")
	}
}
