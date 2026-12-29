//go:build integration

package themes_test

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
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/tenants"
	"github.com/Bril3d/arbah/services/api/internal/modules/themes"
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
	ownerDB   *database.DB
	runtimeDB *database.DB
	srv       *server.Server
	dns       *mockDNSResolver
	storesSvc *stores.Service
	themesSvc *themes.Service
	mu        sync.Mutex
	now       time.Time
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

func openIntegrationEnv(t *testing.T, customRegistry *themes.ThemeRegistry) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run themes integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run themes integration tests")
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
		now:       time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC),
	}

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
	storesSvc, _ := stores.NewService(storesRepo, env.dns, stores.ServiceConfig{
		VerificationTTL: 24 * time.Hour,
		CacheTTL:        time.Minute,
		Clock:           env.currentTime,
	})
	env.storesSvc = storesSvc
	verifyLimiter := middleware.NewRateLimiter(1000, 100)
	storesHandler, _ := stores.NewHandler(storesSvc, idSvc, idSvc, csrfMgr, verifyLimiter, stores.HandlerConfig{SessionCookieName: "arbah_session"})

	themesRepo, _ := themes.NewPostgresRepository(runtimeDB)
	reg := customRegistry
	if reg == nil {
		reg = themes.DefaultRegistry()
	}
	themesSvc, err := themes.NewServiceWithRegistry(themesRepo, storesSvc, reg, themes.ServiceConfig{
		CacheTTL:          time.Minute,
		PreviewCodeTTL:    60 * time.Second,
		PreviewSessionTTL: 15 * time.Minute,
		Clock:             env.currentTime,
	})
	if err != nil {
		t.Fatalf("themes service init failed: %v", err)
	}
	env.themesSvc = themesSvc
	themesHandler, err := themes.NewHandler(themesSvc, idSvc, idSvc, csrfMgr, themes.HandlerConfig{SessionCookieName: "arbah_session"})
	if err != nil {
		t.Fatalf("themes handler init failed: %v", err)
	}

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
		server.WithV1Routes(themesHandler),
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
	pass := "ThemePass!2026#Arbah"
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

