//go:build integration

package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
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
	ownerDB     *database.DB
	runtimeDB   *database.DB
	srv         *server.Server
	dns         *mockDNSResolver
	catalogRepo *catalog.PostgresRepository
}

func openIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run catalog integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run catalog integration tests")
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

	var rolSuper, rolBypassRLS bool
	if err := runtimeDB.Pool().QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&rolSuper, &rolBypassRLS); err != nil {
		t.Fatalf("check runtime role failed: %v", err)
	}
	if rolSuper || rolBypassRLS {
		t.Fatalf("integration tests must run under restricted runtime role (rolsuper=%v, rolbypassrls=%v)", rolSuper, rolBypassRLS)
	}

	dns := newMockDNSResolver()
	idRepo, _ := identity.NewPostgresRepository(runtimeDB)
	idSvc, _ := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL:            24 * time.Hour,
		SessionActivityWindow: 5 * time.Minute,
	})
	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "test-csrf-secret-at-least-32-chars-long", false, 24*time.Hour, []string{"http://localhost:5173"})
	authLimiter := middleware.NewRateLimiter(1000, 100)
	authHandler, _ := identity.NewHandler(idSvc, identity.HandlerConfig{SessionCookieName: "arbah_session", SessionTTL: 24 * time.Hour}, csrfMgr, authLimiter)

	tenantsRepo, _ := tenants.NewPostgresRepository(runtimeDB)
	tenantsSvc, _ := tenants.NewService(tenantsRepo)
	tenantsHandler, _ := tenants.NewHandler(tenantsSvc, idSvc, csrfMgr, "arbah_session")

	storesRepo, _ := stores.NewPostgresRepository(runtimeDB)
	storesSvc, _ := stores.NewService(storesRepo, dns, stores.ServiceConfig{VerificationTTL: 24 * time.Hour, CacheTTL: time.Minute})
	verifyLimiter := middleware.NewRateLimiter(1000, 100)
	storesHandler, _ := stores.NewHandler(storesSvc, idSvc, idSvc, csrfMgr, verifyLimiter, stores.HandlerConfig{SessionCookieName: "arbah_session"})

	catRepo, _ := catalog.NewPostgresRepository(runtimeDB)
	catSvc, _ := catalog.NewService(catRepo, storesSvc)
	catHandler, _ := catalog.NewHandler(catSvc, idSvc, idSvc, csrfMgr, catalog.HandlerConfig{SessionCookieName: "arbah_session"})

	invRepo, _ := inventory.NewPostgresRepository(runtimeDB)
	invSvc, _ := inventory.NewService(invRepo)
	invHandler, _ := inventory.NewHandler(invSvc, idSvc, idSvc, csrfMgr, "arbah_session")

	cfg := config.Config{
		Env:                 "test",
		HTTPAddr:            "127.0.0.1:0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    10 * time.Second,
		HTTPIdleTimeout:     60 * time.Second,
		HTTPShutdownTimeout: 5 * time.Second,
		LogLevel:            slog.LevelError,
		CORS:                config.CORSConfig{AllowedOrigins: []string{"http://localhost:5173"}},
	}

	srv, err := server.New(
		cfg,
		logging.New(io.Discard, slog.LevelError, "test"),
		runtimeDB,
		server.WithV1Routes(authHandler),
		server.WithV1Routes(tenantsHandler),
		server.WithV1Routes(storesHandler),
		server.WithV1Routes(catHandler),
		server.WithV1Routes(invHandler),
	)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}

	return &integrationEnv{
		ownerDB:     ownerDB,
		runtimeDB:   runtimeDB,
		srv:         srv,
		dns:         dns,
		catalogRepo: catRepo,
	}
}

type apiClient struct {
	t      *testing.T
	srv    *server.Server
	jar    *cookiejar.Jar
	csrf   string
	userID string
	email  string
}

func newAPIClient(t *testing.T, srv *server.Server) *apiClient {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &apiClient{t: t, srv: srv, jar: jar}
}

