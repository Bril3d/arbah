//go:build integration

package identity_test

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
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/alexedwards/argon2id"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func openAuthIntegrationDBs(t *testing.T) (ownerDB, runtimeDB *database.DB) {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run identity integration tests")
	}
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run identity integration tests")
	}

	for _, u := range []string{testURL, migURL} {
		parsed, err := pgxpool.ParseConfig(u)
		if err != nil || !strings.Contains(strings.ToLower(parsed.ConnConfig.Database), "test") {
			t.Fatalf("refusing to run integration tests against non-test database %q", u)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ownerDB, err := database.New(ctx, database.Config{
		URL: testURLOr(migURL), MaxConns: 4, MinConns: 1,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open owner DB failed: %v", err)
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

	runtimeDB, err = database.New(ctx, database.Config{
		URL: testURL, MaxConns: 8, MinConns: 1,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open runtime DB failed: %v", err)
	}
	t.Cleanup(runtimeDB.Close)

	// Verify runtime role is restricted (never superuser or BYPASSRLS).
	var rolSuper, rolBypassRLS bool
	if err := runtimeDB.Pool().QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&rolSuper, &rolBypassRLS); err != nil {
		t.Fatalf("check runtime role failed: %v", err)
	}
	if rolSuper || rolBypassRLS {
		t.Fatalf("identity integration tests must run under restricted role (rolsuper=%v, rolbypassrls=%v)", rolSuper, rolBypassRLS)
	}

	return ownerDB, runtimeDB
}

func testURLOr(s string) string { return s }

type testAuthEnv struct {
	ownerDB    *database.DB
	runtimeDB  *database.DB
	srv        *server.Server
	svc        *identity.Service
	csrf       *middleware.CSRFManager
	clockNow   time.Time
	cookieName string
}

func newTestAuthEnv(t *testing.T, ratePerMin, rateBurst int, secureCookie bool) *testAuthEnv {
	t.Helper()

	ownerDB, runtimeDB := openAuthIntegrationDBs(t)
	repo, err := identity.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("NewPostgresRepository() failed: %v", err)
	}

	// Fast Argon2id parameters only for test execution speed while exercising real Argon2id PHC hashing/verification.
	fastParams := &argon2id.Params{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	hasher := identity.NewPasswordHasher(fastParams)

	env := &testAuthEnv{
		ownerDB:    ownerDB,
		runtimeDB:  runtimeDB,
		clockNow:   time.Now().UTC(),
		cookieName: "arbah_session",
	}

	svc, err := identity.NewService(repo, hasher, identity.ServiceConfig{
		SessionTTL:            time.Hour,
		SessionActivityWindow: 5 * time.Minute,
		Clock:                 func() time.Time { return env.clockNow },
	})
	if err != nil {
		t.Fatalf("NewService() failed: %v", err)
	}
	env.svc = svc

	allowedOrigins := []string{"http://localhost:5173"}
	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "test-csrf-secret-at-least-32-bytes-long", secureCookie, time.Hour, allowedOrigins)
	env.csrf = csrfMgr

	limiter := middleware.NewRateLimiter(ratePerMin, rateBurst)
	handler, err := identity.NewHandler(svc, identity.HandlerConfig{
		SessionCookieName:   env.cookieName,
		SessionCookieSecure: secureCookie,
		SessionTTL:          time.Hour,
	}, csrfMgr, limiter)
	if err != nil {
		t.Fatalf("NewHandler() failed: %v", err)
	}

	cfg := config.Config{
		Env:                 "test",
		HTTPAddr:            "127.0.0.1:0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    10 * time.Second,
		HTTPIdleTimeout:     30 * time.Second,
		HTTPShutdownTimeout: 2 * time.Second,
		LogLevel:            slog.LevelInfo,
		CORS:                config.CORSConfig{AllowedOrigins: allowedOrigins},
	}

	srv, err := server.New(cfg, logging.New(io.Discard, slog.LevelInfo, "test"), runtimeDB, server.WithV1Routes(handler))
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}
	env.srv = srv
	return env
}

func doJSONRequest(
	t *testing.T,
	h http.Handler,
	method, path string,
	body any,
	cookies []*http.Cookie,
	headers map[string]string,
) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body failed: %v", err)
		}
		reader = bytes.NewReader(b)
	}

	req := httptest.NewRequest(method, path, reader)
	req.RemoteAddr = "198.51.100.10:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestIntegrationRegistrationLoginSessionsAndSecurity(t *testing.T) {
	env := newTestAuthEnv(t, 60, 30, false)
	suffix := time.Now().UnixNano()
	rawEmail := fmt.Sprintf("  Alice.%d@Example.COM ", suffix)
	normEmail := fmt.Sprintf("alice.%d@example.com", suffix)
	password := "Strong-Password-123!"

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM users WHERE email = $1", normEmail)
	})

	// 1. Invalid registration input rejected (bad email, short password).
	badRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "bad-email",
		"name":     "Alice",
		"password": password,
	}, nil, nil)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad email register status = %d, want 400", badRec.Code)
	}

	shortPWRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    normEmail,
		"name":     "Alice",
		"password": "short",
	}, nil, nil)
	if shortPWRec.Code != http.StatusBadRequest {
		t.Fatalf("short password register status = %d, want 400", shortPWRec.Code)
	}

	// 2. Successful registration normalizes email and hashes password.
	regRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    rawEmail,
		"name":     "Alice Merchant",
		"password": password,
	}, nil, nil)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201 (%s)", regRec.Code, regRec.Body.String())
	}
	if strings.Contains(regRec.Body.String(), password) || strings.Contains(regRec.Body.String(), "$argon2id$") {
		t.Fatal("register response exposed password or hash")
	}

	var regResp struct {
		User identity.User `json:"user"`
	}
	if err := json.Unmarshal(regRec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("unmarshal register response failed: %v", err)
	}
	if regResp.User.Email != normEmail {
		t.Errorf("registered email = %q, want %q", regResp.User.Email, normEmail)
	}

	// Verify Argon2id hash stored in PostgreSQL and never plaintext.
	var storedHash string
	if err := env.runtimeDB.Pool().QueryRow(context.Background(), `SELECT password_hash FROM user_credentials WHERE user_id = $1::uuid`, regResp.User.ID).Scan(&storedHash); err != nil {
		t.Fatalf("query user_credentials failed: %v", err)
	}
	if !strings.HasPrefix(storedHash, "$argon2id$v=19$") || strings.Contains(storedHash, password) {
		t.Fatalf("invalid stored password hash: %q", storedHash)
	}

	// 3. Duplicate email (different casing) rejected with 409.
	dupRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    strings.ToUpper(normEmail),
		"name":     "Alice Duplicate",
		"password": password,
	}, nil, nil)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want 409", dupRec.Code)
	}

	// 4. Unknown email and wrong password both return identical generic 401 error.
	unknownRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    fmt.Sprintf("missing.%d@example.test", suffix),
		"password": password,
	}, nil, nil)
	wrongPWRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    normEmail,
		"password": "Wrong-Password-999!",
	}, nil, nil)
	if unknownRec.Code != http.StatusUnauthorized || wrongPWRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unknown/wrong credentials, got %d / %d", unknownRec.Code, wrongPWRec.Code)
	}
	var errUnknown, errWrong map[string]any
	_ = json.Unmarshal(unknownRec.Body.Bytes(), &errUnknown)
	_ = json.Unmarshal(wrongPWRec.Body.Bytes(), &errWrong)
	if fmt.Sprint(errUnknown["error"]) != fmt.Sprint(errWrong["error"]) {
		t.Fatalf("login error differed between unknown email and wrong password: %v vs %v", errUnknown["error"], errWrong["error"])
	}

	// 5. Successful login sets HttpOnly + SameSite=Lax cookie, stores SHA-256 hash (not raw token), issues CSRF token.
	loginRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    rawEmail,
		"password": password,
	}, nil, map[string]string{"Origin": "http://localhost:5173"})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200 (%s)", loginRec.Code, loginRec.Body.String())
	}
	if got := loginRec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("CORS Allow-Origin = %q, want http://localhost:5173", got)
	}
	if got := loginRec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("CORS Allow-Credentials = %q, want true", got)
	}

	sessCookie1 := findCookie(loginRec, env.cookieName)
	csrfCookie1 := findCookie(loginRec, "arbah_csrf")
	if sessCookie1 == nil || sessCookie1.Value == "" {
		t.Fatal("expected session cookie on login")
	}
	if !sessCookie1.HttpOnly || sessCookie1.SameSite != http.SameSiteLaxMode || sessCookie1.Path != "/" {
		t.Errorf("cookie security flags invalid: HttpOnly=%v SameSite=%v Path=%q", sessCookie1.HttpOnly, sessCookie1.SameSite, sessCookie1.Path)
	}
	if csrfCookie1 == nil || csrfCookie1.Value == "" {
		t.Fatal("expected CSRF cookie on login")
	}

	// Raw token must NOT be stored in sessions table.
	var rawMatchCount int
	if err := env.runtimeDB.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM sessions WHERE token_hash = $1`, sessCookie1.Value).Scan(&rawMatchCount); err != nil {
		t.Fatalf("query sessions raw check failed: %v", err)
	}
	if rawMatchCount != 0 {
		t.Fatal("raw session token was stored in database!")
	}
	var hashedMatchCount int
	if err := env.runtimeDB.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM sessions WHERE token_hash = $1 AND revoked_at IS NULL`, identity.HashSessionToken(sessCookie1.Value)).Scan(&hashedMatchCount); err != nil {
		t.Fatalf("query sessions hash check failed: %v", err)
	}
	if hashedMatchCount != 1 {
		t.Fatalf("expected 1 active hashed session row, got %d", hashedMatchCount)
	}

	// 6. /me authenticates valid cookie and ignores spoofed user_id headers/params.
	meRec := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/me?user_id=99999999-9999-4999-8999-999999999999", nil, []*http.Cookie{sessCookie1}, map[string]string{
		"X-User-ID": "99999999-9999-4999-8999-999999999999",
	})
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /me status = %d, want 200", meRec.Code)
	}
	var meResp struct {
		User identity.User `json:"user"`
	}
	_ = json.Unmarshal(meRec.Body.Bytes(), &meResp)
	if meResp.User.ID != regResp.User.ID || meResp.User.Email != normEmail {
		t.Fatalf("/me returned wrong user: %+v", meResp.User)
	}
	if strings.Contains(meRec.Body.String(), "password") || strings.Contains(meRec.Body.String(), "token_hash") {
		t.Fatalf("/me response leaked sensitive field: %s", meRec.Body.String())
	}

	// 7. Session rotation on re-login revokes sessCookie1 and issues sessCookie2.
	loginRec2 := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    normEmail,
		"password": password,
	}, []*http.Cookie{sessCookie1}, nil)
	if loginRec2.Code != http.StatusOK {
		t.Fatalf("second login status = %d, want 200", loginRec2.Code)
	}
	sessCookie2 := findCookie(loginRec2, env.cookieName)
	csrfCookie2 := findCookie(loginRec2, "arbah_csrf")
	if sessCookie2 == nil || sessCookie2.Value == sessCookie1.Value {
		t.Fatal("expected new rotated session token on re-login")
	}

	// Old rotated cookie must now be rejected with 401.
	oldMeRec := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{sessCookie1}, nil)
	if oldMeRec.Code != http.StatusUnauthorized {
		t.Fatalf("reused rotated session status = %d, want 401", oldMeRec.Code)
	}

	// 8. Logout without CSRF fails with 403; logout with valid CSRF revokes sessCookie2.
	logoutNoCSRF := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/logout", nil, []*http.Cookie{sessCookie2, csrfCookie2}, nil)
	if logoutNoCSRF.Code != http.StatusForbidden {
		t.Fatalf("logout without CSRF status = %d, want 403", logoutNoCSRF.Code)
	}

	logoutOK := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/logout", nil, []*http.Cookie{sessCookie2, csrfCookie2}, map[string]string{
		middleware.CSRFHeader: csrfCookie2.Value,
		"Origin":              "http://localhost:5173",
	})
	if logoutOK.Code != http.StatusOK {
		t.Fatalf("logout with CSRF status = %d, want 200 (%s)", logoutOK.Code, logoutOK.Body.String())
	}

	// Revoked session cannot be reused.
	afterLogoutMe := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{sessCookie2}, nil)
	if afterLogoutMe.Code != http.StatusUnauthorized {
		t.Fatalf("/me after logout status = %d, want 401", afterLogoutMe.Code)
	}

	// 9. Expired session rejection (advance injectable clock beyond 1h TTL).
	loginRec3 := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    normEmail,
		"password": password,
	}, nil, nil)
	sessCookie3 := findCookie(loginRec3, env.cookieName)
	env.clockNow = env.clockNow.Add(2 * time.Hour)
	expiredMe := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{sessCookie3}, nil)
	if expiredMe.Code != http.StatusUnauthorized {
		t.Fatalf("/me with expired session status = %d, want 401", expiredMe.Code)
	}
}

