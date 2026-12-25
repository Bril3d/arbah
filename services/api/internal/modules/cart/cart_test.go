package cart

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
)

func TestCartTokenGenerationAndValidation(t *testing.T) {
	raw, hash, err := GenerateCartToken()
	if err != nil {
		t.Fatalf("GenerateCartToken() failed: %v", err)
	}
	if raw == "" || hash == "" || raw == hash {
		t.Fatalf("unexpected token/hash output")
	}

	gotHash, ok := HashCartToken(raw)
	if !ok || gotHash != hash {
		t.Fatalf("HashCartToken(valid) = (%q, %v), want (%q, true)", gotHash, ok, hash)
	}

	for _, bad := range []string{"", "short", "not!valid!base64", strings.Repeat("a", 150)} {
		if _, ok := HashCartToken(bad); ok {
			t.Errorf("HashCartToken(%q) should reject malformed token", bad)
		}
	}
}

func TestNormalizeQuantityAndFormatMinorUnits(t *testing.T) {
	if _, err := NormalizeQuantity(0); err == nil {
		t.Fatal("expected quantity 0 to be rejected")
	}
	if _, err := NormalizeQuantity(-2); err == nil {
		t.Fatal("expected negative quantity to be rejected")
	}
	if _, err := NormalizeQuantity(maxItemQuantity + 1); err == nil {
		t.Fatal("expected oversized quantity to be rejected")
	}
	qty, err := NormalizeQuantity(3)
	if err != nil || qty != 3 {
		t.Fatalf("NormalizeQuantity(3) = (%d, %v)", qty, err)
	}

	formatted, err := FormatMinorUnits(12345)
	if err != nil || formatted != "123.45" {
		t.Fatalf("FormatMinorUnits(12345) = (%q, %v)", formatted, err)
	}
	if _, err := FormatMinorUnits(-1); err == nil {
		t.Fatal("expected negative minor units error")
	}
}

func TestBuildCartResponsePricingAndAvailability(t *testing.T) {
	now := time.Now().UTC()
	varID := "44444444-4444-4444-8444-444444444444"
	varSKU := "SHOE-42-BLK"
	varPrice := "89.99"
	varCur := "USD"
	varStatus := "active"

	simplePrice := "15.25"
	simpleSKU := "TEE-WHT"

	rec := cartRecord{
		ID:           "55555555-5555-4555-8555-555555555555",
		TenantID:     "22222222-2222-4222-8222-222222222222",
		StoreID:      "11111111-1111-4111-8111-111111111111",
		Status:       CartStatusActive,
		CurrencyCode: "USD",
		CreatedAt:    now,
		UpdatedAt:    now,
		ExpiresAt:    now.Add(24 * time.Hour),
	}

	lines := []cartLineRecord{
		{
			ID:                  "66666666-6666-4666-8666-666666666661",
			ProductID:           "33333333-3333-4333-8333-333333333331",
			Quantity:            2,
			AddedUnitPrice:      "12.00",
			AddedCurrencyCode:   "USD",
			ProductName:         "White Tee",
			ProductSlug:         "white-tee",
			ProductStatus:       "active",
			ProductType:         "simple",
			ProductSKU:          &simpleSKU,
			ProductPrice:        &simplePrice,
			ProductCurrency:     "USD",
			TrackInventory:      true,
			AvailableQuantity:   10,
			HasInventoryRecord:  true,
			CurrentStoreCurCode: "USD",
		},
		{
			ID:                  "66666666-6666-4666-8666-666666666662",
			ProductID:           "33333333-3333-4333-8333-333333333332",
			VariantID:           &varID,
			Quantity:            3,
			AddedUnitPrice:      "89.99",
			AddedCurrencyCode:   "USD",
			ProductName:         "Pro Running Shoe",
			ProductSlug:         "pro-running-shoe",
			ProductStatus:       "active",
			ProductType:         "variable",
			VariantSKU:          &varSKU,
			VariantPrice:        &varPrice,
			VariantCurrency:     &varCur,
			VariantStatus:       &varStatus,
			VariantOptions:      map[string]string{"Size": "42", "Color": "Black"},
			TrackInventory:      true,
			AvailableQuantity:   2,
			HasInventoryRecord:  true,
			CurrentStoreCurCode: "USD",
		},
	}

	built, err := BuildCartResponse(rec, lines)
	if err != nil {
		t.Fatalf("BuildCartResponse() error: %v", err)
	}
	// 2 * 15.25 = 30.50; 3 * 89.99 = 269.97; total = 300.47
	if built.Subtotal != "300.47" || built.ItemCount != 5 || built.CurrencyCode != "USD" {
		t.Fatalf("unexpected cart summary: %+v", built)
	}
	if !built.Items[0].PriceChanged || built.Items[0].AddedUnitPrice != "12.00" || built.Items[0].UnitPrice != "15.25" || built.Items[0].LineSubtotal != "30.50" {
		t.Fatalf("expected price change flag and recalculated line subtotal, got %+v", built.Items[0])
	}
	if !built.Items[0].Available || !built.Items[0].InStock {
		t.Fatalf("expected first item available and in stock, got %+v", built.Items[0])
	}
	if built.Items[1].PriceChanged || built.Items[1].LineSubtotal != "269.97" {
		t.Fatalf("unexpected second item pricing: %+v", built.Items[1])
	}
	if built.Items[1].Available || built.Items[1].UnavailableReason == nil || *built.Items[1].UnavailableReason != "insufficient_stock" {
		t.Fatalf("expected insufficient_stock notice when cart qty exceeds current stock, got %+v", built.Items[1])
	}
}

