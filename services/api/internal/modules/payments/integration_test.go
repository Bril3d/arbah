//go:build integration

package payments_test

import (
	"bytes"
	"context"
	"crypto/hmac"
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
	"github.com/Bril3d/arbah/services/api/internal/modules/payments"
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

type hmacWebhookVerifier struct {
	provider string
}

func (v hmacWebhookVerifier) ProviderName() string { return v.provider }
func (hmacWebhookVerifier) VerifySignature(payload []byte, headers map[string]string, secret string) error {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(headers["X-Signature"])), []byte(expected)) {
		return errors.New("signature mismatch")
	}
	return nil
}
func (hmacWebhookVerifier) ParseEvent(_ context.Context, payload []byte) (payments.NormalizedWebhookEvent, error) {
	var evt payments.NormalizedWebhookEvent
	if err := json.Unmarshal(payload, &evt); err != nil {
		return payments.NormalizedWebhookEvent{}, err
	}
	return evt, nil
}

type integrationEnv struct {
	ownerDB     *database.DB
	runtimeDB   *database.DB
	srv         *server.Server
	dns         *mockDNSResolver
	paymentsSvc *payments.Service
}

func openIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run payments integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run payments integration tests")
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

	idRepo, _ := identity.NewPostgresRepository(runtimeDB)
	idSvc, _ := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL: 24 * time.Hour, SessionActivityWindow: 5 * time.Minute,
	})
	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "integration-test-csrf-secret-0123456789abcdef", false, 24*time.Hour, []string{"http://localhost:5173"})
	authHandler, _ := identity.NewHandler(idSvc, identity.HandlerConfig{
		SessionCookieName: "arbah_session", SessionCookieSecure: false, SessionTTL: 24 * time.Hour,
	}, csrfMgr, middleware.NewRateLimiter(1000, 1000))

	tenantsRepo, _ := tenants.NewPostgresRepository(runtimeDB)
	tenantsSvc, _ := tenants.NewService(tenantsRepo)
	tenantsHandler, _ := tenants.NewHandler(tenantsSvc, idSvc, csrfMgr, "arbah_session")

	storesRepo, _ := stores.NewPostgresRepository(runtimeDB)
	dnsResolver := newMockDNSResolver()
	storesSvc, _ := stores.NewService(storesRepo, dnsResolver, stores.ServiceConfig{
		VerificationTTL: 24 * time.Hour, CacheTTL: 30 * time.Second,
	})
	storesHandler, _ := stores.NewHandler(storesSvc, idSvc, idSvc, csrfMgr, middleware.NewRateLimiter(1000, 1000), stores.HandlerConfig{
		SessionCookieName: "arbah_session", TrustedProxies: []string{"127.0.0.1"},
	})

	catalogRepo, _ := catalog.NewPostgresRepository(runtimeDB)
	catalogSvc, _ := catalog.NewService(catalogRepo, storesSvc)
	catalogHandler, _ := catalog.NewHandler(catalogSvc, idSvc, idSvc, csrfMgr, catalog.HandlerConfig{
		SessionCookieName: "arbah_session", TrustedProxies: []string{"127.0.0.1"},
	})

	inventoryRepo, _ := inventory.NewPostgresRepository(runtimeDB)
	inventorySvc, _ := inventory.NewService(inventoryRepo)
	inventoryHandler, _ := inventory.NewHandler(inventorySvc, idSvc, idSvc, csrfMgr, "arbah_session")

	cartRepo, _ := cart.NewPostgresRepository(runtimeDB)
	cartSvc, _ := cart.NewService(cartRepo, storesSvc, cart.ServiceConfig{CartTTL: 24 * time.Hour})
	cartHandler, _ := cart.NewHandler(cartSvc, cart.HandlerConfig{
		CartCookieName: "arbah_cart", CartCookieSecure: false, CartTTL: 24 * time.Hour, TrustedProxies: []string{"127.0.0.1"},
		CartRateLimitPerMinute: 1000, CartRateLimitBurst: 200, DiscountRateLimitPerMin: 1000, DiscountRateLimitBurst: 200,
	})

	paymentsRepo, _ := payments.NewPostgresRepository(runtimeDB)
	paymentsReg, _ := payments.NewProviderRegistry(payments.NewCODProvider())
	_ = paymentsReg.RegisterWebhookVerifier(hmacWebhookVerifier{provider: "stripe"})
	paymentsSvc, _ := payments.NewService(paymentsRepo, storesSvc, paymentsReg)
	paymentsHandler, _ := payments.NewHandler(paymentsSvc, idSvc, idSvc, csrfMgr, payments.HandlerConfig{
		SessionCookieName: "arbah_session", TrustedProxies: []string{"127.0.0.1"},
	})

	ordersRepo, _ := orders.NewPostgresRepository(runtimeDB, orders.WithPaymentHook(paymentsSvc))
	ordersSvc, _ := orders.NewService(ordersRepo, storesSvc, orders.ServiceConfig{
		Publisher: orders.NewLoggingEventPublisher(logging.New(io.Discard, slog.LevelError, "test")),
	})
	ordersHandler, _ := orders.NewHandler(ordersSvc, idSvc, idSvc, csrfMgr, middleware.NewRateLimiter(1000, 1000), orders.HandlerConfig{
		SessionCookieName: "arbah_session", CartCookieName: "arbah_cart", CartCookieSecure: false, TrustedProxies: []string{"127.0.0.1"},
		CreateRateLimitPerMinute: 1000, CreateRateLimitBurst: 200,
	})

	cfg := config.Config{
		Env: "test", HTTPAddr: ":0",
		HTTPReadTimeout: 5 * time.Second, HTTPWriteTimeout: 10 * time.Second,
		HTTPIdleTimeout: 30 * time.Second, HTTPShutdownTimeout: 5 * time.Second,
		CORS: config.CORSConfig{AllowedOrigins: []string{"http://localhost:5173"}}, TrustedProxies: []string{"127.0.0.1"},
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
		server.WithV1Routes(paymentsHandler),
	)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}

	return &integrationEnv{
		ownerDB:     ownerDB,
		runtimeDB:   runtimeDB,
		srv:         srv,
		dns:         dnsResolver,
		paymentsSvc: paymentsSvc,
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
	req.RemoteAddr = "127.0.0.1:44000"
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

func checkoutPayload(paymentMethod string) map[string]any {
	p := map[string]any{
		"customer_name":  "Sam Buyer",
		"customer_email": "sam@example.com",
		"customer_phone": "+1-555-0144",
		"shipping_address": map[string]any{
			"full_name": "Sam Buyer", "line1": "100 Main St", "city": "Denver", "country_code": "US",
		},
		"billing_same_as_shipping": true,
	}
	if paymentMethod != "" {
		p["payment_method"] = paymentMethod
	}
	return p
}

func TestCODPaymentLifecycleRefundsAndRBACIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	owner := newAPIClient(t, env.srv)
	ownerUID := owner.registerAndLogin(fmt.Sprintf("pay-owner-%s@example.com", suffix), "Pay Owner", "StrongPass#1234")
	tenantID, storeID := owner.onboardTenant("Pay Store Co", "pay-co-"+suffix, "Pay Store", "pay-store", "USD")

	staff := newAPIClient(t, env.srv)
	staffEmail := fmt.Sprintf("pay-staff-%s@example.com", suffix)
	staffUID := staff.registerAndLogin(staffEmail, "Pay Staff", "StrongPass#1234")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cleanupTenantsWithLedger(ctx, env.ownerDB, []string{tenantID}, []string{ownerUID, staffUID})
	})

	hdr := map[string]string{middleware.StoreIDHeader: storeID}
	invRec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/members", map[string]any{"email": staffEmail, "role": "staff"}, true, hdr)
	if invRec.Code != http.StatusAccepted {
		t.Fatalf("invite staff failed: %d %s", invRec.Code, invRec.Body.String())
	}
	var invOut struct {
		InviteToken string `json:"invite_token"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &invOut)
	if accRec := staff.do(http.MethodPost, "/api/v1/invitations/accept", map[string]any{"token": invOut.InviteToken}, true, nil); accRec.Code != http.StatusOK {
		t.Fatalf("accept staff invite failed: %d %s", accRec.Code, accRec.Body.String())
	}

	domain := fmt.Sprintf("pay-%s.example", suffix)
	owner.registerAndVerifyDomain(storeID, domain, env.dns)
	hostHdr := map[string]string{"Host": domain}

	pRec := owner.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Leather Jacket", "slug": "leather-jacket", "status": "active",
		"product_type": "simple", "sku": "JCK-01", "price": "50.00", "initial_stock": 10,
	}, true, hdr)
	if pRec.Code != http.StatusCreated {
		t.Fatalf("create product failed: %d %s", pRec.Code, pRec.Body.String())
	}
	var pOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(pRec.Body.Bytes(), &pOut)
	prodID := pOut.Product.ID

	// 1. Before COD is configured/enabled, public payment methods list is empty and COD checkout rejects cleanly.
	if rec := newAPIClient(t, env.srv).do(http.MethodGet, "/api/v1/public/payment-methods", nil, false, hostHdr); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"payment_methods":[]`) {
		t.Fatalf("expected empty enabled public payment methods, got %d %s", rec.Code, rec.Body.String())
	}

	guest1 := newAPIClient(t, env.srv)
	_ = guest1.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodID, "quantity": 1}, false, hostHdr)
	if rec := guest1.do(http.MethodPost, "/api/v1/public/orders", checkoutPayload("cod"), false, hostHdr); rec.Code != http.StatusConflict {
		t.Fatalf("COD checkout while disabled returned %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	// Verify rollback left 0 orders and 0 reserved stock!
	ctx := context.Background()
	var cntOrders, resQty int
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.orders WHERE store_id = $1::uuid`, storeID).Scan(&cntOrders)
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT reserved_quantity FROM public.inventory_items WHERE product_id = $1::uuid`, prodID).Scan(&resQty)
	if cntOrders != 0 || resQty != 0 {
		t.Fatalf("disabled COD rollback leaked state: orders=%d reserved=%d", cntOrders, resQty)
	}

	// 2. Staff CANNOT create payment methods (403); Owner CAN, while secrets in configuration are rejected (400).
	if rec := staff.do(http.MethodPost, "/api/v1/payment-methods", map[string]any{
		"provider": "cod", "method_type": "cod", "display_name": "Cash on Delivery", "enabled": true,
	}, true, hdr); rec.Code != http.StatusForbidden {
		t.Fatalf("staff create payment method returned %d, want 403", rec.Code)
	}
	if rec := owner.do(http.MethodPost, "/api/v1/payment-methods", map[string]any{
		"provider": "cod", "method_type": "cod", "display_name": "Cash on Delivery", "enabled": true,
		"configuration": map[string]any{"secret_key": "never-allowed"},
	}, true, hdr); rec.Code != http.StatusBadRequest {
		t.Fatalf("secret in config returned %d, want 400", rec.Code)
	}

	pmRec := owner.do(http.MethodPost, "/api/v1/payment-methods", map[string]any{
		"provider": "cod", "method_type": "cod", "display_name": "Pay Cash on Delivery", "enabled": false,
		"configuration": map[string]any{"instructions": "Please have exact cash ready"},
	}, true, hdr)
	if pmRec.Code != http.StatusCreated {
		t.Fatalf("owner create COD method failed: %d %s", pmRec.Code, pmRec.Body.String())
	}
	var pmOut struct {
		PaymentMethod payments.PaymentMethod `json:"payment_method"`
	}
	_ = json.Unmarshal(pmRec.Body.Bytes(), &pmOut)

	// Enable COD via PATCH.
	if rec := owner.do(http.MethodPatch, "/api/v1/payment-methods/"+pmOut.PaymentMethod.ID, map[string]any{"enabled": true}, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("enable COD method failed: %d %s", rec.Code, rec.Body.String())
	}
	pubPM := newAPIClient(t, env.srv).do(http.MethodGet, "/api/v1/public/payment-methods", nil, false, hostHdr)
	if pubPM.Code != http.StatusOK || !strings.Contains(pubPM.Body.String(), `"Pay Cash on Delivery"`) || strings.Contains(pubPM.Body.String(), tenantID) {
		t.Fatalf("unexpected public payment methods response: %d %s", pubPM.Code, pubPM.Body.String())
	}

	// 3. Guest places COD order -> payment_status='pending', payment row pending, cod.initiated logged.
	codOrdRec := guest1.do(http.MethodPost, "/api/v1/public/orders", checkoutPayload("cod"), false, hostHdr)
	if codOrdRec.Code != http.StatusCreated {
		t.Fatalf("COD checkout failed: %d %s", codOrdRec.Code, codOrdRec.Body.String())
	}
	var codOrdOut struct {
		Order orders.PublicOrder `json:"order"`
	}
	_ = json.Unmarshal(codOrdRec.Body.Bytes(), &codOrdOut)
	if codOrdOut.Order.PaymentStatus != orders.PaymentStatusPending {
		t.Fatalf("expected COD order payment_status=pending, got %q", codOrdOut.Order.PaymentStatus)
	}

	payListRec := staff.do(http.MethodGet, "/api/v1/payments?status=pending&provider=cod", nil, false, hdr)
	if payListRec.Code != http.StatusOK {
		t.Fatalf("list payments failed: %d %s", payListRec.Code, payListRec.Body.String())
	}
	var payListOut struct {
		Payments []payments.Payment `json:"payments"`
	}
	_ = json.Unmarshal(payListRec.Body.Bytes(), &payListOut)
	if len(payListOut.Payments) != 1 || payListOut.Payments[0].Amount != "50.00" || payListOut.Payments[0].Status != payments.PaymentStatusPending {
		t.Fatalf("unexpected COD payment record: %+v", payListOut.Payments)
	}
	pay1ID := payListOut.Payments[0].ID
	ord1ID := payListOut.Payments[0].OrderID

	// 4. Concurrent COD confirmation race -> strictly ONE succeeds (collected_by=staffUID), duplicate fails 409!
	var confOK, confConflict atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := staff.do(http.MethodPost, "/api/v1/payments/"+pay1ID+"/confirm-cod", map[string]any{"note": "Collected by courier"}, true, hdr)
			switch r.Code {
			case http.StatusOK:
				confOK.Add(1)
			case http.StatusConflict:
				confConflict.Add(1)
			}
		}()
	}
	wg.Wait()
	if confOK.Load() != 1 || confConflict.Load() != 2 {
		t.Fatalf("concurrent confirm-cod = (ok=%d conflict=%d), want (1, 2)", confOK.Load(), confConflict.Load())
	}

	payDetailRec := staff.do(http.MethodGet, "/api/v1/payments/"+pay1ID, nil, false, hdr)
	var payDetailOut struct {
		Payment payments.Payment `json:"payment"`
	}
	_ = json.Unmarshal(payDetailRec.Body.Bytes(), &payDetailOut)
	if payDetailOut.Payment.Status != payments.PaymentStatusPaid || payDetailOut.Payment.CollectedBy == nil || *payDetailOut.Payment.CollectedBy != staffUID || payDetailOut.Payment.CollectedAt == nil {
		t.Fatalf("expected paid COD with collector & timestamp, got %+v", payDetailOut.Payment)
	}

	// Verify order payment_status synchronized to paid!
	var ordPayStatus string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT payment_status FROM public.orders WHERE id = $1::uuid`, ord1ID).Scan(&ordPayStatus)
	if ordPayStatus != "paid" {
		t.Fatalf("expected order payment_status=paid after COD collection, got %q", ordPayStatus)
	}

	// 5. Cancel paid COD order -> refund_required=true, payment remains paid (NOT falsely refunded!).
	if rec := owner.do(http.MethodPost, "/api/v1/orders/"+ord1ID+"/cancel", map[string]any{"reason": "Returned after pay"}, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("cancel paid COD order failed: %d %s", rec.Code, rec.Body.String())
	}
	var ordRefundReq bool
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT payment_status, refund_required FROM public.orders WHERE id = $1::uuid`, ord1ID).Scan(&ordPayStatus, &ordRefundReq)
	if ordPayStatus != "paid" || !ordRefundReq {
		t.Fatalf("expected order paid + refund_required=true, got (%q, %v)", ordPayStatus, ordRefundReq)
	}

	// 6. Manual COD refund RBAC + partial -> full refund + over-refund guard.
	if rec := staff.do(http.MethodPost, "/api/v1/payments/"+pay1ID+"/refund", map[string]any{"amount": "20.00", "reason": "partial cash return"}, true, hdr); rec.Code != http.StatusForbidden {
		t.Fatalf("staff manual refund returned %d, want 403", rec.Code)
	}
	ref1 := owner.do(http.MethodPost, "/api/v1/payments/"+pay1ID+"/refund", map[string]any{"amount": "20.00", "reason": "partial cash return"}, true, hdr)
	if ref1.Code != http.StatusOK {
		t.Fatalf("partial refund failed: %d %s", ref1.Code, ref1.Body.String())
	}
	ref2 := owner.do(http.MethodPost, "/api/v1/payments/"+pay1ID+"/refund", map[string]any{"amount": "30.00", "reason": "remaining cash return"}, true, hdr)
	if ref2.Code != http.StatusOK {
		t.Fatalf("final refund failed: %d %s", ref2.Code, ref2.Body.String())
	}
	var ref2Out struct {
		Payment payments.Payment `json:"payment"`
	}
	_ = json.Unmarshal(ref2.Body.Bytes(), &ref2Out)
	if ref2Out.Payment.Status != payments.PaymentStatusRefunded || ref2Out.Payment.RefundedAmount != "50.00" {
		t.Fatalf("expected fully refunded 50.00, got %+v", ref2Out.Payment)
	}
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT payment_status, refund_required FROM public.orders WHERE id = $1::uuid`, ord1ID).Scan(&ordPayStatus, &ordRefundReq)
	if ordPayStatus != "refunded" || ordRefundReq {
		t.Fatalf("expected order refunded + refund_required cleared, got (%q, %v)", ordPayStatus, ordRefundReq)
	}

	// 7. Cancelling an UNCOLLECTED pending COD order cancels payment WITHOUT falsely marking refunded.
	guest2 := newAPIClient(t, env.srv)
	_ = guest2.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodID, "quantity": 1}, false, hostHdr)
	_ = guest2.do(http.MethodPost, "/api/v1/public/orders", checkoutPayload("cod"), false, hostHdr)
	var ord2ID, pay2ID string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text, order_id::text FROM public.payments WHERE store_id = $1::uuid AND status = 'pending' LIMIT 1`, storeID).Scan(&pay2ID, &ord2ID)
	if rec := owner.do(http.MethodPost, "/api/v1/orders/"+ord2ID+"/cancel", map[string]any{"reason": "cancelled before delivery"}, true, hdr); rec.Code != http.StatusOK {
		t.Fatalf("cancel pending COD order failed: %d %s", rec.Code, rec.Body.String())
	}
	var pay2Status, pay2RefAmt string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT status, refunded_amount::text FROM public.payments WHERE id = $1::uuid`, pay2ID).Scan(&pay2Status, &pay2RefAmt)
	if pay2Status != "cancelled" || pay2RefAmt != "0.00" {
		t.Fatalf("expected uncollected cancelled COD payment status=cancelled refunded=0.00, got (%q, %q)", pay2Status, pay2RefAmt)
	}
	if rec := staff.do(http.MethodPost, "/api/v1/payments/"+pay2ID+"/confirm-cod", map[string]any{"note": "late"}, true, hdr); rec.Code != http.StatusConflict {
		t.Fatalf("confirm-cod on cancelled payment returned %d, want 409", rec.Code)
	}
}

func TestPaymentWebhookIdempotencyIsolationAndRLSEnforcementIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	ownerA := newAPIClient(t, env.srv)
	uidA := ownerA.registerAndLogin(fmt.Sprintf("pay-a-%s@example.com", suffix), "Owner A", "StrongPass#1234")
	tenantA, storeA1 := ownerA.onboardTenant("Pay Iso A", "pay-ta-"+suffix, "Store A1", "pay-sa1", "USD")

	sA2Rec := ownerA.do(http.MethodPost, "/api/v1/tenants/"+tenantA+"/stores", map[string]any{
		"name": "Store A2", "slug": "pay-sa2", "currency_code": "USD", "time_zone": "UTC",
	}, true, nil)
	var sA2Out struct {
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(sA2Rec.Body.Bytes(), &sA2Out)
	storeA2 := sA2Out.Store.ID

	ownerB := newAPIClient(t, env.srv)
	uidB := ownerB.registerAndLogin(fmt.Sprintf("pay-b-%s@example.com", suffix), "Owner B", "StrongPass#1234")
	tenantB, _ := ownerB.onboardTenant("Pay Iso B", "pay-tb-"+suffix, "Store B1", "pay-sb1", "USD")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cleanupTenantsWithLedger(ctx, env.ownerDB, []string{tenantA, tenantB}, []string{uidA, uidB})
	})

	domA1 := fmt.Sprintf("paya1-%s.example", suffix)
	ownerA.registerAndVerifyDomain(storeA1, domA1, env.dns)
	hdrA1 := map[string]string{middleware.StoreIDHeader: storeA1}

	_ = ownerA.do(http.MethodPost, "/api/v1/payment-methods", map[string]any{
		"provider": "cod", "method_type": "cod", "display_name": "COD", "enabled": true,
	}, true, hdrA1)
	pRec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Watch", "slug": "watch", "status": "active",
		"product_type": "simple", "sku": "W-1", "price": "40.00", "initial_stock": 5,
	}, true, hdrA1)
	var pOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(pRec.Body.Bytes(), &pOut)

	guest := newAPIClient(t, env.srv)
	_ = guest.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": pOut.Product.ID, "quantity": 1}, false, map[string]string{"Host": domA1})
	_ = guest.do(http.MethodPost, "/api/v1/public/orders", checkoutPayload("cod"), false, map[string]string{"Host": domA1})

	payList := ownerA.do(http.MethodGet, "/api/v1/payments", nil, false, hdrA1)
	var payOut struct {
		Payments []payments.Payment `json:"payments"`
	}
	_ = json.Unmarshal(payList.Body.Bytes(), &payOut)
	codPayID := payOut.Payments[0].ID

	// Cross-store & Cross-tenant payment isolation.
	if rec := ownerA.do(http.MethodGet, "/api/v1/payments/"+codPayID, nil, false, map[string]string{middleware.StoreIDHeader: storeA2}); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-store GET payment returned %d, want 404", rec.Code)
	}
	if rec := ownerB.do(http.MethodGet, "/api/v1/payments/"+codPayID, nil, false, hdrA1); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant GET payment returned %d, want 403", rec.Code)
	}

	// Verify FORCE RLS and fail-closed unscoped runtimeDB reads on payment_methods, payments, payment_events.
	ctx := context.Background()
	for _, tbl := range []string{"payment_methods", "payments", "payment_events"} {
		var rlsEnabled, forceRLS bool
		_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE relname = $1`, tbl).Scan(&rlsEnabled, &forceRLS)
		if !rlsEnabled || !forceRLS {
			t.Fatalf("table %s missing FORCE RLS", tbl)
		}
		var cnt int
		if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.`+tbl).Scan(&cnt); err != nil {
			t.Fatalf("unscoped select %s failed unexpectedly: %v", tbl, err)
		}
		if cnt != 0 {
			t.Fatalf("expected 0 visible rows in %s without tenant context, got %d", tbl, cnt)
		}
	}

	// Verified Webhook Processing Boundary test: seed a stripe-provider payment directly as ownerDB to test
	// signature rejection, amount mismatch rejection, valid processing, and event_reference idempotency!
	var ordID, stripePayID string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.orders WHERE store_id = $1::uuid LIMIT 1`, storeA1).Scan(&ordID)
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.payments (tenant_id, store_id, order_id, provider, payment_method, amount, currency_code, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'stripe', 'card', 40.00, 'USD', 'pending')
		RETURNING id::text`, tenantA, storeA1, ordID).Scan(&stripePayID); err != nil {
		t.Fatalf("seed stripe test payment failed: %v", err)
	}

	sign := func(body []byte, secret string) map[string]string {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		return map[string]string{"X-Signature": hex.EncodeToString(mac.Sum(nil))}
	}
	secret := "whsec_integration_test_secret"

	// Bad signature rejected.
	badEvt, _ := json.Marshal(payments.NormalizedWebhookEvent{
		EventReference: "evt_bad", PaymentID: stripePayID, Amount: "40.00", CurrencyCode: "USD", Status: payments.PaymentStatusPaid,
	})
	if _, _, err := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantA, storeA1, "stripe", badEvt, map[string]string{"X-Signature": "wrong"}, secret); !errors.Is(err, payments.ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}

	// Mismatched amount rejected (40.00 order vs 10.00 reported).
	mismatchEvt, _ := json.Marshal(payments.NormalizedWebhookEvent{
		EventReference: "evt_mismatch", PaymentID: stripePayID, Amount: "10.00", CurrencyCode: "USD", Status: payments.PaymentStatusPaid,
	})
	if _, _, err := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantA, storeA1, "stripe", mismatchEvt, sign(mismatchEvt, secret), secret); !errors.Is(err, payments.ErrAmountMismatch) {
		t.Fatalf("expected ErrAmountMismatch, got %v", err)
	}

	// Valid webhook updates payment + order status and records event_reference idempotently on replay.
	validEvt, _ := json.Marshal(payments.NormalizedWebhookEvent{
		EventReference:         "evt_paid_001",
		EventType:              "stripe.payment_intent.succeeded",
		PaymentID:              stripePayID,
		ProviderTransactionRef: "pi_test_123456",
		Amount:                 "40.00",
		CurrencyCode:           "USD",
		Status:                 payments.PaymentStatusPaid,
	})
	paidPay, replayed, err := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantA, storeA1, "stripe", validEvt, sign(validEvt, secret), secret)
	if err != nil || replayed || paidPay.Status != payments.PaymentStatusPaid || *paidPay.ProviderTransactionRef != "pi_test_123456" {
		t.Fatalf("ProcessVerifiedWebhook(valid) = (%+v, replayed=%v, err=%v)", paidPay, replayed, err)
	}

	// Replay same event_reference -> idempotent no-op!
	replayedPay, isReplay, err := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantA, storeA1, "stripe", validEvt, sign(validEvt, secret), secret)
	if err != nil || !isReplay || replayedPay.Status != payments.PaymentStatusPaid || len(replayedPay.Events) != 1 {
		t.Fatalf("ProcessVerifiedWebhook(replay) = (%+v, replayed=%v, err=%v)", replayedPay, isReplay, err)
	}
}

// cleanupTenantsWithLedger removes test fixtures strictly using ownerDB in isolated test DB.
// Production arbah_app has no DELETE grant and cannot disable the immutability trigger.
func cleanupTenantsWithLedger(ctx context.Context, ownerDB *database.DB, tenantIDs, userIDs []string) {
	tx, err := ownerDB.Pool().Begin(ctx)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `ALTER TABLE public.payment_transactions DISABLE TRIGGER trg_payment_transactions_immutability`); err != nil {
		return
	}
	for _, tid := range tenantIDs {
		_, _ = tx.Exec(ctx, `DELETE FROM public.payment_transactions WHERE tenant_id = $1::uuid`, tid)
	}
	if _, err := tx.Exec(ctx, `ALTER TABLE public.payment_transactions ENABLE TRIGGER trg_payment_transactions_immutability`); err != nil {
		return
	}
	for _, tid := range tenantIDs {
		_, _ = tx.Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tid)
		_, _ = tx.Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tid)
	}
	for _, uid := range userIDs {
		_, _ = tx.Exec(ctx, `DELETE FROM public.users WHERE id = $1::uuid`, uid)
	}
	_ = tx.Commit(ctx)
}

func TestFinancialLedgerReconciliationAndConcurrencyIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	ownerA := newAPIClient(t, env.srv)
	uidA := ownerA.registerAndLogin(fmt.Sprintf("led-a-%s@example.com", suffix), "Ledger Owner A", "StrongPass#1234")
	tenantA, storeA := ownerA.onboardTenant("Ledger Co A", "led-ta-"+suffix, "Store A", "led-sa", "TND")

	staffA := newAPIClient(t, env.srv)
	staffEmail := fmt.Sprintf("led-staff-%s@example.com", suffix)
	staffUID := staffA.registerAndLogin(staffEmail, "Ledger Staff", "StrongPass#1234")

	ownerB := newAPIClient(t, env.srv)
	uidB := ownerB.registerAndLogin(fmt.Sprintf("led-b-%s@example.com", suffix), "Ledger Owner B", "StrongPass#1234")
	tenantB, _ := ownerB.onboardTenant("Ledger Co B", "led-tb-"+suffix, "Store B", "led-sb", "TND")

	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cleanupTenantsWithLedger(cctx, env.ownerDB, []string{tenantA, tenantB}, []string{uidA, staffUID, uidB})
	})

	hdrA := map[string]string{middleware.StoreIDHeader: storeA}
	invRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA+"/members", map[string]any{"email": staffEmail, "role": "staff"}, true, hdrA)
	var invOut struct {
		InviteToken string `json:"invite_token"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &invOut)
	if r := staffA.do(http.MethodPost, "/api/v1/invitations/accept", map[string]any{"token": invOut.InviteToken}, true, nil); r.Code != http.StatusOK {
		t.Fatalf("accept staff invite failed: %d %s", r.Code, r.Body.String())
	}

	domA := fmt.Sprintf("ledger-%s.example", suffix)
	ownerA.registerAndVerifyDomain(storeA, domA, env.dns)
	hostHdr := map[string]string{"Host": domA}

	_ = ownerA.do(http.MethodPost, "/api/v1/payment-methods", map[string]any{
		"provider": "cod", "method_type": "cod", "display_name": "COD", "enabled": true,
	}, true, hdrA)
	prodRec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Helmet", "slug": "helmet", "status": "active",
		"product_type": "simple", "sku": "HLM-1", "price": "100.00", "initial_stock": 20,
	}, true, hdrA)
	var prodOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(prodRec.Body.Bytes(), &prodOut)

	placeCODOrder := func() (orderID, payID string) {
		g := newAPIClient(t, env.srv)
		_ = g.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodOut.Product.ID, "quantity": 1}, false, hostHdr)
		oRec := g.do(http.MethodPost, "/api/v1/public/orders", checkoutPayload("cod"), false, hostHdr)
		if oRec.Code != http.StatusCreated {
			t.Fatalf("create order failed: %d %s", oRec.Code, oRec.Body.String())
		}
		var oOut struct {
			Order orders.PublicOrder `json:"order"`
		}
		_ = json.Unmarshal(oRec.Body.Bytes(), &oOut)
		var oid, pid string
		if err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT o.id::text, p.id::text
			FROM public.orders o
			INNER JOIN public.payments p ON p.order_id = o.id
			WHERE o.store_id = $1::uuid AND o.order_number = $2`,
			storeA, oOut.Order.OrderNumber,
		).Scan(&oid, &pid); err != nil {
			t.Fatalf("lookup payment for %q failed: %v", oOut.Order.OrderNumber, err)
		}
		return oid, pid
	}

	// 1. FORCE RLS & fail-closed unscoped read on payment_transactions.
	var rlsEnabled, forceRLS bool
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE relname = 'payment_transactions'`).Scan(&rlsEnabled, &forceRLS)
	if !rlsEnabled || !forceRLS {
		t.Fatalf("payment_transactions missing FORCE RLS")
	}
	var unscopedCnt int
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.payment_transactions`).Scan(&unscopedCnt); err != nil {
		t.Fatalf("unscoped select failed: %v", err)
	}
	if unscopedCnt != 0 {
		t.Fatalf("expected 0 unscoped rows in payment_transactions, got %d", unscopedCnt)
	}

	// 2. COD confirmation creates exactly one immutable collection tx; idempotent retry succeeds cleanly.
	ord1ID, pay1ID := placeCODOrder()
	idempCOD := map[string]string{middleware.StoreIDHeader: storeA, "Idempotency-Key": "cod-k-" + suffix}
	if rec := staffA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/confirm-cod-collection", map[string]any{"note": "Courier collected"}, true, idempCOD); rec.Code != http.StatusOK {
		t.Fatalf("confirm-cod-collection failed: %d %s", rec.Code, rec.Body.String())
	}
	// Replay with identical Idempotency-Key -> 200 OK idempotently!
	if rec := staffA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/confirm-cod-collection", map[string]any{"note": "Courier collected"}, true, idempCOD); rec.Code != http.StatusOK {
		t.Fatalf("idempotent confirm-cod-collection replay failed: %d %s", rec.Code, rec.Body.String())
	}
	var collTxID string
	var collCount int
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*), MIN(id::text) FROM public.payment_transactions WHERE payment_id = $1::uuid AND transaction_type = 'collection' AND status = 'succeeded'`, pay1ID).Scan(&collCount, &collTxID); err != nil || collCount != 1 {
		t.Fatalf("expected 1 succeeded collection tx, got count=%d err=%v", collCount, err)
	}

	// 3. Database immutability check: arbah_app cannot DELETE or UPDATE succeeded transaction!
	errDel := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantA, StoreID: storeA}, func(ctx context.Context, tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `DELETE FROM public.payment_transactions WHERE id = $1::uuid`, collTxID)
		return e
	})
	if errDel == nil {
		t.Fatalf("expected DELETE on payment_transactions to be blocked for arbah_app")
	}
	errUpd := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantA, StoreID: storeA}, func(ctx context.Context, tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE public.payment_transactions SET amount = 1.00 WHERE id = $1::uuid`, collTxID)
		return e
	})
	if errUpd == nil {
		t.Fatalf("expected UPDATE on terminal payment_transactions row to be blocked")
	}

	// 4. Composite FK prevents attaching payment1's transaction to order2!
	ord2ID, pay2ID := placeCODOrder()
	_, fkErr := env.ownerDB.Pool().Exec(ctx, `
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id, transaction_type, status, direction,
			amount, currency_code, provider, idempotency_key, occurred_at
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'fee', 'succeeded', 'outflow', 1.00, 'TND', 'cod', $5, NOW())`,
		tenantA, storeA, pay1ID, ord2ID, "fk-bad-"+suffix,
	)
	if fkErr == nil {
		t.Fatalf("expected composite FK error attaching payment1 to order2")
	}

	// 5. Staff RBAC & cross-tenant isolation on ledger & reconciliation routes.
	if r := staffA.do(http.MethodGet, "/api/v1/admin/payments/transactions", nil, false, hdrA); r.Code != http.StatusForbidden {
		t.Fatalf("staff GET transactions = %d, want 403", r.Code)
	}
	if r := staffA.do(http.MethodGet, "/api/v1/admin/payments/reconciliation", nil, false, hdrA); r.Code != http.StatusForbidden {
		t.Fatalf("staff GET reconciliation = %d, want 403", r.Code)
	}
	if r := ownerB.do(http.MethodGet, "/api/v1/admin/payments/transactions/"+collTxID, nil, false, hdrA); r.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant GET transaction = %d, want 403", r.Code)
	}

	// 6. Concurrent partial refunds competing for 100.00 collected balance: 3 x 40.00 -> exactly 2 succeed, 1 conflicts!
	var refOK, refConflict atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			h := map[string]string{middleware.StoreIDHeader: storeA, "Idempotency-Key": fmt.Sprintf("ref-race-%s-%d", suffix, idx)}
			r := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/refunds", map[string]any{
				"amount": "40.00", "reason": "partial return",
			}, true, h)
			switch r.Code {
			case http.StatusOK:
				refOK.Add(1)
			case http.StatusConflict:
				refConflict.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if refOK.Load() != 2 || refConflict.Load() != 1 {
		t.Fatalf("concurrent partial refunds = (ok=%d conflict=%d), want (2, 1)", refOK.Load(), refConflict.Load())
	}

	// 7. Pending refund blocks spending remaining 20.00!
	_, errPend := env.ownerDB.Pool().Exec(ctx, `
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id, transaction_type, status, direction,
			amount, currency_code, provider, idempotency_key, occurred_at
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'refund', 'pending', 'outflow', 15.00, 'TND', 'cod', $5, NOW())`,
		tenantA, storeA, pay1ID, ord1ID, "pend-ref-"+suffix,
	)
	if errPend != nil {
		t.Fatalf("seed pending refund failed: %v", errPend)
	}
	if r := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/refunds", map[string]any{
		"amount": "10.00", "reason": "exceeds remaining after pending",
	}, true, map[string]string{middleware.StoreIDHeader: storeA, "Idempotency-Key": "ref-over-pend-" + suffix}); r.Code != http.StatusConflict {
		t.Fatalf("expected 409 when pending refund leaves only 5.00, got %d %s", r.Code, r.Body.String())
	}

	// 8. Fee & manual reasoned adjustment (blank reason rejected 400).
	if r := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/adjustments", map[string]any{
		"direction": "inflow", "amount": "5.00", "reason": "  ", "idempotency_key": "adj-blank-" + suffix,
	}, true, hdrA); r.Code != http.StatusBadRequest {
		t.Fatalf("blank adjustment reason = %d, want 400", r.Code)
	}
	if r := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/adjustments", map[string]any{
		"direction": "inflow", "amount": "5.00", "reason": "rounding correction", "idempotency_key": "adj-ok-" + suffix,
	}, true, hdrA); r.Code != http.StatusCreated {
		t.Fatalf("valid adjustment = %d %s, want 201", r.Code, r.Body.String())
	}
	if r := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/fees", map[string]any{
		"amount": "2.50", "note": "gateway fee", "idempotency_key": "fee-ok-" + suffix,
	}, true, hdrA); r.Code != http.StatusCreated {
		t.Fatalf("valid fee = %d %s, want 201", r.Code, r.Body.String())
	}

	// 9. Reversal against remaining 5.00 (100 collected - 80 refunded - 15 pending refund = 5.00 remaining).
	// Attempting 10.00 reversal MUST fail (LEDGER-001)!
	if rOver := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/reversals", map[string]any{
		"related_transaction_id": collTxID, "amount": "10.00", "reason": "exceeds remaining",
		"idempotency_key": "rev-over-" + suffix,
	}, true, hdrA); rOver.Code != http.StatusConflict {
		t.Fatalf("expected 409 for reversal exceeding remaining 5.00, got %d %s", rOver.Code, rOver.Body.String())
	}
	revRec := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/reversals", map[string]any{
		"related_transaction_id": collTxID, "amount": "5.00", "reason": "partial chargeback",
		"idempotency_key": "rev-1-" + suffix,
	}, true, hdrA)
	if revRec.Code != http.StatusCreated {
		t.Fatalf("record reversal failed: %d %s", revRec.Code, revRec.Body.String())
	}
	if r := ownerA.do(http.MethodPost, "/api/v1/admin/payments/"+pay1ID+"/reversals", map[string]any{
		"related_transaction_id": collTxID, "amount": "5.00", "reason": "second chargeback",
		"idempotency_key": "rev-2-" + suffix,
	}, true, hdrA); r.Code != http.StatusConflict {
		t.Fatalf("duplicate reversal = %d, want 409", r.Code)
	}
	var origStatus string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT status FROM public.payment_transactions WHERE id = $1::uuid`, collTxID).Scan(&origStatus)
	if origStatus != "succeeded" {
		t.Fatalf("original collection mutated to %q, must stay immutable 'succeeded'", origStatus)
	}

	// 10. Collection vs cancellation race on order2: exactly one valid state wins!
	var raceCancelOK, raceConfirmOK atomic.Int32
	wg.Add(2)
	go func() {
		defer wg.Done()
		r := ownerA.do(http.MethodPost, "/api/v1/orders/"+ord2ID+"/cancel", map[string]any{"reason": "race cancel"}, true, hdrA)
		if r.Code == http.StatusOK {
			raceCancelOK.Add(1)
		}
	}()
	go func() {
		defer wg.Done()
		r := staffA.do(http.MethodPost, "/api/v1/payments/"+pay2ID+"/confirm-cod", map[string]any{"note": "race confirm"}, true, hdrA)
		if r.Code == http.StatusOK {
			raceConfirmOK.Add(1)
		}
	}()
	wg.Wait()
	if raceCancelOK.Load()+raceConfirmOK.Load() == 0 {
		t.Fatalf("neither cancel nor confirm succeeded in race")
	}

	// 11. Concurrent duplicate webhook deliveries for a stripe payment -> 1 collection tx & failed attempt never counts.
	var ord3ID, stripePayID string
	ord3ID, _ = placeCODOrder()
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.payments (tenant_id, store_id, order_id, provider, payment_method, amount, currency_code, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'stripe', 'card', 100.00, 'TND', 'pending')
		RETURNING id::text`, tenantA, storeA, ord3ID).Scan(&stripePayID); err != nil {
		t.Fatalf("seed stripe pay failed: %v", err)
	}
	sign := func(body []byte, secret string) map[string]string {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		return map[string]string{"X-Signature": hex.EncodeToString(mac.Sum(nil))}
	}
	whSecret := "whsec_ledger_race"
	failEvt, _ := json.Marshal(payments.NormalizedWebhookEvent{
		EventReference: "evt_fail_" + suffix, PaymentID: stripePayID, Amount: "100.00", CurrencyCode: "TND", Status: payments.PaymentStatusFailed,
	})
	if _, _, err := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantA, storeA, "stripe", failEvt, sign(failEvt, whSecret), whSecret); err != nil {
		t.Fatalf("failed attempt webhook error: %v", err)
	}
	paidEvt, _ := json.Marshal(payments.NormalizedWebhookEvent{
		EventReference: "evt_paid_race_" + suffix, PaymentID: stripePayID, ProviderTransactionRef: "pi_race_" + suffix,
		Amount: "100.00", CurrencyCode: "TND", Status: payments.PaymentStatusPaid, FeeAmount: "3.00",
	})
	var whOK, whReplay atomic.Int32
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, rep, err := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantA, storeA, "stripe", paidEvt, sign(paidEvt, whSecret), whSecret)
			if err != nil {
				t.Errorf("concurrent webhook error: %v", err)
				return
			}
			if rep {
				whReplay.Add(1)
			} else {
				whOK.Add(1)
			}
		}()
	}
	wg.Wait()
	if whOK.Load() != 1 || whReplay.Load() != 3 {
		t.Fatalf("concurrent webhooks = (new=%d replay=%d), want (1, 3)", whOK.Load(), whReplay.Load())
	}

	// 12. Reconciliation report verifies exact net cash math (zero discrepancy for active ledger math).
	recResp := ownerA.do(http.MethodGet, "/api/v1/admin/payments/reconciliation", nil, false, hdrA)
	if recResp.Code != http.StatusOK {
		t.Fatalf("reconciliation failed: %d %s", recResp.Code, recResp.Body.String())
	}
	var recOut struct {
		Reconciliation payments.ReconciliationReport `json:"reconciliation"`
	}
	if err := json.Unmarshal(recResp.Body.Bytes(), &recOut); err != nil {
		t.Fatalf("decode reconciliation failed: %v", err)
	}
	if recOut.Reconciliation.Summary.TotalRefunds != "80.00" ||
		recOut.Reconciliation.Summary.TotalReversals != "5.00" ||
		recOut.Reconciliation.Summary.TotalFees != "5.50" ||
		recOut.Reconciliation.Summary.PendingRefunds != "15.00" ||
		recOut.Reconciliation.Summary.TotalAdjustmentsInflow != "5.00" {
		t.Fatalf("unexpected reconciliation summary: %+v", recOut.Reconciliation.Summary)
	}
}

func TestAuditRemediationInvariantsAndSecurityIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	ctx := context.Background()
	suf := fmt.Sprintf("%d", time.Now().UnixNano())

	owner := newAPIClient(t, env.srv)
	uid := owner.registerAndLogin(fmt.Sprintf("rem-%s@example.com", suf), "Rem Owner", "StrongPass#1234")
	tenantID, storeID := owner.onboardTenant("Rem Co", "rem-t-"+suf, "Rem Store", "rem-s", "TND")
	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cleanupTenantsWithLedger(cctx, env.ownerDB, []string{tenantID}, []string{uid})
	})

	hdr := map[string]string{middleware.StoreIDHeader: storeID}
	dom := fmt.Sprintf("rem-%s.example", suf)
	owner.registerAndVerifyDomain(storeID, dom, env.dns)
	hostHdr := map[string]string{"Host": dom}

	_ = owner.do(http.MethodPost, "/api/v1/payment-methods", map[string]any{
		"provider": "cod", "method_type": "cod", "display_name": "COD", "enabled": true,
	}, true, hdr)
	prodRec := owner.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name": "Boot", "slug": "boot", "status": "active",
		"product_type": "simple", "sku": "BT-1", "price": "100.00", "initial_stock": 50,
	}, true, hdr)
	var prodOut struct {
		Product catalog.Product `json:"product"`
	}
	_ = json.Unmarshal(prodRec.Body.Bytes(), &prodOut)

	newOrder := func() (oid, pid string) {
		g := newAPIClient(t, env.srv)
		_ = g.do(http.MethodPost, "/api/v1/public/cart/items", map[string]any{"product_id": prodOut.Product.ID, "quantity": 1}, false, hostHdr)
		oRec := g.do(http.MethodPost, "/api/v1/public/orders", checkoutPayload("cod"), false, hostHdr)
		if oRec.Code != http.StatusCreated {
			t.Fatalf("create order failed: %d %s", oRec.Code, oRec.Body.String())
		}
		var oOut struct {
			Order orders.PublicOrder `json:"order"`
		}
		_ = json.Unmarshal(oRec.Body.Bytes(), &oOut)
		if err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT o.id::text, p.id::text
			FROM public.orders o JOIN public.payments p ON p.order_id = o.id
			WHERE o.store_id = $1::uuid AND o.order_number = $2`,
			storeID, oOut.Order.OrderNumber,
		).Scan(&oid, &pid); err != nil {
			t.Fatalf("lookup order/payment failed: %v", err)
		}
		return
	}
	newPaidCOD := func(tag string) (oid, pid, collTxID string) {
		oid, pid = newOrder()
		r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid+"/confirm-cod-collection", map[string]any{"note": tag}, true, hdr)
		if r.Code != http.StatusOK {
			t.Fatalf("confirm cod failed: %d %s", r.Code, r.Body.String())
		}
		_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.payment_transactions WHERE payment_id=$1::uuid AND transaction_type='collection' AND status='succeeded'`, pid).Scan(&collTxID)
		return
	}

	// 1. LEDGER-001: Refund 60 -> Reversal 100 MUST fail (409); Reversal 40 MUST succeed (201) -> remaining 0.00!
	_, pid1, coll1 := newPaidCOD("l1-seq")
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid1+"/refunds", map[string]any{"amount": "60.00", "reason": "partial", "idempotency_key": "l1-r60-" + suf}, true, hdr); r.Code != http.StatusOK {
		t.Fatalf("refund 60 failed: %d %s", r.Code, r.Body.String())
	}
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid1+"/reversals", map[string]any{"related_transaction_id": coll1, "amount": "100.00", "reason": "over", "idempotency_key": "l1-rev100-" + suf}, true, hdr); r.Code != http.StatusConflict {
		t.Fatalf("LEDGER-001 refund 60 then reversal 100 = %d, want 409 (%s)", r.Code, r.Body.String())
	}
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid1+"/reversals", map[string]any{"related_transaction_id": coll1, "amount": "40.00", "reason": "exact rem", "idempotency_key": "l1-rev40-" + suf}, true, hdr); r.Code != http.StatusCreated {
		t.Fatalf("refund 60 then reversal 40 = %d, want 201 (%s)", r.Code, r.Body.String())
	}
	p1Get := owner.do(http.MethodGet, "/api/v1/payments/"+pid1, nil, false, hdr)
	var p1Out struct {
		Payment payments.Payment `json:"payment"`
	}
	_ = json.Unmarshal(p1Get.Body.Bytes(), &p1Out)
	if p1Out.Payment.RemainingRefundableAmount != "0.00" || p1Out.Payment.EffectivePaymentState != "refunded_and_reversed" || p1Out.Payment.ReversedAmount != "40.00" {
		t.Fatalf("unexpected payment1 derived state: %+v", p1Out.Payment)
	}

	// 2. LEDGER-001: Pending refund 60 blocks reversal 60; Pending reversal 60 blocks refund 60!
	oid2, pid2, coll2 := newPaidCOD("l1-pend-ref")
	_, err := env.ownerDB.Pool().Exec(ctx, `
		INSERT INTO public.payment_transactions (tenant_id, store_id, payment_id, order_id, transaction_type, status, direction, amount, currency_code, provider, idempotency_key, occurred_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'refund', 'pending', 'outflow', 60.00, 'TND', 'cod', $5, NOW())`,
		tenantID, storeID, pid2, oid2, "l1-pr-"+suf)
	if err != nil {
		t.Fatalf("seed pending refund failed: %v", err)
	}
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid2+"/reversals", map[string]any{"related_transaction_id": coll2, "amount": "60.00", "reason": "blocked", "idempotency_key": "l1-prev60-" + suf}, true, hdr); r.Code != http.StatusConflict {
		t.Fatalf("pending refund 60 then reversal 60 = %d, want 409", r.Code)
	}

	oid3, pid3, coll3 := newPaidCOD("l1-pend-rev")
	_, err = env.ownerDB.Pool().Exec(ctx, `
		INSERT INTO public.payment_transactions (tenant_id, store_id, payment_id, order_id, transaction_type, status, direction, amount, currency_code, provider, idempotency_key, related_transaction_id, occurred_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'reversal', 'pending', 'outflow', 60.00, 'TND', 'cod', $5, $6::uuid, NOW())`,
		tenantID, storeID, pid3, oid3, "l1-prev-"+suf, coll3)
	if err != nil {
		t.Fatalf("seed pending reversal failed: %v", err)
	}
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid3+"/refunds", map[string]any{"amount": "60.00", "reason": "blocked", "idempotency_key": "l1-pr60-" + suf}, true, hdr); r.Code != http.StatusConflict {
		t.Fatalf("pending reversal 60 then refund 60 = %d, want 409", r.Code)
	}

	// 3. LEDGER-001: Barrier-synchronized concurrent Refund 60 + Reversal 60 -> EXACTLY ONE succeeds!
	_, pid4, coll4 := newPaidCOD("l1-race-60-60")
	barrier1 := make(chan struct{})
	var wg sync.WaitGroup
	var ok1, cf1 atomic.Int32
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-barrier1
		r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid4+"/refunds", map[string]any{"amount": "60.00", "reason": "race", "idempotency_key": "r60-" + suf}, true, hdr)
		if r.Code == http.StatusOK {
			ok1.Add(1)
		} else if r.Code == http.StatusConflict {
			cf1.Add(1)
		}
	}()
	go func() {
		defer wg.Done()
		<-barrier1
		r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid4+"/reversals", map[string]any{"related_transaction_id": coll4, "amount": "60.00", "reason": "race", "idempotency_key": "v60-" + suf}, true, hdr)
		if r.Code == http.StatusCreated {
			ok1.Add(1)
		} else if r.Code == http.StatusConflict {
			cf1.Add(1)
		}
	}()
	close(barrier1)
	wg.Wait()
	if ok1.Load() != 1 || cf1.Load() != 1 {
		t.Fatalf("concurrent refund 60 + reversal 60 = (ok=%d conflict=%d), want (1, 1)", ok1.Load(), cf1.Load())
	}

	// 4. LEDGER-001: Barrier-synchronized concurrent Refund 60 + Reversal 40 -> BOTH succeed (sum=100)!
	_, pid5, coll5 := newPaidCOD("l1-race-60-40")
	barrier2 := make(chan struct{})
	var ok2 atomic.Int32
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-barrier2
		if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid5+"/refunds", map[string]any{"amount": "60.00", "reason": "race", "idempotency_key": "r60b-" + suf}, true, hdr); r.Code == http.StatusOK {
			ok2.Add(1)
		}
	}()
	go func() {
		defer wg.Done()
		<-barrier2
		if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid5+"/reversals", map[string]any{"related_transaction_id": coll5, "amount": "40.00", "reason": "race", "idempotency_key": "v40b-" + suf}, true, hdr); r.Code == http.StatusCreated {
			ok2.Add(1)
		}
	}()
	close(barrier2)
	wg.Wait()
	if ok2.Load() != 2 {
		t.Fatalf("concurrent refund 60 + reversal 40 succeeded=%d, want 2", ok2.Load())
	}

	// 5. LEDGER-002: Cancelled paid order fully reversed -> outstanding_refund_amount == 0.00!
	oid6, pid6, coll6 := newPaidCOD("l2-cancel-rev")
	_ = owner.do(http.MethodPost, "/api/v1/orders/"+oid6+"/cancel", map[string]any{"reason": "cancel"}, true, hdr)
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pid6+"/reversals", map[string]any{"related_transaction_id": coll6, "amount": "100.00", "reason": "full rev", "idempotency_key": "l2-rev-" + suf}, true, hdr); r.Code != http.StatusCreated {
		t.Fatalf("full reversal failed: %d %s", r.Code, r.Body.String())
	}

	// 6. LEDGER-003: Legacy pre-ledger paid payment (created before earliest collection) + 2 partial refunds stays legacy info!
	oidLeg, pidLeg := newOrder()
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.payments SET status='paid', refunded_amount=0, created_at='2025-01-01T00:00:00Z' WHERE id=$1::uuid`, pidLeg)
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.orders SET payment_status='paid' WHERE id=$1::uuid`, oidLeg)
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pidLeg+"/refunds", map[string]any{"amount": "30.00", "reason": "legacy 1", "idempotency_key": "leg-r1-" + suf}, true, hdr); r.Code != http.StatusOK {
		t.Fatalf("legacy refund 1 failed: %d %s", r.Code, r.Body.String())
	}
	if r := owner.do(http.MethodPost, "/api/v1/admin/payments/"+pidLeg+"/refunds", map[string]any{"amount": "20.00", "reason": "legacy 2", "idempotency_key": "leg-r2-" + suf}, true, hdr); r.Code != http.StatusOK {
		t.Fatalf("legacy refund 2 failed: %d %s", r.Code, r.Body.String())
	}

	// Newly created paid payment AFTER earliest collection with missing collection -> MUST be high severity non-legacy!
	oidNewMiss, pidNewMiss := newOrder()
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.payments SET status='paid', refunded_amount=0, created_at=NOW() + interval '1 minute' WHERE id=$1::uuid`, pidNewMiss)
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.orders SET payment_status='paid' WHERE id=$1::uuid`, oidNewMiss)

	// 7. LEDGER-004: Direct SQL probes against hardened 00023 constraints/triggers!
	// 7a. collection + reversed rejected
	if _, e := env.ownerDB.Pool().Exec(ctx, `INSERT INTO public.payment_transactions (tenant_id, store_id, payment_id, order_id, transaction_type, status, direction, amount, currency_code, provider, idempotency_key, occurred_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'collection','reversed','inflow',100,'TND','cod',$5,NOW())`, tenantID, storeID, pidNewMiss, oidNewMiss, "bad-rev-"+suf); e == nil {
		t.Fatalf("LEDGER-004 expected collection+reversed rejected by CHECK")
	}
	// 7b. wrong currency rejected by composite FK
	if _, e := env.ownerDB.Pool().Exec(ctx, `INSERT INTO public.payment_transactions (tenant_id, store_id, payment_id, order_id, transaction_type, status, direction, amount, currency_code, provider, idempotency_key, occurred_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'fee','succeeded','outflow',1,'USD','cod',$5,NOW())`, tenantID, storeID, pid1, oid2, "bad-cur-"+suf); e == nil {
		t.Fatalf("LEDGER-004 expected wrong currency rejected by FK")
	}
	// 7c. reversal of fee rejected by validate_payment_transaction_related trigger
	var feeID string
	_ = env.ownerDB.Pool().QueryRow(ctx, `INSERT INTO public.payment_transactions (tenant_id, store_id, payment_id, order_id, transaction_type, status, direction, amount, currency_code, provider, idempotency_key, occurred_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'fee','succeeded','outflow',1,'TND','cod',$5,NOW()) RETURNING id::text`, tenantID, storeID, pid2, oid2, "fee-t-"+suf).Scan(&feeID)
	if _, e := env.ownerDB.Pool().Exec(ctx, `INSERT INTO public.payment_transactions (tenant_id, store_id, payment_id, order_id, transaction_type, status, direction, amount, currency_code, provider, idempotency_key, related_transaction_id, occurred_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'reversal','succeeded','outflow',1,'TND','cod',$5,$6::uuid,NOW())`, tenantID, storeID, pid2, oid2, "bad-rev-fee-"+suf, feeID); e == nil {
		t.Fatalf("LEDGER-004 expected reversal of fee rejected by trigger")
	}
	// 7d. pending row in-place edit without finalizing status rejected
	var pendID string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.payment_transactions WHERE idempotency_key=$1`, "l1-pr-"+suf).Scan(&pendID)
	if _, e := env.ownerDB.Pool().Exec(ctx, `UPDATE public.payment_transactions SET reason='tampered' WHERE id=$1::uuid`, pendID); e == nil {
		t.Fatalf("LEDGER-004 expected pending reason/in-place edit rejected by trigger")
	}
	if _, e := env.ownerDB.Pool().Exec(ctx, `UPDATE public.payment_transactions SET metadata='{"x":1}'::jsonb WHERE id=$1::uuid`, pendID); e == nil {
		t.Fatalf("LEDGER-004 expected pending in-place metadata edit rejected by trigger")
	}

	// 8. LEDGER-005: Webhook refund_pending validates remaining balance & releases on paid return!
	oidWH, _ := newOrder()
	var payWH string
	_ = env.ownerDB.Pool().QueryRow(ctx, `INSERT INTO public.payments (tenant_id, store_id, order_id, provider, payment_method, amount, currency_code, status) VALUES ($1::uuid,$2::uuid,$3::uuid,'stripe','card',100.00,'TND','pending') RETURNING id::text`, tenantID, storeID, oidWH).Scan(&payWH)
	sign := func(body []byte, secret string) map[string]string {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		return map[string]string{"X-Signature": hex.EncodeToString(mac.Sum(nil))}
	}
	whSecret := "whsec_rem_test"
	paidB, _ := json.Marshal(payments.NormalizedWebhookEvent{EventReference: "wh-p-" + suf, PaymentID: payWH, Amount: "100.00", CurrencyCode: "TND", Status: payments.PaymentStatusPaid})
	if _, _, e := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantID, storeID, "stripe", paidB, sign(paidB, whSecret), whSecret); e != nil {
		t.Fatalf("wh paid failed: %v", e)
	}
	// Oversized pending refund (120 > 100) MUST fail!
	overPendB, _ := json.Marshal(payments.NormalizedWebhookEvent{EventReference: "wh-rp-over-" + suf, PaymentID: payWH, Amount: "100.00", RefundAmount: "120.00", CurrencyCode: "TND", Status: payments.PaymentStatusRefundPending})
	if _, _, e := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantID, storeID, "stripe", overPendB, sign(overPendB, whSecret), whSecret); !errors.Is(e, payments.ErrConflict) {
		t.Fatalf("LEDGER-005 oversized refund_pending error = %v, want ErrConflict", e)
	}
	// Valid pending refund 60 -> succeeds, replay -> no duplicate, then paid return releases it!
	pendB, _ := json.Marshal(payments.NormalizedWebhookEvent{EventReference: "wh-rp60-" + suf, PaymentID: payWH, Amount: "100.00", RefundAmount: "60.00", CurrencyCode: "TND", Status: payments.PaymentStatusRefundPending})
	if _, _, e := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantID, storeID, "stripe", pendB, sign(pendB, whSecret), whSecret); e != nil {
		t.Fatalf("valid refund_pending failed: %v", e)
	}
	if _, rep, e := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantID, storeID, "stripe", pendB, sign(pendB, whSecret), whSecret); e != nil || !rep {
		t.Fatalf("duplicate refund_pending expected replay, got rep=%v err=%v", rep, e)
	}
	failRefB, _ := json.Marshal(payments.NormalizedWebhookEvent{EventReference: "wh-rf-fail-" + suf, PaymentID: payWH, Amount: "100.00", CurrencyCode: "TND", Status: payments.PaymentStatusPaid})
	if _, _, e := env.paymentsSvc.ProcessVerifiedWebhook(ctx, tenantID, storeID, "stripe", failRefB, sign(failRefB, whSecret), whSecret); e != nil {
		t.Fatalf("release pending refund failed: %v", e)
	}

	// 9. LEDGER-006: Seed stuck pending tx (10 days old) + check reconciliation report.
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.payment_transactions SET created_at = NOW() - interval '10 days' WHERE id=$1::uuid`, pendID)
	// Wait: trigger blocks UPDATE on created_at! Use fresh INSERT with backdated created_at to test stuck pending detection cleanly.
	_, _ = env.ownerDB.Pool().Exec(ctx, `INSERT INTO public.payment_transactions (tenant_id, store_id, payment_id, order_id, transaction_type, status, direction, amount, currency_code, provider, idempotency_key, occurred_at, created_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'refund','pending','outflow',1.00,'TND','cod',$5,NOW()-interval '10 days',NOW()-interval '10 days')`, tenantID, storeID, pid3, oid3, "stuck-ref-"+suf)

	recResp := owner.do(http.MethodGet, "/api/v1/admin/payments/reconciliation", nil, false, hdr)
	var recOut struct {
		Reconciliation payments.ReconciliationReport `json:"reconciliation"`
	}
	_ = json.Unmarshal(recResp.Body.Bytes(), &recOut)
	if recOut.Reconciliation.Summary.OutstandingRefundAmount != "0.00" {
		t.Fatalf("LEDGER-002 expected outstanding_refund_amount=0.00 after full reversal, got %s", recOut.Reconciliation.Summary.OutstandingRefundAmount)
	}
	var sawLegacyInfo, sawNewHigh, sawStuck bool
	for _, f := range recOut.Reconciliation.Findings {
		if f.PaymentID != nil && *f.PaymentID == pidLeg && f.AnomalyType == payments.AnomalyPaidWithoutCollectionTx && f.Legacy && f.Severity == "info" {
			sawLegacyInfo = true
		}
		if f.PaymentID != nil && *f.PaymentID == pidNewMiss && f.AnomalyType == payments.AnomalyPaidWithoutCollectionTx && !f.Legacy && f.Severity == "high" {
			sawNewHigh = true
		}
		if f.AnomalyType == payments.AnomalyStuckPendingTransaction && f.Severity == "medium" {
			sawStuck = true
		}
	}
	if !sawLegacyInfo {
		t.Fatalf("LEDGER-003 expected refunded legacy payment to remain legacy=true severity=info; findings=%+v", recOut.Reconciliation.Findings)
	}
	if !sawNewHigh {
		t.Fatalf("LEDGER-003 expected new paid payment missing collection to be legacy=false severity=high; findings=%+v", recOut.Reconciliation.Findings)
	}
	if !sawStuck {
		t.Fatalf("LEDGER-006 expected stuck_pending_transaction finding; findings=%+v", recOut.Reconciliation.Findings)
	}
}