func TestIntegrationRegistrationTransactionAtomicity(t *testing.T) {
	ownerDB, runtimeDB := openAuthIntegrationDBs(t)
	repo, err := identity.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatalf("NewPostgresRepository() failed: %v", err)
	}

	email := fmt.Sprintf("atomic-%d@example.test", time.Now().UnixNano())
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DELETE FROM users WHERE email = $1", email)
	})

	// Empty passwordHash violates user_credentials_password_hash_not_blank CHECK after users INSERT;
	// transaction rollback must leave zero partial row in users.
	_, err = repo.CreateUserWithCredential(context.Background(), email, "Atomic User", "")
	if err == nil {
		t.Fatal("expected CreateUserWithCredential with blank hash to fail CHECK constraint")
	}

	var count int
	if err := runtimeDB.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email = $1`, email).Scan(&count); err != nil {
		t.Fatalf("query users count failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("transaction failure left %d orphan user rows, want 0", count)
	}
}

func TestIntegrationRateLimitCORSAndSecureCookieConfig(t *testing.T) {
	env := newTestAuthEnv(t, 1, 2, true)

	// Disallowed CORS origin is rejected (403) and gets no Allow-Origin.
	corsRec := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/csrf", nil, nil, map[string]string{
		"Origin": "https://evil.example.com",
	})
	if corsRec.Code != http.StatusForbidden {
		t.Fatalf("unauthorized origin status = %d, want 403", corsRec.Code)
	}
	if got := corsRec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unauthorized origin received Allow-Origin = %q", got)
	}

	// Secure cookie flag check when SessionCookieSecure = true.
	csrfRec := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/csrf", nil, nil, map[string]string{
		"Origin": "http://localhost:5173",
	})
	if csrfRec.Code != http.StatusOK {
		t.Fatalf("GET /csrf status = %d, want 200", csrfRec.Code)
	}
	if c := findCookie(csrfRec, "arbah_csrf"); c == nil || !c.Secure {
		t.Fatalf("expected Secure=true on CSRF cookie when configured, got %+v", c)
	}

	// Verify Secure=true + HttpOnly=true on session cookie during login as well.
	secureEmail := fmt.Sprintf("secure-%d@example.test", time.Now().UnixNano())
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM users WHERE email = $1", secureEmail)
	})
	regRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": secureEmail, "name": "Secure User", "password": "Secure-Password-99!",
	}, nil, nil)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201", regRec.Code)
	}
	loginRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": secureEmail, "password": "Secure-Password-99!",
	}, nil, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200", loginRec.Code)
	}
	if sc := findCookie(loginRec, env.cookieName); sc == nil || !sc.Secure || !sc.HttpOnly || sc.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected Secure=true, HttpOnly=true, SameSite=Lax on session cookie, got %+v", sc)
	}
}

func TestIntegrationRateLimit(t *testing.T) {
	env := newTestAuthEnv(t, 1, 2, false)

	// Rate limit burst=2 allows 2 login attempts, 3rd returns 429 with Retry-After.
	for i := 0; i < 2; i++ {
		rec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
			"email":    "nobody@example.test",
			"password": "Password-123!",
		}, nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}
	limitedRec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "nobody@example.test",
		"password": "Password-123!",
	}, nil, nil)
	if limitedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd attempt status = %d, want 429", limitedRec.Code)
	}
	if limitedRec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on 429 response")
	}
}

func TestIntegrationStoreRBACAndRLSPropagation(t *testing.T) {
	env := newTestAuthEnv(t, 60, 30, false)
	suffix := time.Now().UnixNano()

	tenantAID := fmt.Sprintf("a1000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	tenantBID := fmt.Sprintf("b1000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeA1ID := fmt.Sprintf("a2000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeA2ID := fmt.Sprintf("a3000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeB1ID := fmt.Sprintf("b2000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)

	emails := map[string]string{
		"owner":    fmt.Sprintf("owner-%d@example.test", suffix),
		"admin":    fmt.Sprintf("admin-%d@example.test", suffix),
		"staff":    fmt.Sprintf("staff-%d@example.test", suffix),
		"outsider": fmt.Sprintf("outsider-%d@example.test", suffix),
		"tenantB":  fmt.Sprintf("tenantb-%d@example.test", suffix),
	}
	password := "Store-Member-Pass-99!"

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_settings WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_memberships WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM stores WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM tenants WHERE id IN ($1, $2)", tenantAID, tenantBID)
		for _, em := range emails {
			_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM users WHERE email = $1", em)
		}
	})

	ctx := context.Background()

	// Seed tenants and stores via restricted runtime role inside WithTenantTx.
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name, slug) VALUES ($1, 'Tenant A', $2)`, tenantAID, fmt.Sprintf("rbac-a-%d", suffix)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stores (id, tenant_id, name, slug, currency_code) VALUES ($1, $2, 'Store A1', 'a1', 'USD'), ($3, $2, 'Store A2', 'a2', 'USD')`, storeA1ID, tenantAID, storeA2ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO store_settings (store_id, tenant_id, settings) VALUES ($1, $2, '{"brand":"a1"}'), ($3, $2, '{"brand":"a2"}')`, storeA1ID, tenantAID, storeA2ID)
		return err
	}); err != nil {
		t.Fatalf("seed Tenant A failed: %v", err)
	}

	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name, slug) VALUES ($1, 'Tenant B', $2)`, tenantBID, fmt.Sprintf("rbac-b-%d", suffix)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stores (id, tenant_id, name, slug, currency_code) VALUES ($1, $2, 'Store B1', 'b1', 'EUR')`, storeB1ID, tenantBID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO store_settings (store_id, tenant_id, settings) VALUES ($1, $2, '{"brand":"b1"}')`, storeB1ID, tenantBID)
		return err
	}); err != nil {
		t.Fatalf("seed Tenant B failed: %v", err)
	}

	// Register all 5 users through the real HTTP endpoint.
	userIDs := make(map[string]string, len(emails))
	for key, em := range emails {
		rec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/register", map[string]string{
			"email": em, "name": "User " + key, "password": password,
		}, nil, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("register %s status = %d", key, rec.Code)
		}
		var resp struct {
			User identity.User `json:"user"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		userIDs[key] = resp.User.ID
	}

	// Create memberships: owner/admin/staff in Store A1; tenantB user is owner of Store B1.
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, StoreID: storeA1ID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO store_memberships (tenant_id, store_id, user_id, role)
			VALUES ($1, $2, $3, 'owner'), ($1, $2, $4, 'admin'), ($1, $2, $5, 'staff')
		`, tenantAID, storeA1ID, userIDs["owner"], userIDs["admin"], userIDs["staff"])
		return err
	}); err != nil {
		t.Fatalf("seed Tenant A memberships failed: %v", err)
	}
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID, StoreID: storeB1ID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'owner')`, tenantBID, storeB1ID, userIDs["tenantB"])
		return err
	}); err != nil {
		t.Fatalf("seed Tenant B membership failed: %v", err)
	}

	// Mount test-only store-protected routes exercising RequireAuth + CSRF + RequireStorePermission + WithTenantTx RLS!
	storeProbeHandler := func(c *gin.Context) {
		sc, ok := middleware.StoreContextFromGin(c)
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		var visibleStores int
		var brand string
		err := env.runtimeDB.WithTenantTx(c.Request.Context(), database.TenantContext{
			TenantID: sc.TenantID,
			UserID:   sc.UserID,
			StoreID:  sc.StoreID,
		}, func(ctx context.Context, tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM stores`).Scan(&visibleStores); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `SELECT settings->>'brand' FROM store_settings`).Scan(&brand)
		})
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"role":           sc.Role,
			"tenant_id":      sc.TenantID,
			"store_id":       sc.StoreID,
			"visible_stores": visibleStores,
			"brand":          brand,
		})
	}

	protectedStores := env.srv.Engine().Group("/api/v1/_test/stores/:store_id")
	protectedStores.Use(middleware.RequireAuth(env.svc, env.cookieName), env.csrf.RequireValidCSRF())
	protectedStores.GET("/read", middleware.RequireStorePermission(env.svc, string(identity.PermStoreRead)), storeProbeHandler)
	protectedStores.POST("/ops", middleware.RequireStorePermission(env.svc, string(identity.PermStoreOperations)), storeProbeHandler)
	protectedStores.POST("/manage", middleware.RequireStorePermission(env.svc, string(identity.PermStoreManage)), storeProbeHandler)
	protectedStores.POST("/ownership", middleware.RequireStorePermission(env.svc, string(identity.PermStoreOwnership)), storeProbeHandler)

	// Helper to log in and keep jar-like cookies + CSRF.
	loginUser := func(key string) ([]*http.Cookie, map[string]string) {
		rec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
			"email": emails[key], "password": password,
		}, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s status = %d", key, rec.Code)
		}
		sc := findCookie(rec, env.cookieName)
		cc := findCookie(rec, "arbah_csrf")
		return []*http.Cookie{sc, cc}, map[string]string{
			middleware.CSRFHeader: cc.Value,
			"Origin":              "http://localhost:5173",
			"X-Tenant-ID":         tenantBID, // Deliberate spoof attempt; backend must ignore and use DB membership tenant!
		}
	}

	matrix := []struct {
		userKey string
		method  string
		action  string
		storeID string
		want    int
	}{
		{"owner", http.MethodGet, "read", storeA1ID, http.StatusOK},
		{"owner", http.MethodPost, "ops", storeA1ID, http.StatusOK},
		{"owner", http.MethodPost, "manage", storeA1ID, http.StatusOK},
		{"owner", http.MethodPost, "ownership", storeA1ID, http.StatusOK},

		{"admin", http.MethodGet, "read", storeA1ID, http.StatusOK},
		{"admin", http.MethodPost, "ops", storeA1ID, http.StatusOK},
		{"admin", http.MethodPost, "manage", storeA1ID, http.StatusOK},
		{"admin", http.MethodPost, "ownership", storeA1ID, http.StatusForbidden},

		{"staff", http.MethodGet, "read", storeA1ID, http.StatusOK},
		{"staff", http.MethodPost, "ops", storeA1ID, http.StatusOK},
		{"staff", http.MethodPost, "manage", storeA1ID, http.StatusForbidden},
		{"staff", http.MethodPost, "ownership", storeA1ID, http.StatusForbidden},

		// Non-member, cross-tenant user, and invalid store ID.
		{"outsider", http.MethodGet, "read", storeA1ID, http.StatusForbidden},
		{"tenantB", http.MethodGet, "read", storeA1ID, http.StatusForbidden},
		{"owner", http.MethodGet, "read", storeB1ID, http.StatusForbidden},
		{"owner", http.MethodGet, "read", storeA2ID, http.StatusForbidden},
		{"owner", http.MethodGet, "read", "invalid-store-uuid", http.StatusBadRequest},
	}

	cookiesByUser := map[string][]*http.Cookie{}
	headersByUser := map[string]map[string]string{}
	for k := range emails {
		cookiesByUser[k], headersByUser[k] = loginUser(k)
	}

	for _, tc := range matrix {
		path := fmt.Sprintf("/api/v1/_test/stores/%s/%s", tc.storeID, tc.action)
		rec := doJSONRequest(t, env.srv.Handler(), tc.method, path, nil, cookiesByUser[tc.userKey], headersByUser[tc.userKey])
		if rec.Code != tc.want {
			t.Errorf("%s %s (%s) status = %d, want %d (%s)", tc.userKey, path, tc.method, rec.Code, tc.want, rec.Body.String())
			continue
		}
		if tc.want == http.StatusOK {
			var body struct {
				TenantID      string `json:"tenant_id"`
				StoreID       string `json:"store_id"`
				VisibleStores int    `json:"visible_stores"`
				Brand         string `json:"brand"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if body.TenantID != tenantAID || body.StoreID != tc.storeID || body.VisibleStores != 1 || body.Brand != "a1" {
				t.Errorf("unexpected RLS/RBAC response for %s %s: %+v", tc.userKey, path, body)
			}
		}
	}

	// Verify store_memberships_self_lookup strictly restricts User A from reading User B's memberships.
	if err := env.runtimeDB.WithAuthUserTx(ctx, userIDs["owner"], func(ctx context.Context, tx pgx.Tx) error {
		var count int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM store_memberships WHERE user_id = $1::uuid`, userIDs["tenantB"]).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			t.Fatalf("self_lookup policy leaked %d rows of another user's memberships", count)
		}
		// Ensure stores/tenants remain completely invisible during pre-tenant auth lookup.
		var storeCount int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM stores`).Scan(&storeCount); err != nil {
			return err
		}
		if storeCount != 0 {
			t.Fatalf("WithAuthUserTx unexpectedly saw %d stores without tenant context", storeCount)
		}
		return nil
	}); err != nil {
		t.Fatalf("WithAuthUserTx isolation check failed: %v", err)
	}

	// Keep cookiejar import cleanly unused-safe check if needed (verify standard jar works against httptest.Server).
	ts := httptest.NewServer(env.srv.Handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	loginBody, _ := json.Marshal(map[string]string{"email": emails["owner"], "password": password})
	resp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("cookiejar login failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cookiejar login status = %d, want 200", resp.StatusCode)
	}
	meResp, err := client.Get(ts.URL + "/api/v1/auth/me")
	if err != nil {
		t.Fatalf("cookiejar GET /me failed: %v", err)
	}
	_ = meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("cookiejar GET /me status = %d, want 200", meResp.StatusCode)
	}
}