type fakeStoreResolver struct {
	res stores.PublicStoreResolution
	err error
}

func (f fakeStoreResolver) ResolvePublicStore(_ context.Context, _ string) (stores.PublicStoreResolution, error) {
	return f.res, f.err
}

type memoryCartRepo struct {
	productID string
	price     string
	currency  string
	stock     int
	carts     map[string]cartRecord
	lines     map[string][]cartLineRecord
	seq       int
}

func (m *memoryCartRepo) CreateCart(_ context.Context, tc database.TenantContext, storeCurrency, tokenHash string, now, expiresAt time.Time) (cartRecord, error) {
	m.seq++
	rec := cartRecord{
		ID:           fmt.Sprintf("55555555-5555-4555-8555-%012d", m.seq),
		TenantID:     tc.TenantID,
		StoreID:      tc.StoreID,
		Status:       CartStatusActive,
		CurrencyCode: storeCurrency,
		CreatedAt:    now,
		UpdatedAt:    now,
		ExpiresAt:    expiresAt,
	}
	m.carts[tokenHash] = rec
	return rec, nil
}

func (m *memoryCartRepo) GetCart(_ context.Context, _ database.TenantContext, tokenHash string, now time.Time, _ *string, _ *time.Time) (cartRecord, []cartLineRecord, error) {
	rec, ok := m.carts[tokenHash]
	if !ok {
		return cartRecord{}, nil, ErrCartTokenInvalid
	}
	if !rec.ExpiresAt.After(now) {
		return cartRecord{}, nil, ErrCartExpired
	}
	return rec, m.lines[rec.ID], nil
}

func (m *memoryCartRepo) AddOrIncrementItem(_ context.Context, tc database.TenantContext, storeCurrency string, existingTokenHash *string, newTokenHash string, productID string, _ *string, addQty int, now, expiresAt time.Time) (cartRecord, []cartLineRecord, bool, error) {
	var rec cartRecord
	issued := false
	if existingTokenHash == nil {
		var err error
		rec, err = m.CreateCart(context.Background(), tc, storeCurrency, newTokenHash, now, expiresAt)
		if err != nil {
			return cartRecord{}, nil, false, err
		}
		issued = true
	} else {
		var ok bool
		rec, ok = m.carts[*existingTokenHash]
		if !ok {
			return cartRecord{}, nil, false, ErrCartTokenInvalid
		}
	}

	if productID != m.productID {
		return cartRecord{}, nil, false, ErrNotFound
	}
	if addQty > m.stock {
		return cartRecord{}, nil, false, ErrInsufficientStock
	}

	sku := "BAG-1"
	price := m.price
	m.lines[rec.ID] = []cartLineRecord{{
		ID:                  "66666666-6666-4666-8666-666666666661",
		ProductID:           productID,
		Quantity:            addQty,
		AddedUnitPrice:      price,
		AddedCurrencyCode:   m.currency,
		ProductName:         "Canvas Bag",
		ProductSlug:         "canvas-bag",
		ProductStatus:       "active",
		ProductType:         "simple",
		ProductSKU:          &sku,
		ProductPrice:        &price,
		ProductCurrency:     m.currency,
		TrackInventory:      true,
		AvailableQuantity:   m.stock,
		HasInventoryRecord:  true,
		CurrentStoreCurCode: storeCurrency,
	}}
	return rec, m.lines[rec.ID], issued, nil
}