func (c *apiClient) do(method, path string, body any, withCSRF bool, headers map[string]string) *httptest.ResponseRecorder {
	c.t.Helper()
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	req := httptest.NewRequest(method, "http://api.local"+path, bodyReader)
	req.RemoteAddr = "198.51.100.55:44321"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	cookieURL := req.URL
	for _, ck := range c.jar.Cookies(cookieURL) {
		req.AddCookie(ck)
	}
	if withCSRF && c.csrf != "" {
		req.Header.Set(middleware.CSRFHeader, c.csrf)
	}
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
			req.Header.Set("Host", v)
		} else {
			req.Header.Set(k, v)
		}
	}

	rec := httptest.NewRecorder()
	c.srv.Engine().ServeHTTP(rec, req)
	if setCookies := rec.Result().Cookies(); len(setCookies) > 0 {
		c.jar.SetCookies(cookieURL, setCookies)
		for _, ck := range setCookies {
			if ck.Name == "arbah_csrf" && ck.Value != "" {
				c.csrf = ck.Value
			}
		}
	}
	return rec
}

func registerAndLogin(t *testing.T, env *integrationEnv, email, name string) *apiClient {
	t.Helper()
	cl := newAPIClient(t, env.srv)
	pass := "CatalogPass!2026#Arbah"
	if rec := cl.do(http.MethodPost, "/api/v1/auth/register", map[string]string{"email": email, "name": name, "password": pass}, false, nil); rec.Code != http.StatusCreated {
		t.Fatalf("register %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	rec := cl.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": pass}, false, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	var out struct {
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	cl.userID = out.User.ID
	cl.email = out.User.Email
	return cl
}

func onboardTenantAndVerifyDomain(t *testing.T, env *integrationEnv, owner *apiClient, slugSuffix, currency, domain string) (tenantID, storeID string) {
	t.Helper()
	onb := owner.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Tenant " + slugSuffix,
		"tenant_slug":   "ten-" + slugSuffix,
		"store_name":    "Store " + slugSuffix,
		"store_slug":    "store-" + slugSuffix,
		"currency_code": currency,
		"time_zone":     "UTC",
	}, true, nil)
	if onb.Code != http.StatusCreated {
		t.Fatalf("onboard %s failed: %d %s", slugSuffix, onb.Code, onb.Body.String())
	}
	var onbOut struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(onb.Body.Bytes(), &onbOut)
	tenantID, storeID = onbOut.Tenant.ID, onbOut.Store.ID

	domRec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/domains", map[string]string{"domain": domain}, true, nil)
	if domRec.Code != http.StatusCreated {
		t.Fatalf("register domain %s failed: %d %s", domain, domRec.Code, domRec.Body.String())
	}
	var domOut struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(domRec.Body.Bytes(), &domOut)
	env.dns.SetTXT(domOut.Challenge.TXTRecordName, domOut.Challenge.TXTRecordValue)
	if vr := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/domains/"+domOut.Domain.ID+"/verify", nil, true, nil); vr.Code != http.StatusOK {
		t.Fatalf("verify domain %s failed: %d %s", domain, vr.Code, vr.Body.String())
	}
	return tenantID, storeID
}

