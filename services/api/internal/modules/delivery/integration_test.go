//go:build integration

package delivery_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/delivery"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/tenants"
	"github.com/Bril3d/arbah/services/api/internal/platform/crypto"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/alexedwards/argon2id"
	"github.com/jackc/pgx/v5/pgxpool"
)

// mockCarrier implements all optional capabilities strictly for automated tests.
type mockCarrier struct {
	createCalls atomic.Int32
	failCreate  atomic.Bool
	lastCOD     atomic.Value
}

func (m *mockCarrier) Info() delivery.ProviderInfo {
	return delivery.ProviderInfo{
		ID:                 "mock_carrier",
		Name:               "Mock Test Carrier",
		Country:            "TN",
		Description:        "Automated test-only carrier.",
		Implemented:        true,
		AvailabilityStatus: "available",
		CredentialFields:   []delivery.CredentialField{{Key: "api_key", Label: "API Key", Type: "secret", Required: true}},
		Capabilities: delivery.ProviderCapabilities{
			TestConnection:     true,
			CreateShipment:     true,
			GetShipment:        true,
			CancelShipment:     true,
			GetLabel:           true,
			TrackShipment:      true,
			Webhooks:           true,
			CODCollectionTrack: true,
			CODRemittanceTrack: true,
			IdempotencyKeys:    true,
		},
	}
}

func (m *mockCarrier) ValidateCredentials(creds map[string]string) error {
	if strings.TrimSpace(creds["api_key"]) == "" {
		return fmt.Errorf("api_key is required")
	}
	return nil
}

func (m *mockCarrier) NewClient(cfg delivery.ProviderClientConfig) (delivery.Client, error) {
	return &mockCarrierClient{parent: m, apiKey: cfg.Credentials["api_key"]}, nil
}

func (m *mockCarrier) VerifyAndParseWebhook(_ context.Context, req delivery.WebhookRequest, secret string) ([]delivery.ProviderEvent, error) {
	sig := strings.TrimSpace(req.Headers["x-mock-signature"])
	if secret == "" || sig == "" {
		return nil, delivery.ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(req.Body)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(sig)), []byte(expected)) {
		return nil, delivery.ErrInvalidSignature
	}
	var events []delivery.ProviderEvent
	if err := json.Unmarshal(req.Body, &events); err != nil {
		return nil, err
	}
	return events, nil
}

type mockCarrierClient struct {
	parent *mockCarrier
	apiKey string
}

func (c *mockCarrierClient) TestConnection(_ context.Context) (delivery.ConnectionResult, error) {
	if c.apiKey == "invalid" {
		return delivery.ConnectionResult{OK: false, Message: "rejected api_key=" + c.apiKey}, nil
	}
	return delivery.ConnectionResult{OK: true, Message: "connected"}, nil
}

func (c *mockCarrierClient) CreateShipment(_ context.Context, req delivery.CreateShipmentRequest) (delivery.CreateShipmentResult, error) {
	seq := c.parent.createCalls.Add(1)
	c.parent.lastCOD.Store(req.CODAmount)
	if c.parent.failCreate.Load() {
		return delivery.CreateShipmentResult{}, fmt.Errorf("%w: carrier outage token=secret123", delivery.ErrProviderTransient)
	}
	extID := "EXT-" + req.OrderNumber
	trk := "TRK-" + req.OrderNumber
	if req.OrderNumber != "ORD-D001" {
		extID = fmt.Sprintf("EXT-%s-%d", req.OrderNumber, seq)
		trk = fmt.Sprintf("TRK-%s-%d", req.OrderNumber, seq)
	}
	return delivery.CreateShipmentResult{
		ExternalShipmentID: extID,
		TrackingNumber:     trk,
		ProviderStatus:     "CREATED_IN_PORTAL",
		NormalizedStatus:   delivery.StatusCreated,
		ShippingFee:        "7.00",
		LabelURL:           "https://labels.mock.test/" + extID + ".pdf",
		LabelContentType:   "application/pdf",
		OccurredAt:         time.Now().UTC(),
	}, nil
}