func onboardTenantAndVerifyDomain(t *testing.T, env *integrationEnv, owner *apiClient, slugSuffix, currency, domain string) (tenantID, storeID, domainID string) {
	t.Helper()
	onb := owner.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name":   "Tenant " + slugSuffix,
		"tenant_slug":   "th-ten-" + slugSuffix,
		"store_name":    "Store " + slugSuffix,
		"store_slug":    "th-store-" + slugSuffix,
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
	return tenantID, storeID, domOut.Domain.ID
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

func TestThemesDraftPublishConcurrencyPreviewAndIsolationIntegration(t *testing.T) {
	env := openIntegrationEnv(t, nil)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("th-a-%d@example.test", suffix)
	emailStaff := fmt.Sprintf("th-staff-%d@example.test", suffix)
	emailB := fmt.Sprintf("th-b-%d@example.test", suffix)
	domainA := fmt.Sprintf("moto-a-%d.example.test", suffix)
	domainAAlt := fmt.Sprintf("moto-a-alt-%d.example.test", suffix)
	domainPending := fmt.Sprintf("moto-a-pend-%d.example.test", suffix)
	domainB := fmt.Sprintf("moto-b-%d.example.test", suffix)

	var tenantIDs []string
	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, tenantIDs, []string{emailA, emailStaff, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Moto Owner A")
	staffA := registerAndLogin(t, env, emailStaff, "Moto Staff A")
	ownerB := registerAndLogin(t, env, emailB, "Moto Owner B")

	tenantA, storeA1, _ := onboardTenantAndVerifyDomain(t, env, ownerA, fmt.Sprintf("a-%d", suffix), "USD", domainA)
	tenantIDs = append(tenantIDs, tenantA)
	tenantB, _, _ := onboardTenantAndVerifyDomain(t, env, ownerB, fmt.Sprintf("b-%d", suffix), "EUR", domainB)
	tenantIDs = append(tenantIDs, tenantB)

	// Add second verified domain and one pending domain on Store A1, plus second store A2 in Tenant A.
	altDomRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/domains", map[string]string{"domain": domainAAlt}, true, nil)
	var altDomOut struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(altDomRec.Body.Bytes(), &altDomOut)
	env.dns.SetTXT(altDomOut.Challenge.TXTRecordName, altDomOut.Challenge.TXTRecordValue)
	if vr := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/domains/"+altDomOut.Domain.ID+"/verify", nil, true, nil); vr.Code != http.StatusOK {
		t.Fatalf("verify alt domain failed: %d", vr.Code)
	}
	_ = ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/domains", map[string]string{"domain": domainPending}, true, nil)

	sA2Rec := ownerA.do(http.MethodPost, "/api/v1/tenants/"+tenantA+"/stores", map[string]string{
		"name": "Moto Store A2", "slug": fmt.Sprintf("a2-%d", suffix), "currency_code": "GBP", "time_zone": "UTC",
	}, true, nil)
	var sA2Out struct {
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(sA2Rec.Body.Bytes(), &sA2Out)
	storeA2 := sA2Out.Store.ID

	invRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/members", map[string]string{
		"email": emailStaff, "role": "staff",
	}, true, nil)
	if invRec.Code != http.StatusAccepted {
		t.Fatalf("invite staff failed: %d %s", invRec.Code, invRec.Body.String())
	}
	var invOut struct {
		InviteToken string `json:"invite_token"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &invOut)
	if accRec := staffA.do(http.MethodPost, "/api/v1/invitations/accept", map[string]string{
		"token": invOut.InviteToken,
	}, true, nil); accRec.Code != http.StatusOK {
		t.Fatalf("accept staff invite failed: %d %s", accRec.Code, accRec.Body.String())
	}

	// 1. Initial GET /themes shows virtual revision=0, moto active, atelier/maison planned.
	listRec := ownerA.do(http.MethodGet, "/api/v1/stores/"+storeA1+"/themes", nil, false, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /themes status = %d body=%s", listRec.Code, listRec.Body.String())
	}
	if cc := listRec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("admin themes Cache-Control = %q, want no-store", cc)
	}
	var listOut struct {
		ActiveThemeKey    themes.ThemeKey           `json:"active_theme_key"`
		SelectionRevision int                       `json:"selection_revision"`
		Registry          []themes.ThemeMetadata    `json:"registry"`
		Configs           []themes.StoreThemeConfig `json:"configs"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listOut); err != nil {
		t.Fatalf("unmarshal themes list: %v", err)
	}
	// Registry contains all 6 implemented themes since migration 00031.
	if listOut.ActiveThemeKey != themes.ThemeKeyMoto || listOut.SelectionRevision != 0 || len(listOut.Configs) != 6 {
		t.Fatalf("unexpected initial themes overview: %+v", listOut)
	}
	regStatus := make(map[themes.ThemeKey]themes.ThemeStatus, len(listOut.Registry))
	for _, meta := range listOut.Registry {
		regStatus[meta.Key] = meta.Status
	}
	if regStatus[themes.ThemeKeyMoto] != themes.ThemeStatusImplemented ||
		regStatus[themes.ThemeKeyPulse] != themes.ThemeStatusImplemented ||
		regStatus[themes.ThemeKeyVolt] != themes.ThemeStatusImplemented ||
		regStatus[themes.ThemeKeyAtelier] != themes.ThemeStatusImplemented ||
		regStatus[themes.ThemeKeyMaison] != themes.ThemeStatusImplemented ||
		regStatus[themes.ThemeKeyMotion] != themes.ThemeStatusImplemented {
		t.Fatalf("unexpected registry statuses: %+v", regStatus)
	}
	if listOut.Configs[0].Revision != 0 || listOut.Configs[0].PublishedRevision != nil || !listOut.Configs[0].Active {
		t.Fatalf("unexpected initial moto config: %+v", listOut.Configs[0])
	}

	// 2. Public GET /public/theme before publish strictly returns 404 (no unpublished storefront leak).
	anon := newAPIClient(t, env.srv)
	pub1 := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA})
	if pub1.Code != http.StatusNotFound {
		t.Fatalf("initial unpublished public theme status = %d, want 404 body=%s", pub1.Code, pub1.Body.String())
	}
	if cc := pub1.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("unpublished public theme Cache-Control = %q, want no-store", cc)
	}
	defaultETag := ""

	// 3. RBAC & Cross-tenant isolation:
	// - Staff can read & create preview, cannot write/publish/switch/reset.
	if rec := staffA.do(http.MethodGet, "/api/v1/stores/"+storeA1+"/themes/moto/preview", nil, false, nil); rec.Code != http.StatusOK {
		t.Fatalf("staff preview read = %d, want 200", rec.Code)
	}
	if rec := staffA.do(http.MethodPut, "/api/v1/stores/"+storeA1+"/themes/moto/draft", map[string]any{
		"expected_revision": 0, "config": listOut.Configs[0].DraftConfig,
	}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("staff save draft = %d, want 403", rec.Code)
	}
	if rec := staffA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/publish", map[string]any{}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("staff publish = %d, want 403", rec.Code)
	}
	// - Owner B cannot access Store A1; Owner A cannot use Store A1 URL with mismatched permissions (and Store A2 is isolated).
	if rec := ownerB.do(http.MethodGet, "/api/v1/stores/"+storeA1+"/themes", nil, false, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant GET themes = %d, want 403", rec.Code)
	}
	if rec := ownerB.do(http.MethodPut, "/api/v1/stores/"+storeA1+"/themes/moto/draft", map[string]any{
		"expected_revision": 0, "config": listOut.Configs[0].DraftConfig,
	}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant PUT draft = %d, want 403", rec.Code)
	}

	// 4. Validation rejections: unsafe URLs, bad hex color, unselectable theme switch.
	badDoc := listOut.Configs[0].DraftConfig
	badJS := "javascript:alert(1)"
	badDoc.GlobalSettings.Branding.LogoURL = &badJS
	if rec := ownerA.do(http.MethodPut, "/api/v1/stores/"+storeA1+"/themes/moto/draft", map[string]any{
		"expected_revision": 0, "config": badDoc,
	}, true, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("javascript logo_url = %d, want 400", rec.Code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/switch", map[string]any{
		"theme_key": "nonexistent_theme",
	}, true, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("switch to unknown theme = %d, want 400", rec.Code)
	}

	// 5. Optimistic concurrency on initial SaveDraft (2 concurrent expected_revision=0 -> 1 succeeds, 1 gets 409).
	draftDoc := listOut.Configs[0].DraftConfig
	draftDoc.GlobalSettings.Branding.BrandName = "Apex Moto Concurrent"
	var okCnt, conflictCnt, otherCnt atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := ownerA.do(http.MethodPut, "/api/v1/stores/"+storeA1+"/themes/moto/draft", map[string]any{
				"expected_revision": 0,
				"config":            draftDoc,
			}, true, nil)
			switch rec.Code {
			case http.StatusOK:
				okCnt.Add(1)
			case http.StatusConflict:
				conflictCnt.Add(1)
			default:
				otherCnt.Add(1)
			}
		}()
	}
	wg.Wait()
	if okCnt.Load() != 1 || conflictCnt.Load() != 1 || otherCnt.Load() != 0 {
		t.Fatalf("concurrent initial SaveDraft: ok=%d conflict=%d other=%d, want 1/1/0", okCnt.Load(), conflictCnt.Load(), otherCnt.Load())
	}

	// Verify Store A2 was completely unaffected by Store A1's save!
	a2List := ownerA.do(http.MethodGet, "/api/v1/stores/"+storeA2+"/themes/moto", nil, false, nil)
	var a2Out struct {
		Theme themes.StoreThemeConfig `json:"theme"`
	}
	_ = json.Unmarshal(a2List.Body.Bytes(), &a2Out)
	if a2Out.Theme.Revision != 0 {
		t.Fatalf("Store A2 revision = %d, want 0 (isolated from Store A1)", a2Out.Theme.Revision)
	}

	// Also verify PublishTheme works directly when NO draft row exists (Store A2 -> rev=1, published_revision=1).
	pubA2 := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA2+"/themes/moto/publish", map[string]any{}, true, nil)
	if pubA2.Code != http.StatusOK {
		t.Fatalf("publish without prior draft on Store A2 = %d body=%s", pubA2.Code, pubA2.Body.String())
	}
	var pubA2Out struct {
		Theme themes.StoreThemeConfig `json:"theme"`
	}
	_ = json.Unmarshal(pubA2.Body.Bytes(), &pubA2Out)
	if pubA2Out.Theme.Revision != 1 || pubA2Out.Theme.PublishedRevision == nil || *pubA2Out.Theme.PublishedRevision != 1 {
		t.Fatalf("unexpected direct publish state on Store A2: %+v", pubA2Out.Theme)
	}

	// 6. Draft does NOT leak to public GET /public/theme before publish (must be 404).
	pubBefore := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA})
	if pubBefore.Code != http.StatusNotFound || strings.Contains(pubBefore.Body.String(), "Apex Moto Concurrent") {
		t.Fatalf("public /theme leaked unpublished draft: status=%d body=%s", pubBefore.Code, pubBefore.Body.String())
	}

	// 7. Authenticated Draft Preview Flow (Staff creates -> Exchange -> Preview Read -> Exit -> Revoked -> Membership Revoked).
	prevSessRec := staffA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/preview-sessions", map[string]any{}, true, nil)
	if prevSessRec.Code != http.StatusCreated {
		t.Fatalf("create preview session status = %d body=%s", prevSessRec.Code, prevSessRec.Body.String())
	}
	var prevSessOut themes.PreviewSessionCreated
	_ = json.Unmarshal(prevSessRec.Body.Bytes(), &prevSessOut)
	if len(prevSessOut.PreviewDomains) != 2 {
		t.Fatalf("expected 2 verified preview_domains (excluding pending), got %v", prevSessOut.PreviewDomains)
	}

	// Cross-store exchange rejected (401).
	if rec := anon.do(http.MethodPost, "/api/v1/public/theme-preview/exchange", map[string]string{
		"exchange_code": prevSessOut.ExchangeCode,
	}, false, map[string]string{"Host": domainB}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cross-store preview exchange = %d, want 401", rec.Code)
	}

	// Valid exchange succeeds.
	exchRec := anon.do(http.MethodPost, "/api/v1/public/theme-preview/exchange", map[string]string{
		"exchange_code": prevSessOut.ExchangeCode,
	}, false, map[string]string{"Host": domainA})
	if exchRec.Code != http.StatusOK {
		t.Fatalf("preview exchange = %d body=%s", exchRec.Code, exchRec.Body.String())
	}
	if cc := exchRec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("preview exchange Cache-Control = %q, want no-store", cc)
	}
	var exchOut themes.PreviewExchangeResult
	_ = json.Unmarshal(exchRec.Body.Bytes(), &exchOut)

	// Single-use replay rejected (401).
	if rec := anon.do(http.MethodPost, "/api/v1/public/theme-preview/exchange", map[string]string{
		"exchange_code": prevSessOut.ExchangeCode,
	}, false, map[string]string{"Host": domainA}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed preview exchange = %d, want 401", rec.Code)
	}

	// Preview read returns draft_config with no-store; cross-store rejected (401).
	prevRead := anon.do(http.MethodGet, "/api/v1/public/theme-preview", nil, false, map[string]string{
		"Host":                    domainA,
		themes.PreviewTokenHeader: exchOut.PreviewToken,
	})
	if prevRead.Code != http.StatusOK || !strings.Contains(prevRead.Body.String(), "Apex Moto Concurrent") {
		t.Fatalf("preview read = %d body=%s", prevRead.Code, prevRead.Body.String())
	}
	if cc := prevRead.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("preview read Cache-Control = %q, want no-store", cc)
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme-preview", nil, false, map[string]string{
		"Host":                    domainB,
		themes.PreviewTokenHeader: exchOut.PreviewToken,
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cross-store preview read = %d, want 401", rec.Code)
	}

	// Exit revokes token.
	exitRec := anon.do(http.MethodPost, "/api/v1/public/theme-preview/exit", nil, false, map[string]string{
		"Host":                    domainA,
		themes.PreviewTokenHeader: exchOut.PreviewToken,
	})
	if exitRec.Code != http.StatusOK {
		t.Fatalf("preview exit = %d", exitRec.Code)
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme-preview", nil, false, map[string]string{
		"Host":                    domainA,
		themes.PreviewTokenHeader: exchOut.PreviewToken,
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked preview token read = %d, want 401", rec.Code)
	}

	// Membership revocation invalidates existing preview token immediately!
	prevSess2Rec := staffA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/preview-sessions", map[string]any{}, true, nil)
	var prevSess2 themes.PreviewSessionCreated
	_ = json.Unmarshal(prevSess2Rec.Body.Bytes(), &prevSess2)
	exch2Rec := anon.do(http.MethodPost, "/api/v1/public/theme-preview/exchange", map[string]string{
		"exchange_code": prevSess2.ExchangeCode,
	}, false, map[string]string{"Host": domainA})
	var exch2 themes.PreviewExchangeResult
	_ = json.Unmarshal(exch2Rec.Body.Bytes(), &exch2)

	if rmRec := ownerA.do(http.MethodDelete, "/api/v1/stores/"+storeA1+"/members/"+staffA.userID, nil, true, nil); rmRec.Code != http.StatusOK {
		t.Fatalf("remove staff failed: %d body=%s", rmRec.Code, rmRec.Body.String())
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme-preview", nil, false, map[string]string{
		"Host":                    domainA,
		themes.PreviewTokenHeader: exch2.PreviewToken,
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("preview token after membership revocation = %d, want 401", rec.Code)
	}

	// 7b. Server-side has_previewed flag persists across sessions in GET /themes.
	afterPrevList := ownerA.do(http.MethodGet, "/api/v1/stores/"+storeA1+"/themes", nil, false, nil)
	if afterPrevList.Code != http.StatusOK || !strings.Contains(afterPrevList.Body.String(), `"has_previewed":true`) {
		t.Fatalf("expected has_previewed:true after creating preview session, got %d body=%s", afterPrevList.Code, afterPrevList.Body.String())
	}

	// 8. Publish draft -> public theme updates, ETag changes, ResetDraft works.
	pubA1 := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/publish", map[string]any{
		"expected_revision": 1,
	}, true, nil)
	if pubA1.Code != http.StatusOK {
		t.Fatalf("publish Store A1 failed: %d body=%s", pubA1.Code, pubA1.Body.String())
	}
	pubAfter := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA})
	if pubAfter.Code != http.StatusOK || !strings.Contains(pubAfter.Body.String(), "Apex Moto Concurrent") {
		t.Fatalf("public theme after publish = %d body=%s", pubAfter.Code, pubAfter.Body.String())
	}
	pubETag := pubAfter.Header().Get("ETag")
	if pubETag == defaultETag || !strings.Contains(pubETag, ":moto:2:") {
		t.Fatalf("expected updated rev=2 ETag, got %q (default was %q)", pubETag, defaultETag)
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA, "If-None-Match": `W/"stale"`}); rec.Code != http.StatusOK {
		t.Fatalf("stale If-None-Match should return 200, got %d", rec.Code)
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA, "If-None-Match": pubETag}); rec.Code != http.StatusNotModified {
		t.Fatalf("matching If-None-Match should return 304, got %d", rec.Code)
	}

	// Store metadata update invalidates ThemeCache via meta_hash freshness check!
	if rec := ownerA.do(http.MethodPatch, "/api/v1/stores/"+storeA1, map[string]string{"name": "Renamed Moto Shop"}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("update store name failed: %d", rec.Code)
	}
	pubRenamed := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA})
	if pubRenamed.Code != http.StatusOK || !strings.Contains(pubRenamed.Body.String(), "Renamed Moto Shop") || pubRenamed.Header().Get("ETag") == pubETag {
		t.Fatalf("store metadata update did not refresh public theme/ETag: code=%d etag=%q body=%s", pubRenamed.Code, pubRenamed.Header().Get("ETag"), pubRenamed.Body.String())
	}

	// Deleted domain fails closed even when store ThemeCache is warm!
	if rec := ownerA.do(http.MethodDelete, "/api/v1/stores/"+storeA1+"/domains/"+altDomOut.Domain.ID, nil, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete alt domain failed: %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainAAlt}); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted domain /public/theme = %d, want 404", rec.Code)
	}

	// Save another draft (rev 2 -> 3) then ResetDraftToPublished (rev 3 -> 4) restores published brand name.
	draftDoc.GlobalSettings.Branding.BrandName = "Temporary Unwanted Draft"
	if rec := ownerA.do(http.MethodPut, "/api/v1/stores/"+storeA1+"/themes/moto/draft", map[string]any{
		"expected_revision": 2, "config": draftDoc,
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("save draft rev 2->3 failed: %d", rec.Code)
	}
	resetRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/reset-draft", map[string]any{
		"expected_revision": 3,
	}, true, nil)
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset draft failed: %d body=%s", resetRec.Code, resetRec.Body.String())
	}
	var resetOut struct {
		Theme themes.StoreThemeConfig `json:"theme"`
	}
	_ = json.Unmarshal(resetRec.Body.Bytes(), &resetOut)
	if resetOut.Theme.Revision != 4 || resetOut.Theme.DraftConfig.GlobalSettings.Branding.BrandName != "Apex Moto Concurrent" || resetOut.Theme.HasUnpublishedChanges {
		t.Fatalf("unexpected reset draft result: %+v", resetOut.Theme)
	}

	// Unpublish enforces authorization and immediately removes public access while preserving draft.
	if rec := anon.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/unpublish", map[string]any{}, false, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous unpublish = %d, want 401", rec.Code)
	}
	if rec := staffA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/unpublish", map[string]any{}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("staff unpublish = %d, want 403", rec.Code)
	}
	if rec := ownerB.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/unpublish", map[string]any{}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant unpublish = %d, want 403", rec.Code)
	}
	unpubRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/unpublish", map[string]any{
		"expected_revision": 4,
	}, true, nil)
	if unpubRec.Code != http.StatusOK {
		t.Fatalf("unpublish Store A1 failed: %d body=%s", unpubRec.Code, unpubRec.Body.String())
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusNotFound {
		t.Fatalf("public /theme after unpublish = %d, want 404", rec.Code)
	}
	// Republish recovers cleanly.
	if rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/publish", map[string]any{
		"expected_revision": 5,
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("republish Store A1 failed: %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA}); rec.Code != http.StatusOK {
		t.Fatalf("public /theme after republish = %d, want 200", rec.Code)
	}

	// Preview expiration via clock advance.
	prevSess3Rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA1+"/themes/moto/preview-sessions", map[string]any{}, true, nil)
	var prevSess3 themes.PreviewSessionCreated
	_ = json.Unmarshal(prevSess3Rec.Body.Bytes(), &prevSess3)
	env.advanceTime(61 * time.Second)
	if rec := anon.do(http.MethodPost, "/api/v1/public/theme-preview/exchange", map[string]string{
		"exchange_code": prevSess3.ExchangeCode,
	}, false, map[string]string{"Host": domainA}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired exchange_code = %d, want 401", rec.Code)
	}
}

