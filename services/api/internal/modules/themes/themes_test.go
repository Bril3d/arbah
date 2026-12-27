package themes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/gin-gonic/gin"
)

func TestValidateAssetURLAndInternalHref(t *testing.T) {
	validURLs := []string{
		"https://cdn.example.com/assets/moto-hero.webp",
		"http://127.0.0.1:9000/arbah-media/logo.webp",
	}
	for _, raw := range validURLs {
		if got, err := ValidateAssetURL(raw); err != nil || got == "" {
			t.Fatalf("ValidateAssetURL(%q) unexpected error: %v", raw, err)
		}
	}

	invalidURLs := []string{
		"",
		"   ",
		"javascript:alert(1)",
		"JaVaScRiPt:alert(1)",
		"data:image/svg+xml;base64,PHN2Zz4=",
		"vbscript:msgbox(1)",
		"file:///etc/passwd",
		"blob:https://example.com/123",
		"//evil.example.com/payload.js",
		"https://user:pass@example.com/logo.png",
		"https://example.com/logo.png\nX-Inject: 1",
		"https://example.com/my logo.png",
		`https://example.com/\evil`,
		"https://example.com/" + strings.Repeat("a", 500),
		"/relative/path.png",
	}
	for _, raw := range invalidURLs {
		if got, err := ValidateAssetURL(raw); err == nil {
			t.Fatalf("ValidateAssetURL(%q) = %q, want error", raw, got)
		}
	}

	validHrefs := []string{
		"/products",
		"/products?q=brake-pad&sort=price_asc",
		"/categories/helmets",
		"/orders/lookup",
	}
	for _, raw := range validHrefs {
		if got, err := ValidateInternalHref(raw); err != nil || got == "" {
			t.Fatalf("ValidateInternalHref(%q) unexpected error: %v", raw, err)
		}
	}

	invalidHrefs := []string{
		"",
		"//evil.example.com",
		"https://external.example.com/products",
		"javascript:alert(1)",
		"/products with space",
		"/" + strings.Repeat("a", 210),
	}
	for _, raw := range invalidHrefs {
		if got, err := ValidateInternalHref(raw); err == nil {
			t.Fatalf("ValidateInternalHref(%q) = %q, want error", raw, got)
		}
	}
}

func TestValidateHexColor(t *testing.T) {
	got, err := ValidateHexColor(" #c83e1d ")
	if err != nil {
		t.Fatalf("ValidateHexColor() unexpected error: %v", err)
	}
	if got != "#C83E1D" {
		t.Fatalf("got %q, want #C83E1D", got)
	}

	for _, bad := range []string{"", "#fff", "C83E1D", "#GGGGGG", "rgb(200,62,29)", "#1234567"} {
		if _, err := ValidateHexColor(bad); err == nil {
			t.Fatalf("ValidateHexColor(%q) expected error", bad)
		}
	}
}