func TestIntegrationSessionBootstrapAndListUserStoresSecurity(t *testing.T) {
	env := newTestAuthEnv(t, 60, 30, false)
	suffix := time.Now().UnixNano()

	tenantAID := fmt.Sprintf("c1000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	tenantBID := fmt.Sprintf("d1000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeA1ID := fmt.Sprintf("c2000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeB1ID := fmt.Sprintf("d2000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)
	storeB2ID := fmt.Sprintf("d3000000-0000-4000-8000-%012d", suffix%1_000_000_000_000)

	emails := map[string]string{
		"alice":    fmt.Sprintf("alice-stores-%d@example.test", suffix),
		"bob":      fmt.Sprintf("bob-stores-%d@example.test", suffix),
		"outsider": fmt.Sprintf("outsider-stores-%d@example.test", suffix),
	}
	password := "Stores-List-Pass-99!"

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM store_memberships WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM stores WHERE tenant_id IN ($1, $2)", tenantAID, tenantBID)
		_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM tenants WHERE id IN ($1, $2)", tenantAID, tenantBID)
		for _, em := range emails {
			_, _ = env.ownerDB.Pool().Exec(cleanCtx, "DELETE FROM users WHERE email = $1", em)
		}
	})

	ctx := context.Background()

	// 1. Unauthenticated /auth/session returns 200 authenticated=false (no 401), while /auth/me & /auth/stores return 401.
	sessUnauth := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/session", nil, nil, nil)
	if sessUnauth.Code != http.StatusOK {
		t.Fatalf("unauthenticated GET /auth/session status = %d, want 200", sessUnauth.Code)
	}
	if got := sessUnauth.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET /auth/session Cache-Control = %q, want no-store", got)
	}
	var sessUnauthBody struct {
		Authenticated bool           `json:"authenticated"`
		User          *identity.User `json:"user"`
	}
	if err := json.Unmarshal(sessUnauth.Body.Bytes(), &sessUnauthBody); err != nil {
		t.Fatalf("unmarshal session response: %v", err)
	}
	if sessUnauthBody.Authenticated || sessUnauthBody.User != nil {
		t.Fatalf("expected unauthenticated session payload, got %+v", sessUnauthBody)
	}

	storesUnauth := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/stores", nil, nil, nil)
	if storesUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /auth/stores status = %d, want 401", storesUnauth.Code)
	}
	meUnauth := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/me", nil, nil, nil)
	if meUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /auth/me status = %d, want 401", meUnauth.Code)
	}

	// 2. Verify SECURITY DEFINER hardening on public.list_user_stores(uuid).
	var secDef bool
	var configOpts []string
	var publicCanExec, appCanExec bool
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		SELECT
			p.prosecdef,
			COALESCE(p.proconfig, ARRAY[]::text[]),
			has_function_privilege('public', p.oid, 'EXECUTE'),
			has_function_privilege('arbah_app', p.oid, 'EXECUTE')
		FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.proname = 'list_user_stores'
	`).Scan(&secDef, &configOpts, &publicCanExec, &appCanExec); err != nil {
		t.Fatalf("inspect list_user_stores privileges: %v", err)
	}
	if !secDef || publicCanExec || !appCanExec {
		t.Fatalf("unexpected list_user_stores privileges: secDef=%v publicExec=%v appExec=%v", secDef, publicCanExec, appCanExec)
	}
	hasSafeSearchPath := false
	for _, opt := range configOpts {
		if opt == "search_path=pg_catalog, pg_temp" {
			hasSafeSearchPath = true
		}
	}
	if !hasSafeSearchPath {
		t.Fatalf("list_user_stores missing fixed safe search_path, got %v", configOpts)
	}

	// NULL input must fail closed (0 rows) and leave no persistent tenant context.
	var nullCount int
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.list_user_stores(NULL)`).Scan(&nullCount); err != nil {
		t.Fatalf("call list_user_stores(NULL): %v", err)
	}
	if nullCount != 0 {
		t.Fatalf("list_user_stores(NULL) returned %d rows, want 0", nullCount)
	}

	// 3. Seed two tenants & three stores.
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name, slug) VALUES ($1, 'Alpha Corp', $2)`, tenantAID, fmt.Sprintf("alpha-%d", suffix)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO stores (id, tenant_id, name, slug, currency_code, time_zone) VALUES ($1, $2, 'Alpha Shop', 'alpha-shop', 'TND', 'Africa/Tunis')`, storeA1ID, tenantAID)
		return err
	}); err != nil {
		t.Fatalf("seed Tenant A: %v", err)
	}
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID}, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name, slug) VALUES ($1, 'Beta Corp', $2)`, tenantBID, fmt.Sprintf("beta-%d", suffix)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO stores (id, tenant_id, name, slug, currency_code, time_zone)
			VALUES ($1, $2, 'Beta Primary', 'beta-primary', 'EUR', 'UTC'),
			       ($3, $2, 'Beta Outlet', 'beta-outlet', 'USD', 'UTC')
		`, storeB1ID, tenantBID, storeB2ID)
		return err
	}); err != nil {
		t.Fatalf("seed Tenant B: %v", err)
	}

	userIDs := make(map[string]string, len(emails))
	for key, em := range emails {
		rec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/register", map[string]string{
			"email": em, "name": "User " + key, "password": password,
		}, nil, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("register %s status = %d", key, rec.Code)
		}
		var resp struct {
			User identity.User `json:"user"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		userIDs[key] = resp.User.ID
	}

	// Alice owns Alpha Shop and is staff on Beta Outlet. Bob owns Beta Primary only. Outsider belongs nowhere.
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantAID, StoreID: storeA1ID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO store_memberships (tenant_id, store_id, user_id, role) VALUES ($1, $2, $3, 'owner')`, tenantAID, storeA1ID, userIDs["alice"])
		return err
	}); err != nil {
		t.Fatalf("seed Alice A1 membership: %v", err)
	}
	if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantBID}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO store_memberships (tenant_id, store_id, user_id, role)
			VALUES ($1, $2, $3, 'owner'), ($1, $4, $5, 'staff')
		`, tenantBID, storeB1ID, userIDs["bob"], storeB2ID, userIDs["alice"])
		return err
	}); err != nil {
		t.Fatalf("seed Tenant B memberships: %v", err)
	}

	loginCookie := func(key string) *http.Cookie {
		rec := doJSONRequest(t, env.srv.Handler(), http.MethodPost, "/api/v1/auth/login", map[string]string{
			"email": emails[key], "password": password,
		}, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s status = %d", key, rec.Code)
		}
		return findCookie(rec, env.cookieName)
	}

	aliceCookie := loginCookie("alice")
	bobCookie := loginCookie("bob")
	outsiderCookie := loginCookie("outsider")

	// 4. Authenticated /auth/session returns 200 authenticated=true with user.
	sessAuth := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/session", nil, []*http.Cookie{aliceCookie}, nil)
	if sessAuth.Code != http.StatusOK {
		t.Fatalf("authenticated GET /auth/session status = %d, want 200", sessAuth.Code)
	}
	var sessAuthBody struct {
		Authenticated bool           `json:"authenticated"`
		User          *identity.User `json:"user"`
	}
	_ = json.Unmarshal(sessAuth.Body.Bytes(), &sessAuthBody)
	if !sessAuthBody.Authenticated || sessAuthBody.User == nil || sessAuthBody.User.ID != userIDs["alice"] {
		t.Fatalf("unexpected authenticated session body: %+v", sessAuthBody)
	}

	// 5. Alice sees ONLY Alpha Shop (owner) and Beta Outlet (staff) even when attempting to spoof Bob's user_id/tenant_id.
	aliceStoresRec := doJSONRequest(t, env.srv.Handler(), http.MethodGet,
		fmt.Sprintf("/api/v1/auth/stores?user_id=%s&tenant_id=%s", userIDs["bob"], tenantBID),
		nil,
		[]*http.Cookie{aliceCookie},
		map[string]string{"X-User-ID": userIDs["bob"], "X-Store-ID": storeB1ID},
	)
	if aliceStoresRec.Code != http.StatusOK {
		t.Fatalf("alice GET /auth/stores status = %d, want 200 (%s)", aliceStoresRec.Code, aliceStoresRec.Body.String())
	}
	if got := aliceStoresRec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET /auth/stores Cache-Control = %q, want no-store", got)
	}
	var aliceStores struct {
		Stores []identity.UserStoreSummary `json:"stores"`
	}
	if err := json.Unmarshal(aliceStoresRec.Body.Bytes(), &aliceStores); err != nil {
		t.Fatalf("unmarshal alice stores: %v", err)
	}
	if len(aliceStores.Stores) != 2 {
		t.Fatalf("alice got %d stores, want 2 (%+v)", len(aliceStores.Stores), aliceStores.Stores)
	}
	if aliceStores.Stores[0].ID != storeA1ID || aliceStores.Stores[0].Role != identity.RoleOwner || aliceStores.Stores[0].CurrencyCode != "TND" {
		t.Errorf("unexpected alice store[0]: %+v", aliceStores.Stores[0])
	}
	if aliceStores.Stores[1].ID != storeB2ID || aliceStores.Stores[1].Role != identity.RoleStaff || aliceStores.Stores[1].TenantName != "Beta Corp" {
		t.Errorf("unexpected alice store[1]: %+v", aliceStores.Stores[1])
	}

	// Bob sees ONLY Beta Primary (never Alpha Shop or Beta Outlet).
	bobStoresRec := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/stores", nil, []*http.Cookie{bobCookie}, nil)
	var bobStores struct {
		Stores []identity.UserStoreSummary `json:"stores"`
	}
	_ = json.Unmarshal(bobStoresRec.Body.Bytes(), &bobStores)
	if len(bobStores.Stores) != 1 || bobStores.Stores[0].ID != storeB1ID || bobStores.Stores[0].Role != identity.RoleOwner {
		t.Fatalf("bob got unexpected stores: %+v", bobStores.Stores)
	}

	// Outsider sees empty array [].
	outsiderStoresRec := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/stores", nil, []*http.Cookie{outsiderCookie}, nil)
	var outsiderStores struct {
		Stores []identity.UserStoreSummary `json:"stores"`
	}
	_ = json.Unmarshal(outsiderStoresRec.Body.Bytes(), &outsiderStores)
	if len(outsiderStores.Stores) != 0 {
		t.Fatalf("outsider expected 0 stores, got %+v", outsiderStores.Stores)
	}

	// 6. Calling /auth/session with expired cookie clears cookie and returns 200 authenticated=false.
	env.clockNow = env.clockNow.Add(2 * time.Hour)
	expiredSess := doJSONRequest(t, env.srv.Handler(), http.MethodGet, "/api/v1/auth/session", nil, []*http.Cookie{aliceCookie}, nil)
	if expiredSess.Code != http.StatusOK {
		t.Fatalf("expired GET /auth/session status = %d, want 200", expiredSess.Code)
	}
	var expiredBody struct {
		Authenticated bool `json:"authenticated"`
	}
	_ = json.Unmarshal(expiredSess.Body.Bytes(), &expiredBody)
	if expiredBody.Authenticated {
		t.Fatal("expired session unexpectedly reported authenticated=true")
	}
	if cleared := findCookie(expiredSess, env.cookieName); cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("expected expired session cookie to be cleared, got %+v", cleared)
	}
}
