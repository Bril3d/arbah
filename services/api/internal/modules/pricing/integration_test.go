//go:build integration

package pricing_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/Bril3d/arbah/services/api/internal/modules/payments"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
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

func openIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run pricing integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run pricing integration tests")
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
		t.Fatal(err)
	}
	idSvc, err := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL:            24 * time.Hour,
		SessionActivityWindow: 5 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "integration-test-csrf-secret-0123456789abcdef", false, 24*time.Hour, []string{"http://localhost:5173"})
	authHandler, err := identity.NewHandler(idSvc, identity.HandlerConfig{
		SessionCookieName:   "arbah_session",
		SessionCookieSecure: false,
		SessionTTL:          24 * time.Hour,
	}, csrfMgr, middleware.NewRateLimiter(1000, 1000))
	if err != nil {
		t.Fatal(err)
	}

	tenantsRepo, _ := tenants.NewPostgresRepository(runtimeDB)
	tenantsSvc, _ := tenants.NewService(tenantsRepo)
	tenantsHandler, _ := tenants.NewHandler(tenantsSvc, idSvc, csrfMgr, "arbah_session")

	storesRepo, _ := stores.NewPostgresRepository(runtimeDB)
	dnsResolver := newMockDNSResolver()
	storesSvc, _ := stores.NewService(storesRepo, dnsResolver, stores.ServiceConfig{
		VerificationTTL: 24 * time.Hour,
		CacheTTL:        30 * time.Second,
	})
	storesHandler, _ := stores.NewHandler(storesSvc, idSvc, idSvc, csrfMgr, middleware.NewRateLimiter(1000, 1000), stores.HandlerConfig{
		SessionCookieName: "arbah_session",
		TrustedProxies:    []string{"127.0.0.1"},
	})

	catalogRepo, _ := catalog.NewPostgresRepository(runtimeDB)
	catalogSvc, _ := catalog.NewService(catalogRepo, storesSvc)
	catalogHandler, _ := catalog.NewHandler(catalogSvc, idSvc, idSvc, csrfMgr, catalog.HandlerConfig{
		SessionCookieName: "arbah_session",
		TrustedProxies:    []string{"127.0.0.1"},
	})

	inventoryRepo, _ := inventory.NewPostgresRepository(runtimeDB)
	inventorySvc, _ := inventory.NewService(inventoryRepo)
	inventoryHandler, _ := inventory.NewHandler(inventorySvc, idSvc, idSvc, csrfMgr, "arbah_session")

	pricingRepo, _ := pricing.NewPostgresRepository(runtimeDB)
	pricingSvc, _ := pricing.NewService(pricingRepo, storesSvc)
	pricingHandler, _ := pricing.NewHandler(pricingSvc, idSvc, idSvc, csrfMgr, pricing.HandlerConfig{
		SessionCookieName: "arbah_session",
		CartCookieName:    "arbah_cart",
		TrustedProxies:    []string{"127.0.0.1"},
	})

	cartRepo, _ := cart.NewPostgresRepository(runtimeDB, cart.WithPricingEvaluator(pricingSvc))
	cartSvc, _ := cart.NewService(cartRepo, storesSvc, cart.ServiceConfig{CartTTL: 24 * time.Hour})
	pricingHandler.SetCartShippingMethodLookup(cartSvc)
	cartHandler, _ := cart.NewHandler(cartSvc, cart.HandlerConfig{
		CartCookieName:          "arbah_cart",
		CartCookieSecure:        false,
		CartTTL:                 24 * time.Hour,
		TrustedProxies:          []string{"127.0.0.1"},
		CartRateLimitPerMinute:  1000,
		CartRateLimitBurst:      200,
		DiscountRateLimitPerMin: 1000,
		DiscountRateLimitBurst:  200,
	})

	paymentsRepo, _ := payments.NewPostgresRepository(runtimeDB)
	paymentsReg, _ := payments.NewProviderRegistry(payments.NewCODProvider())
	paymentsSvc, _ := payments.NewService(paymentsRepo, storesSvc, paymentsReg)
	paymentsHandler, _ := payments.NewHandler(paymentsSvc, idSvc, idSvc, csrfMgr, payments.HandlerConfig{
		SessionCookieName: "arbah_session",
		TrustedProxies:    []string{"127.0.0.1"},
	})

	ordersRepo, _ := orders.NewPostgresRepository(runtimeDB, orders.WithPaymentHook(paymentsSvc), orders.WithPricingHook(pricingSvc))
	ordersSvc, _ := orders.NewService(ordersRepo, storesSvc, orders.ServiceConfig{
		Publisher: orders.NewLoggingEventPublisher(logging.New(io.Discard, slog.LevelError, "test")),
	})
	ordersHandler, _ := orders.NewHandler(
		ordersSvc,
		idSvc,
		idSvc,
		csrfMgr,
		middleware.NewRateLimiter(1000, 1000),
		orders.HandlerConfig{
			SessionCookieName:        "arbah_session",
			CartCookieName:           "arbah_cart",
			CartCookieSecure:         false,
			TrustedProxies:           []string{"127.0.0.1"},
			CreateRateLimitPerMinute: 1000,
			CreateRateLimitBurst:     200,
		},
	)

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
		server.WithV1Routes(pricingHandler),
		server.WithV1Routes(cartHandler),
		server.WithV1Routes(ordersHandler),
		server.WithV1Routes(paymentsHandler),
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