func TestNonDestructiveThemeSwitchingIntegration(t *testing.T) {
	// Register an injectable registry with both moto and selectable atelier to test non-destructive switching.
	allowed := map[themes.PageKey][]string{
		themes.PageKeyHome:    {"hero_showcase", "category_grid", "featured_products", "feature_strip", "promo_banner", "brand_story", "faq_or_notices"},
		themes.PageKeyCatalog: {"promo_banner", "feature_strip", "faq_or_notices"},
		themes.PageKeyProduct: {"feature_strip", "faq_or_notices", "promo_banner"},
	}
	testReg, err := themes.NewRegistry(
		themes.ThemeMetadata{
			Key: themes.ThemeKeyMoto, Name: "Moto", Version: "1.0.0",
			Status: themes.ThemeStatusImplemented, Selectable: true,
			FontPresets: []string{"moto_industrial", "moto_technical"}, RadiusPresets: []string{"machined", "sharp", "soft"},
			AllowedSections: allowed,
		},
		themes.ThemeMetadata{
			Key: themes.ThemeKeyAtelier, Name: "Atelier Test", Version: "1.0.0",
			Status: themes.ThemeStatusImplemented, Selectable: true,
			FontPresets: []string{"atelier_serif", "editorial", "modern"}, RadiusPresets: []string{"rounded", "sharp", "soft"},
			AllowedSections: allowed,
		},
	)
	if err != nil {
		t.Fatalf("NewRegistry() failed: %v", err)
	}

	env := openIntegrationEnv(t, testReg)
	suffix := time.Now().UnixNano()
	email := fmt.Sprintf("switch-%d@example.test", suffix)
	domain := fmt.Sprintf("switch-%d.example.test", suffix)
	var tenantIDs []string
	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, tenantIDs, []string{email})
	})

	owner := registerAndLogin(t, env, email, "Switch Owner")
	tenantID, storeID, _ := onboardTenantAndVerifyDomain(t, env, owner, fmt.Sprintf("sw-%d", suffix), "USD", domain)
	tenantIDs = append(tenantIDs, tenantID)

	// Customize & publish moto.
	motoDoc := themes.DefaultThemeConfig(themes.ThemeKeyMoto, "Moto Custom", nil)
	motoDoc.GlobalSettings.Branding.BrandName = "Moto Preserved Brand"
	if rec := owner.do(http.MethodPut, "/api/v1/stores/"+storeID+"/themes/moto/draft", map[string]any{
		"expected_revision": 0, "config": motoDoc,
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("save moto draft failed: %d", rec.Code)
	}
	if rec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/themes/moto/publish", map[string]any{"expected_revision": 1}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("publish moto failed: %d", rec.Code)
	}

	// Switch to atelier, customize & publish atelier.
	if rec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/themes/switch", map[string]any{"theme_key": "atelier"}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("switch to atelier failed: %d body=%s", rec.Code, rec.Body.String())
	}
	atelierDoc := themes.DefaultThemeConfig(themes.ThemeKeyAtelier, "Atelier Custom", nil)
	atelierDoc.GlobalSettings.Branding.BrandName = "Atelier Boutique Brand"
	if rec := owner.do(http.MethodPut, "/api/v1/stores/"+storeID+"/themes/atelier/draft", map[string]any{
		"expected_revision": 1, "config": atelierDoc,
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("save atelier draft failed: %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/themes/atelier/publish", map[string]any{"expected_revision": 2}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("publish atelier failed: %d", rec.Code)
	}

	anon := newAPIClient(t, env.srv)
	pubAtelier := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domain})
	if pubAtelier.Code != http.StatusOK || !strings.Contains(pubAtelier.Body.String(), "Atelier Boutique Brand") {
		t.Fatalf("expected atelier active publicly, got %d %s", pubAtelier.Code, pubAtelier.Body.String())
	}

	// Switch back to moto -> moto config is preserved non-destructively!
	if rec := owner.do(http.MethodPost, "/api/v1/stores/"+storeID+"/themes/switch", map[string]any{"theme_key": "moto"}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("switch back to moto failed: %d", rec.Code)
	}
	pubMoto := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domain})
	if pubMoto.Code != http.StatusOK || !strings.Contains(pubMoto.Body.String(), "Moto Preserved Brand") {
		t.Fatalf("expected moto preserved publicly after switch back, got %d %s", pubMoto.Code, pubMoto.Body.String())
	}
}