func cleanupTenantsAndUsers(t *testing.T, ownerDB *database.DB, tenantIDs []string, emails []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, tid := range tenantIDs {
		if tid == "" {
			continue
		}
		_, _ = ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tid)
		_, _ = ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tid)
	}
	for _, email := range emails {
		if email == "" {
			continue
		}
		_, _ = ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE email = $1`, strings.ToLower(strings.TrimSpace(email)))
	}
}

func TestCatalogCategoriesProductsVariantsAndPublicStorefrontIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("cat-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("cat-b-%d@example.test", suffix)
	domainA := fmt.Sprintf("store-a-%d.example.test", suffix)
	domainB := fmt.Sprintf("store-b-%d.example.test", suffix)

	var tenantIDs []string
	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, tenantIDs, []string{emailA, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Owner B")

	tenantA, storeA1 := onboardTenantAndVerifyDomain(t, env, ownerA, fmt.Sprintf("a-%d", suffix), "USD", domainA)
	tenantIDs = append(tenantIDs, tenantA)
	tenantB, storeB1 := onboardTenantAndVerifyDomain(t, env, ownerB, fmt.Sprintf("b-%d", suffix), "EUR", domainB)
	tenantIDs = append(tenantIDs, tenantB)

	// Create second store A2 inside same Tenant A to test cross-store isolation inside one tenant.
	sA2Rec := ownerA.do(http.MethodPost, "/api/v1/tenants/"+tenantA+"/stores", map[string]string{
		"name": "Store A2", "slug": fmt.Sprintf("a2-%d", suffix), "currency_code": "GBP", "time_zone": "UTC",
	}, true, nil)
	if sA2Rec.Code != http.StatusCreated {
		t.Fatalf("create store A2 failed: %d %s", sA2Rec.Code, sA2Rec.Body.String())
	}
	var sA2Out struct {
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(sA2Rec.Body.Bytes(), &sA2Out)
	storeA2 := sA2Out.Store.ID

	hdrA1 := map[string]string{"X-Store-ID": storeA1}
	hdrA2 := map[string]string{"X-Store-ID": storeA2}
	hdrB1 := map[string]string{"X-Store-ID": storeB1}

	// --- Categories: hierarchy, circular reference prevention, cross-store isolation ---
	cRootRec := ownerA.do(http.MethodPost, "/api/v1/categories", map[string]any{
		"name": "Apparel", "slug": "apparel", "sort_order": 1,
	}, true, hdrA1)
	if cRootRec.Code != http.StatusCreated {
		t.Fatalf("create root category failed: %d %s", cRootRec.Code, cRootRec.Body.String())
	}
	var cRootOut struct {
		Category catalog.Category `json:"category"`
	}
	_ = json.Unmarshal(cRootRec.Body.Bytes(), &cRootOut)
	rootCatID := cRootOut.Category.ID

	cChildRec := ownerA.do(http.MethodPost, "/api/v1/categories", map[string]any{
		"parent_id": rootCatID, "name": "T-Shirts", "slug": "t-shirts", "sort_order": 2,
	}, true, hdrA1)
	if cChildRec.Code != http.StatusCreated {
		t.Fatalf("create child category failed: %d %s", cChildRec.Code, cChildRec.Body.String())
	}
	var cChildOut struct {
		Category catalog.Category `json:"category"`
	}
	_ = json.Unmarshal(cChildRec.Body.Bytes(), &cChildOut)
	childCatID := cChildOut.Category.ID

	// Circular hierarchy prevention: root -> child -> root must fail 409.
	if rec := ownerA.do(http.MethodPatch, "/api/v1/categories/"+rootCatID, map[string]any{"parent_id": childCatID}, true, hdrA1); rec.Code != http.StatusConflict {
		t.Fatalf("circular category parent status = %d, want 409", rec.Code)
	}
	// Self-parent must fail 409.
	if rec := ownerA.do(http.MethodPatch, "/api/v1/categories/"+rootCatID, map[string]any{"parent_id": rootCatID}, true, hdrA1); rec.Code != http.StatusConflict {
		t.Fatalf("self parent status = %d, want 409", rec.Code)
	}
	// Cross-store parent inside same tenant must fail 404.
	if rec := ownerA.do(http.MethodPost, "/api/v1/categories", map[string]any{
		"parent_id": rootCatID, "name": "Cross Store", "slug": "cross-store",
	}, true, hdrA2); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-store parent category status = %d, want 404", rec.Code)
	}

	// Inactive category hidden publicly; archival works.
	cDraftRec := ownerA.do(http.MethodPost, "/api/v1/categories", map[string]any{
		"name": "Hidden Seasonal", "slug": "hidden-seasonal", "is_active": false,
	}, true, hdrA1)
	if cDraftRec.Code != http.StatusCreated {
		t.Fatalf("create inactive category failed: %d", cDraftRec.Code)
	}

	// --- Price validation & Simple Product ---
	if rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Bad Negative", "slug": "bad-neg", "product_type": "simple", "sku": "BAD-1", "price": "-5.00",
	}, true, hdrA1); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative price status = %d, want 400", rec.Code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Bad Compare", "slug": "bad-comp", "product_type": "simple", "sku": "BAD-2", "price": "30.00", "compare_at_price": "20.00",
	}, true, hdrA1); rec.Code != http.StatusBadRequest {
		t.Fatalf("compare_at_price < price status = %d, want 400", rec.Code)
	}

	// Create active simple product with store currency USD inherited server-side.
	pSimpleRec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name":              "Classic Cotton Tee",
		"slug":              "classic-cotton-tee",
		"short_description": "Soft organic cotton tee",
		"status":            "active",
		"product_type":      "simple",
		"brand":             "Arbah Basics",
		"sku":               "TEE-SIMPLE-001",
		"price":             "25",
		"compare_at_price":  "32.50",
		"weight_grams":      220,
		"category_ids":      []string{childCatID},
		"initial_stock":     10,
	}, true, hdrA1)
	if pSimpleRec.Code != http.StatusCreated {
		t.Fatalf("create simple product failed: %d %s", pSimpleRec.Code, pSimpleRec.Body.String())
	}
	var pSimpleOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(pSimpleRec.Body.Bytes(), &pSimpleOut)
	simpleProdID := pSimpleOut.Product.ID
	if pSimpleOut.Product.CurrencyCode != "USD" || *pSimpleOut.Product.Price != "25.00" {
		t.Fatalf("unexpected simple product pricing: %+v", pSimpleOut.Product)
	}

	// Simple product cannot accept variants (409).
	if rec := ownerA.do(http.MethodPost, "/api/v1/products/"+simpleProdID+"/variants", map[string]any{
		"sku": "VAR-ON-SIMPLE", "price": "19.99", "options": map[string]string{"Size": "M"},
	}, true, hdrA1); rec.Code != http.StatusConflict {
		t.Fatalf("variant on simple product status = %d, want 409", rec.Code)
	}

	// Same SKU rejected in same store (409), allowed in Store A2 and Tenant B!
	if rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Dup SKU", "slug": "dup-sku", "product_type": "simple", "sku": "tee-simple-001", "price": "10.00",
	}, true, hdrA1); rec.Code != http.StatusConflict {
		t.Fatalf("case-insensitive duplicate SKU in same store = %d, want 409", rec.Code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Same SKU Store A2", "slug": "same-sku-a2", "status": "active", "product_type": "simple", "sku": "TEE-SIMPLE-001", "price": "15.00",
	}, true, hdrA2); rec.Code != http.StatusCreated {
		t.Fatalf("same SKU in Store A2 should succeed, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := ownerB.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Tenant B Product", "slug": "classic-cotton-tee", "status": "active", "product_type": "simple", "sku": "TEE-SIMPLE-001", "price": "20.00",
	}, true, hdrB1); rec.Code != http.StatusCreated {
		t.Fatalf("same slug & SKU in Tenant B should succeed, got %d %s", rec.Code, rec.Body.String())
	}

	// --- Variable Product & Variant Option Combination Uniqueness ---
	if rec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Bad Variable", "slug": "bad-var", "product_type": "variable", "sku": "NO-SKU", "price": "10.00",
	}, true, hdrA1); rec.Code != http.StatusBadRequest {
		t.Fatalf("variable product with top-level sku/price status = %d, want 400", rec.Code)
	}

	pVarRec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name":              "Pro Running Shoe",
		"slug":              "pro-running-shoe",
		"short_description": "Lightweight cushioned runner",
		"status":            "active",
		"product_type":      "variable",
		"brand":             "Stride",
		"category_ids":      []string{rootCatID},
	}, true, hdrA1)
	if pVarRec.Code != http.StatusCreated {
		t.Fatalf("create variable product failed: %d %s", pVarRec.Code, pVarRec.Body.String())
	}
	var pVarOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(pVarRec.Body.Bytes(), &pVarOut)
	varProdID := pVarOut.Product.ID

	v1Rec := ownerA.do(http.MethodPost, "/api/v1/products/"+varProdID+"/variants", map[string]any{
		"sku": "SHOE-42-BLK", "price": "89.99", "compare_at_price": "110.00",
		"options": map[string]string{"Size": "42", "Color": "Black"}, "initial_stock": 5,
	}, true, hdrA1)
	if v1Rec.Code != http.StatusCreated {
		t.Fatalf("create variant 1 failed: %d %s", v1Rec.Code, v1Rec.Body.String())
	}
	var v1Out struct {
		Variant catalog.ProductVariant `json:"variant"`
	}
	_ = json.Unmarshal(v1Rec.Body.Bytes(), &v1Out)

	// Duplicate option combination (different key order & casing) rejected (409).
	if rec := ownerA.do(http.MethodPost, "/api/v1/products/"+varProdID+"/variants", map[string]any{
		"sku": "SHOE-42-BLK-DUP", "price": "89.99",
		"options": map[string]string{"color": "black", "size": "42"},
	}, true, hdrA1); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate variant option combination = %d, want 409", rec.Code)
	}

	// Second variant at lower price ($59.99) and an archived variant ($5.00 - must be ignored publicly).
	v2Rec := ownerA.do(http.MethodPost, "/api/v1/products/"+varProdID+"/variants", map[string]any{
		"sku": "SHOE-40-WHT", "price": "59.99", "options": map[string]string{"Size": "40", "Color": "White"}, "initial_stock": 3,
	}, true, hdrA1)
	if v2Rec.Code != http.StatusCreated {
		t.Fatalf("create variant 2 failed: %d", v2Rec.Code)
	}
	v3Rec := ownerA.do(http.MethodPost, "/api/v1/products/"+varProdID+"/variants", map[string]any{
		"sku": "SHOE-38-OLD", "price": "5.00", "status": "archived", "options": map[string]string{"Size": "38", "Color": "Gray"},
	}, true, hdrA1)
	if v3Rec.Code != http.StatusCreated {
		t.Fatalf("create archived variant failed: %d", v3Rec.Code)
	}

	// Draft & archived products must be hidden publicly.
	_ = ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Secret Draft Tee", "slug": "secret-draft-tee", "status": "draft", "product_type": "simple", "sku": "DRAFT-1", "price": "12.00",
	}, true, hdrA1)
	pArchRec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Old Archived Tee", "slug": "old-archived-tee", "status": "active", "product_type": "simple", "sku": "ARCH-1", "price": "14.00",
	}, true, hdrA1)
	var pArchOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(pArchRec.Body.Bytes(), &pArchOut)
	if delRec := ownerA.do(http.MethodDelete, "/api/v1/products/"+pArchOut.Product.ID, nil, true, hdrA1); delRec.Code != http.StatusOK {
		t.Fatalf("archive product failed: %d", delRec.Code)
	}

	// --- Public Storefront Resolution, Filtering, Search, Sorting, Pagination ---
	anon := newAPIClient(t, env.srv)
	for _, hiddenSlug := range []string{"secret-draft-tee", "old-archived-tee"} {
		if rec := anon.do(http.MethodGet, "/api/v1/public/products/"+hiddenSlug, nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusNotFound {
			t.Fatalf("hidden product %s publicly returned %d, want 404", hiddenSlug, rec.Code)
		}
	}

	pubCatRec := anon.do(http.MethodGet, "/api/v1/public/categories", nil, false, map[string]string{"Host": domainA})
	if pubCatRec.Code != http.StatusOK || strings.Contains(pubCatRec.Body.String(), "hidden-seasonal") || strings.Contains(pubCatRec.Body.String(), tenantA) {
		t.Fatalf("unexpected public categories response: code=%d body=%s", pubCatRec.Code, pubCatRec.Body.String())
	}

	// Public products sorted price_asc -> Classic Tee (25.00) before Pro Shoe (min active variant 59.99; archived 5.00 ignored).
	pubList := anon.do(http.MethodGet, "/api/v1/public/products?sort=price_asc&page=1&limit=10", nil, false, map[string]string{"Host": domainA})
	if pubList.Code != http.StatusOK {
		t.Fatalf("public list failed: %d %s", pubList.Code, pubList.Body.String())
	}
	if strings.Contains(pubList.Body.String(), tenantA) {
		t.Fatalf("public catalog leaked tenant_id: %s", pubList.Body.String())
	}
	var pubListOut struct {
		Products   []catalog.PublicProduct `json:"products"`
		Pagination catalog.PageMeta        `json:"pagination"`
	}
	_ = json.Unmarshal(pubList.Body.Bytes(), &pubListOut)
	if pubListOut.Pagination.Total != 2 || len(pubListOut.Products) != 2 {
		t.Fatalf("expected 2 active public products, got %+v", pubListOut)
	}
	if pubListOut.Products[0].Slug != "classic-cotton-tee" || pubListOut.Products[1].Slug != "pro-running-shoe" {
		t.Fatalf("unexpected price_asc ordering: %+v", pubListOut.Products)
	}
	if *pubListOut.Products[1].MinPrice != "59.99" || *pubListOut.Products[1].MaxPrice != "89.99" {
		t.Fatalf("variable product min/max active prices = (%v, %v), want (59.99, 89.99)", pubListOut.Products[1].MinPrice, pubListOut.Products[1].MaxPrice)
	}
	if pubListOut.Products[0].WeightGrams == nil || *pubListOut.Products[0].WeightGrams != 220 {
		t.Fatalf("simple product weight_grams = %v, want 220", pubListOut.Products[0].WeightGrams)
	}

	// SKU search matches simple product SKU and active variant SKU (case-insensitive), ignoring archived variant SKU.
	if rec := anon.do(http.MethodGet, "/api/v1/public/products?q=tee-simple", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusOK {
		t.Fatalf("simple SKU search failed: %d", rec.Code)
	} else {
		var sOut struct {
			Products []catalog.PublicProduct `json:"products"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &sOut)
		if len(sOut.Products) != 1 || sOut.Products[0].Slug != "classic-cotton-tee" {
			t.Fatalf("simple SKU search got %+v, want classic-cotton-tee", sOut.Products)
		}
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/products?q=SHOE-40-WHT", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusOK {
		t.Fatalf("variant SKU search failed: %d", rec.Code)
	} else {
		var sOut struct {
			Products []catalog.PublicProduct `json:"products"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &sOut)
		if len(sOut.Products) != 1 || sOut.Products[0].Slug != "pro-running-shoe" {
			t.Fatalf("variant SKU search got %+v, want pro-running-shoe", sOut.Products)
		}
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/products?q=SHOE-38-OLD", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusOK {
		t.Fatalf("archived variant SKU search failed: %d", rec.Code)
	} else {
		var sOut struct {
			Products []catalog.PublicProduct `json:"products"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &sOut)
		if len(sOut.Products) != 0 {
			t.Fatalf("archived variant SKU search got %+v, want 0 products", sOut.Products)
		}
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/products/classic-cotton-tee", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusOK {
		t.Fatalf("public get classic-cotton-tee failed: %d", rec.Code)
	} else {
		var pOut struct {
			Product catalog.PublicProduct `json:"product"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &pOut)
		if pOut.Product.WeightGrams == nil || *pOut.Product.WeightGrams != 220 {
			t.Fatalf("public get simple product weight_grams = %v, want 220", pOut.Product.WeightGrams)
		}
	}

	// Search + Price filter + Category slug products endpoint.
	if rec := anon.do(http.MethodGet, "/api/v1/public/products?q=Runner&min_price=50&max_price=100", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusOK {
		t.Fatalf("search+price filter failed: %d", rec.Code)
	} else {
		var sOut struct {
			Products []catalog.PublicProduct `json:"products"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &sOut)
		if len(sOut.Products) != 1 || sOut.Products[0].Slug != "pro-running-shoe" {
			t.Fatalf("search+price filter got %+v, want pro-running-shoe", sOut.Products)
		}
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/categories/t-shirts/products", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusOK {
		t.Fatalf("public category products failed: %d", rec.Code)
	} else {
		var cOut struct {
			Products []catalog.PublicProduct `json:"products"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &cOut)
		if len(cOut.Products) != 1 || cOut.Products[0].Slug != "classic-cotton-tee" {
			t.Fatalf("category products got %+v, want classic-cotton-tee", cOut.Products)
		}
	}

	// Public product detail exposes ONLY active variants (2, not archived 3rd) and zero tenant_id.
	pubShoe := anon.do(http.MethodGet, "/api/v1/public/products/pro-running-shoe", nil, false, map[string]string{"Host": domainA})
	if pubShoe.Code != http.StatusOK {
		t.Fatalf("public get shoe failed: %d %s", pubShoe.Code, pubShoe.Body.String())
	}
	var shoeOut struct {
		Product catalog.PublicProduct `json:"product"`
	}
	_ = json.Unmarshal(pubShoe.Body.Bytes(), &shoeOut)
	if len(shoeOut.Product.Variants) != 2 || !shoeOut.Product.InStock {
		t.Fatalf("expected 2 active in-stock variants, got %+v", shoeOut.Product)
	}

	// Cross-tenant & cross-store access denial.
	if rec := ownerB.do(http.MethodGet, "/api/v1/products/"+simpleProdID, nil, false, hdrA1); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant product read = %d, want 403", rec.Code)
	}
	if rec := ownerA.do(http.MethodGet, "/api/v1/products/"+simpleProdID, nil, false, hdrA2); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-store product read from store A2 = %d, want 404", rec.Code)
	}

	// Transaction rollback on failure: invalid category ID rolls back product insertion.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rollbackSlug := fmt.Sprintf("rollback-prod-%d", suffix)
	priceTen := "10.00"
	skuRB := "RB-SKU-1"
	_, rbErr := env.catalogRepo.CreateProduct(ctx, middleware.StoreContext{
		TenantID: tenantA, StoreID: storeA1, UserID: ownerA.userID, Role: "owner",
	}, catalog.CreateProductInput{
		Name: "Rollback Prod", Slug: rollbackSlug, Status: "draft", ProductType: "simple",
		SKU: &skuRB, Price: &priceTen, CategoryIDs: []string{"99999999-9999-4999-8999-999999999999"},
	})
	if rbErr == nil {
		t.Fatal("expected CreateProduct failure for nonexistent category_id")
	}
	var prodCount int
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.products WHERE slug = $1`, rollbackSlug).Scan(&prodCount); err != nil {
		t.Fatalf("count rollback product failed: %v", err)
	}
	if prodCount != 0 {
		t.Fatalf("product rows after failed category link = %d, want 0", prodCount)
	}
}

