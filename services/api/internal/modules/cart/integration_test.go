//go:build integration

package cart_test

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
	cartRepo  *cart.PostgresRepository
	cartSvc   *cart.Service
}

func openIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run cart integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run cart integration tests")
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
		CartTTL:          24 * time.Hour,
		TokenRotateAfter: 12 * time.Hour,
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
	)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}

	return &integrationEnv{
		ownerDB:   ownerDB,
		runtimeDB: runtimeDB,
		srv:       srv,
		dns:       dnsResolver,
		cartRepo:  cartRepo,
		cartSvc:   cartSvc,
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
	req.RemoteAddr = "127.0.0.1:41000"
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

func (c *apiClient) createStore(tenantID, name, slug, currency string) string {
	rec := c.do(http.MethodPost, "/api/v1/tenants/"+tenantID+"/stores", map[string]any{
		"name": name, "slug": slug, "currency_code": currency, "time_zone": "UTC",
	}, true, nil)
	if rec.Code != http.StatusCreated {
		c.t.Fatalf("create store failed: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Store.ID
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

func TestCartLifecyclePricingInventoryAndPriceChangesIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	owner := newAPIClient(t, env.srv)
	userEmail := fmt.Sprintf("cart-owner-%s@example.com", suffix)
	userID := owner.registerAndLogin(userEmail, "Cart Owner", "StrongPass#1234")
	tenantID, storeID := owner.onboardTenant("Cart Store Co", "cart-co-"+suffix, "Cart Main", "cart-main", "USD")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tenantID)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE id = $1::uuid`, userID)
	})

	domain := fmt.Sprintf("shop-cart-%s.example", suffix)
	owner.registerAndVerifyDomain(storeID, domain, env.dns)
	hdr := map[string]string{middleware.StoreIDHeader: storeID}

	// Create simple active product ($15.50, stock 4), untracked active product ($9.00, track_inventory=false),
	// draft product, archived product, and variable product with active & archived variants.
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
		"name": "Cotton Tee", "slug": "cotton-tee", "status": "active",
		"product_type": "simple", "sku": "TEE-01", "price": "15.50", "initial_stock": 4,
	})
	untrackedID := createProduct(map[string]any{
		"name": "Digital Gift Guide", "slug": "gift-guide", "status": "active",
		"product_type": "simple", "sku": "DIG-01", "price": "9.00", "initial_stock": 0, "track_inventory": false,
	})
	draftID := createProduct(map[string]any{
		"name": "Draft Hat", "slug": "draft-hat", "status": "draft",
		"product_type": "simple", "sku": "DRF-01", "price": "20.00", "initial_stock": 10,
	})
	archID := createProduct(map[string]any{
		"name": "Archived Mug", "slug": "archived-mug", "status": "active",
		"product_type": "simple", "sku": "ARC-01", "price": "12.00", "initial_stock": 10,
	})
	if rec := owner.do(http.MethodDelete, "/api/v1/products/"+archID, nil, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("archive product failed: %d %s", rec.Code, rec.Body.String())
	}

	varProdID := createProduct(map[string]any{
		"name": "Running Shoe", "slug": "running-shoe", "status": "active", "product_type": "variable",
	})
	createVariant := func(payload map[string]any) string {
		rec := owner.do(http.MethodPost, "/api/v1/products/"+varProdID+"/variants", payload, true, hdr)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create variant failed: %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Variant catalog.ProductVariant `json:"variant"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Variant.ID
	}
	activeVarID := createVariant(map[string]any{
		"sku": "SHOE-42-BLK", "price": "89.99", "options": map[string]string{"Size": "42", "Color": "Black"}, "initial_stock": 3,
	})
	archivedVarID := createVariant(map[string]any{
		"sku": "SHOE-39-OLD", "price": "49.99", "status": "archived", "options": map[string]string{"Size": "39", "Color": "Gray"}, "initial_stock": 5,
	})

	// 1. Guest cart creation via GET /api/v1/public/cart + persistence across requests.
	guest := newAPIClient(t, env.srv)
	hostHdr := map[string]string{"Host": domain}
	getRec := guest.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET public cart failed: %d %s", getRec.Code, getRec.Body.String())
	}
	cartCookie, ok := guest.cookies["arbah_cart"]
	if !ok || !cartCookie.HttpOnly || cartCookie.SameSite != http.SameSiteLaxMode || cartCookie.Value == "" {
		t.Fatalf("expected secure HttpOnly SameSite=Lax arbah_cart cookie, got %+v", cartCookie)
	}
	rawInitialToken := cartCookie.Value
	if strings.Contains(getRec.Body.String(), rawInitialToken) || strings.Contains(getRec.Body.String(), tenantID) {
		t.Fatal("cart response leaked raw token or tenant_id")
	}

	var cartOut struct {
		Cart cart.Cart `json:"cart"`
	}
	_ = json.Unmarshal(getRec.Body.Bytes(), &cartOut)
	firstCartID := cartOut.Cart.ID
	if cartOut.Cart.Subtotal != "0.00" || cartOut.Cart.CurrencyCode != "USD" || cartOut.Cart.ItemCount != 0 {
		t.Fatalf("unexpected initial empty cart: %+v", cartOut.Cart)
	}

	// Verify only hashed token exists in DB (never raw token).
	sum := sha256.Sum256([]byte(rawInitialToken))
	expectedHash := hex.EncodeToString(sum[:])
	var storedHash string
	if err := env.ownerDB.Pool().QueryRow(context.Background(), `SELECT token_hash FROM public.carts WHERE id = $1::uuid`, firstCartID).Scan(&storedHash); err != nil {
		t.Fatalf("query stored cart token_hash failed: %v", err)
	}
	if storedHash != expectedHash || storedHash == rawInitialToken {
		t.Fatalf("stored token_hash mismatch: got=%q want=%q", storedHash, expectedHash)
	}

	// 2. Cart persists on repeat GET without issuing a new cart ID.
	getAgain := guest.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr)
	_ = json.Unmarshal(getAgain.Body.Bytes(), &cartOut)
	if cartOut.Cart.ID != firstCartID {
		t.Fatalf("cart did not persist across requests: %q vs %q", cartOut.Cart.ID, firstCartID)
	}

	// 3. Add simple product twice (merges to qty 3) + add variable product variant (qty 2) + untracked item (qty 5).
	addSimple1 := guest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": simpleID, "quantity": 2}, false, hostHdr)
	if addSimple1.Code != http.StatusOK {
		t.Fatalf("add simple failed: %d %s", addSimple1.Code, addSimple1.Body.String())
	}
	addSimple2 := guest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": simpleID, "quantity": 1}, false, hostHdr)
	if addSimple2.Code != http.StatusOK {
		t.Fatalf("merge simple failed: %d %s", addSimple2.Code, addSimple2.Body.String())
	}
	addVar := guest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": varProdID, "variant_id": activeVarID, "quantity": 2}, false, hostHdr)
	if addVar.Code != http.StatusOK {
		t.Fatalf("add variant failed: %d %s", addVar.Code, addVar.Body.String())
	}
	addUntracked := guest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": untrackedID, "quantity": 5}, false, hostHdr)
	if addUntracked.Code != http.StatusOK {
		t.Fatalf("add untracked item failed: %d %s", addUntracked.Code, addUntracked.Body.String())
	}
	_ = json.Unmarshal(addUntracked.Body.Bytes(), &cartOut)
	// 3*15.50 (46.50) + 2*89.99 (179.98) + 5*9.00 (45.00) = 271.48, item_count = 10, lines = 3
	if len(cartOut.Cart.Items) != 3 || cartOut.Cart.ItemCount != 10 || cartOut.Cart.Subtotal != "271.48" {
		t.Fatalf("unexpected multi-item cart state: %+v", cartOut.Cart)
	}
	simpleLineID := cartOut.Cart.Items[0].ID
	varLine := cartOut.Cart.Items[1]
	if varLine.VariantID == nil || *varLine.VariantID != activeVarID || varLine.VariantOptions["Size"] != "42" || varLine.SKU != "SHOE-42-BLK" {
		t.Fatalf("expected variant details in cart item, got %+v", varLine)
	}

	// Verify inventory was NOT reserved or decremented when adding to cart!
	var stockQty, reservedQty int
	if err := env.ownerDB.Pool().QueryRow(context.Background(), `
		SELECT stock_quantity, reserved_quantity FROM public.inventory_items
		WHERE product_id = $1::uuid AND variant_id IS NULL`, simpleID).Scan(&stockQty, &reservedQty); err != nil {
		t.Fatalf("query inventory failed: %v", err)
	}
	if stockQty != 4 || reservedQty != 0 {
		t.Fatalf("cart must NOT decrement or reserve inventory: got stock=%d reserved=%d", stockQty, reservedQty)
	}

	// 4. Reject unavailable products/variants and stock overflows.
	for _, tc := range []struct {
		name    string
		payload map[string]any
		want    int
	}{
		{"draft product", map[string]any{"product_id": draftID, "quantity": 1}, http.StatusNotFound},
		{"archived product", map[string]any{"product_id": archID, "quantity": 1}, http.StatusNotFound},
		{"archived variant", map[string]any{"product_id": varProdID, "variant_id": archivedVarID, "quantity": 1}, http.StatusNotFound},
		{"simple product with variant_id", map[string]any{"product_id": simpleID, "variant_id": activeVarID, "quantity": 1}, http.StatusBadRequest},
		{"variable product without variant_id", map[string]any{"product_id": varProdID, "quantity": 1}, http.StatusBadRequest},
		{"cumulative exceeds stock", map[string]any{"product_id": simpleID, "quantity": 2}, http.StatusConflict},
		{"variant exceeds stock", map[string]any{"product_id": varProdID, "variant_id": activeVarID, "quantity": 2}, http.StatusConflict},
	} {
		rec := guest.do(http.MethodPost, "/api/v1/public/cart/items", tc.payload, false, hostHdr)
		if rec.Code != tc.want {
			t.Fatalf("%s: got status %d, want %d (body=%s)", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}

	// 5. Update quantity (PATCH) & reject stock overflow on PATCH.
	patchTooHigh := guest.do(http.MethodPatch, "/api/v1/public/cart/items/"+simpleLineID, map[string]any{"quantity": 5}, false, hostHdr)
	if patchTooHigh.Code != http.StatusConflict {
		t.Fatalf("PATCH exceeding stock returned %d, want 409", patchTooHigh.Code)
	}
	patchValid := guest.do(http.MethodPatch, "/api/v1/public/cart/items/"+simpleLineID, map[string]any{"quantity": 4}, false, hostHdr)
	if patchValid.Code != http.StatusOK {
		t.Fatalf("PATCH valid quantity failed: %d %s", patchValid.Code, patchValid.Body.String())
	}

	// 6. Merchant changes simple product price -> GET recalculates subtotal and flags price_changed.
	if rec := owner.do(http.MethodPatch, "/api/v1/products/"+simpleID, map[string]any{"price": "19.00"}, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("merchant update price failed: %d %s", rec.Code, rec.Body.String())
	}
	afterPriceChange := guest.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr)
	_ = json.Unmarshal(afterPriceChange.Body.Bytes(), &cartOut)
	if !cartOut.Cart.Items[0].PriceChanged || cartOut.Cart.Items[0].AddedUnitPrice != "15.50" || cartOut.Cart.Items[0].UnitPrice != "19.00" || cartOut.Cart.Items[0].LineSubtotal != "76.00" {
		t.Fatalf("expected price_changed=true with updated pricing, got %+v", cartOut.Cart.Items[0])
	}
	// 76.00 + 179.98 + 45.00 = 300.98
	if cartOut.Cart.Subtotal != "300.98" {
		t.Fatalf("recalculated cart subtotal = %q, want 300.98", cartOut.Cart.Subtotal)
	}

	// 6b. Merchant archives untracked item -> GET surfaces unavailable_reason=product_unavailable cleanly.
	if rec := owner.do(http.MethodDelete, "/api/v1/products/"+untrackedID, nil, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("archive untracked product failed: %d %s", rec.Code, rec.Body.String())
	}
	afterArchive := guest.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr)
	_ = json.Unmarshal(afterArchive.Body.Bytes(), &cartOut)
	if cartOut.Cart.Items[2].Available || cartOut.Cart.Items[2].UnavailableReason == nil || *cartOut.Cart.Items[2].UnavailableReason != "product_unavailable" {
		t.Fatalf("expected archived item flagged product_unavailable, got %+v", cartOut.Cart.Items[2])
	}

	// 7. Remove item (DELETE /items/:id).
	delRec := guest.do(http.MethodDelete, "/api/v1/public/cart/items/"+cartOut.Cart.Items[2].ID, nil, false, hostHdr)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE cart item failed: %d %s", delRec.Code, delRec.Body.String())
	}
	_ = json.Unmarshal(delRec.Body.Bytes(), &cartOut)
	if len(cartOut.Cart.Items) != 2 || cartOut.Cart.Subtotal != "255.98" {
		t.Fatalf("unexpected cart after item removal: %+v", cartOut.Cart)
	}

	// 8. Clear cart (DELETE /cart) deletes items AND rotates token so old raw token is invalidated.
	clearRec := guest.do(http.MethodDelete, "/api/v1/public/cart", nil, false, hostHdr)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("DELETE clear cart failed: %d %s", clearRec.Code, clearRec.Body.String())
	}
	_ = json.Unmarshal(clearRec.Body.Bytes(), &cartOut)
	if len(cartOut.Cart.Items) != 0 || cartOut.Cart.Subtotal != "0.00" || cartOut.Cart.ItemCount != 0 {
		t.Fatalf("expected empty cart after clear, got %+v", cartOut.Cart)
	}
	rotatedToken := guest.cookies["arbah_cart"].Value
	if rotatedToken == "" || rotatedToken == rawInitialToken {
		t.Fatal("expected clear cart to rotate arbah_cart cookie token")
	}

	// Old token must immediately fail.
	oldVisitor := newAPIClient(t, env.srv)
	oldVisitor.cookies["arbah_cart"] = &http.Cookie{Name: "arbah_cart", Value: rawInitialToken}
	if rec := oldVisitor.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr); rec.Code != http.StatusUnauthorized {
		t.Fatalf("stale token after rotation returned %d, want 401", rec.Code)
	}
}

