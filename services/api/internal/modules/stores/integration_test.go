//go:build integration

package stores_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/tenants"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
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
	storesSvc   *stores.Service
	tenantsRepo *tenants.PostgresRepository
	mu          sync.Mutex
	now         time.Time
}

func (e *integrationEnv) currentTime() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *integrationEnv) advanceTime(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

func openIntegrationEnv(t *testing.T, verifyBurst int) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run stores integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run stores integration tests")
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

	env := &integrationEnv{
		ownerDB:   ownerDB,
		runtimeDB: runtimeDB,
		dns:       newMockDNSResolver(),
		now:       time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC),
	}

	idRepo, err := identity.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("identity repo init failed: %v", err)
	}
	idSvc, err := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL:            24 * time.Hour,
		SessionActivityWindow: 5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("identity service init failed: %v", err)
	}

	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "test-csrf-secret-at-least-32-chars-long", false, 24*time.Hour, []string{"http://localhost:5173"})
	authLimiter := middleware.NewRateLimiter(1000, 100)
	authHandler, err := identity.NewHandler(idSvc, identity.HandlerConfig{
		SessionCookieName: "arbah_session",
		SessionTTL:        24 * time.Hour,
	}, csrfMgr, authLimiter)
	if err != nil {
		t.Fatalf("auth handler init failed: %v", err)
	}

	tenantsRepo, err := tenants.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("tenants repo init failed: %v", err)
	}
	env.tenantsRepo = tenantsRepo
	tenantsSvc, err := tenants.NewService(tenantsRepo)
	if err != nil {
		t.Fatalf("tenants service init failed: %v", err)
	}
	tenantsHandler, err := tenants.NewHandler(tenantsSvc, idSvc, csrfMgr, "arbah_session")
	if err != nil {
		t.Fatalf("tenants handler init failed: %v", err)
	}

	storesRepo, err := stores.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("stores repo init failed: %v", err)
	}
	storesSvc, err := stores.NewService(storesRepo, env.dns, stores.ServiceConfig{
		VerificationTTL: 24 * time.Hour,
		CacheTTL:        time.Minute,
		Clock:           env.currentTime,
	})
	if err != nil {
		t.Fatalf("stores service init failed: %v", err)
	}
	env.storesSvc = storesSvc
	if verifyBurst <= 0 {
		verifyBurst = 50
	}
	verifyLimiter := middleware.NewRateLimiter(60, verifyBurst)
	storesHandler, err := stores.NewHandler(storesSvc, idSvc, idSvc, csrfMgr, verifyLimiter, stores.HandlerConfig{
		SessionCookieName:              "arbah_session",
		TrustedProxies:                 []string{"127.0.0.1"},
		ResolutionRateLimitPerMinute:   1000,
		ResolutionRateLimitBurst:       200,
		MemberRateLimitPerMinute:       1000,
		MemberRateLimitBurst:           200,
		DomainCreateRateLimitPerMinute: 1000,
		DomainCreateRateLimitBurst:     200,
	})
	if err != nil {
		t.Fatalf("stores handler init failed: %v", err)
	}

	cfg := config.Config{
		Env:                 "test",
		HTTPAddr:            "127.0.0.1:0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    10 * time.Second,
		HTTPIdleTimeout:     60 * time.Second,
		HTTPShutdownTimeout: 5 * time.Second,
		LogLevel:            slog.LevelError,
		TrustedProxies:      []string{"127.0.0.1"},
		CORS: config.CORSConfig{
			AllowedOrigins: []string{"http://localhost:5173"},
		},
	}

	srv, err := server.New(
		cfg,
		logging.New(io.Discard, slog.LevelError, "test"),
		runtimeDB,
		server.WithV1Routes(authHandler),
		server.WithV1Routes(tenantsHandler),
		server.WithV1Routes(storesHandler),
	)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}
	env.srv = srv
	return env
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
		} else if strings.EqualFold(k, "RemoteAddr") {
			req.RemoteAddr = v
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
	client := newAPIClient(t, env.srv)
	password := "StrongPass!2026#Arbah"

	regRec := client.do(http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    email,
		"name":     name,
		"password": password,
	}, false, nil)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register %s status = %d body=%s", email, regRec.Code, regRec.Body.String())
	}

	loginRec := client.do(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, false, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login %s status = %d body=%s", email, loginRec.Code, loginRec.Body.String())
	}

	var payload struct {
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal login response: %v", err)
	}
	client.userID = payload.User.ID
	client.email = payload.User.Email
	return client
}

