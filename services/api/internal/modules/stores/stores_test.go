package stores

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/gin-gonic/gin"
)

func TestNormalizeDomain(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"Shop.Example.COM", "shop.example.com"},
		{"  shop.example.com. ", "shop.example.com"},
		{"sub.domain-1.example.co.uk", "sub.domain-1.example.co.uk"},
		{"münich.example", "xn--mnich-kva.example"},
	}
	for _, tc := range valid {
		got, err := NormalizeDomain(tc.in)
		if err != nil {
			t.Fatalf("NormalizeDomain(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"localhost",
		"https://shop.example.com",
		"shop.example.com/store",
		"shop.example.com:8080",
		"user@shop.example.com",
		"*.example.com",
		"127.0.0.1",
		"192.168.1.10",
		"::1",
		"[::1]",
		"shop..example.com",
		".shop.example.com",
		"-shop.example.com",
		"shop-.example.com",
		"shop.1234",
		"shop_1.example.com",
	}
	for _, raw := range invalid {
		if got, err := NormalizeDomain(raw); err == nil {
			t.Errorf("NormalizeDomain(%q) = %q, want error", raw, got)
		}
	}
}

func TestExtractHostFromRequest(t *testing.T) {
	trusted, err := ParseTrustedProxyNets([]string{"127.0.0.1", "10.0.0.0/8"})
	if err != nil {
		t.Fatalf("ParseTrustedProxyNets() unexpected error: %v", err)
	}

	t.Run("ignores X-Forwarded-Host from untrusted peer", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/store-resolution", nil)
		req.RemoteAddr = "198.51.100.10:5000"
		req.Host = "store.example.com:443"
		req.Header.Set("X-Forwarded-Host", "evil.example.com")

		host, err := ExtractHostFromRequest(req, trusted)
		if err != nil {
			t.Fatalf("ExtractHostFromRequest() unexpected error: %v", err)
		}
		if host != "store.example.com" {
			t.Errorf("host = %q, want store.example.com", host)
		}
	})

	t.Run("honors X-Forwarded-Host from trusted proxy", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/store-resolution", nil)
		req.RemoteAddr = "10.1.2.3:5000"
		req.Host = "internal-api.local:8080"
		req.Header.Set("X-Forwarded-Host", "Merchant.Example.com:443")

		host, err := ExtractHostFromRequest(req, trusted)
		if err != nil {
			t.Fatalf("ExtractHostFromRequest() unexpected error: %v", err)
		}
		if host != "merchant.example.com" {
			t.Errorf("host = %q, want merchant.example.com", host)
		}
	})

	t.Run("rejects multi-value X-Forwarded-Host injection from trusted proxy", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/store-resolution", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Host = "api.local"
		req.Header.Set("X-Forwarded-Host", "a.example.com, b.example.com")

		if _, err := ExtractHostFromRequest(req, trusted); err == nil {
			t.Fatal("expected error for comma-separated X-Forwarded-Host")
		}
	})

	t.Run("rejects duplicate Host header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/store-resolution", nil)
		req.Host = "a.example.com"
		req.Header.Add("Host", "a.example.com")
		req.Header.Add("Host", "b.example.com")

		if _, err := ExtractHostFromRequest(req, trusted); err == nil {
			t.Fatal("expected error for duplicate Host headers")
		}
	})

	t.Run("rejects IP host", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/store-resolution", nil)
		req.Host = "127.0.0.1:8080"

		if _, err := ExtractHostFromRequest(req, nil); err == nil {
			t.Fatal("expected error for IP Host")
		}
	})
}

func TestVerificationTokenAndMatching(t *testing.T) {
	raw, hash, err := GenerateVerificationToken()
	if err != nil {
		t.Fatalf("GenerateVerificationToken() error: %v", err)
	}
	if raw == "" || raw == hash {
		t.Fatal("raw token must be non-empty and distinct from hash")
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64", len(hash))
	}
	if !matchesVerificationTXTRecords([]string{"v=spf1 ~all", TXTRecordValue(raw)}, hash) {
		t.Fatal("expected matching TXT record to validate")
	}
	if matchesVerificationTXTRecords([]string{"arbah-domain-verification=wrong-token"}, hash) {
		t.Fatal("expected mismatched TXT record to fail")
	}
}

func TestResolutionCacheTTLAndInvalidation(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	cache := NewResolutionCache(time.Minute, func() time.Time { return now })

	res1 := PublicStoreResolution{
		StoreID:  "store-1",
		TenantID: "tenant-1",
		Domain:   "shop1.example.com",
	}
	res2 := PublicStoreResolution{
		StoreID:  "store-2",
		TenantID: "tenant-1",
		Domain:   "shop2.example.com",
	}
	cache.Set(res1)
	cache.Set(res2)

	if got, ok := cache.Get("shop1.example.com"); !ok || got.StoreID != "store-1" {
		t.Fatalf("expected cache hit for shop1.example.com")
	}

	cache.InvalidateStore("store-1")
	if _, ok := cache.Get("shop1.example.com"); ok {
		t.Fatal("expected shop1.example.com to be evicted after InvalidateStore")
	}
	if _, ok := cache.Get("shop2.example.com"); !ok {
		t.Fatal("expected shop2.example.com to remain cached")
	}

	now = now.Add(61 * time.Second)
	if _, ok := cache.Get("shop2.example.com"); ok {
		t.Fatal("expected shop2.example.com to expire after TTL")
	}
}