func TestCartSecurityIsolationAndRLSEnforcementIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	ownerA := newAPIClient(t, env.srv)
	uidA := ownerA.registerAndLogin(fmt.Sprintf("iso-a-%s@example.com", suffix), "Owner A", "StrongPass#1234")
	tenantA, storeA1 := ownerA.onboardTenant("Iso Tenant A", "iso-ta-"+suffix, "Store A1", "store-a1", "USD")
	storeA2 := ownerA.createStore(tenantA, "Store A2", "store-a2", "EUR")

	ownerB := newAPIClient(t, env.srv)
	uidB := ownerB.registerAndLogin(fmt.Sprintf("iso-b-%s@example.com", suffix), "Owner B", "StrongPass#1234")
	tenantB, storeB1 := ownerB.onboardTenant("Iso Tenant B", "iso-tb-"+suffix, "Store B1", "store-b1", "USD")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE id IN ($1::uuid, $2::uuid)`, uidA, uidB)
	})

	domA1 := fmt.Sprintf("a1-%s.example", suffix)
	domA2 := fmt.Sprintf("a2-%s.example", suffix)
	domB1 := fmt.Sprintf("b1-%s.example", suffix)
	ownerA.registerAndVerifyDomain(storeA1, domA1, env.dns)
	ownerA.registerAndVerifyDomain(storeA2, domA2, env.dns)
	ownerB.registerAndVerifyDomain(storeB1, domB1, env.dns)

	createActive := func(c *apiClient, storeID, slug, sku, price string) string {
		rec := c.do(http.MethodPost, "/api/v1/products", map[string]any{
			"name": slug, "slug": slug, "status": "active",
			"product_type": "simple", "sku": sku, "price": price, "initial_stock": 10,
		}, true, map[string]string{middleware.StoreIDHeader: storeID})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create product failed: %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Product catalog.Product `json:"product"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Product.ID
	}

	prodA1 := createActive(ownerA, storeA1, "prod-a1", "SKU-A1", "10.00")
	prodA2 := createActive(ownerA, storeA2, "prod-a2", "SKU-A2", "20.00")
	prodB1 := createActive(ownerB, storeB1, "prod-b1", "SKU-B1", "30.00")

	// Visitor A creates cart on Store A1.
	visitorA := newAPIClient(t, env.srv)
	addRec := visitorA.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodA1, "quantity": 2}, false, map[string]string{"Host": domA1})
	if addRec.Code != http.StatusOK {
		t.Fatalf("visitor A add failed: %d %s", addRec.Code, addRec.Body.String())
	}
	var cartA struct {
		Cart cart.Cart `json:"cart"`
	}
	_ = json.Unmarshal(addRec.Body.Bytes(), &cartA)
	itemA := cartA.Cart.Items[0].ID

	// 1. Cross-store isolation (same tenant): A1 cookie rejected on A2; A2 product rejected on A1 cart.
	if rec := visitorA.do(http.MethodGet, "/api/v1/public/cart", nil, false, map[string]string{"Host": domA2}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cross-store cart GET returned %d, want 401", rec.Code)
	}
	// Restore A1 cookie (client deleted on 401) and verify A2 product cannot enter A1 cart.
	visitorA2 := newAPIClient(t, env.srv)
	_ = visitorA2.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodA1, "quantity": 1}, false, map[string]string{"Host": domA1})
	if rec := visitorA2.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodA2, "quantity": 1}, false, map[string]string{"Host": domA1}); rec.Code != http.StatusNotFound {
		t.Fatalf("adding store A2 product to store A1 cart returned %d, want 404", rec.Code)
	}

	// 2. Cross-tenant isolation: Tenant A cart cookie rejected on Tenant B, Tenant B product rejected on Store A1.
	if rec := visitorA2.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodB1, "quantity": 1}, false, map[string]string{"Host": domA1}); rec.Code != http.StatusNotFound {
		t.Fatalf("adding tenant B product to tenant A cart returned %d, want 404", rec.Code)
	}
	if rec := visitorA2.do(http.MethodGet, "/api/v1/public/cart", nil, false, map[string]string{"Host": domB1}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cross-tenant cart GET returned %d, want 401", rec.Code)
	}

	// 3. Another visitor on same Store A1 cannot read/modify/delete Visitor A's cart item UUID.
	visitorOther := newAPIClient(t, env.srv)
	_ = visitorOther.do(http.MethodGet, "/api/v1/public/cart", nil, false, map[string]string{"Host": domA1})
	if rec := visitorOther.do(http.MethodPatch, "/api/v1/public/cart/items/"+itemA, map[string]any{"quantity": 9}, false, map[string]string{"Host": domA1}); rec.Code != http.StatusNotFound {
		t.Fatalf("other visitor PATCH itemA returned %d, want 404", rec.Code)
	}
	if rec := visitorOther.do(http.MethodDelete, "/api/v1/public/cart/items/"+itemA, nil, false, map[string]string{"Host": domA1}); rec.Code != http.StatusNotFound {
		t.Fatalf("other visitor DELETE itemA returned %d, want 404", rec.Code)
	}

	// 4. Unknown/unverified host rejected.
	if rec := visitorOther.do(http.MethodGet, "/api/v1/public/cart", nil, false, map[string]string{"Host": "unverified.example"}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown domain returned %d, want 404", rec.Code)
	}

	// 5. Verify FORCE ROW LEVEL SECURITY and direct fail-closed queries without tenant context under runtimeDB.
	ctx := context.Background()
	for _, tbl := range []string{"carts", "cart_items"} {
		var rlsEnabled, forceRLS bool
		if err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT relrowsecurity, relforcerowsecurity
			FROM pg_class WHERE relname = $1`, tbl).Scan(&rlsEnabled, &forceRLS); err != nil {
			t.Fatalf("inspect pg_class for %s failed: %v", tbl, err)
		}
		if !rlsEnabled || !forceRLS {
			t.Fatalf("table %s missing RLS: enabled=%v force=%v", tbl, rlsEnabled, forceRLS)
		}
	}

	var count int
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.carts`).Scan(&count); err != nil {
		t.Fatalf("unscoped select carts failed unexpectedly: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 visible carts without tenant RLS context, got %d", count)
	}
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.cart_items`).Scan(&count); err != nil {
		t.Fatalf("unscoped select cart_items failed unexpectedly: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 visible cart_items without tenant RLS context, got %d", count)
	}

	// 6. Verify duplicate constraint rejects duplicate (cart_id, product_id) when bypassed SQL insert attempted
	// AND WithTenantTx rolls back failures cleanly.
	errRollback := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantA, StoreID: storeA1}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.cart_items (tenant_id, store_id, cart_id, product_id, variant_id, quantity, added_unit_price, added_currency_code)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, NULL, 1, 10.00, 'USD')`,
			tenantA, storeA1, cartA.Cart.ID, prodA1,
		); err != nil {
			return err
		}
		return errors.New("unreachable")
	})
	if errRollback == nil {
		t.Fatal("expected unique index violation on duplicate simple cart item insert")
	}

	sentinelErr := errors.New("forced rollback")
	_, rbRaw, _ := cart.GenerateCartToken()
	rbErr := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantA, StoreID: storeA1}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO public.carts (tenant_id, store_id, token_hash, status, currency_code, expires_at)
			VALUES ($1::uuid, $2::uuid, $3, 'active', 'USD', NOW() + INTERVAL '1 day')`,
			tenantA, storeA1, rbRaw,
		)
		if err != nil {
			return err
		}
		return sentinelErr
	})
	if !errors.Is(rbErr, sentinelErr) {
		t.Fatalf("expected sentinelErr rollback, got %v", rbErr)
	}
	var rbFound int
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.carts WHERE token_hash = $1`, rbRaw).Scan(&rbFound)
	if rbFound != 0 {
		t.Fatalf("expected rolled back cart not persisted, found %d", rbFound)
	}
}