func cleanupUsersAndTenants(t *testing.T, ownerDB *database.DB, tenantIDs []string, emails []string) {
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

func TestTenantOnboardingAndRollbackIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 50)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("onboard-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("onboard-b-%d@example.test", suffix)

	var createdTenants []string
	t.Cleanup(func() {
		cleanupUsersAndTenants(t, env.ownerDB, createdTenants, []string{emailA, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Owner B")

	// 1. Unauthenticated onboarding fails with 401.
	anon := newAPIClient(t, env.srv)
	unauthRec := anon.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Anon Co",
		"tenant_slug":   fmt.Sprintf("anon-%d", suffix),
		"store_name":    "Anon Store",
		"store_slug":    "main",
		"currency_code": "USD",
		"time_zone":     "UTC",
	}, false, nil)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated onboard status = %d, want 401", unauthRec.Code)
	}

	// 2. Missing CSRF rejected.
	noCSRFRec := ownerA.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Acme",
		"tenant_slug":   fmt.Sprintf("acme-%d", suffix),
		"store_name":    "Main",
		"store_slug":    "main",
		"currency_code": "USD",
		"time_zone":     "UTC",
	}, false, nil)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF onboard status = %d, want 403", noCSRFRec.Code)
	}

	// 3. Client-supplied user_id rejected (cannot onboard as another user).
	spoofRec := ownerA.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"user_id":       ownerB.userID,
		"tenant_name":   "Spoof Co",
		"tenant_slug":   fmt.Sprintf("spoof-%d", suffix),
		"store_name":    "Spoof Store",
		"store_slug":    "main",
		"currency_code": "USD",
		"time_zone":     "UTC",
	}, true, nil)
	if spoofRec.Code != http.StatusBadRequest {
		t.Fatalf("spoof user_id onboard status = %d, want 400", spoofRec.Code)
	}

	// 4. Successful onboarding.
	tenantSlug := fmt.Sprintf("acme-%d", suffix)
	okRec := ownerA.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Acme Commerce",
		"tenant_slug":   tenantSlug,
		"store_name":    "Acme Flagship",
		"store_slug":    "flagship",
		"currency_code": "usd",
		"time_zone":     "America/New_York",
	}, true, nil)
	if okRec.Code != http.StatusCreated {
		t.Fatalf("onboard status = %d, want 201 body=%s", okRec.Code, okRec.Body.String())
	}

	var onboardResp struct {
		Tenant struct {
			ID     string `json:"id"`
			Slug   string `json:"slug"`
			Status string `json:"status"`
		} `json:"tenant"`
		Store struct {
			ID           string `json:"id"`
			TenantID     string `json:"tenant_id"`
			CurrencyCode string `json:"currency_code"`
		} `json:"store"`
		Membership struct {
			UserID string `json:"user_id"`
			Role   string `json:"role"`
		} `json:"membership"`
	}
	if err := json.Unmarshal(okRec.Body.Bytes(), &onboardResp); err != nil {
		t.Fatalf("unmarshal onboard response: %v", err)
	}
	createdTenants = append(createdTenants, onboardResp.Tenant.ID)

	if onboardResp.Membership.UserID != ownerA.userID || onboardResp.Membership.Role != "owner" {
		t.Fatalf("expected owner membership for %s, got %+v", ownerA.userID, onboardResp.Membership)
	}
	if onboardResp.Store.CurrencyCode != "USD" {
		t.Fatalf("currency = %q, want USD", onboardResp.Store.CurrencyCode)
	}

	// 5. Duplicate tenant slug rejected (409).
	dupRec := ownerB.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Duplicate Slug Co",
		"tenant_slug":   tenantSlug,
		"store_name":    "Store B",
		"store_slug":    "main",
		"currency_code": "EUR",
		"time_zone":     "UTC",
	}, true, nil)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("duplicate tenant slug status = %d, want 409 body=%s", dupRec.Code, dupRec.Body.String())
	}

	// 6. Failure during initial store creation rolls back tenant creation.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	failStoreSlug := fmt.Sprintf("rollback-store-%d", suffix)
	badTenantID, _ := stores.NewUUIDv4()
	badStoreID, _ := stores.NewUUIDv4()
	_, err := env.tenantsRepo.OnboardTenant(ctx, ownerA.userID, badTenantID, badStoreID, tenants.OnboardInput{
		TenantName:   "Rollback Store Co",
		TenantSlug:   failStoreSlug,
		StoreName:    "Bad Store",
		StoreSlug:    "bad-store",
		CurrencyCode: "INVALID", // triggers stores_currency_iso CHECK failure after INSERT INTO tenants
		TimeZone:     "UTC",
	})
	if err == nil {
		t.Fatal("expected OnboardTenant failure on invalid currency check constraint")
	}

	var count int
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.tenants WHERE slug = $1`, failStoreSlug).Scan(&count); err != nil {
		t.Fatalf("query tenants count: %v", err)
	}
	if count != 0 {
		t.Fatalf("tenant rows after failed store creation = %d, want 0 (rollback failed)", count)
	}

	// 7. Failure during membership creation rolls back both tenant and store creation.
	failMemSlug := fmt.Sprintf("rollback-mem-%d", suffix)
	badTenantID2, _ := stores.NewUUIDv4()
	badStoreID2, _ := stores.NewUUIDv4()
	_, err = env.tenantsRepo.OnboardTenant(ctx, "99999999-9999-4999-8999-999999999999", badTenantID2, badStoreID2, tenants.OnboardInput{
		TenantName:   "Rollback Mem Co",
		TenantSlug:   failMemSlug,
		StoreName:    "Good Store",
		StoreSlug:    "good-store",
		CurrencyCode: "USD",
		TimeZone:     "UTC",
	})
	if err == nil {
		t.Fatal("expected OnboardTenant failure on nonexistent user FK in store_memberships")
	}

	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.tenants WHERE slug = $1`, failMemSlug).Scan(&count); err != nil {
		t.Fatalf("query tenants count: %v", err)
	}
	if count != 0 {
		t.Fatalf("tenant rows after failed membership creation = %d, want 0", count)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.stores WHERE id = $1::uuid`, badStoreID2).Scan(&count); err != nil {
		t.Fatalf("query stores count: %v", err)
	}
	if count != 0 {
		t.Fatalf("store rows after failed membership creation = %d, want 0", count)
	}
}

func TestStoreAndMembershipManagementIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 50)
	suffix := time.Now().UnixNano()
	ownerEmail := fmt.Sprintf("rbac-owner-%d@example.test", suffix)
	adminEmail := fmt.Sprintf("rbac-admin-%d@example.test", suffix)
	staffEmail := fmt.Sprintf("rbac-staff-%d@example.test", suffix)
	outsiderEmail := fmt.Sprintf("rbac-outsider-%d@example.test", suffix)

	var createdTenants []string
	t.Cleanup(func() {
		cleanupUsersAndTenants(t, env.ownerDB, createdTenants, []string{ownerEmail, adminEmail, staffEmail, outsiderEmail})
	})

	owner := registerAndLogin(t, env, ownerEmail, "Store Owner")
	admin := registerAndLogin(t, env, adminEmail, "Store Admin")
	staff := registerAndLogin(t, env, staffEmail, "Store Staff")
	outsider := registerAndLogin(t, env, outsiderEmail, "Outsider User")

	onbRec := owner.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "RBAC Tenant",
		"tenant_slug":   fmt.Sprintf("rbac-tenant-%d", suffix),
		"store_name":    "Store One",
		"store_slug":    "store-one",
		"currency_code": "USD",
		"time_zone":     "UTC",
	}, true, nil)
	if onbRec.Code != http.StatusCreated {
		t.Fatalf("onboard status = %d body=%s", onbRec.Code, onbRec.Body.String())
	}
	var onb struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(onbRec.Body.Bytes(), &onb)
	tenantID := onb.Tenant.ID
	store1ID := onb.Store.ID
	createdTenants = append(createdTenants, tenantID)

	// Outsider creates Tenant B.
	onbBRec := outsider.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Other Tenant",
		"tenant_slug":   fmt.Sprintf("other-tenant-%d", suffix),
		"store_name":    "Other Store",
		"store_slug":    "store-one",
		"currency_code": "GBP",
		"time_zone":     "Europe/London",
	}, true, nil)
	if onbBRec.Code != http.StatusCreated {
		t.Fatalf("onboard B status = %d", onbBRec.Code)
	}
	var onbB struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
	}
	_ = json.Unmarshal(onbBRec.Body.Bytes(), &onbB)
	createdTenants = append(createdTenants, onbB.Tenant.ID)

	// Add admin and staff via non-enumerating invitations + explicit recipient acceptance (AUD-002).
	inviteAndAccept := func(email, role string, recipient *apiClient) {
		t.Helper()
		invRec := owner.do(http.MethodPost, "/api/v1/stores/"+store1ID+"/members", map[string]string{
			"email": email,
			"role":  role,
		}, true, nil)
		if invRec.Code != http.StatusAccepted {
			t.Fatalf("invite %s status = %d body=%s", email, invRec.Code, invRec.Body.String())
		}
		var invResp struct {
			Status      string `json:"status"`
			InviteToken string `json:"invite_token"`
		}
		_ = json.Unmarshal(invRec.Body.Bytes(), &invResp)
		if invResp.Status != "invitation_pending" || invResp.InviteToken == "" {
			t.Fatalf("unexpected invitation response: %s", invRec.Body.String())
		}
		// Wrong recipient cannot accept another user's invitation.
		if badAcc := outsider.do(http.MethodPost, "/api/v1/invitations/accept", map[string]string{
			"token": invResp.InviteToken,
		}, true, nil); badAcc.Code != http.StatusNotFound {
			t.Fatalf("wrong recipient accept status = %d, want 404", badAcc.Code)
		}
		// Matching recipient accepts cleanly.
		if acc := recipient.do(http.MethodPost, "/api/v1/invitations/accept", map[string]string{
			"token": invResp.InviteToken,
		}, true, nil); acc.Code != http.StatusOK {
			t.Fatalf("recipient accept status = %d body=%s", acc.Code, acc.Body.String())
		}
		// Replay of accepted invitation fails.
		if replay := recipient.do(http.MethodPost, "/api/v1/invitations/accept", map[string]string{
			"token": invResp.InviteToken,
		}, true, nil); replay.Code != http.StatusNotFound {
			t.Fatalf("replay accept status = %d, want 404", replay.Code)
		}
	}

	inviteAndAccept("  "+strings.ToUpper(adminEmail)+"  ", "admin", admin)
	inviteAndAccept(staffEmail, "staff", staff)

	// Non-enumeration (AUD-002): existing member, existing user, and nonexistent email all return uniform 202.
	for _, probeEmail := range []string{staffEmail, outsiderEmail, "missing-user@example.test"} {
		probeRec := owner.do(http.MethodPost, "/api/v1/stores/"+store1ID+"/members", map[string]string{
			"email": probeEmail,
			"role":  "staff",
		}, true, nil)
		if probeRec.Code != http.StatusAccepted {
			t.Fatalf("probe invite %q status = %d, want uniform 202", probeEmail, probeRec.Code)
		}
	}
	// Verify outsider was NOT added without consent.
	if rec := outsider.do(http.MethodGet, "/api/v1/stores/"+store1ID, nil, false, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("unconsented outsider must not have access, got %d", rec.Code)
	}

	// Admin cannot grant owner role or promote self to owner or demote/remove owner.
	if rec := admin.do(http.MethodPost, "/api/v1/stores/"+store1ID+"/members", map[string]string{
		"email": outsiderEmail,
		"role":  "owner",
	}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("admin adding owner status = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPatch, "/api/v1/stores/"+store1ID+"/members/"+admin.userID, map[string]string{
		"role": "owner",
	}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("admin self-promotion status = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPatch, "/api/v1/stores/"+store1ID+"/members/"+owner.userID, map[string]string{
		"role": "staff",
	}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("admin demoting owner status = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodDelete, "/api/v1/stores/"+store1ID+"/members/"+owner.userID, nil, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("admin removing owner status = %d, want 403", rec.Code)
	}

	// Staff cannot manage memberships or update store or create additional stores.
	if rec := staff.do(http.MethodGet, "/api/v1/stores/"+store1ID+"/members", nil, false, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("staff list members status = %d, want 403", rec.Code)
	}
	if rec := staff.do(http.MethodPatch, "/api/v1/stores/"+store1ID, map[string]string{"name": "Hack"}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("staff patch store status = %d, want 403", rec.Code)
	}
	if rec := staff.do(http.MethodPost, "/api/v1/tenants/"+tenantID+"/stores", map[string]string{
		"name": "Unauthorized Store", "slug": "unauth-store", "currency_code": "USD", "time_zone": "UTC",
	}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("staff create store status = %d, want 403", rec.Code)
	}
	if rec := staff.do(http.MethodGet, "/api/v1/stores/"+store1ID, nil, false, nil); rec.Code != http.StatusOK {
		t.Fatalf("staff read store status = %d, want 200", rec.Code)
	}

	// Owner cannot remove or demote the last owner.
	if rec := owner.do(http.MethodPatch, "/api/v1/stores/"+store1ID+"/members/"+owner.userID, map[string]string{
		"role": "admin",
	}, true, nil); rec.Code != http.StatusConflict {
		t.Fatalf("last owner demote status = %d, want 409", rec.Code)
	}
	if rec := owner.do(http.MethodDelete, "/api/v1/stores/"+store1ID+"/members/"+owner.userID, nil, true, nil); rec.Code != http.StatusConflict {
		t.Fatalf("last owner delete status = %d, want 409", rec.Code)
	}

	// Owner promotes admin to owner, then first owner steps down cleanly.
	if rec := owner.do(http.MethodPatch, "/api/v1/stores/"+store1ID+"/members/"+admin.userID, map[string]string{
		"role": "owner",
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("promote second owner status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := owner.do(http.MethodPatch, "/api/v1/stores/"+store1ID+"/members/"+owner.userID, map[string]string{
		"role": "admin",
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("step down with second owner present status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Store creation inside tenant: admin creates Store 2, duplicate slug rejected.
	store2Rec := admin.do(http.MethodPost, "/api/v1/tenants/"+tenantID+"/stores", map[string]string{
		"name":          "Store Two",
		"slug":          "store-two",
		"currency_code": "CAD",
		"time_zone":     "America/Toronto",
	}, true, nil)
	if store2Rec.Code != http.StatusCreated {
		t.Fatalf("create store 2 status = %d body=%s", store2Rec.Code, store2Rec.Body.String())
	}
	if dupSlugRec := admin.do(http.MethodPost, "/api/v1/tenants/"+tenantID+"/stores", map[string]string{
		"name":          "Duplicate Slug",
		"slug":          "store-two",
		"currency_code": "USD",
		"time_zone":     "UTC",
	}, true, nil); dupSlugRec.Code != http.StatusConflict {
		t.Fatalf("duplicate store slug within tenant status = %d, want 409", dupSlugRec.Code)
	}

	// Staff only sees Store 1 in GET /tenants/:tenantID/stores (not Store 2).
	staffListRec := staff.do(http.MethodGet, "/api/v1/tenants/"+tenantID+"/stores", nil, false, nil)
	if staffListRec.Code != http.StatusOK {
		t.Fatalf("staff list tenant stores status = %d", staffListRec.Code)
	}
	var listResp struct {
		Stores []stores.Store `json:"stores"`
	}
	_ = json.Unmarshal(staffListRec.Body.Bytes(), &listResp)
	if len(listResp.Stores) != 1 || listResp.Stores[0].ID != store1ID {
		t.Fatalf("staff saw stores %+v, want only store1 %s", listResp.Stores, store1ID)
	}

	// Disallowed status field rejected on generic PATCH /stores/:storeID; allowed fields succeed.
	if rec := admin.do(http.MethodPatch, "/api/v1/stores/"+store1ID, map[string]string{
		"status": "suspended",
	}, true, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("disallowed store status PATCH = %d, want 400", rec.Code)
	}
	if rec := admin.do(http.MethodPatch, "/api/v1/stores/"+store1ID, map[string]string{
		"name": "Store One Renamed",
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("valid store PATCH = %d body=%s", rec.Code, rec.Body.String())
	}

	// Cross-tenant outsider rejected on all tenant & store endpoints.
	if rec := outsider.do(http.MethodGet, "/api/v1/tenants/"+tenantID+"/stores", nil, false, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider list tenant stores = %d, want 403", rec.Code)
	}
	if rec := outsider.do(http.MethodGet, "/api/v1/stores/"+store1ID, nil, false, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider get store = %d, want 403", rec.Code)
	}
	if rec := outsider.do(http.MethodGet, "/api/v1/stores/"+store1ID+"/members", nil, false, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider list members = %d, want 403", rec.Code)
	}
}

func TestCustomDomainsVerificationAndPublicResolutionIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 20)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("dom-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("dom-b-%d@example.test", suffix)

	var createdTenants []string
	t.Cleanup(func() {
		cleanupUsersAndTenants(t, env.ownerDB, createdTenants, []string{emailA, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Domain Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Domain Owner B")

	onbA := ownerA.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Domain Tenant A",
		"tenant_slug":   fmt.Sprintf("dom-tenant-a-%d", suffix),
		"store_name":    "Storefront Alpha",
		"store_slug":    "alpha",
		"currency_code": "USD",
		"time_zone":     "UTC",
	}, true, nil)
	var respA struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(onbA.Body.Bytes(), &respA)
	tenantAID, storeAID := respA.Tenant.ID, respA.Store.ID
	createdTenants = append(createdTenants, tenantAID)

	onbB := ownerB.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Domain Tenant B",
		"tenant_slug":   fmt.Sprintf("dom-tenant-b-%d", suffix),
		"store_name":    "Storefront Beta",
		"store_slug":    "beta",
		"currency_code": "EUR",
		"time_zone":     "Europe/Paris",
	}, true, nil)
	var respB struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(onbB.Body.Bytes(), &respB)
	tenantBID, storeBID := respB.Tenant.ID, respB.Store.ID
	createdTenants = append(createdTenants, tenantBID)

	// Invalid domains rejected.
	for _, badDomain := range []string{"https://shop.example.com", "shop.example.com/path", "127.0.0.1", "localhost"} {
		rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains", map[string]string{"domain": badDomain}, true, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad domain %q status = %d, want 400", badDomain, rec.Code)
		}
	}

	// Register normalized IDN domain.
	rawDomain := fmt.Sprintf("  Bücher.Shop-%d.EXAMPLE. ", suffix)
	wantDomain := fmt.Sprintf("xn--bcher-kva.shop-%d.example", suffix)
	regRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains", map[string]string{"domain": rawDomain}, true, nil)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register domain status = %d body=%s", regRec.Code, regRec.Body.String())
	}
	var regResp struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regResp)
	domain1ID := regResp.Domain.ID
	if regResp.Domain.Domain != wantDomain {
		t.Fatalf("normalized domain = %q, want %q", regResp.Domain.Domain, wantDomain)
	}

	// Verify raw token is NOT stored in DB (only SHA-256 hex digest).
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var storedHash string
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT verification_token_hash FROM public.store_domains WHERE id = $1::uuid`, domain1ID).Scan(&storedHash); err != nil {
		t.Fatalf("query token hash failed: %v", err)
	}
	sum := sha256.Sum256([]byte(regResp.Challenge.Token))
	if storedHash == regResp.Challenge.Token || storedHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("stored token hash mismatch or plaintext leak: stored=%q", storedHash)
	}

	// AUD-004: Pending unverified claim by Store A does NOT block Store B from claiming the same domain;
	// only verified ownership is globally unique!
	if rec := ownerB.do(http.MethodPost, "/api/v1/stores/"+storeBID+"/domains", map[string]string{"domain": wantDomain}, true, nil); rec.Code != http.StatusCreated {
		t.Fatalf("pending domain claim by Store B status = %d, want 201 (no squatting)", rec.Code)
	}
	if rec := ownerB.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains/"+domain1ID+"/verify", nil, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant verify status = %d, want 403", rec.Code)
	}

	// Unverified domain must NOT resolve publicly.
	if rec := ownerA.do(http.MethodGet, "/api/v1/public/store-resolution", nil, false, map[string]string{"Host": wantDomain}); rec.Code != http.StatusNotFound {
		t.Fatalf("unverified public resolution status = %d, want 404", rec.Code)
	}

	// Incorrect DNS TXT record rejected.
	env.dns.SetTXT(regResp.Challenge.TXTRecordName, "arbah-domain-verification=wrong")
	if rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains/"+domain1ID+"/verify", nil, true, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong DNS TXT verify status = %d, want 422", rec.Code)
	}

	// Expired challenge rejected, then regenerated and verified.
	env.advanceTime(25 * time.Hour)
	if rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains/"+domain1ID+"/verify", nil, true, nil); rec.Code != http.StatusConflict {
		t.Fatalf("expired verification status = %d, want 409", rec.Code)
	}

	regenRec := ownerA.do(http.MethodPatch, "/api/v1/stores/"+storeAID+"/domains/"+domain1ID, map[string]any{
		"regenerate_verification": true,
	}, true, nil)
	if regenRec.Code != http.StatusOK {
		t.Fatalf("regenerate verification status = %d body=%s", regenRec.Code, regenRec.Body.String())
	}
	var regenResp struct {
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(regenRec.Body.Bytes(), &regenResp)
	env.dns.SetTXT(regenResp.Challenge.TXTRecordName, regenResp.Challenge.TXTRecordValue)

	verifyOK := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains/"+domain1ID+"/verify", nil, true, nil)
	if verifyOK.Code != http.StatusOK {
		t.Fatalf("verify domain status = %d body=%s", verifyOK.Code, verifyOK.Body.String())
	}

	// Add internal vs public store_settings and check public resolution strips internal settings.
	if _, err := env.ownerDB.Pool().Exec(ctx, `
		UPDATE public.store_settings
		SET settings = '{"public":{"theme":"emerald","brand":"Alpha"},"internal_webhook_secret":"super-secret"}'::jsonb
		WHERE store_id = $1::uuid`, storeAID); err != nil {
		t.Fatalf("update store_settings failed: %v", err)
	}

	// Verified domain resolves publicly; untrusted X-Forwarded-Host ignored; trusted X-Forwarded-Host works; query overrides ignored.
	anon := newAPIClient(t, env.srv)
	pubOK := anon.do(http.MethodGet, "/api/v1/public/store-resolution?tenant_id="+tenantBID+"&store_id="+storeBID, nil, false, map[string]string{
		"Host":             wantDomain + ":443",
		"X-Forwarded-Host": "evil.example.test",
		"RemoteAddr":       "198.51.100.1:4000",
	})
	if pubOK.Code != http.StatusOK {
		t.Fatalf("public resolution status = %d body=%s", pubOK.Code, pubOK.Body.String())
	}
	if strings.Contains(pubOK.Body.String(), "super-secret") {
		t.Fatalf("public resolution leaked private store_settings: %s", pubOK.Body.String())
	}
	var pubResp struct {
		Store stores.PublicStoreResolution `json:"store"`
	}
	_ = json.Unmarshal(pubOK.Body.Bytes(), &pubResp)
	if pubResp.Store.StoreID != storeAID || pubResp.Store.TenantID != tenantAID {
		t.Fatalf("resolved wrong store/tenant: %+v", pubResp.Store)
	}

	trustedProxyOK := anon.do(http.MethodGet, "/api/v1/public/store-resolution", nil, false, map[string]string{
		"Host":             "api-internal.local",
		"X-Forwarded-Host": wantDomain,
		"RemoteAddr":       "127.0.0.1:5000",
	})
	if trustedProxyOK.Code != http.StatusOK {
		t.Fatalf("trusted proxy public resolution status = %d body=%s", trustedProxyOK.Code, trustedProxyOK.Body.String())
	}

	// Malformed Host & Host-header injection rejected (400); unknown domain returns safe 404.
	if rec := anon.do(http.MethodGet, "/api/v1/public/store-resolution", nil, false, map[string]string{
		"Host":             "api-internal.local",
		"X-Forwarded-Host": wantDomain + ", attacker.test",
		"RemoteAddr":       "127.0.0.1:5000",
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("multi X-Forwarded-Host injection status = %d, want 400", rec.Code)
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/store-resolution", nil, false, map[string]string{
		"Host": "unknown-store.example.test",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown domain status = %d, want 404", rec.Code)
	}

	// Direct SQL queries without tenant context under runtimeDB still return 0 rows (RLS enforced).
	for _, tbl := range []string{"tenants", "stores", "store_domains", "store_settings"} {
		var cnt int
		if err := env.runtimeDB.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM public."+tbl).Scan(&cnt); err != nil {
			t.Fatalf("query %s without tenant context failed: %v", tbl, err)
		}
		if cnt != 0 {
			t.Fatalf("RLS leak: COUNT(*) from %s without tenant context = %d, want 0", tbl, cnt)
		}
	}

	// Cache invalidation after store suspension and tenant suspension.
	if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'suspended' WHERE id = $1::uuid`, storeAID); err != nil {
		t.Fatalf("suspend store failed: %v", err)
	}
	// Still cached until invalidated or TTL expires:
	env.storesSvc.InvalidateStoreCache(storeAID)
	if rec := anon.do(http.MethodGet, "/api/v1/public/store-resolution", nil, false, map[string]string{"Host": wantDomain}); rec.Code != http.StatusNotFound {
		t.Fatalf("suspended store after cache invalidation status = %d, want 404", rec.Code)
	}

	// Reactivate store, suspend tenant, advance past cache TTL to verify suspended tenant rejected too.
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'active' WHERE id = $1::uuid`, storeAID)
	_ = anon.do(http.MethodGet, "/api/v1/public/store-resolution", nil, false, map[string]string{"Host": wantDomain}) // repopulate cache
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'suspended' WHERE id = $1::uuid`, tenantAID)
	env.advanceTime(2 * time.Minute)
	if rec := anon.do(http.MethodGet, "/api/v1/public/store-resolution", nil, false, map[string]string{"Host": wantDomain}); rec.Code != http.StatusNotFound {
		t.Fatalf("suspended tenant after cache TTL status = %d, want 404", rec.Code)
	}
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'active' WHERE id = $1::uuid`, tenantAID)

	// Deleting last verified domain rejected; adding/verifying second domain allows primary switch and deleting old domain.
	if rec := ownerA.do(http.MethodDelete, "/api/v1/stores/"+storeAID+"/domains/"+domain1ID, nil, true, nil); rec.Code != http.StatusConflict {
		t.Fatalf("delete last verified domain status = %d, want 409", rec.Code)
	}

	domain2Name := fmt.Sprintf("shop2-%d.example.test", suffix)
	d2Rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains", map[string]string{"domain": domain2Name}, true, nil)
	var d2Resp struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(d2Rec.Body.Bytes(), &d2Resp)
	domain2ID := d2Resp.Domain.ID
	env.dns.SetTXT(d2Resp.Challenge.TXTRecordName, d2Resp.Challenge.TXTRecordValue)
	if rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains/"+domain2ID+"/verify", nil, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("verify domain2 status = %d", rec.Code)
	}

	// Promote domain2 to primary and delete domain1.
	if rec := ownerA.do(http.MethodPatch, "/api/v1/stores/"+storeAID+"/domains/"+domain2ID, map[string]any{"is_primary": true}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("promote domain2 primary status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := ownerA.do(http.MethodDelete, "/api/v1/stores/"+storeAID+"/domains/"+domain1ID, nil, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete non-primary domain1 status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestConcurrencyAndRateLimitIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 2) // burst 2 for verify rate limit test
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("conc-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("conc-b-%d@example.test", suffix)

	var createdTenants []string
	t.Cleanup(func() {
		cleanupUsersAndTenants(t, env.ownerDB, createdTenants, []string{emailA, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Conc A")
	ownerB := registerAndLogin(t, env, emailB, "Conc B")

	var respA, respB struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	rA := ownerA.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name": "Conc A", "tenant_slug": fmt.Sprintf("conc-a-%d", suffix),
		"store_name": "A", "store_slug": "a", "currency_code": "USD", "time_zone": "UTC",
	}, true, nil)
	_ = json.Unmarshal(rA.Body.Bytes(), &respA)
	createdTenants = append(createdTenants, respA.Tenant.ID)

	rB := ownerB.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name": "Conc B", "tenant_slug": fmt.Sprintf("conc-b-%d", suffix),
		"store_name": "B", "store_slug": "b", "currency_code": "USD", "time_zone": "UTC",
	}, true, nil)
	_ = json.Unmarshal(rB.Body.Bytes(), &respB)
	createdTenants = append(createdTenants, respB.Tenant.ID)

	// 1. Concurrent attempts to claim the same unverified domain by different stores both succeed
	// (AUD-004: prevents squatting); duplicate claims within the SAME store return 409.
	contestedDomain := fmt.Sprintf("contested-%d.example.test", suffix)
	const callers = 8
	var wins, conflicts, other atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cl, storeID := ownerA, respA.Store.ID
			if idx%2 == 1 {
				cl, storeID = ownerB, respB.Store.ID
			}
			rec := cl.do(http.MethodPost, "/api/v1/stores/"+storeID+"/domains", map[string]string{"domain": contestedDomain}, true, nil)
			switch rec.Code {
			case http.StatusCreated:
				wins.Add(1)
			case http.StatusConflict:
				conflicts.Add(1)
			default:
				other.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 2 || conflicts.Load() != callers-2 || other.Load() != 0 {
		t.Fatalf("concurrent domain claim: wins=%d conflicts=%d other=%d (want 2 wins, 6 conflicts)", wins.Load(), conflicts.Load(), other.Load())
	}

	// 2. Concurrent primary-domain switching across 2 verified domains on Store A.
	d1Name := fmt.Sprintf("pri1-%d.example.test", suffix)
	d2Name := fmt.Sprintf("pri2-%d.example.test", suffix)
	registerAndVerify := func(dom string) string {
		r := ownerA.do(http.MethodPost, "/api/v1/stores/"+respA.Store.ID+"/domains", map[string]string{"domain": dom}, true, nil)
		var out struct {
			Domain    stores.Domain          `json:"domain"`
			Challenge stores.DomainChallenge `json:"challenge"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		env.dns.SetTXT(out.Challenge.TXTRecordName, out.Challenge.TXTRecordValue)
		vr := ownerA.do(http.MethodPost, "/api/v1/stores/"+respA.Store.ID+"/domains/"+out.Domain.ID+"/verify", nil, true, nil)
		if vr.Code != http.StatusOK {
			t.Fatalf("verify %s status = %d body=%s", dom, vr.Code, vr.Body.String())
		}
		return out.Domain.ID
	}
	d1ID := registerAndVerify(d1Name)
	d2ID := registerAndVerify(d2Name)

	var priErrs atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			target := d1ID
			if idx%2 == 1 {
				target = d2ID
			}
			rec := ownerA.do(http.MethodPatch, "/api/v1/stores/"+respA.Store.ID+"/domains/"+target, map[string]any{"is_primary": true}, true, nil)
			if rec.Code != http.StatusOK {
				priErrs.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if priErrs.Load() != 0 {
		t.Fatalf("concurrent primary-domain updates had %d non-200 responses", priErrs.Load())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var primaryCount int
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.store_domains WHERE store_id = $1::uuid AND is_primary = TRUE`, respA.Store.ID).Scan(&primaryCount); err != nil {
		t.Fatalf("count primary domains failed: %v", err)
	}
	if primaryCount != 1 {
		t.Fatalf("primary domains count = %d, want 1", primaryCount)
	}

	// 3. Domain verify rate limiting triggers 429 (burst was 2, already used twice above).
	d3Rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+respA.Store.ID+"/domains", map[string]string{
		"domain": fmt.Sprintf("ratelim-%d.example.test", suffix),
	}, true, nil)
	var d3 struct {
		Domain struct {
			ID string `json:"id"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(d3Rec.Body.Bytes(), &d3)
	rateLimited := ownerA.do(http.MethodPost, "/api/v1/stores/"+respA.Store.ID+"/domains/"+d3.Domain.ID+"/verify", nil, true, nil)
	if rateLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after verify rate limit burst exhausted, got %d", rateLimited.Code)
	}
}