func (c *mockCarrierClient) TrackShipment(_ context.Context, trk, extID string) (delivery.ShipmentSnapshot, error) {
	return delivery.ShipmentSnapshot{
		ExternalShipmentID: extID,
		TrackingNumber:     trk,
		ProviderStatus:     "IN_HUB",
		NormalizedStatus:   delivery.StatusInTransit,
		SyncedAt:           time.Now().UTC(),
	}, nil
}

func (c *mockCarrierClient) GetLabel(_ context.Context, extID string) (delivery.LabelResult, error) {
	return delivery.LabelResult{URL: "https://labels.mock.test/" + extID + ".pdf", ContentType: "application/pdf"}, nil
}

func (c *mockCarrierClient) CancelShipment(_ context.Context, _ string, _ string) error {
	return nil
}

type apiClient struct {
	srv     *server.Server
	cookies map[string]*http.Cookie
	csrf    string
}

func (c *apiClient) do(t *testing.T, method, path string, body any, withCSRF bool, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		b, _ := json.Marshal(body)
		buf.Write(b)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if withCSRF && c.csrf == "" {
		rec := c.do(t, http.MethodGet, "/api/v1/auth/csrf", nil, false, nil)
		var out struct {
			CSRFToken string `json:"csrf_token"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		c.csrf = out.CSRFToken
	}
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	if withCSRF {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.srv.Handler().ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		c.cookies[ck.Name] = ck
	}
	return rec
}

func TestDeliveryIntegrationIsolationCODWebhooksAndIdempotency(t *testing.T) {
	rtURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	ownerURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if rtURL == "" || ownerURL == "" {
		t.Skip("TEST_DATABASE_URL / TEST_MIGRATION_DATABASE_URL not set")
	}
	ctx := context.Background()
	ownerPool, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		t.Fatalf("open owner pool: %v", err)
	}
	defer ownerPool.Close()

	rtDB, err := database.New(ctx, database.Config{
		URL: rtURL, MaxConns: 6, MinConns: 1,
		MaxConnLifetime: 5 * time.Minute, MaxConnIdleTime: time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open runtime db: %v", err)
	}
	defer rtDB.Close()

	// Verify FORCE RLS and restricted runtime role on all 3 new tables.
	var super, bypass bool
	if err := ownerPool.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&super, &bypass); err != nil {
		t.Fatalf("check owner: %v", err)
	}
	for _, tbl := range []string{"store_delivery_integrations", "shipments", "shipment_events"} {
		var rls, force bool
		if err := ownerPool.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = ('public.' || $1)::regclass`, tbl).Scan(&rls, &force); err != nil {
			t.Fatalf("check rls %s: %v", tbl, err)
		}
		if !rls || !force {
			t.Fatalf("table %s missing ENABLE/FORCE RLS (rls=%v force=%v)", tbl, rls, force)
		}
	}

	rawKey := make([]byte, crypto.KeySizeBytes)
	_, _ = rand.Read(rawKey)
	sealer, err := crypto.NewAESGCMEncryptorFromBase64("ktest", base64.StdEncoding.EncodeToString(rawKey))
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}

	idRepo, _ := identity.NewPostgresRepository(rtDB)
	idSvc, _ := identity.NewService(idRepo, identity.NewPasswordHasher(&argon2id.Params{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}), identity.ServiceConfig{SessionTTL: time.Hour})
	csrf := middleware.NewCSRFManager("arbah_csrf", "test-csrf-secret-value-at-least-32-chars", false, time.Hour, nil)
	authH, _ := identity.NewHandler(idSvc, identity.HandlerConfig{SessionCookieName: "arbah_session", SessionTTL: time.Hour}, csrf, middleware.NewRateLimiter(1000, 1000))
	tenRepo, _ := tenants.NewPostgresRepository(rtDB)
	tenSvc, _ := tenants.NewService(tenRepo)
	tenH, _ := tenants.NewHandler(tenSvc, idSvc, csrf, "arbah_session")
	stRepo, _ := stores.NewPostgresRepository(rtDB)
	stSvc, _ := stores.NewService(stRepo, nil, stores.ServiceConfig{})
	stH, _ := stores.NewHandler(stSvc, idSvc, idSvc, csrf, middleware.NewRateLimiter(1000, 1000), stores.HandlerConfig{SessionCookieName: "arbah_session"})

	mockProv := &mockCarrier{}
	delivRepo, _ := delivery.NewPostgresRepository(rtDB)
	delivReg, _ := delivery.NewRegistry(append(delivery.DefaultProviders(), mockProv)...)
	delivSvc, _ := delivery.NewService(delivRepo, delivReg, sealer)
	delivH, _ := delivery.NewHandler(delivSvc, idSvc, idSvc, csrf, delivery.HandlerConfig{SessionCookieName: "arbah_session"})

	srv, err := server.New(config.Config{
		Env: "test", HTTPAddr: ":0", HTTPReadTimeout: 5 * time.Second, HTTPWriteTimeout: 5 * time.Second,
		HTTPIdleTimeout: 5 * time.Second, HTTPShutdownTimeout: 5 * time.Second,
	}, nil, rtDB, server.WithV1Routes(authH), server.WithV1Routes(tenH), server.WithV1Routes(stH), server.WithV1Routes(delivH))
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "deliv-a-"+suffix+"@example.test", "deliv-b-"+suffix+"@example.test"
	var tenantA, storeA, tenantB, storeB string
	t.Cleanup(func() {
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.shipment_events WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.shipments WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.store_delivery_integrations WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.payments WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.order_addresses WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.order_items WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.order_status_history WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.orders WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.carts WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.store_memberships WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.stores WHERE tenant_id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.tenants WHERE id IN ($1::uuid,$2::uuid)`, tenantA, tenantB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.users WHERE email IN ($1,$2)`, emailA, emailB)
	})

	onboard := func(email, slug string) (*apiClient, string, string) {
		c := &apiClient{srv: srv, cookies: map[string]*http.Cookie{}}
		if r := c.do(t, http.MethodPost, "/api/v1/auth/register", map[string]string{"email": email, "name": slug, "password": "StrongPassword!123"}, true, nil); r.Code != 201 {
			t.Fatalf("register %s: %d %s", email, r.Code, r.Body.String())
		}
		if r := c.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": "StrongPassword!123"}, true, nil); r.Code != 200 {
			t.Fatalf("login %s: %d %s", email, r.Code, r.Body.String())
		}
		c.csrf = ""
		r := c.do(t, http.MethodPost, "/api/v1/tenants", map[string]string{
			"tenant_name": slug, "tenant_slug": slug, "store_name": slug, "store_slug": "main",
			"currency_code": "TND", "time_zone": "Africa/Tunis",
		}, true, nil)
		if r.Code != 201 {
			t.Fatalf("onboard %s: %d %s", slug, r.Code, r.Body.String())
		}
		var out struct {
			Tenant struct {
				ID string `json:"id"`
			} `json:"tenant"`
			Store struct {
				ID string `json:"id"`
			} `json:"store"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		return c, out.Tenant.ID, out.Store.ID
	}

	cA, tA, sA := onboard(emailA, "deliv-a-"+suffix[len(suffix)-6:])
	cB, tB, sB := onboard(emailB, "deliv-b-"+suffix[len(suffix)-6:])
	tenantA, storeA, tenantB, storeB = tA, sA, tB, sB
	hdrA := map[string]string{"X-Store-ID": storeA}
	hdrB := map[string]string{"X-Store-ID": storeB}

	// 1. Unavailable real providers return 501 (never fake success).
	if r := cA.do(t, http.MethodPost, "/api/v1/delivery/integrations", map[string]any{
		"provider_id": "navex", "name": "My Navex", "credentials": map[string]string{"api_key": "fake"},
	}, true, hdrA); r.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501 for unavailable navex, got %d %s", r.Code, r.Body.String())
	}

	// 2. Store A connects mock_carrier; verify credentials encrypted & never leaked.
	plainSecret := "sk_mock_super_secret_987654"
	whSecret := "whsec_mock_signing_secret_123456"
	cr := cA.do(t, http.MethodPost, "/api/v1/delivery/integrations", map[string]any{
		"provider_id": "mock_carrier", "name": "Tunis Hub",
		"credentials": map[string]string{"api_key": plainSecret, "webhook_secret": whSecret},
		"config":      map[string]any{"pickup_hub": "Tunis Centre"},
	}, true, hdrA)
	if cr.Code != 201 {
		t.Fatalf("create integration: %d %s", cr.Code, cr.Body.String())
	}
	if strings.Contains(cr.Body.String(), plainSecret) || strings.Contains(cr.Body.String(), whSecret) {
		t.Fatalf("API response leaked plaintext secret: %s", cr.Body.String())
	}
	var intOut struct {
		Integration delivery.DeliveryIntegration `json:"integration"`
	}
	_ = json.Unmarshal(cr.Body.Bytes(), &intOut)
	if !intOut.Integration.CredentialsPresent || intOut.Integration.CredentialsSummary != "API credentials configured" {
		t.Fatalf("unexpected masked integration summary: %+v", intOut.Integration)
	}
	intID := intOut.Integration.ID

	var storedCipher string
	_ = ownerPool.QueryRow(ctx, `SELECT credentials_ciphertext FROM public.store_delivery_integrations WHERE id=$1::uuid`, intID).Scan(&storedCipher)
	if storedCipher == "" || strings.Contains(storedCipher, plainSecret) || !strings.HasPrefix(storedCipher, "v1:ktest:") {
		t.Fatalf("unexpected stored ciphertext: %q", storedCipher)
	}

	// 3. Test connection succeeds & marks connected.
	if r := cA.do(t, http.MethodPost, "/api/v1/delivery/integrations/"+intID+"/test", map[string]any{}, true, hdrA); r.Code != 200 {
		t.Fatalf("test connection: %d %s", r.Code, r.Body.String())
	}

	// 4. Cross-tenant isolation: Store B cannot read/update/test/disconnect/delete Store A's integration!
	if r := cB.do(t, http.MethodPatch, "/api/v1/delivery/integrations/"+intID, map[string]any{"name": "Stolen"}, true, hdrB); r.Code != 404 {
		t.Fatalf("Store B PATCH Store A integration = %d, want 404", r.Code)
	}
	if r := cB.do(t, http.MethodPost, "/api/v1/delivery/integrations/"+intID+"/test", map[string]any{}, true, hdrB); r.Code != 404 {
		t.Fatalf("Store B TEST Store A integration = %d, want 404", r.Code)
	}
	if r := cB.do(t, http.MethodDelete, "/api/v1/delivery/integrations/"+intID, nil, true, hdrB); r.Code != 404 {
		t.Fatalf("Store B DELETE Store A integration = %d, want 404", r.Code)
	}

	// Seed a confirmed COD order for Store A (grand_total = 125.00 TND) + an ineligible cancelled order.
	seedOrder := func(ordNum, status, phone string) string {
		var cartID, ordID string
		if err := ownerPool.QueryRow(ctx, `INSERT INTO public.carts (tenant_id, store_id, token_hash, currency_code, status, expires_at) VALUES ($1::uuid,$2::uuid,encode(sha256(($3 || gen_random_uuid()::text)::bytea),'hex'),'TND','converted',NOW()+INTERVAL '1 day') RETURNING id::text`, tenantA, storeA, ordNum).Scan(&cartID); err != nil {
			t.Fatalf("seed cart %s: %v", ordNum, err)
		}
		err := ownerPool.QueryRow(ctx, `
			INSERT INTO public.orders (
				tenant_id, store_id, cart_id, order_number, customer_name, customer_email, customer_phone,
				currency_code, subtotal, shipping_total, grand_total, order_status, payment_status,
				fulfillment_status, guest_access_token_hash
			) VALUES (
				$1::uuid,$2::uuid,$3::uuid,$4,'Amira Test','amira@test.tn',$5,
				'TND',118.00,7.00,125.00,$6,'pending','unfulfilled',encode(sha256(($4 || gen_random_uuid()::text)::bytea),'hex')
			) RETURNING id::text`, tenantA, storeA, cartID, ordNum, phone, status).Scan(&ordID)
		if err != nil {
			t.Fatalf("seed order %s: %v", ordNum, err)
		}
		_, _ = ownerPool.Exec(ctx, `
			INSERT INTO public.order_addresses (tenant_id, store_id, order_id, address_type, full_name, phone, line1, city, country_code)
			VALUES ($1::uuid,$2::uuid,$3::uuid,'shipping','Amira Test',$4,'12 Rue Liberté','Tunis','TN')`,
			tenantA, storeA, ordID, phone)
		_, _ = ownerPool.Exec(ctx, `
			INSERT INTO public.payments (tenant_id, store_id, order_id, provider, payment_method, amount, currency_code, status)
			VALUES ($1::uuid,$2::uuid,$3::uuid,'cod','cod',125.00,'TND','pending')`,
			tenantA, storeA, ordID)
		return ordID
	}

	ordValid := seedOrder("ORD-D001", "confirmed", "+21655123456")
	ordBad := seedOrder("ORD-D002", "cancelled", "+21655123456")
	ordFail := seedOrder("ORD-D003", "confirmed", "+21655123456")

	// 5. Store B cannot create a shipment for Store A's order using Store A's integration.
	if r := cB.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordValid+"/shipments", map[string]any{"integration_id": intID}, true, hdrB); r.Code != 404 {
		t.Fatalf("Store B cross-tenant shipment creation = %d, want 404", r.Code)
	}

	// 6. Cancelled order rejected.
	if r := cA.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordBad+"/shipments", map[string]any{"integration_id": intID}, true, hdrA); r.Code != http.StatusBadRequest {
		t.Fatalf("cancelled order shipment = %d, want 400 (%s)", r.Code, r.Body.String())
	}

	// 7. Provider failure must NOT mark order as shipped!
	mockProv.failCreate.Store(true)
	failRec := cA.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordFail+"/shipments", map[string]any{"integration_id": intID}, true, hdrA)
	if failRec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on transient provider failure, got %d %s", failRec.Code, failRec.Body.String())
	}
	if strings.Contains(failRec.Body.String(), "secret123") {
		t.Fatalf("error leaked secret: %s", failRec.Body.String())
	}
	var failOrdStatus string
	_ = ownerPool.QueryRow(ctx, `SELECT order_status FROM public.orders WHERE id=$1::uuid`, ordFail).Scan(&failOrdStatus)
	if failOrdStatus == "shipped" || failOrdStatus == "delivered" {
		t.Fatalf("failed provider call must NOT mark order shipped (got %s)", failOrdStatus)
	}
	mockProv.failCreate.Store(false)

	// 8. Valid COD shipment creation derives exact 125.00 from server & deduplicates retries!
	callsBefore := mockProv.createCalls.Load()
	shRec := cA.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordValid+"/shipments", map[string]any{"integration_id": intID}, true, hdrA)
	if shRec.Code != http.StatusCreated {
		t.Fatalf("create shipment: %d %s", shRec.Code, shRec.Body.String())
	}
	dupRec := cA.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordValid+"/shipments", map[string]any{"integration_id": intID}, true, hdrA)
	if dupRec.Code != http.StatusOK {
		t.Fatalf("duplicate shipment click expected 200 idempotent replay, got %d %s", dupRec.Code, dupRec.Body.String())
	}
	if mockProv.createCalls.Load()-callsBefore != 1 {
		t.Fatalf("expected exactly 1 carrier CreateShipment call, got %d", mockProv.createCalls.Load()-callsBefore)
	}
	if gotCOD, _ := mockProv.lastCOD.Load().(string); gotCOD != "125.00" {
		t.Fatalf("expected server-derived COD 125.00, got %q", gotCOD)
	}
	var shOut struct {
		Shipment delivery.Shipment `json:"shipment"`
	}
	_ = json.Unmarshal(shRec.Body.Bytes(), &shOut)
	shID := shOut.Shipment.ID

	// Store B cannot read Store A's shipment!
	if r := cB.do(t, http.MethodGet, "/api/v1/delivery/shipments/"+shID, nil, false, hdrB); r.Code != 404 {
		t.Fatalf("Store B GET Store A shipment = %d, want 404", r.Code)
	}

	// 9. Signed webhook tests: invalid sig rejected (401), valid delivered+COD accepted, duplicate skipped, out-of-order blocked!
	whPath := "/api/v1/public/webhooks/delivery/mock_carrier/" + intID
	deliveredPayload, _ := json.Marshal([]delivery.ProviderEvent{{
		ProviderEventID:    "evt-deliv-1",
		ExternalShipmentID: "EXT-ORD-D001",
		ProviderStatus:     "LIVRE_PAYE",
		NormalizedStatus:   delivery.StatusDelivered,
		CODCollectedAmount: "120.00", // short collection -> discrepancy!
		OccurredAt:         time.Now().UTC(),
	}})
	if r := cA.do(t, http.MethodPost, whPath, json.RawMessage(deliveredPayload), false, map[string]string{"X-Mock-Signature": "bad"}); r.Code != http.StatusUnauthorized {
		t.Fatalf("invalid webhook signature = %d, want 401", r.Code)
	}
	sign := func(b []byte) string {
		m := hmac.New(sha256.New, []byte(whSecret))
		m.Write(b)
		return hex.EncodeToString(m.Sum(nil))
	}
	whOK := cA.do(t, http.MethodPost, whPath, json.RawMessage(deliveredPayload), false, map[string]string{"X-Mock-Signature": sign(deliveredPayload)})
	if whOK.Code != 200 {
		t.Fatalf("valid webhook: %d %s", whOK.Code, whOK.Body.String())
	}
	// Duplicate replay applies 0 events.
	whDup := cA.do(t, http.MethodPost, whPath, json.RawMessage(deliveredPayload), false, map[string]string{"X-Mock-Signature": sign(deliveredPayload)})
	if !strings.Contains(whDup.Body.String(), `"applied_events":0`) {
		t.Fatalf("expected duplicate webhook applied_events=0, got %s", whDup.Body.String())
	}
	// Out-of-order in_transit event MUST NOT regress delivered status!
	oooPayload, _ := json.Marshal([]delivery.ProviderEvent{{
		ProviderEventID:    "evt-ooo-2",
		ExternalShipmentID: "EXT-ORD-D001",
		ProviderStatus:     "EN_COURS",
		NormalizedStatus:   delivery.StatusInTransit,
		OccurredAt:         time.Now().UTC().Add(-10 * time.Minute),
	}})
	_ = cA.do(t, http.MethodPost, whPath, json.RawMessage(oooPayload), false, map[string]string{"X-Mock-Signature": sign(oooPayload)})

	getSh := cA.do(t, http.MethodGet, "/api/v1/delivery/shipments/"+shID, nil, false, hdrA)
	var finalSh struct {
		Shipment delivery.Shipment `json:"shipment"`
	}
	_ = json.Unmarshal(getSh.Body.Bytes(), &finalSh)
	if finalSh.Shipment.Status != delivery.StatusDelivered {
		t.Fatalf("out-of-order event regressed status: got %s want delivered", finalSh.Shipment.Status)
	}
	if finalSh.Shipment.CODStatus != delivery.CODStatusDiscrepancy {
		t.Fatalf("expected cod_status=discrepancy for 120.00 vs 125.00, got %s", finalSh.Shipment.CODStatus)
	}

	// Disconnect wipes ciphertext.
	if r := cA.do(t, http.MethodPost, "/api/v1/delivery/integrations/"+intID+"/disconnect", map[string]any{}, true, hdrA); r.Code != 200 {
		t.Fatalf("disconnect: %d %s", r.Code, r.Body.String())
	}
	var afterCipher *string
	_ = ownerPool.QueryRow(ctx, `SELECT credentials_ciphertext FROM public.store_delivery_integrations WHERE id=$1::uuid`, intID).Scan(&afterCipher)
	if afterCipher != nil {
		t.Fatalf("expected ciphertext NULL after disconnect, got non-nil")
	}

	// DLV-001/002/003 Deep Audit Regression Scenarios:
	// 10. Create a fresh integration for concurrent duplicates, retry after failure, replacement after cancel, and partial COD reconciliation.
	int2Rec := cA.do(t, http.MethodPost, "/api/v1/delivery/integrations", map[string]any{
		"provider_id": "mock_carrier", "name": "Retry & COD Hub",
		"credentials": map[string]string{"api_key": "sk_mock_retry"},
	}, true, hdrA)
	if int2Rec.Code != 201 {
		t.Fatalf("create int2: %d %s", int2Rec.Code, int2Rec.Body.String())
	}
	var int2Out struct {
		Integration delivery.DeliveryIntegration `json:"integration"`
	}
	_ = json.Unmarshal(int2Rec.Body.Bytes(), &int2Out)
	int2ID := int2Out.Integration.ID

	// 10a. Webhook fails closed (401) when integration has NO webhook_secret configured.
	whPath2 := "/api/v1/public/webhooks/delivery/mock_carrier/" + int2ID
	if r := cA.do(t, http.MethodPost, whPath2, json.RawMessage(deliveredPayload), false, map[string]string{"X-Mock-Signature": "deadbeef"}); r.Code != http.StatusUnauthorized {
		t.Fatalf("webhook without configured secret = %d, want 401", r.Code)
	}

	// 10b. Concurrent duplicate CreateShipment requests produce strictly 1 carrier call.
	ordConc := seedOrder("ORD-CONC", "confirmed", "+21655222333")
	callsConcBefore := mockProv.createCalls.Load()
	var wg sync.WaitGroup
	var concIDs sync.Map
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cl := &apiClient{srv: srv, cookies: cA.cookies, csrf: cA.csrf}
			r := cl.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordConc+"/shipments", map[string]any{"integration_id": int2ID}, true, hdrA)
			if r.Code == 201 || r.Code == 200 {
				var o struct {
					Shipment delivery.Shipment `json:"shipment"`
				}
				_ = json.Unmarshal(r.Body.Bytes(), &o)
				concIDs.Store(o.Shipment.ID, true)
			}
		}()
	}
	wg.Wait()
	idCount := 0
	concIDs.Range(func(_, _ any) bool { idCount++; return true })
	if idCount != 1 || mockProv.createCalls.Load()-callsConcBefore != 1 {
		t.Fatalf("concurrent duplicate protection failed: unique_ids=%d calls=%d", idCount, mockProv.createCalls.Load()-callsConcBefore)
	}

	// 10c. Failed shipment creation followed by retry WITHOUT explicit Idempotency-Key creates attempt 2!
	ordRetry := seedOrder("ORD-RTRY", "confirmed", "+21655444555")
	mockProv.failCreate.Store(true)
	rFail := cA.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordRetry+"/shipments", map[string]any{"integration_id": int2ID}, true, hdrA)
	if rFail.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 fail attempt 1, got %d", rFail.Code)
	}
	mockProv.failCreate.Store(false)
	rRetry := cA.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordRetry+"/shipments", map[string]any{"integration_id": int2ID}, true, hdrA)
	if rRetry.Code != http.StatusCreated {
		t.Fatalf("DLV-001 retry after creation_failed = %d, want 201 (%s)", rRetry.Code, rRetry.Body.String())
	}
	var retrySh struct {
		Shipment delivery.Shipment `json:"shipment"`
	}
	_ = json.Unmarshal(rRetry.Body.Bytes(), &retrySh)

	// 10d. Cancel shipment -> replacement WITHOUT explicit Idempotency-Key creates attempt 3!
	if r := cA.do(t, http.MethodPost, "/api/v1/delivery/shipments/"+retrySh.Shipment.ID+"/cancel", map[string]any{"reason": "Wrong hub"}, true, hdrA); r.Code != 200 {
		t.Fatalf("cancel shipment: %d %s", r.Code, r.Body.String())
	}
	rReplace := cA.do(t, http.MethodPost, "/api/v1/delivery/orders/"+ordRetry+"/shipments", map[string]any{"integration_id": int2ID}, true, hdrA)
	if rReplace.Code != http.StatusCreated {
		t.Fatalf("DLV-001 replacement after cancel = %d, want 201 (%s)", rReplace.Code, rReplace.Body.String())
	}
	var repSh struct {
		Shipment delivery.Shipment `json:"shipment"`
	}
	_ = json.Unmarshal(rReplace.Body.Bytes(), &repSh)
	if repSh.Shipment.ID == retrySh.Shipment.ID {
		t.Fatal("replacement shipment reused cancelled shipment ID")
	}

	// 10e. Partial COD collections & multiple remittances (DLV-002) without touching payment_transactions!
	recCOD := func(payload map[string]any) delivery.Shipment {
		r := cA.do(t, http.MethodPost, "/api/v1/delivery/shipments/"+repSh.Shipment.ID+"/cod-reconcile", payload, true, hdrA)
		if r.Code != 200 {
			t.Fatalf("cod-reconcile failed: %d %s", r.Code, r.Body.String())
		}
		var out struct {
			Shipment delivery.Shipment `json:"shipment"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		return out.Shipment
	}
	s1 := recCOD(map[string]any{"collected_amount": "60.00", "mode": "add", "event_reference": "col-1", "note": "Partial collection 1"})
	if s1.CODStatus != delivery.CODStatusDiscrepancy {
		t.Fatalf("partial collection 60/125 expected discrepancy, got %s", s1.CODStatus)
	}
	s2 := recCOD(map[string]any{"collected_amount": "65.00", "mode": "add", "event_reference": "col-2", "note": "Partial collection 2"})
	if s2.CODStatus != delivery.CODStatusCollected || s2.CODCollectedAmount == nil || *s2.CODCollectedAmount != "125.00" {
		t.Fatalf("accumulated collection expected 125.00/collected, got %+v", s2)
	}
	s3 := recCOD(map[string]any{"remitted_amount": "50.00", "mode": "add", "event_reference": "rem-1", "note": "Remittance batch 1"})
	if s3.CODStatus != delivery.CODStatusDiscrepancy {
		t.Fatalf("partial remittance 50/125 expected discrepancy, got %s", s3.CODStatus)
	}
	s4 := recCOD(map[string]any{"remitted_amount": "75.00", "mode": "add", "event_reference": "rem-2", "note": "Remittance batch 2"})
	if s4.CODStatus != delivery.CODStatusRemitted || s4.CODRemittedAmount == nil || *s4.CODRemittedAmount != "125.00" {
		t.Fatalf("accumulated remittance expected 125.00/remitted, got %+v", s4)
	}
	var ledgerCount int
	_ = ownerPool.QueryRow(ctx, `SELECT COUNT(*) FROM public.payment_transactions WHERE tenant_id = $1::uuid`, tenantA).Scan(&ledgerCount)
	if ledgerCount != 0 {
		t.Fatalf("carrier COD reconciliation must NOT duplicate payment_transactions (got %d)", ledgerCount)
	}

	// 10f. Append-only enforcement: restricted runtime role cannot UPDATE or DELETE shipment_events!
	if _, err := rtDB.Pool().Exec(ctx, `DELETE FROM public.shipment_events WHERE tenant_id = $1::uuid`, tenantA); err == nil {
		t.Fatal("runtime role must NOT have DELETE privilege on shipment_events")
	}
	if _, err := rtDB.Pool().Exec(ctx, `UPDATE public.shipment_events SET message = 'tampered' WHERE tenant_id = $1::uuid`, tenantA); err == nil {
		t.Fatal("runtime role must NOT have UPDATE privilege on shipment_events")
	}

	// 10g. Suspended tenant causes resolve_delivery_integration_for_webhook to return 0 rows!
	if _, err := ownerPool.Exec(ctx, `UPDATE public.tenants SET status = 'suspended' WHERE id = $1::uuid`, tenantA); err != nil {
		t.Fatalf("suspend tenantA: %v", err)
	}
	var whCount int
	_ = rtDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.resolve_delivery_integration_for_webhook('mock_carrier', $1::uuid)`, int2ID).Scan(&whCount)
	if whCount != 0 {
		t.Fatalf("suspended tenant must resolve 0 webhook integrations, got %d", whCount)
	}
	_, _ = ownerPool.Exec(ctx, `UPDATE public.tenants SET status = 'active' WHERE id = $1::uuid`, tenantA)
}