func TestValidateThemeConfig(t *testing.T) {
	reg := DefaultRegistry()

	t.Run("default moto config is valid", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		clean, raw, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc)
		if err != nil {
			t.Fatalf("ValidateThemeConfig() unexpected error: %v", err)
		}
		if len(raw) == 0 || clean.GlobalSettings.Branding.BrandName != "Apex Moto" {
			t.Fatalf("unexpected validated config: %+v", clean)
		}
	})

	t.Run("default pulse clothing config is valid and selectable", func(t *testing.T) {
		meta, ok := reg.Lookup(ThemeKeyPulse)
		if !ok || !meta.Selectable || meta.Status != ThemeStatusImplemented {
			t.Fatalf("expected pulse theme selectable and implemented, got %+v ok=%v", meta, ok)
		}
		doc := DefaultThemeConfig(ThemeKeyPulse, "Pulse Studio", nil)
		clean, raw, err := ValidateThemeConfig(reg, ThemeKeyPulse, doc)
		if err != nil {
			t.Fatalf("ValidateThemeConfig(pulse) unexpected error: %v", err)
		}
		if len(raw) == 0 || clean.GlobalSettings.Tokens.PalettePreset != "pulse_acid" || clean.GlobalSettings.Tokens.AccentPrimary != "#D4F500" {
			t.Fatalf("unexpected validated pulse config: %+v", clean.GlobalSettings.Tokens)
		}
	})

	t.Run("rejects unknown setting keys and disallowed section types", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		doc.Pages.Home.Sections[0].Settings["unknown_field"] = "injected"
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); err == nil {
			t.Fatal("expected error for unknown section setting key")
		}

		doc = DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		doc.Pages.Catalog.Sections = []PageSection{
			{
				ID:      "hero-on-catalog",
				Type:    SectionTypeHeroShowcase,
				Enabled: true,
				Settings: map[string]any{
					"heading":           "Not allowed on catalog",
					"primary_cta_label": "Shop",
					"primary_cta_href":  "/products",
					"show_search_bar":   false,
				},
			},
		}
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); err == nil {
			t.Fatal("expected error for hero_showcase on catalog page")
		}
	})

	t.Run("rejects section count limit and duplicate IDs", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		doc.Pages.Home.Sections = nil
		for i := 0; i < maxHomeSections+1; i++ {
			doc.Pages.Home.Sections = append(doc.Pages.Home.Sections, PageSection{
				ID:      "sec-" + string(rune('a'+i)),
				Type:    SectionTypePromoBanner,
				Enabled: true,
				Settings: map[string]any{
					"title": "Promo",
					"tone":  "accent",
				},
			})
		}
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); err == nil {
			t.Fatal("expected error for >12 home sections")
		}

		doc = DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		doc.Pages.Home.Sections = []PageSection{
			{ID: "dup-id", Type: SectionTypePromoBanner, Enabled: true, Settings: map[string]any{"title": "A", "tone": "accent"}},
			{ID: "dup-id", Type: SectionTypePromoBanner, Enabled: true, Settings: map[string]any{"title": "B", "tone": "dark"}},
		}
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); err == nil {
			t.Fatal("expected error for duplicate section IDs")
		}
	})

	t.Run("rejects invalid presets, invalid category filter, and disallowed control chars", func(t *testing.T) {
		doc := DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		doc.GlobalSettings.Tokens.FontPreset = "comic_sans"
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); err == nil {
			t.Fatal("expected error for disallowed font_preset")
		}

		doc = DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		doc.Pages.Home.Sections = []PageSection{
			{
				ID:      "cat-featured",
				Type:    SectionTypeFeaturedProducts,
				Enabled: true,
				Settings: map[string]any{
					"heading": "Featured",
					"filter":  "category",
					"limit":   4,
					"columns": 4,
				},
			},
		}
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); err == nil {
			t.Fatal("expected error for category filter without category_slug")
		}

		doc = DefaultThemeConfig(ThemeKeyMoto, "Apex Moto", nil)
		doc.GlobalSettings.Branding.BrandName = "Apex\x00Moto"
		if _, _, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc); err == nil {
			t.Fatal("expected error for NUL control character")
		}
	})
}

func TestLegacyPublicSettingsFallback(t *testing.T) {
	legacy := json.RawMessage(`{
		"branding": {"name": "Legacy Cycles", "tagline": "Street & track spares", "logo_url": "javascript:alert(1)"},
		"palette": {"primary": "#112233", "background": "not-a-hex"},
		"hero": {"title": "Legacy Hero", "cta_label": "Explore", "cta_href": "//evil.com"},
		"promo": {"title": "Brake Pads In Stock", "cta_label": "View", "cta_href": "/products?q=brake"},
		"announcement": "Weekend dispatch"
	}`)

	doc := DefaultThemeConfig(ThemeKeyMoto, "Fallback Store", legacy)
	if doc.GlobalSettings.Branding.BrandName != "Legacy Cycles" {
		t.Fatalf("brand_name = %q, want Legacy Cycles", doc.GlobalSettings.Branding.BrandName)
	}
	if doc.GlobalSettings.Branding.LogoURL != nil {
		t.Fatalf("unsafe legacy logo_url should be ignored, got %v", *doc.GlobalSettings.Branding.LogoURL)
	}
	if doc.GlobalSettings.Tokens.AccentPrimary != "#112233" || doc.GlobalSettings.Tokens.BgCanvas != "#F4F5F6" {
		t.Fatalf("unexpected palette fallback: %+v", doc.GlobalSettings.Tokens)
	}
	if doc.Pages.Home.Sections[0].Settings["primary_cta_href"] != "/products" {
		t.Fatalf("unsafe legacy cta_href should keep safe /products fallback, got %v", doc.Pages.Home.Sections[0].Settings["primary_cta_href"])
	}
	last := doc.Pages.Home.Sections[len(doc.Pages.Home.Sections)-1]
	if last.Type != SectionTypePromoBanner || last.Settings["title"] != "Brake Pads In Stock" {
		t.Fatalf("expected legacy promo banner appended, got %+v", last)
	}
}

