package onboarding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/alexedwards/argon2id"
	"github.com/gin-gonic/gin"
)

type fakeRepo struct {
	plans        map[string]Plan
	emails       map[string]bool
	collisions   int
	provisionErr error
	lastParams   ProvisionParams
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		plans: map[string]Plan{
			"starter":  {ID: "starter", Name: "Starter", CurrencyCode: "TND", MonthlyPriceMillimes: 29000, AnnualPriceMillimes: 290000, SortOrder: 1},
			"growth":   {ID: "growth", Name: "Growth", CurrencyCode: "TND", MonthlyPriceMillimes: 59000, AnnualPriceMillimes: 590000, SortOrder: 2},
			"pro":      {ID: "pro", Name: "Pro", CurrencyCode: "TND", MonthlyPriceMillimes: 99000, AnnualPriceMillimes: 990000, SortOrder: 3},
			"business": {ID: "business", Name: "Business", CurrencyCode: "TND", MonthlyPriceMillimes: 179000, AnnualPriceMillimes: 1790000, SortOrder: 4},
		},
		emails: make(map[string]bool),
	}
}

func (f *fakeRepo) ListActivePlans(_ context.Context) ([]Plan, error) {
	return []Plan{f.plans["starter"], f.plans["growth"], f.plans["pro"], f.plans["business"]}, nil
}

func (f *fakeRepo) GetActivePlan(_ context.Context, planID string) (Plan, error) {
	p, ok := f.plans[planID]
	if !ok {
		return Plan{}, ErrInvalidPlan
	}
	return p, nil
}

func (f *fakeRepo) ProvisionMerchant(_ context.Context, p ProvisionParams) (RegisterMerchantResult, error) {
	f.lastParams = p
	if f.provisionErr != nil {
		return RegisterMerchantResult{}, f.provisionErr
	}
	if f.emails[p.Email] {
		return RegisterMerchantResult{}, ErrEmailExists
	}
	if f.collisions > 0 {
		f.collisions--
		return RegisterMerchantResult{}, ErrConflict
	}
	f.emails[p.Email] = true
	return RegisterMerchantResult{
		User:   UserSummary{ID: "11111111-1111-4111-8111-111111111111", Email: p.Email, Name: p.FullName, CreatedAt: p.Now},
		Tenant: TenantSummary{ID: p.TenantID, Name: p.StoreName, Slug: p.Slug, Status: "active"},
		Store:  StoreSummary{ID: p.StoreID, Name: p.StoreName, Slug: p.Slug, Status: "active", CurrencyCode: p.CurrencyCode, TimeZone: p.TimeZone},
		Subscription: SubscriptionSummary{
			PlanID:          p.PlanID,
			BillingInterval: p.BillingInterval,
			Status:          StatusPendingActivation,
			BusinessType:    p.BusinessType,
		},
		RedirectPath: "/stores/" + p.StoreID,
	}, nil
}

func (f *fakeRepo) ProvisionAdditionalStore(_ context.Context, userID string, p ProvisionParams) (CreateAdditionalStoreResult, error) {
	f.lastParams = p
	return CreateAdditionalStoreResult{
		Tenant: TenantSummary{ID: p.TenantID, Name: p.StoreName, Slug: p.Slug, Status: "active"},
		Store:  StoreSummary{ID: p.StoreID, Name: p.StoreName, Slug: p.Slug, Status: "active", CurrencyCode: p.CurrencyCode, TimeZone: p.TimeZone},
		Subscription: SubscriptionSummary{
			PlanID:          p.PlanID,
			BillingInterval: p.BillingInterval,
			Status:          StatusPendingActivation,
			BusinessType:    p.BusinessType,
		},
		RedirectPath: "/stores/" + p.StoreID,
	}, nil
}