func TestConcurrentPublishTokenHashingAndStoreIntegrityIntegration(t *testing.T) {
	env := openIntegrationEnv(t, nil)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("sec-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("sec-b-%d@example.test", suffix)
	domainA := fmt.Sprintf("sec-a-%d.example.test", suffix)
	domainB := fmt.Sprintf("sec-b-%d.example.test", suffix)

	var tenantIDs []string
	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, tenantIDs, []string{emailA, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Sec Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Sec Owner B")

	tenantA, storeA, _ := onboardTenantAndVerifyDomain(t, env, ownerA, fmt.Sprintf("seca-%d", suffix), "USD", domainA)
	tenantIDs = append(tenantIDs, tenantA)
	tenantB, storeB, _ := onboardTenantAndVerifyDomain(t, env, ownerB, fmt.Sprintf("secb-%d", suffix), "EUR", domainB)
	tenantIDs = append(tenantIDs, tenantB)

	// Save unicode draft on Store A (revision 0 -> 1).
	docA := themes.DefaultThemeConfig(themes.ThemeKeyMoto, "Café Moto — Édition", nil)
	docA.GlobalSettings.SEO.Title = "Café Moto — Édition · دراجة نارية"
	docA.GlobalSettings.Branding.BrandName = "Store A — オートバイ"
	if rec := ownerA.do(http.MethodPut, "/api/v1/stores/"+storeA+"/themes/moto/draft", map[string]any{
		"expected_revision": 0, "config": docA,
	}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("save unicode draft A failed: %d body=%s", rec.Code, rec.Body.String())
	}

	// Verify Store A preview session stores ONLY SHA-256 hex hashes, never raw code or token.
	psRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA+"/themes/moto/preview-sessions", map[string]any{}, true, nil)
	if psRec.Code != http.StatusCreated {
		t.Fatalf("create preview session failed: %d", psRec.Code)
	}
	var ps themes.PreviewSessionCreated
	_ = json.Unmarshal(psRec.Body.Bytes(), &ps)

	anon := newAPIClient(t, env.srv)
	exRec := anon.do(http.MethodPost, "/api/v1/public/theme-preview/exchange", map[string]string{
		"exchange_code": ps.ExchangeCode,
	}, false, map[string]string{"Host": domainA})
	if exRec.Code != http.StatusOK {
		t.Fatalf("exchange preview code failed: %d", exRec.Code)
	}
	var ex themes.PreviewExchangeResult
	_ = json.Unmarshal(exRec.Body.Bytes(), &ex)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var codeHash, tokenHash string
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		SELECT exchange_code_hash, COALESCE(preview_token_hash, '')
		FROM public.store_theme_preview_sessions
		WHERE store_id = $1::uuid
		ORDER BY created_at DESC LIMIT 1`, storeA).Scan(&codeHash, &tokenHash); err != nil {
		t.Fatalf("inspect preview session row failed: %v", err)
	}
	if codeHash == ps.ExchangeCode || len(codeHash) != 64 || tokenHash == ex.PreviewToken || len(tokenHash) != 64 {
		t.Fatalf("preview session did not store SHA-256 hashes exclusively: codeLen=%d tokLen=%d", len(codeHash), len(tokenHash))
	}

	// Concurrent publish with expected_revision=1 -> exactly 1 succeeds, 1 conflicts (409).
	var okCnt, conflictCnt, otherCnt atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeA+"/themes/moto/publish", map[string]any{
				"expected_revision": 1,
			}, true, nil)
			switch rec.Code {
			case http.StatusOK:
				okCnt.Add(1)
			case http.StatusConflict:
				conflictCnt.Add(1)
			default:
				otherCnt.Add(1)
			}
		}()
	}
	wg.Wait()
	if okCnt.Load() != 1 || conflictCnt.Load() != 1 || otherCnt.Load() != 0 {
		t.Fatalf("concurrent publish expected 1/1/0, got ok=%d conflict=%d other=%d", okCnt.Load(), conflictCnt.Load(), otherCnt.Load())
	}

	// Verify Store A public theme preserves Unicode intact and Store B remains strictly 404 while unpublished.
	pubA := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainA})
	pubB := anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainB})
	if pubA.Code != http.StatusOK || !strings.Contains(pubA.Body.String(), "Café Moto — Édition · دراجة نارية") {
		t.Fatalf("Store A unicode SEO title lost or corrupted: %d %s", pubA.Code, pubA.Body.String())
	}
	if pubB.Code != http.StatusNotFound || strings.Contains(pubB.Body.String(), "オートバイ") || strings.Contains(pubB.Body.String(), "Café Moto") {
		t.Fatalf("unpublished Store B should return 404 without leaking Store A data: %d %s", pubB.Code, pubB.Body.String())
	}
	// Publish Store B and verify distinct ETags and strict tenant isolation.
	if rec := ownerB.do(http.MethodPost, "/api/v1/stores/"+storeB+"/themes/moto/publish", map[string]any{}, true, nil); rec.Code != http.StatusOK {
		t.Fatalf("publish Store B failed: %d body=%s", rec.Code, rec.Body.String())
	}
	pubB = anon.do(http.MethodGet, "/api/v1/public/theme", nil, false, map[string]string{"Host": domainB})
	if pubB.Code != http.StatusOK || strings.Contains(pubB.Body.String(), "オートバイ") || strings.Contains(pubB.Body.String(), "Café Moto") {
		t.Fatalf("Store B leaked Store A theme data: %d %s", pubB.Code, pubB.Body.String())
	}
	if pubA.Header().Get("ETag") == pubB.Header().Get("ETag") {
		t.Fatalf("Store A and Store B shared identical ETag: %q", pubA.Header().Get("ETag"))
	}

	// Confirm stores table currency_code and store_id remain untouched.
	var curA, curB string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT currency_code FROM public.stores WHERE id = $1::uuid`, storeA).Scan(&curA)
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT currency_code FROM public.stores WHERE id = $1::uuid`, storeB).Scan(&curB)
	if strings.TrimSpace(curA) != "USD" || strings.TrimSpace(curB) != "EUR" {
		t.Fatalf("theme publish unexpectedly altered store currencies: A=%q B=%q", curA, curB)
	}
}