func TestThemeCacheAndETag(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	cache := NewThemeCache(30*time.Second, func() time.Time { return now })

	rev := 2
	meta1 := ComputeStoreMetaHash("Apex", "apex", "USD", "UTC")
	etag := BuildPublicThemeETag("store-1", ThemeKeyMoto, &rev, meta1)
	if etag != `W/"store-1:moto:2:`+meta1+`"` {
		t.Fatalf("unexpected etag %q", etag)
	}
	defaultETag := BuildPublicThemeETag("store-1", ThemeKeyMoto, nil, meta1)
	if defaultETag != `W/"store-1:moto:default:`+meta1+`"` {
		t.Fatalf("unexpected default etag %q", defaultETag)
	}

	cache.Set("store-1", CachedPublicTheme{
		Resolution: PublicThemeResolution{StoreID: "store-1", StoreName: "Apex", Domain: "a.example.com"},
		ETag:       etag,
		MetaHash:   meta1,
	})

	if got, ok := cache.Get("store-1", meta1, "", "b.example.com"); !ok || got.Resolution.Domain != "b.example.com" {
		t.Fatalf("expected cache hit with updated domain, got ok=%v res=%+v", ok, got)
	}

	meta2 := ComputeStoreMetaHash("Apex Renamed", "apex", "USD", "UTC")
	if _, ok := cache.Get("store-1", meta2, "", "a.example.com"); ok {
		t.Fatal("expected cache miss when store metadata hash changed")
	}

	cache.Set("store-1", CachedPublicTheme{
		Resolution: PublicThemeResolution{StoreID: "store-1", StoreName: "Apex", Domain: "a.example.com"},
		ETag:       etag,
		MetaHash:   meta1,
	})
	now = now.Add(31 * time.Second)
	if _, ok := cache.Get("store-1", meta1, "", "a.example.com"); ok {
		t.Fatal("expected cache miss after TTL expiry")
	}

	if !ETagMatches(`"other", `+etag, etag) || !ETagMatches("*", etag) || ETagMatches(`"wrong"`, etag) {
		t.Fatal("unexpected ETagMatches result")
	}
}

type fakeRepo struct {
	Repository
	lookupRow PublishedThemeLookupRow
	lookupErr error
	lookups   int
}

func (f *fakeRepo) ResolvePublishedThemeByDomain(_ context.Context, _ string) (PublishedThemeLookupRow, error) {
	f.lookups++
	return f.lookupRow, f.lookupErr
}

type fakeStoreResolver struct {
	res stores.PublicStoreResolution
	err error
}

func (f *fakeStoreResolver) ResolvePublicStore(_ context.Context, _ string) (stores.PublicStoreResolution, error) {
	return f.res, f.err
}

type fakeAuthn struct{}

func (fakeAuthn) AuthenticateToken(_ context.Context, _ string) (middleware.AuthPrincipal, error) {
	return middleware.AuthPrincipal{UserID: "11111111-1111-4111-8111-111111111111"}, nil
}

type fakeAuthz struct{}

func (fakeAuthz) AuthorizeStoreAccess(_ context.Context, userID, storeID, _ string) (middleware.StoreContext, error) {
	return middleware.StoreContext{
		TenantID: "22222222-2222-4222-8222-222222222222",
		StoreID:  storeID,
		UserID:   userID,
		Role:     "owner",
	}, nil
}