func TestInventoryConcurrencyRBACAndRLSIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := time.Now().UnixNano()
	ownerEmail := fmt.Sprintf("inv-owner-%d@example.test", suffix)
	staffEmail := fmt.Sprintf("inv-staff-%d@example.test", suffix)
	domain := fmt.Sprintf("inv-%d.example.test", suffix)

	var tenantIDs []string
	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, tenantIDs, []string{ownerEmail, staffEmail})
	})

	owner := registerAndLogin(t, env, ownerEmail, "Inv Owner")
	staff := registerAndLogin(t, env, staffEmail, "Inv Staff")
	tenantID, storeID := onboardTenantAndVerifyDomain(t, env, owner, fmt.Sprintf("inv-%d", suffix), "USD", domain)
	tenantIDs = append(tenantIDs, tenantID)
	hdr := map[string]string{"X-Store-ID": storeID}

	inviteRec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/members", map[string]string{
		"email": staffEmail, "role": "staff",
	}, true, nil)
	if inviteRec.Code != http.StatusAccepted {
		t.Fatalf("invite staff failed: %d %s", inviteRec.Code, inviteRec.Body.String())
	}
	var inviteOut struct {
		InviteToken string `json:"invite_token"`
	}
	_ = json.Unmarshal(inviteRec.Body.Bytes(), &inviteOut)
	if accRec := staff.do(http.MethodPost, "/api/v1/invitations/accept", map[string]string{
		"token": inviteOut.InviteToken,
	}, true, nil); accRec.Code != http.StatusOK {
		t.Fatalf("accept staff invite failed: %d %s", accRec.Code, accRec.Body.String())
	}

	pRec := owner.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Concurrent Mug", "slug": "concurrent-mug", "status": "active",
		"product_type": "simple", "sku": "MUG-1", "price": "15.00", "initial_stock": 15,
	}, true, hdr)
	if pRec.Code != http.StatusCreated {
		t.Fatalf("create mug failed: %d %s", pRec.Code, pRec.Body.String())
	}
	var pOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(pRec.Body.Bytes(), &pOut)
	prodID := pOut.Product.ID

	// Staff RBAC: can read products & inventory and perform audited adjustments, CANNOT create/edit products or inventory config.
	if rec := staff.do(http.MethodGet, "/api/v1/products/"+prodID, nil, false, hdr); rec.Code != http.StatusOK {
		t.Fatalf("staff read product = %d, want 200", rec.Code)
	}
	if rec := staff.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Blocked", "slug": "blocked", "product_type": "simple", "sku": "BLK-1", "price": "5.00",
	}, true, hdr); rec.Code != http.StatusForbidden {
		t.Fatalf("staff create product = %d, want 403", rec.Code)
	}
	if rec := staff.do(http.MethodPatch, "/api/v1/products/"+prodID+"/inventory", map[string]any{"allow_negative": true}, true, hdr); rec.Code != http.StatusForbidden {
		t.Fatalf("staff update inventory config = %d, want 403", rec.Code)
	}

	// Staff performs one +5 restock adjustment (stock becomes 20), audited with staff.userID.
	adjStaff := staff.do(http.MethodPost, "/api/v1/products/"+prodID+"/inventory/adjustments", map[string]any{
		"delta": 5, "reason": "receiving_restock",
	}, true, hdr)
	if adjStaff.Code != http.StatusCreated {
		t.Fatalf("staff inventory adjustment = %d %s", adjStaff.Code, adjStaff.Body.String())
	}
	var adjOut inventory.AdjustmentResult
	_ = json.Unmarshal(adjStaff.Body.Bytes(), &adjOut)
	if adjOut.Movement.PerformedBy != staff.userID || adjOut.Item.StockQuantity != 20 {
		t.Fatalf("unexpected staff adjustment result: %+v", adjOut)
	}

	// Negative stock prevented unless allow_negative=true.
	if rec := owner.do(http.MethodPost, "/api/v1/products/"+prodID+"/inventory/adjustments", map[string]any{
		"delta": -25, "reason": "oversell_attempt",
	}, true, hdr); rec.Code != http.StatusConflict {
		t.Fatalf("negative stock adjustment = %d, want 409", rec.Code)
	}

	// Concurrent inventory updates: 10 goroutines each deduct -3 from stock 20 -> 6 succeed (6*3=18, remaining=2), 4 get 409!
	const workers = 10
	var okCount, conflictCount, otherCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rec := owner.do(http.MethodPost, "/api/v1/products/"+prodID+"/inventory/adjustments", map[string]any{
				"delta": -3, "reason": fmt.Sprintf("concurrent_pick_%d", idx),
			}, true, hdr)
			switch rec.Code {
			case http.StatusCreated:
				okCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				otherCount.Add(1)
			}
		}(i)
	}
	wg.Wait()

	if okCount.Load() != 6 || conflictCount.Load() != 4 || otherCount.Load() != 0 {
		t.Fatalf("concurrent inventory adjustments: ok=%d conflict=%d other=%d, want 6/4/0", okCount.Load(), conflictCount.Load(), otherCount.Load())
	}

	// Verify final stock == 2 and movement history has 1 (initial) + 1 (staff) + 6 (concurrent) = 8 entries.
	invRec := owner.do(http.MethodGet, "/api/v1/products/"+prodID+"/inventory", nil, false, hdr)
	var invList struct {
		Items []inventory.InventoryItem `json:"items"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &invList)
	if len(invList.Items) != 1 || invList.Items[0].StockQuantity != 2 || invList.Items[0].AvailableQuantity != 2 {
		t.Fatalf("unexpected final inventory: %+v", invList.Items)
	}

	movRec := owner.do(http.MethodGet, "/api/v1/products/"+prodID+"/inventory/movements?limit=50", nil, false, hdr)
	var movOut struct {
		Movements  []inventory.InventoryMovement `json:"movements"`
		Pagination inventory.PageMeta            `json:"pagination"`
	}
	_ = json.Unmarshal(movRec.Body.Bytes(), &movOut)
	if movOut.Pagination.Total != 8 || len(movOut.Movements) != 8 {
		t.Fatalf("expected 8 movement entries, got total=%d len=%d", movOut.Pagination.Total, len(movOut.Movements))
	}

	// Verify RLS isolation without tenant context & inventory_movements immutability under runtimeDB (arbah_test_app).
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, tbl := range []string{"categories", "products", "product_categories", "product_variants", "inventory_items", "inventory_movements"} {
		var rls, forceRLS bool
		if err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT c.relrowsecurity, c.relforcerowsecurity
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relname = $1`, tbl).Scan(&rls, &forceRLS); err != nil {
			t.Fatalf("check RLS %s: %v", tbl, err)
		}
		if !rls || !forceRLS {
			t.Fatalf("table %s missing forced RLS", tbl)
		}
		var cnt int
		if err := env.runtimeDB.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM public."+tbl).Scan(&cnt); err != nil {
			t.Fatalf("direct SELECT %s failed: %v", tbl, err)
		}
		if cnt != 0 {
			t.Fatalf("RLS leak on %s without tenant context: count=%d", tbl, cnt)
		}
	}

	// Runtime role cannot UPDATE or DELETE inventory_movements even inside valid TenantContext.
	var updErr, delErr error
	_ = env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID, UserID: owner.userID}, func(ctx context.Context, tx pgx.Tx) error {
		_, updErr = tx.Exec(ctx, `UPDATE public.inventory_movements SET delta = 999 WHERE product_id = $1::uuid`, prodID)
		return updErr
	})
	_ = env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID, UserID: owner.userID}, func(ctx context.Context, tx pgx.Tx) error {
		_, delErr = tx.Exec(ctx, `DELETE FROM public.inventory_movements WHERE product_id = $1::uuid`, prodID)
		return delErr
	})
	if updErr == nil || delErr == nil {
		t.Fatalf("inventory_movements must reject UPDATE and DELETE for runtime role (updErr=%v delErr=%v)", updErr, delErr)
	}
}