func TestValidationHelpers(t *testing.T) {
	if got, err := NormalizeCurrencyCode(" usd "); err != nil || got != "USD" {
		t.Fatalf("NormalizeCurrencyCode() = %q, %v", got, err)
	}
	if _, err := NormalizeCurrencyCode("US"); err == nil {
		t.Fatal("expected error for 2-letter currency")
	}
	if got, err := ValidateTimeZone("America/New_York"); err != nil || got != "America/New_York" {
		t.Fatalf("ValidateTimeZone() = %q, %v", got, err)
	}
	if _, err := ValidateTimeZone("Local"); err == nil {
		t.Fatal("expected error for Local timezone")
	}
	if _, err := ValidateTimeZone("Mars/Olympus_Mons"); err == nil {
		t.Fatal("expected error for invalid timezone")
	}
}

type countingResolveRepo struct {
	Repository
	resolveCalls atomic.Int32
}

func (r *countingResolveRepo) ResolvePublicStoreByDomain(_ context.Context, _ string) (PublicStoreResolution, error) {
	r.resolveCalls.Add(1)
	return PublicStoreResolution{}, ErrNotFound
}

func TestNegativeCachePreventsRepeatedDBLookups(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	repo := &countingResolveRepo{}
	svc, err := NewService(repo, nil, ServiceConfig{
		CacheTTL: time.Minute,
		Clock:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewService() error: %v", err)
	}

	for i := 0; i < 5; i++ {
		if _, err := svc.ResolvePublicStore(context.Background(), "missing.example.com"); err != ErrNotFound {
			t.Fatalf("attempt %d: got err %v, want ErrNotFound", i, err)
		}
	}
	if got := repo.resolveCalls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 DB lookup for repeated unknown host, got %d", got)
	}

	// After negative TTL (10s) expires, lookup hits DB again.
	now = now.Add(11 * time.Second)
	_, _ = svc.ResolvePublicStore(context.Background(), "missing.example.com")
	if got := repo.resolveCalls.Load(); got != 2 {
		t.Fatalf("expected lookup after negative TTL expiry, got %d", got)
	}
}

type stubAuthn struct{}

func (stubAuthn) AuthenticateToken(_ context.Context, _ string) (middleware.AuthPrincipal, error) {
	return middleware.AuthPrincipal{UserID: "11111111-1111-4111-8111-111111111111", SessionID: "22222222-2222-4222-8222-222222222222"}, nil
}

type stubAuthz struct{}

func (stubAuthz) AuthorizeStoreAccess(_ context.Context, userID, storeID, _ string) (middleware.StoreContext, error) {
	return middleware.StoreContext{
		TenantID: "33333333-3333-4333-8333-333333333333",
		StoreID:  storeID,
		UserID:   userID,
		Role:     "owner",
	}, nil
}

func TestStoresHandlerRateLimits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &countingResolveRepo{}
	svc, err := NewService(repo, nil, ServiceConfig{CacheTTL: time.Minute})
	if err != nil {
		t.Fatalf("NewService() error: %v", err)
	}
	csrf := middleware.NewCSRFManager("arbah_csrf", "test-csrf-secret-at-least-32-chars-long", false, time.Hour, []string{"http://localhost:5173"})
	h, err := NewHandler(svc, stubAuthn{}, stubAuthz{}, csrf, middleware.NewRateLimiter(10, 2), HandlerConfig{
		SessionCookieName:              "arbah_session",
		ResolutionRateLimitPerMinute:   1,
		ResolutionRateLimitBurst:       2,
		MemberRateLimitPerMinute:       1,
		MemberRateLimitBurst:           1,
		DomainCreateRateLimitPerMinute: 1,
		DomainCreateRateLimitBurst:     1,
	})
	if err != nil {
		t.Fatalf("NewHandler() error: %v", err)
	}
	r := gin.New()
	h.RegisterRoutes(r.Group("/api/v1"))

	// Public store resolution rate limit
	var got429 bool
	for i := 0; i < 4; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/store-resolution", nil)
		req.Host = "unknown.example.com"
		req.RemoteAddr = "198.51.100.20:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("expected 429 on /public/store-resolution after burst exceeded")
	}

	var csrfToken string
	var csrfCookie *http.Cookie
	issueRec := httptest.NewRecorder()
	issueCtx, _ := gin.CreateTestContext(issueRec)
	issueCtx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	tok, err := csrf.IssueToken(issueCtx)
	if err != nil {
		t.Fatalf("IssueToken() error: %v", err)
	}
	csrfToken = tok
	for _, ck := range issueRec.Result().Cookies() {
		if ck.Name == "arbah_csrf" {
			csrfCookie = ck
		}
	}
	if csrfCookie == nil {
		t.Fatal("expected arbah_csrf cookie to be set")
	}

	postWithAuth := func(path string) int {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", csrfToken)
		req.Header.Set("Origin", "http://localhost:5173")
		req.RemoteAddr = "198.51.100.21:1234"
		req.AddCookie(&http.Cookie{Name: "arbah_session", Value: "sess"})
		req.AddCookie(csrfCookie)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	// Members POST rate limit
	_ = postWithAuth("/api/v1/stores/44444444-4444-4444-8444-444444444444/members")
	if code := postWithAuth("/api/v1/stores/44444444-4444-4444-8444-444444444444/members"); code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on second POST /members, got %d", code)
	}

	// Domains POST rate limit
	_ = postWithAuth("/api/v1/stores/44444444-4444-4444-8444-444444444444/domains")
	if code := postWithAuth("/api/v1/stores/44444444-4444-4444-8444-444444444444/domains"); code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on second POST /domains, got %d", code)
	}
}