func TestCartConcurrencyExpirationAndCleanupIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	owner := newAPIClient(t, env.srv)
	uid := owner.registerAndLogin(fmt.Sprintf("conc-%s@example.com", suffix), "Conc Owner", "StrongPass#1234")
	tenantID, storeID := owner.onboardTenant("Conc Tenant", "conc-t-"+suffix, "Conc Store", "conc-store", "USD")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tenantID)
		_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE id = $1::uuid`, uid)
	})

	domain := fmt.Sprintf("conc-%s.example", suffix)
	owner.registerAndVerifyDomain(storeID, domain, env.dns)

	rec := owner.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Limited Sneaker", "slug": "limited-sneaker", "status": "active",
		"product_type": "simple", "sku": "LIM-01", "price": "50.00", "initial_stock": 4,
	}, true, map[string]string{middleware.StoreIDHeader: storeID})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create product failed: %d %s", rec.Code, rec.Body.String())
	}
	var pOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pOut)
	prodID := pOut.Product.ID

	// Initialize cart first so all concurrent goroutines contend on the same cart & product stock=4.
	hostHdr := map[string]string{"Host": domain}
	initGuest := newAPIClient(t, env.srv)
	if r := initGuest.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr); r.Code != http.StatusOK {
		t.Fatalf("init cart failed: %d", r.Code)
	}
	sharedCookie := initGuest.cookies["arbah_cart"]

	var okCount, conflictCount, unexpectedCount atomic.Int32
	var wg sync.WaitGroup
	const workers = 6
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			payload, _ := json.Marshal(map[string]any{"product_id": prodID, "quantity": 1})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/public/cart/items", bytes.NewReader(payload))
			req.RemoteAddr = "127.0.0.1:41001"
			req.Host = domain
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(sharedCookie)
			rr := httptest.NewRecorder()
			env.srv.Handler().ServeHTTP(rr, req)
			switch rr.Code {
			case http.StatusOK:
				okCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				unexpectedCount.Add(1)
			}
		}()
	}
	wg.Wait()

	if unexpectedCount.Load() != 0 || okCount.Load() != 4 || conflictCount.Load() != 2 {
		t.Fatalf("concurrent adds = (ok=%d conflict=%d unexpected=%d), want (4, 2, 0)", okCount.Load(), conflictCount.Load(), unexpectedCount.Load())
	}

	verifyRec := initGuest.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr)
	var concCart struct {
		Cart cart.Cart `json:"cart"`
	}
	_ = json.Unmarshal(verifyRec.Body.Bytes(), &concCart)
	if len(concCart.Cart.Items) != 1 || concCart.Cart.Items[0].Quantity != 4 || concCart.Cart.Subtotal != "200.00" {
		t.Fatalf("unexpected concurrent cart result (duplicate lines or lost updates?): %+v", concCart.Cart)
	}

	// Create second active cart that must survive expired-cart cleanup.
	activeGuest := newAPIClient(t, env.srv)
	addActive := activeGuest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodID, "quantity": 1}, false, hostHdr)
	if addActive.Code != http.StatusOK {
		t.Fatalf("create second active cart failed: %d", addActive.Code)
	}
	var activeCart struct {
		Cart cart.Cart `json:"cart"`
	}
	_ = json.Unmarshal(addActive.Body.Bytes(), &activeCart)

	// Force first cart to expire in DB and confirm reads/writes fail with 410 and do NOT modify the expired cart.
	ctx := context.Background()
	if _, err := env.ownerDB.Pool().Exec(ctx, `
		UPDATE public.carts SET expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1::uuid`,
		concCart.Cart.ID,
	); err != nil {
		t.Fatalf("expire cart failed: %v", err)
	}

	// Use fresh client holding the expired cookie directly so we verify both 410 and Set-Cookie clearing.
	expClient := newAPIClient(t, env.srv)
	expClient.cookies["arbah_cart"] = sharedCookie
	if rec := expClient.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodID, "quantity": 1}, false, hostHdr); rec.Code != http.StatusGone {
		t.Fatalf("POST to expired cart returned %d, want 410", rec.Code)
	}
	expClient.cookies["arbah_cart"] = sharedCookie
	if rec := expClient.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr); rec.Code != http.StatusGone {
		t.Fatalf("GET expired cart returned %d, want 410", rec.Code)
	}
	if _, stillSet := expClient.cookies["arbah_cart"]; stillSet {
		t.Fatal("expected expired cookie to be cleared by server response")
	}

	// Cleanup expired carts globally using restricted runtime role function: deletes expired cart, keeps active cart,
	// and second run returns 0 cleanly.
	deleted1, err := env.cartSvc.CleanupExpiredCarts(ctx, 100)
	if err != nil {
		t.Fatalf("CleanupExpiredCarts() first pass failed: %v", err)
	}
	if deleted1 < 1 {
		t.Fatalf("expected >= 1 expired cart deleted, got %d", deleted1)
	}
	deleted2, err := env.cartSvc.CleanupExpiredCarts(ctx, 100)
	if err != nil {
		t.Fatalf("CleanupExpiredCarts() repeat pass failed: %v", err)
	}
	if deleted2 != 0 {
		t.Fatalf("expected idempotent repeat cleanup to delete 0 carts, got %d", deleted2)
	}

	var expiredRemaining, activeRemaining int
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.carts WHERE id = $1::uuid`, concCart.Cart.ID).Scan(&expiredRemaining)
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.carts WHERE id = $1::uuid`, activeCart.Cart.ID).Scan(&activeRemaining)
	if expiredRemaining != 0 || activeRemaining != 1 {
		t.Fatalf("cleanup verification failed: expiredRemaining=%d activeRemaining=%d", expiredRemaining, activeRemaining)
	}

	// Also verify store-scoped cleanup skips active carts and deletes only expired ones.
	storeDeleted, err := env.cartRepo.CleanupExpiredCartsForStore(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID}, 0)
	if err != nil || storeDeleted != 0 {
		t.Fatalf("CleanupExpiredCartsForStore() = (%d, %v), want (0, nil)", storeDeleted, err)
	}

	// Verify idle active cart past TokenRotateAfter rotates its cookie token cleanly on GET.
	beforeIdleToken := activeGuest.cookies["arbah_cart"].Value
	if _, err := env.ownerDB.Pool().Exec(ctx, `
		UPDATE public.carts SET updated_at = NOW() - INTERVAL '13 hours' WHERE id = $1::uuid`,
		activeCart.Cart.ID,
	); err != nil {
		t.Fatalf("backdate updated_at failed: %v", err)
	}
	if rec := activeGuest.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr); rec.Code != http.StatusOK {
		t.Fatalf("idle cart GET failed: %d %s", rec.Code, rec.Body.String())
	}
	afterIdleToken := activeGuest.cookies["arbah_cart"].Value
	if afterIdleToken == "" || afterIdleToken == beforeIdleToken {
		t.Fatal("expected idle cart GET past TokenRotateAfter to rotate guest cookie token")
	}
	staleIdleClient := newAPIClient(t, env.srv)
	staleIdleClient.cookies["arbah_cart"] = &http.Cookie{Name: "arbah_cart", Value: beforeIdleToken}
	if rec := staleIdleClient.do(http.MethodGet, "/api/v1/public/cart", nil, false, hostHdr); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old rotated idle token returned %d, want 401", rec.Code)
	}
}