func (c *apiClient) onboardTenant(tenantName, tenantSlug, storeName, storeSlug, currency string) (string, string) {
	rec := c.do(http.MethodPost, "/api/v1/tenants", map[string]any{
		"tenant_name": tenantName, "tenant_slug": tenantSlug,
		"store_name": storeName, "store_slug": storeSlug,
		"currency_code": currency, "time_zone": "UTC",
	}, true, nil)
	if rec.Code != http.StatusCreated {
		c.t.Fatalf("onboard failed: %d %s", rec.Code, rec.Body.String())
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

func (c *apiClient) verifyDomain(storeID, domain string, dns *mockDNSResolver) {
	rec := c.do(http.MethodPost, "/api/v1/stores/"+storeID+"/domains", map[string]any{"domain": domain}, true, map[string]string{middleware.StoreIDHeader: storeID})
	if rec.Code != http.StatusCreated {
		c.t.Fatalf("register domain failed: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	dns.SetTXT(out.Challenge.TXTRecordName, out.Challenge.TXTRecordValue)
	vRec := c.do(http.MethodPost, "/api/v1/stores/"+storeID+"/domains/"+out.Domain.ID+"/verify", nil, true, map[string]string{middleware.StoreIDHeader: storeID})
	if vRec.Code != http.StatusOK {
		c.t.Fatalf("verify domain failed: %d %s", vRec.Code, vRec.Body.String())
	}
}

func registerPricingCleanup(t *testing.T, ownerDB *database.DB, tenantIDs, userIDs *[]string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, tid := range *tenantIDs {
			_, _ = ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tid)
			_, _ = ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tid)
		}
		for _, uid := range *userIDs {
			_, _ = ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE id = $1::uuid`, uid)
		}
	})
}

func TestPricingShippingTaxDiscountsCartOrderIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var cleanupTenants, cleanupUsers []string
	registerPricingCleanup(t, env.ownerDB, &cleanupTenants, &cleanupUsers)

	ownerA := newAPIClient(t, env.srv)
	uidA := ownerA.registerAndLogin("owner-a-"+suffix+"@pricing.test", "Owner A", "StrongPass!2026A")
	cleanupUsers = append(cleanupUsers, uidA)
	tenantA, storeA := ownerA.onboardTenant("Pricing Tenant A", "pricing-a-"+suffix, "Store A", "store-a", "USD")
	cleanupTenants = append(cleanupTenants, tenantA)
	domainA := "shop-a-" + suffix + ".pricing.test"
	ownerA.verifyDomain(storeA, domainA, env.dns)
	hdrA := map[string]string{middleware.StoreIDHeader: storeA}
	hostA := map[string]string{"Host": domainA}

	// Enable COD payment method on Store A.
	pmRec := ownerA.do(http.MethodPost, "/api/v1/payment-methods", map[string]any{
		"provider": "cod", "method_type": "cod", "display_name": "Cash on Delivery", "enabled": true,
	}, true, hdrA)
	if pmRec.Code != http.StatusCreated {
		t.Fatalf("enable COD failed: %d %s", pmRec.Code, pmRec.Body.String())
	}

	// Create categories and products (including one with weight and one missing weight).
	catRec := ownerA.do(http.MethodPost, "/api/v1/categories", map[string]any{"name": "Food", "slug": "food", "is_active": true}, true, hdrA)
	if catRec.Code != http.StatusCreated {
		t.Fatalf("create category failed: %d %s", catRec.Code, catRec.Body.String())
	}
	var catOut struct {
		Category catalog.Category `json:"category"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &catOut)

	prod1Rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Espresso Machine", "slug": "espresso-machine", "status": "active", "product_type": "simple",
		"sku": "ESP-1", "price": "100.00", "weight_grams": 1500, "initial_stock": 20,
	}, true, hdrA)
	if prod1Rec.Code != http.StatusCreated {
		t.Fatalf("create prod1 failed: %d %s", prod1Rec.Code, prod1Rec.Body.String())
	}
	var p1Out struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(prod1Rec.Body.Bytes(), &p1Out)
	if p1Out.Product.WeightGrams == nil || *p1Out.Product.WeightGrams != 1500 {
		t.Fatalf("expected weight_grams=1500, got %+v", p1Out.Product.WeightGrams)
	}

	prod2Rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Coffee Beans", "slug": "coffee-beans", "status": "active", "product_type": "simple",
		"sku": "BEAN-1", "price": "20.00", "category_ids": []string{catOut.Category.ID}, "initial_stock": 20,
	}, true, hdrA)
	if prod2Rec.Code != http.StatusCreated {
		t.Fatalf("create prod2 failed: %d %s", prod2Rec.Code, prod2Rec.Body.String())
	}
	var p2Out struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(prod2Rec.Body.Bytes(), &p2Out)

	// 1. Shipping zones + overlap rejection + all 4 method types + missing weight policy.
	zUSRec := ownerA.do(http.MethodPost, "/api/v1/shipping/zones", map[string]any{
		"name": "US Domestic", "countries": []string{"US"}, "priority": 10,
	}, true, hdrA)
	if zUSRec.Code != http.StatusCreated {
		t.Fatalf("create US zone failed: %d %s", zUSRec.Code, zUSRec.Body.String())
	}
	var zUSOut struct {
		Zone pricing.ShippingZone `json:"zone"`
	}
	_ = json.Unmarshal(zUSRec.Body.Bytes(), &zUSOut)

	// Overlapping enabled zone for US must return 409 Conflict.
	zOverlap := ownerA.do(http.MethodPost, "/api/v1/shipping/zones", map[string]any{
		"name": "US Duplicate", "countries": []string{"US"},
	}, true, hdrA)
	if zOverlap.Code != http.StatusConflict {
		t.Fatalf("overlapping zone returned %d, want 409: %s", zOverlap.Code, zOverlap.Body.String())
	}

	// Add Flat Rate ($10), Weight-Based ($5 base for 1000g + $2/kg), Min-Order Free ($8 below $150), Free ($0).
	createMethod := func(payload map[string]any) pricing.ShippingMethod {
		r := ownerA.do(http.MethodPost, "/api/v1/shipping/methods", payload, true, hdrA)
		if r.Code != http.StatusCreated {
			t.Fatalf("create shipping method failed: %d %s", r.Code, r.Body.String())
		}
		var out struct {
			Method pricing.ShippingMethod `json:"method"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		return out.Method
	}
	mFlat := createMethod(map[string]any{"zone_id": zUSOut.Zone.ID, "name": "Standard", "method_type": "flat_rate", "price": "10.00", "sort_order": 1})
	mWeight := createMethod(map[string]any{
		"zone_id": zUSOut.Zone.ID, "name": "Courier Weight", "method_type": "weight_based", "price": "5.00",
		"conditions": map[string]any{"base_weight_grams": 1000, "per_kg_price": "2.00"}, "sort_order": 2,
	})
	_ = createMethod(map[string]any{
		"zone_id": zUSOut.Zone.ID, "name": "Free over 150", "method_type": "min_order_free", "price": "8.00",
		"conditions": map[string]any{"min_order_amount": "150.00"}, "sort_order": 3,
	})
	_ = createMethod(map[string]any{"zone_id": zUSOut.Zone.ID, "name": "Pickup", "method_type": "free", "price": "0.00", "sort_order": 4})

	// 2. Tax rules: US general 10% (applies to shipping) + Food category 5%.
	trUS := ownerA.do(http.MethodPost, "/api/v1/tax/rules", map[string]any{
		"name": "US Standard Tax", "rate_percent": "10.0", "country_code": "US", "applies_to": "all", "apply_to_shipping": true,
	}, true, hdrA)
	if trUS.Code != http.StatusCreated {
		t.Fatalf("create US tax rule failed: %d %s", trUS.Code, trUS.Body.String())
	}
	var trUSOut struct {
		TaxRule pricing.TaxRule `json:"tax_rule"`
	}
	_ = json.Unmarshal(trUSRecBytes(trUS), &trUSOut)

	trFood := ownerA.do(http.MethodPost, "/api/v1/tax/rules", map[string]any{
		"name": "Food Reduced", "rate_percent": "5", "country_code": "US", "applies_to": "categories", "category_ids": []string{catOut.Category.ID},
	}, true, hdrA)
	if trFood.Code != http.StatusCreated {
		t.Fatalf("create Food tax rule failed: %d %s", trFood.Code, trFood.Body.String())
	}

	// 3. Discounts: SAVE20 (20%, max 15.00, excludes prod2), plus EXPIRED10, plus AUTOMATIC ($2.00 fixed, non-stackable).
	dSave := ownerA.do(http.MethodPost, "/api/v1/discounts", map[string]any{
		"code": "save20", "description": "20% off machines", "discount_type": "percentage", "value": "20",
		"max_discount_amount": "15.00", "excluded_product_ids": []string{p2Out.Product.ID},
	}, true, hdrA)
	if dSave.Code != http.StatusCreated {
		t.Fatalf("create SAVE20 failed: %d %s", dSave.Code, dSave.Body.String())
	}
	var dSaveOut struct {
		Discount pricing.Discount `json:"discount"`
	}
	_ = json.Unmarshal(dSave.Body.Bytes(), &dSaveOut)
	if dSaveOut.Discount.Code == nil || *dSaveOut.Discount.Code != "SAVE20" {
		t.Fatalf("expected normalized uppercase code SAVE20, got %+v", dSaveOut.Discount.Code)
	}

	pastEnd := time.Now().UTC().Add(-2 * time.Hour)
	pastStart := pastEnd.Add(-48 * time.Hour)
	_ = ownerA.do(http.MethodPost, "/api/v1/discounts", map[string]any{
		"code": "EXPIRED10", "discount_type": "percentage", "value": "10", "starts_at": pastStart, "expires_at": pastEnd,
	}, true, hdrA)

	// 4. Guest cart flow: add Espresso Machine ($100, 1500g) + Coffee Beans ($20, no weight).
	guest := newAPIClient(t, env.srv)
	for _, item := range []map[string]any{
		{"product_id": p1Out.Product.ID, "quantity": 1},
		{"product_id": p2Out.Product.ID, "quantity": 1},
	} {
		r := guest.do(http.MethodPost, "/api/v1/public/cart/items", item, false, hostA)
		if r.Code != http.StatusOK {
			t.Fatalf("add cart item failed: %d %s", r.Code, r.Body.String())
		}
	}

	// Applying EXPIRED10 must fail cleanly with 422 and NOT persist.
	rExp := guest.do(http.MethodPost, "/api/v1/public/cart/discounts", map[string]any{"code": "EXPIRED10"}, false, hostA)
	if rExp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for expired discount, got %d %s", rExp.Code, rExp.Body.String())
	}

	// Applying SAVE20 recalculates cart ($120 - $15 = $105) without consuming usage_count.
	rApp := guest.do(http.MethodPost, "/api/v1/public/cart/discounts", map[string]any{"code": "SAVE20"}, false, hostA)
	if rApp.Code != http.StatusOK {
		t.Fatalf("apply SAVE20 failed: %d %s", rApp.Code, rApp.Body.String())
	}
	var cartResp struct {
		Cart cart.Cart `json:"cart"`
	}
	_ = json.Unmarshal(rApp.Body.Bytes(), &cartResp)
	if cartResp.Cart.DiscountTotal != "15.00" || cartResp.Cart.GrandTotal != "105.00" {
		t.Fatalf("unexpected cart after SAVE20: %+v", cartResp.Cart)
	}

	// Verify usage_count is still 0!
	var discUsageBefore int
	_ = env.ownerDB.Pool().QueryRow(context.Background(), `SELECT usage_count FROM public.discounts WHERE id = $1::uuid`, dSaveOut.Discount.ID).Scan(&discUsageBefore)
	if discUsageBefore != 0 {
		t.Fatalf("applying coupon to cart must NOT reserve usage_count, got %d", discUsageBefore)
	}

	// Test missing_weight_policy = 'reject' with weight_based shipping.
	setPol := ownerA.do(http.MethodPatch, "/api/v1/shipping/settings", map[string]any{"missing_weight_policy": "reject"}, true, hdrA)
	if setPol.Code != http.StatusOK {
		t.Fatalf("set reject weight policy failed: %d %s", setPol.Code, setPol.Body.String())
	}
	estReject := guest.do(http.MethodPost, "/api/v1/public/cart/shipping-estimate", map[string]any{
		"country_code": "US", "shipping_method_id": mWeight.ID,
	}, false, hostA)
	if estReject.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 missing_product_weight when reject policy active, got %d %s", estReject.Code, estReject.Body.String())
	}

	// Switch to 'default' (500g) => total weight = 1500g + 500g = 2000g -> weight shipping = $5 + $2 = $7.00!
	_ = ownerA.do(http.MethodPatch, "/api/v1/shipping/settings", map[string]any{"missing_weight_policy": "default", "default_weight_grams": 500}, true, hdrA)
	pubMethods := guest.do(http.MethodGet, "/api/v1/public/shipping-methods?country_code=US", nil, false, hostA)
	if pubMethods.Code != http.StatusOK {
		t.Fatalf("GET public shipping-methods failed: %d %s", pubMethods.Code, pubMethods.Body.String())
	}
	var pmList struct {
		Methods []pricing.PublicShippingMethod `json:"shipping_methods"`
	}
	_ = json.Unmarshal(pubMethods.Body.Bytes(), &pmList)
	var foundWeight string
	for _, m := range pmList.Methods {
		if m.ID == mWeight.ID {
			foundWeight = m.EstimatedCost
		}
	}
	if foundWeight != "7.00" {
		t.Fatalf("expected cart-aware Courier Weight estimated_cost=7.00, got %q", foundWeight)
	}

	// Unavailable country estimate rejected.
	estCA := guest.do(http.MethodPost, "/api/v1/public/cart/shipping-estimate", map[string]any{"country_code": "CA"}, false, hostA)
	if estCA.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for unserved country CA, got %d %s", estCA.Code, estCA.Body.String())
	}

	// Estimate with Flat Rate ($10.00):
	// ProdA net = 85.00 @ 10% = 8.50; ProdB net = 20.00 @ 5% = 1.00; Shipping = 10.00 @ 10% = 1.00 => Tax = 10.50; GrandTotal = 105 + 10 + 10.50 = 125.50!
	estOK := guest.do(http.MethodPost, "/api/v1/public/cart/shipping-estimate", map[string]any{
		"country_code": "US", "shipping_method_id": mFlat.ID,
	}, false, hostA)
	if estOK.Code != http.StatusOK {
		t.Fatalf("shipping estimate failed: %d %s", estOK.Code, estOK.Body.String())
	}
	_ = json.Unmarshal(estOK.Body.Bytes(), &cartResp)
	if cartResp.Cart.ShippingTotal != "10.00" || cartResp.Cart.TaxTotal != "10.50" || cartResp.Cart.GrandTotal != "125.50" {
		t.Fatalf("unexpected cart estimate breakdown: %+v", cartResp.Cart)
	}

	// Remove & re-apply discount works.
	if rem := guest.do(http.MethodDelete, "/api/v1/public/cart/discounts", nil, false, hostA); rem.Code != http.StatusOK {
		t.Fatalf("remove cart discount failed: %d %s", rem.Code, rem.Body.String())
	}
	if reApp := guest.do(http.MethodPost, "/api/v1/public/cart/discounts", map[string]any{"code": "SAVE20"}, false, hostA); reApp.Code != http.StatusOK {
		t.Fatalf("reapply cart discount failed: %d %s", reApp.Code, reApp.Body.String())
	}

	// 5. Place Order via COD (shipping destination CA must fail; US must succeed and consume coupon!).
	badOrder := guest.do(http.MethodPost, "/api/v1/public/orders", map[string]any{
		"customer_name": "Jane Doe", "customer_email": "jane@pricing.test", "customer_phone": "+1-555-0101", "payment_method": "cod",
		"shipping_address": map[string]any{"full_name": "Jane Doe", "line1": "1 Main", "city": "Toronto", "country_code": "CA"},
	}, false, hostA)
	if badOrder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for unserved shipping address CA, got %d %s", badOrder.Code, badOrder.Body.String())
	}

	goodOrder := guest.do(http.MethodPost, "/api/v1/public/orders", map[string]any{
		"customer_name": "Jane Doe", "customer_email": "jane@pricing.test", "customer_phone": "+1-555-0101", "payment_method": "cod",
		"shipping_address": map[string]any{"full_name": "Jane Doe", "line1": "100 Main St", "city": "Austin", "state_region": "TX", "postal_code": "78701", "country_code": "US"},
	}, false, hostA)
	if goodOrder.Code != http.StatusCreated {
		t.Fatalf("order placement failed: %d %s", goodOrder.Code, goodOrder.Body.String())
	}
	var ordOut struct {
		Order orders.PublicOrder `json:"order"`
	}
	_ = json.Unmarshal(goodOrder.Body.Bytes(), &ordOut)
	if ordOut.Order.Subtotal != "120.00" || ordOut.Order.DiscountTotal != "15.00" || ordOut.Order.ShippingTotal != "10.00" || ordOut.Order.TaxTotal != "10.50" || ordOut.Order.GrandTotal != "125.50" {
		t.Fatalf("unexpected order totals: %+v", ordOut.Order)
	}
	if len(ordOut.Order.AppliedDiscounts) != 1 || len(ordOut.Order.AppliedTaxes) != 2 {
		t.Fatalf("expected 1 discount snapshot & 2 tax snapshots, got disc=%d tax=%d", len(ordOut.Order.AppliedDiscounts), len(ordOut.Order.AppliedTaxes))
	}

	// Verify COD payment record created with GrandTotal 125.50.
	var payAmount string
	_ = env.ownerDB.Pool().QueryRow(context.Background(), `SELECT amount::text FROM public.payments WHERE store_id = $1::uuid`, storeA).Scan(&payAmount)
	if payAmount != "125.50" {
		t.Fatalf("expected COD payment amount 125.50, got %q", payAmount)
	}

	// 6. Post-order tax rate modification must NEVER alter historical order snapshots!
	if updTax := ownerA.do(http.MethodPatch, "/api/v1/tax/rules/"+trUSOut.TaxRule.ID, map[string]any{"rate_percent": "25.00"}, true, hdrA); updTax.Code != http.StatusOK {
		t.Fatalf("update tax rule failed: %d %s", updTax.Code, updTax.Body.String())
	}
	listOrd := ownerA.do(http.MethodGet, "/api/v1/orders", nil, false, hdrA)
	var ordListOut struct {
		Orders []orders.Order `json:"orders"`
	}
	_ = json.Unmarshal(listOrd.Body.Bytes(), &ordListOut)
	if len(ordListOut.Orders) != 1 || ordListOut.Orders[0].TaxTotal != "10.50" || ordListOut.Orders[0].GrandTotal != "125.50" {
		t.Fatalf("historical order totals changed after tax edit: %+v", ordListOut.Orders)
	}
	ordDetail := ownerA.do(http.MethodGet, "/api/v1/orders/"+ordListOut.Orders[0].ID, nil, false, hdrA)
	var detOut struct {
		Order orders.Order `json:"order"`
	}
	_ = json.Unmarshal(ordDetail.Body.Bytes(), &detOut)
	var foundUSTaxRate, foundFoodTaxRate string
	for _, ts := range detOut.Order.AppliedTaxes {
		if ts.TaxRuleID == trUSOut.TaxRule.ID {
			foundUSTaxRate = ts.RatePercent
		} else {
			foundFoodTaxRate = ts.RatePercent
		}
	}
	if foundUSTaxRate != "10.0000" || foundFoodTaxRate != "5.0000" {
		t.Fatalf("historical order tax rate snapshots changed: %+v", detOut.Order.AppliedTaxes)
	}

	// 7. Cancelling order releases coupon redemption usage_count cleanly back to 0!
	_ = env.ownerDB.Pool().QueryRow(context.Background(), `SELECT usage_count FROM public.discounts WHERE id = $1::uuid`, dSaveOut.Discount.ID).Scan(&discUsageBefore)
	if discUsageBefore != 1 {
		t.Fatalf("expected usage_count=1 after order, got %d", discUsageBefore)
	}
	cancelRec := ownerA.do(http.MethodPost, "/api/v1/orders/"+detOut.Order.ID+"/cancel", map[string]any{"reason": "Customer requested"}, true, hdrA)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel order failed: %d %s", cancelRec.Code, cancelRec.Body.String())
	}
	var discUsageAfterCancel int
	_ = env.ownerDB.Pool().QueryRow(context.Background(), `SELECT usage_count FROM public.discounts WHERE id = $1::uuid`, dSaveOut.Discount.ID).Scan(&discUsageAfterCancel)
	if discUsageAfterCancel != 0 {
		t.Fatalf("expected usage_count=0 after order cancellation, got %d", discUsageAfterCancel)
	}

	// 8. Concurrent coupon usage limit race test (5 guests race for usage_limit=2).
	dRaceRec := ownerA.do(http.MethodPost, "/api/v1/discounts", map[string]any{
		"code": "LIMITED2", "discount_type": "fixed_amount", "value": "5.00", "usage_limit": 2,
	}, true, hdrA)
	if dRaceRec.Code != http.StatusCreated {
		t.Fatalf("create LIMITED2 failed: %d %s", dRaceRec.Code, dRaceRec.Body.String())
	}
	var dRaceOut struct {
		Discount pricing.Discount `json:"discount"`
	}
	_ = json.Unmarshal(dRaceRec.Body.Bytes(), &dRaceOut)

	const workers = 5
	carts := make([]*apiClient, workers)
	for i := 0; i < workers; i++ {
		cl := newAPIClient(t, env.srv)
		if r := cl.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": p1Out.Product.ID, "quantity": 1}, false, hostA); r.Code != http.StatusOK {
			t.Fatalf("worker %d add cart failed: %d", i, r.Code)
		}
		carts[i] = cl
	}

	var succeeded atomic.Int32
	var limitRejected atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			r := carts[idx].do(http.MethodPost, "/api/v1/public/orders", map[string]any{
				"customer_name": fmt.Sprintf("Buyer %d", idx), "customer_email": fmt.Sprintf("buyer%d@pricing.test", idx),
				"customer_phone": fmt.Sprintf("+1-555-01%02d", idx),
				"payment_method": "cod", "shipping_method_id": mFlat.ID, "discount_code": "LIMITED2",
				"shipping_address": map[string]any{"full_name": "Buyer", "line1": "10 Oak", "city": "NYC", "country_code": "US"},
			}, false, hostA)
			switch r.Code {
			case http.StatusCreated:
				succeeded.Add(1)
			case http.StatusConflict:
				limitRejected.Add(1)
			default:
				t.Errorf("unexpected race checkout status %d: %s", r.Code, r.Body.String())
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if succeeded.Load() != 2 || limitRejected.Load() != 3 {
		t.Fatalf("expected 2 succeeded and 3 usage-exceeded under concurrent race, got ok=%d conflict=%d", succeeded.Load(), limitRejected.Load())
	}
	var finalUsage int
	_ = env.ownerDB.Pool().QueryRow(context.Background(), `SELECT usage_count FROM public.discounts WHERE id = $1::uuid`, dRaceOut.Discount.ID).Scan(&finalUsage)
	if finalUsage != 2 {
		t.Fatalf("expected DB usage_count=2, got %d", finalUsage)
	}

	// 9. Cross-tenant isolation & RLS defense-in-depth checks.
	ownerB := newAPIClient(t, env.srv)
	uidB := ownerB.registerAndLogin("owner-b-"+suffix+"@pricing.test", "Owner B", "StrongPass!2026B")
	cleanupUsers = append(cleanupUsers, uidB)
	tenantB, storeB := ownerB.onboardTenant("Pricing Tenant B", "pricing-b-"+suffix, "Store B", "store-b", "USD")
	cleanupTenants = append(cleanupTenants, tenantB)
	hdrB := map[string]string{middleware.StoreIDHeader: storeB}

	if r := ownerB.do(http.MethodGet, "/api/v1/shipping/zones", nil, false, hdrA); r.Code != http.StatusForbidden {
		t.Fatalf("Tenant B accessing Tenant A zones returned %d, want 403", r.Code)
	}
	if r := ownerB.do(http.MethodDelete, "/api/v1/discounts/"+dSaveOut.Discount.ID, nil, true, hdrB); r.Code != http.StatusNotFound {
		t.Fatalf("Tenant B deleting Tenant A discount with Store B header returned %d, want 404", r.Code)
	}

	// Verify FORCE RLS blocks direct queries by arbah_app without tenant context & rollback clears GUC.
	ctx := context.Background()
	var cnt int
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.discounts`).Scan(&cnt); err != nil {
		t.Fatalf("unscoped discounts query error: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("expected 0 discounts visible without tenant context under FORCE RLS, got %d", cnt)
	}

	conn, err := env.runtimeDB.Pool().Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tx.Exec(ctx, `SELECT set_config('app.current_tenant_id', $1, true), set_config('app.current_store_id', $2, true)`, tenantA, storeA)
	_ = tx.Rollback(ctx)
	var leakedTenant string
	_ = conn.QueryRow(ctx, `SELECT COALESCE(current_setting('app.current_tenant_id', true), '')`).Scan(&leakedTenant)
	if leakedTenant != "" {
		t.Fatalf("expected rolled-back transaction not to leak app.current_tenant_id, got %q", leakedTenant)
	}

	// Check RLS forced on all 11 new pricing tables.
	var unforcedCount int
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public'
		  AND c.relname = ANY(ARRAY[
			'store_pricing_settings','shipping_zones','shipping_methods',
			'tax_rules','tax_rule_products','tax_rule_categories',
			'discounts','discount_eligible_products','discount_eligible_categories',
			'discount_excluded_products','discount_redemptions'
		  ])
		  AND (NOT c.relrowsecurity OR NOT c.relforcerowsecurity)`).Scan(&unforcedCount); err != nil {
		t.Fatal(err)
	}
	if unforcedCount != 0 {
		t.Fatalf("all 11 pricing tables must enable and FORCE RLS; found %d without", unforcedCount)
	}
}

func TestTaxInclusivePerCustomerAndAntiStackingIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var cleanupTenants, cleanupUsers []string
	registerPricingCleanup(t, env.ownerDB, &cleanupTenants, &cleanupUsers)

	owner := newAPIClient(t, env.srv)
	uid := owner.registerAndLogin("owner-ti-"+suffix+"@pricing.test", "Owner TI", "StrongPass!2026TI")
	cleanupUsers = append(cleanupUsers, uid)
	tenantID, storeID := owner.onboardTenant("TI Tenant", "ti-tenant-"+suffix, "TI Store", "ti-store", "EUR")
	cleanupTenants = append(cleanupTenants, tenantID)
	domain := "ti-" + suffix + ".pricing.test"
	owner.verifyDomain(storeID, domain, env.dns)
	hdr := map[string]string{middleware.StoreIDHeader: storeID}
	host := map[string]string{"Host": domain}

	// Configure tax-inclusive store & 20% VAT.
	if r := owner.do(http.MethodPatch, "/api/v1/tax/settings", map[string]any{"tax_inclusive": true}, true, hdr); r.Code != http.StatusOK {
		t.Fatalf("set tax_inclusive failed: %d %s", r.Code, r.Body.String())
	}
	if r := owner.do(http.MethodPost, "/api/v1/tax/rules", map[string]any{
		"name": "EU VAT 20", "rate_percent": "20", "country_code": "DE", "applies_to": "all",
	}, true, hdr); r.Code != http.StatusCreated {
		t.Fatalf("create VAT rule failed: %d %s", r.Code, r.Body.String())
	}
	zRec := owner.do(http.MethodPost, "/api/v1/shipping/zones", map[string]any{"name": "DE", "countries": []string{"DE"}}, true, hdr)
	var zOut struct {
		Zone pricing.ShippingZone `json:"zone"`
	}
	_ = json.Unmarshal(zRec.Body.Bytes(), &zOut)
	mRec := owner.do(http.MethodPost, "/api/v1/shipping/methods", map[string]any{
		"zone_id": zOut.Zone.ID, "name": "DHL", "method_type": "flat_rate", "price": "12.00",
	}, true, hdr)
	var mOut struct {
		Method pricing.ShippingMethod `json:"method"`
	}
	_ = json.Unmarshal(mRec.Body.Bytes(), &mOut)

	pRec := owner.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Lamp", "slug": "lamp", "status": "active", "product_type": "simple",
		"sku": "LAMP-1", "price": "120.00", "initial_stock": 10,
	}, true, hdr)
	var pOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(pRec.Body.Bytes(), &pOut)

	// Automatic fixed discount €5 (non-stackable) + ONCE10 fixed €10 (non-stackable, per_customer_limit=1) + FREEDEL free shipping (stackable).
	_ = owner.do(http.MethodPost, "/api/v1/discounts", map[string]any{
		"is_automatic": true, "description": "Auto €5 off", "discount_type": "fixed_amount", "value": "5.00", "stackable": false,
	}, true, hdr)
	_ = owner.do(http.MethodPost, "/api/v1/discounts", map[string]any{
		"code": "ONCE10", "discount_type": "fixed_amount", "value": "10.00", "per_customer_limit": 1, "stackable": false,
	}, true, hdr)
	_ = owner.do(http.MethodPost, "/api/v1/discounts", map[string]any{
		"code": "FREEDEL", "discount_type": "free_shipping", "value": "0.00", "stackable": true,
	}, true, hdr)

	// First order using ONCE10: non-stackable ONCE10 (€10) blocks Auto (€5).
	// Net merchandise = 120 - 10 = 110.00, VAT inclusive 20% = round(110 * 20 / 120) = 18.33, plus DHL €12 => 122.00.
	g1 := newAPIClient(t, env.srv)
	_ = g1.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": pOut.Product.ID, "quantity": 1}, false, host)
	o1 := g1.do(http.MethodPost, "/api/v1/public/orders", map[string]any{
		"customer_name": "Hans", "customer_email": "hans@pricing.test", "customer_phone": "+49-30-123456",
		"shipping_method_id": mOut.Method.ID, "discount_code": "ONCE10",
		"shipping_address": map[string]any{"full_name": "Hans", "line1": "1 Berlin Str", "city": "Berlin", "country_code": "DE"},
	}, false, host)
	if o1.Code != http.StatusCreated {
		t.Fatalf("first order failed: %d %s", o1.Code, o1.Body.String())
	}
	var ord1 struct {
		Order orders.PublicOrder `json:"order"`
	}
	_ = json.Unmarshal(o1.Body.Bytes(), &ord1)
	if !ord1.Order.TaxInclusive || ord1.Order.DiscountTotal != "10.00" || ord1.Order.TaxTotal != "18.33" || ord1.Order.GrandTotal != "122.00" {
		t.Fatalf("unexpected tax-inclusive order breakdown: %+v", ord1.Order)
	}

	// Same customer retrying ONCE10 must be rejected with 409 per-customer usage limit exceeded.
	g2 := newAPIClient(t, env.srv)
	_ = g2.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": pOut.Product.ID, "quantity": 1}, false, host)
	o2 := g2.do(http.MethodPost, "/api/v1/public/orders", map[string]any{
		"customer_name": "Hans", "customer_email": "hans@pricing.test", "customer_phone": "+49-30-123456",
		"shipping_method_id": mOut.Method.ID, "discount_code": "ONCE10",
		"shipping_address": map[string]any{"full_name": "Hans", "line1": "1 Berlin Str", "city": "Berlin", "country_code": "DE"},
	}, false, host)
	if o2.Code != http.StatusConflict {
		t.Fatalf("expected 409 for per_customer_limit exceeded, got %d %s", o2.Code, o2.Body.String())
	}

	// AUD-017: Symmetric anti-stacking — stackable FREEDEL code must NOT stack with non-stackable Auto (€5).
	// FREEDEL zeroes €12 shipping and grand_total stays €120.00 (Auto is not stacked).
	o3 := g2.do(http.MethodPost, "/api/v1/public/orders", map[string]any{
		"customer_name": "Hans", "customer_email": "hans@pricing.test", "customer_phone": "+49-30-123456",
		"shipping_method_id": mOut.Method.ID, "discount_code": "FREEDEL",
		"shipping_address": map[string]any{"full_name": "Hans", "line1": "1 Berlin Str", "city": "Berlin", "country_code": "DE"},
	}, false, host)
	if o3.Code != http.StatusCreated {
		t.Fatalf("FREEDEL order failed: %d %s", o3.Code, o3.Body.String())
	}
	var ord3 struct {
		Order orders.PublicOrder `json:"order"`
	}
	_ = json.Unmarshal(o3.Body.Bytes(), &ord3)
	if ord3.Order.ShippingTotal != "0.00" || ord3.Order.DiscountTotal != "12.00" || ord3.Order.GrandTotal != "120.00" {
		t.Fatalf("expected shipping=0.00, discount=12.00, grand_total=120.00 (symmetric anti-stacking), got %+v", ord3.Order)
	}
}

func trUSRecBytes(rec *httptest.ResponseRecorder) []byte {
	return rec.Body.Bytes()
}

var _ = pgx.ErrNoRows