func (m *memoryCartRepo) UpdateItemQuantity(context.Context, database.TenantContext, string, string, int, time.Time, time.Time) (cartRecord, []cartLineRecord, error) {
	return cartRecord{}, nil, ErrNotFound
}

func (m *memoryCartRepo) RemoveItem(context.Context, database.TenantContext, string, string, time.Time, time.Time) (cartRecord, []cartLineRecord, error) {
	return cartRecord{}, nil, ErrNotFound
}

func (m *memoryCartRepo) ClearCart(context.Context, database.TenantContext, string, string, time.Time, time.Time) (cartRecord, error) {
	return cartRecord{}, ErrNotFound
}

func (m *memoryCartRepo) ApplyDiscountCode(context.Context, database.TenantContext, string, string, time.Time, time.Time) (cartRecord, []cartLineRecord, error) {
	return cartRecord{}, nil, ErrNotFound
}

func (m *memoryCartRepo) RemoveDiscountCode(context.Context, database.TenantContext, string, time.Time, time.Time) (cartRecord, []cartLineRecord, error) {
	return cartRecord{}, nil, ErrNotFound
}

func (m *memoryCartRepo) EstimateShipping(context.Context, database.TenantContext, string, pricing.Destination, *string, time.Time, time.Time) (cartRecord, []cartLineRecord, *pricing.ShippingZone, []pricing.PublicShippingMethod, error) {
	return cartRecord{}, nil, nil, nil, ErrNotFound
}

func (m *memoryCartRepo) GetShippingMethodsForCart(context.Context, database.TenantContext, *string, pricing.Destination, time.Time) (*pricing.ShippingZone, []pricing.PublicShippingMethod, error) {
	return nil, nil, ErrNotFound
}

func (m *memoryCartRepo) CleanupExpiredCartsForStore(context.Context, database.TenantContext, time.Duration) (int64, error) {
	return 0, nil
}

func (m *memoryCartRepo) CleanupExpiredCartsGlobal(context.Context, time.Duration, int) (int64, error) {
	return 0, nil
}