func TestHandlerPublicCachingAndBodyLimits(t *testing.T) {
	gin.SetMode(gin.TestMode)

	storeID := "33333333-3333-4333-8333-333333333333"
	tenantID := "22222222-2222-4222-8222-222222222222"
	repo := &fakeRepo{
		lookupRow: PublishedThemeLookupRow{
			StoreID:      storeID,
			TenantID:     tenantID,
			StoreName:    "Moto Works",
			StoreSlug:    "moto-works",
			CurrencyCode: "USD",
			TimeZone:     "UTC",
			Domain:       "moto.example.test",
			ThemeKey:     ThemeKeyMoto,
			ThemeVersion: "1.0.0",
		},
	}
	resolver := &fakeStoreResolver{
		res: stores.PublicStoreResolution{
			StoreID:      storeID,
			TenantID:     tenantID,
			StoreName:    "Moto Works",
			StoreSlug:    "moto-works",
			CurrencyCode: "USD",
			TimeZone:     "UTC",
			Domain:       "moto.example.test",
		},
	}
	svc, err := NewService(repo, resolver, ServiceConfig{CacheTTL: time.Minute})
	if err != nil {
		t.Fatalf("NewService() failed: %v", err)
	}
	csrf := middleware.NewCSRFManager("arbah_csrf", "test-csrf-secret-at-least-32-chars-long", false, time.Hour, []string{"http://localhost:5173"})
	h, err := NewHandler(svc, fakeAuthn{}, fakeAuthz{}, csrf, HandlerConfig{SessionCookieName: "arbah_session"})
	if err != nil {
		t.Fatalf("NewHandler() failed: %v", err)
	}

	r := gin.New()
	h.RegisterRoutes(r.Group("/api/v1"))

	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/public/theme", nil)
	req1.Host = "moto.example.test"
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET /public/theme status = %d body=%s", rec1.Code, rec1.Body.String())
	}
	if cc := rec1.Header().Get("Cache-Control"); cc != "public, max-age=30, must-revalidate" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if vary := rec1.Header().Get("Vary"); vary != "Host, X-Forwarded-Host" {
		t.Fatalf("Vary = %q", vary)
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/public/theme", nil)
	req2.Host = "moto.example.test"
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("conditional GET /public/theme status = %d, want 304", rec2.Code)
	}
	if repo.lookups != 1 {
		t.Fatalf("expected 1 DB lookup due to ThemeCache hit, got %d", repo.lookups)
	}

	// Oversized (>128 KiB) draft body returns 413.
	issueReq := httptest.NewRequest(http.MethodGet, "/", nil)
	issueRec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(issueRec)
	c.Request = issueReq
	csrfTok, _ := csrf.IssueToken(c)
	csrfCookie := issueRec.Result().Cookies()[0]

	bigBody := []byte(`{"expected_revision":0,"config":{"global_settings":{"branding":{"brand_name":"` + strings.Repeat("a", MaxThemeRequestBytes+1024) + `"}}}}`)
	reqBig := httptest.NewRequest(http.MethodPut, "/api/v1/stores/"+storeID+"/themes/moto/draft", bytes.NewReader(bigBody))
	reqBig.Header.Set("Content-Type", "application/json")
	reqBig.Header.Set(middleware.CSRFHeader, csrfTok)
	reqBig.AddCookie(&http.Cookie{Name: "arbah_session", Value: "sess"})
	reqBig.AddCookie(csrfCookie)
	recBig := httptest.NewRecorder()
	r.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized draft PUT status = %d, want 413 body=%s", recBig.Code, recBig.Body.String())
	}
}

func TestValidateThemeConfigUnicodeAndNonLatinPreservation(t *testing.T) {
	reg := DefaultRegistry()
	doc := DefaultThemeConfig(ThemeKeyMoto, "Café Racer — Édition 2026", nil)
	doc.GlobalSettings.Branding.BrandName = `Café Racer — Édition 2026`
	doc.GlobalSettings.Branding.Tagline = `Pièces d’origine & オートバイ部品 · دراجة نارية`
	doc.GlobalSettings.SEO.Title = `Café Racer — Édition «Pro» · دراجة نارية`
	doc.GlobalSettings.SEO.Description = `Matériaux vérifiés — Röhrl & Söhne’s "Spec" オートバイ`
	doc.Pages.Home.Sections[0].Settings["heading"] = `Préparé pour la route — دراجة نارية`
	doc.Pages.Home.Sections[0].Settings["subheading"] = `Équipement vérifié · オートバイ用ブレーキ`

	clean, raw, err := ValidateThemeConfig(reg, ThemeKeyMoto, doc)
	if err != nil {
		t.Fatalf("ValidateThemeConfig() unicode error: %v", err)
	}
	if strings.Contains(string(raw), "â€") {
		t.Fatalf("serialized JSON contains mojibake: %s", string(raw))
	}

	var roundTrip ThemeConfigDocument
	if err := json.Unmarshal(raw, &roundTrip); err != nil {
		t.Fatalf("json.Unmarshal round-trip failed: %v", err)
	}
	if roundTrip.GlobalSettings.SEO.Title != doc.GlobalSettings.SEO.Title {
		t.Fatalf("SEO title corrupted: got %q, want %q", roundTrip.GlobalSettings.SEO.Title, doc.GlobalSettings.SEO.Title)
	}
	if roundTrip.GlobalSettings.Branding.Tagline != doc.GlobalSettings.Branding.Tagline {
		t.Fatalf("tagline corrupted: got %q, want %q", roundTrip.GlobalSettings.Branding.Tagline, doc.GlobalSettings.Branding.Tagline)
	}
	if clean.Pages.Home.Sections[0].Settings["heading"] != doc.Pages.Home.Sections[0].Settings["heading"] {
		t.Fatalf("heading corrupted: got %v, want %v", clean.Pages.Home.Sections[0].Settings["heading"], doc.Pages.Home.Sections[0].Settings["heading"])
	}
}