func fastTestHasher() *identity.PasswordHasher {
	return identity.NewPasswordHasher(&argon2id.Params{
		Memory:      1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   16,
	})
}

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"+216 22 123 456", "+21622123456", false},
		{"22123456", "+21622123456", false},
		{"0021655111222", "+21655111222", false},
		{"21698765432", "+21698765432", false},
		{"+33612345678", "+33612345678", false},
		{"+2161234", "", true},
		{"abc12345", "", true},
		{"", "", true},
		{"12345", "", true},
	}
	for _, tc := range tests {
		got, err := NormalizePhone(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("NormalizePhone(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestGenerateBaseSlug(t *testing.T) {
	if got := GenerateBaseSlug("Dar Amira — Café & Co!"); got != "dar-amira-cafe-co" {
		t.Fatalf("unexpected slug: %q", got)
	}
	if got := GenerateBaseSlug("متجر النور"); got != "store" {
		t.Fatalf("non-latin fallback slug = %q, want store", got)
	}
}

func TestServiceRegisterMerchantValidationAndSlugRetry(t *testing.T) {
	repo := newFakeRepo()
	repo.collisions = 1
	svc, err := NewService(repo, fastTestHasher(), ServiceConfig{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.RegisterMerchant(context.Background(), RegisterMerchantInput{
		FullName:        "Amira Ben Ali",
		Email:           "  AMIRA@Example.TN ",
		Password:        "strong-pass-123",
		Phone:           "22 333 444",
		StoreName:       "Dar Amira",
		BusinessType:    "fashion",
		PlanID:          "growth",
		BillingInterval: "annual",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Subscription.Status != StatusPendingActivation {
		t.Fatalf("expected pending_activation, got %q", res.Subscription.Status)
	}
	if res.Store.CurrencyCode != "TND" || res.Store.TimeZone != "Africa/Tunis" {
		t.Fatalf("unexpected store defaults: %+v", res.Store)
	}
	if res.RawToken == "" {
		t.Fatal("expected session raw token")
	}
	if res.User.Email != "amira@example.tn" {
		t.Fatalf("expected normalized email, got %q", res.User.Email)
	}
	if repo.lastParams.Phone != "+21622333444" {
		t.Fatalf("expected normalized phone, got %q", repo.lastParams.Phone)
	}
	if repo.lastParams.Slug == "dar-amira" {
		t.Fatal("expected retry suffix after slug collision")
	}

	// Duplicate email
	_, err = svc.RegisterMerchant(context.Background(), RegisterMerchantInput{
		FullName: "Amira Two", Email: "amira@example.tn", Password: "strong-pass-123",
		Phone: "+21622333444", StoreName: "Dar Amira 2", BusinessType: "fashion", PlanID: "starter",
	})
	if !errors.Is(err, ErrEmailExists) {
		t.Fatalf("expected ErrEmailExists, got %v", err)
	}

	// Invalid plan
	_, err = svc.RegisterMerchant(context.Background(), RegisterMerchantInput{
		FullName: "Other", Email: "other@example.tn", Password: "strong-pass-123",
		Phone: "+21622333444", StoreName: "Other Store", BusinessType: "fashion", PlanID: "enterprise_fake",
	})
	if !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("expected ErrInvalidPlan, got %v", err)
	}

	// Invalid business type
	_, err = svc.RegisterMerchant(context.Background(), RegisterMerchantInput{
		FullName: "Other", Email: "other@example.tn", Password: "strong-pass-123",
		Phone: "+21622333444", StoreName: "Other Store", BusinessType: "weapons", PlanID: "starter",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad business_type, got %v", err)
	}

	// Weak password
	_, err = svc.RegisterMerchant(context.Background(), RegisterMerchantInput{
		FullName: "Other", Email: "other@example.tn", Password: "short",
		Phone: "+21622333444", StoreName: "Other Store", BusinessType: "fashion", PlanID: "starter",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for weak password, got %v", err)
	}
}

func TestHandlerCSRFStrictJSONAndEntitlementProtection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newFakeRepo()
	svc, err := NewService(repo, fastTestHasher(), ServiceConfig{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	csrf := middleware.NewCSRFManager("arbah_csrf", "0123456789abcdef0123456789abcdef", false, time.Hour, []string{"http://localhost:4322"})
	h, err := NewHandler(svc, nil, HandlerConfig{SessionCookieName: "arbah_session", SessionCookieSecure: false, SessionTTL: time.Hour}, csrf, middleware.NewRateLimiter(60, 10))
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	v1 := r.Group("/api/v1")
	v1.GET("/auth/csrf", func(c *gin.Context) {
		tok, _ := csrf.IssueToken(c)
		c.JSON(http.StatusOK, gin.H{"csrf_token": tok})
	})
	h.RegisterRoutes(v1)

	// 1. GET /api/v1/plans
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /plans status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 2. Reject missing CSRF token
	body := `{"full_name":"Test","email":"t@example.tn","password":"password123","phone":"+21622333444","store_name":"Test Store","business_type":"fashion","plan_id":"growth","billing_interval":"monthly"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/onboarding/register", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:4322")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF, got %d", rec.Code)
	}

	// Acquire CSRF token + cookie
	csrfRec := httptest.NewRecorder()
	r.ServeHTTP(csrfRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil))
	var csrfResp struct {
		Token string `json:"csrf_token"`
	}
	_ = json.Unmarshal(csrfRec.Body.Bytes(), &csrfResp)
	csrfCookie := csrfRec.Result().Cookies()[0]

	// 3. Reject unknown fields (e.g. client trying to inject status="active" or role="owner")
	evilBody := `{"full_name":"Evil","email":"evil@example.tn","password":"password123","phone":"+21622333444","store_name":"Evil","business_type":"fashion","plan_id":"growth","status":"active"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/onboarding/register", bytes.NewBufferString(evilBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:4322")
	req.Header.Set(middleware.CSRFHeader, csrfResp.Token)
	req.AddCookie(csrfCookie)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown field injection, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 4. Reject disallowed Origin
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/onboarding/register", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set(middleware.CSRFHeader, csrfResp.Token)
	req.AddCookie(csrfCookie)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on bad origin, got %d", rec.Code)
	}

	// 5. Valid registration sets HttpOnly session cookie & returns pending_activation
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/onboarding/register", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:4322")
	req.Header.Set(middleware.CSRFHeader, csrfResp.Token)
	req.AddCookie(csrfCookie)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var foundSession bool
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "arbah_session" {
			foundSession = true
			if !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
				t.Fatalf("unexpected session cookie flags: HttpOnly=%v SameSite=%v", ck.HttpOnly, ck.SameSite)
			}
		}
	}
	if !foundSession {
		t.Fatal("expected arbah_session HttpOnly cookie on 201")
	}
}