func TestHandlerCookieSecurityAndStrictInput(t *testing.T) {
	prodID := "33333333-3333-4333-8333-333333333333"
	repo := &memoryCartRepo{
		productID: prodID,
		price:     "24.50",
		currency:  "USD",
		stock:     5,
		carts:     make(map[string]cartRecord),
		lines:     make(map[string][]cartLineRecord),
	}
	svc, err := NewService(repo, fakeStoreResolver{
		res: stores.PublicStoreResolution{
			StoreID:      "11111111-1111-4111-8111-111111111111",
			TenantID:     "22222222-2222-4222-8222-222222222222",
			CurrencyCode: "USD",
		},
	}, ServiceConfig{CartTTL: 24 * time.Hour})
	if err != nil {
		t.Fatalf("NewService() error: %v", err)
	}

	h, err := NewHandler(svc, HandlerConfig{
		CartCookieName:   "arbah_cart",
		CartCookieSecure: true,
		CartTTL:          24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("NewHandler() error: %v", err)
	}

	srv, err := server.New(config.Config{
		Env:                 "test",
		HTTPAddr:            ":0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    5 * time.Second,
		HTTPIdleTimeout:     30 * time.Second,
		HTTPShutdownTimeout: 5 * time.Second,
	}, logging.New(bytes.NewBuffer(nil), 0, "test"), nil, server.WithV1Routes(h))
	if err != nil {
		t.Fatalf("server.New() error: %v", err)
	}

	reqBadHost := httptest.NewRequest(http.MethodGet, "/api/v1/public/cart", nil)
	reqBadHost.Host = "invalid_host!"
	recBadHost := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recBadHost, reqBadHost)
	if recBadHost.Code != http.StatusBadRequest {
		t.Fatalf("bad Host status = %d, want 400", recBadHost.Code)
	}

	reqForgedPrice := httptest.NewRequest(http.MethodPost, "/api/v1/public/cart/items", strings.NewReader(`{"product_id":"`+prodID+`","quantity":1,"price":"0.01"}`))
	reqForgedPrice.Host = "shop.example.com"
	reqForgedPrice.Header.Set("Content-Type", "application/json")
	recForgedPrice := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recForgedPrice, reqForgedPrice)
	if recForgedPrice.Code != http.StatusBadRequest {
		t.Fatalf("forged price status = %d, want 400", recForgedPrice.Code)
	}

	reqAdd := httptest.NewRequest(http.MethodPost, "/api/v1/public/cart/items", strings.NewReader(`{"product_id":"`+prodID+`","quantity":2}`))
	reqAdd.Host = "shop.example.com"
	reqAdd.Header.Set("Content-Type", "application/json")
	recAdd := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recAdd, reqAdd)
	if recAdd.Code != http.StatusOK {
		t.Fatalf("valid add status = %d, body=%s", recAdd.Code, recAdd.Body.String())
	}

	if recAdd.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", recAdd.Header().Get("Cache-Control"))
	}
	cookies := recAdd.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 Set-Cookie header, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != "arbah_cart" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Value == "" {
		t.Fatalf("unexpected cookie attributes: %+v", c)
	}
	if strings.Contains(recAdd.Body.String(), c.Value) {
		t.Fatal("raw cart token must never appear in API JSON response")
	}
	if strings.Contains(recAdd.Body.String(), "22222222-2222-4222-8222-222222222222") {
		t.Fatal("tenant_id must never appear in public cart response")
	}

	var out struct {
		Cart Cart `json:"cart"`
	}
	if err := json.Unmarshal(recAdd.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode cart response failed: %v", err)
	}
	if out.Cart.Subtotal != "49.00" || out.Cart.ItemCount != 2 || len(out.Cart.Items) != 1 {
		t.Fatalf("unexpected cart totals: %+v", out.Cart)
	}
	if out.Cart.Items[0].LineSubtotal != "49.00" || out.Cart.Items[0].UnitPrice != "24.50" {
		t.Fatalf("unexpected item totals: %+v", out.Cart.Items[0])
	}

	// Discount code attempts are strictly rate-limited (burst 5) to block coupon brute forcing (AUD-007).
	var discount429 bool
	for i := 0; i < 8; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/cart/discounts", strings.NewReader(`{"code":"GUESS"}`))
		req.Host = "shop.example.com"
		req.RemoteAddr = "198.51.100.30:42000"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			discount429 = true
			break
		}
	}
	if !discount429 {
		t.Fatal("expected 429 on POST /public/cart/discounts after burst exceeded")
	}
}

func TestBuildCartItemHonorsAllowNegative(t *testing.T) {
	pPrice := "10.00"
	pSKU := "BACKORDER-1"
	line := cartLineRecord{
		ID:                  "line-1",
		ProductID:           "prod-1",
		Quantity:            5,
		AddedUnitPrice:      pPrice,
		AddedCurrencyCode:   "USD",
		ProductName:         "Backorder Part",
		ProductSlug:         "backorder-part",
		ProductStatus:       "active",
		ProductType:         "simple",
		ProductSKU:          &pSKU,
		ProductPrice:        &pPrice,
		ProductCurrency:     "USD",
		HasInventoryRecord:  true,
		TrackInventory:      true,
		AllowNegative:       true,
		AvailableQuantity:   0,
		CurrentStoreCurCode: "USD",
	}
	item, _, err := hydrateCartItem(line)
	if err != nil {
		t.Fatalf("hydrateCartItem() error: %v", err)
	}
	if !item.Available || !item.InStock || item.UnavailableReason != nil {
		t.Fatalf("AUD-018 expected allow_negative=true item to remain available & in_stock, got %+v", item)
	}

	line.AllowNegative = false
	itemBlocked, _, err := hydrateCartItem(line)
	if err != nil {
		t.Fatalf("hydrateCartItem(blocked) error: %v", err)
	}
	if itemBlocked.Available || itemBlocked.InStock {
		t.Fatalf("AUD-018 expected allow_negative=false item with 0 stock to be unavailable, got %+v", itemBlocked)
	}
}
