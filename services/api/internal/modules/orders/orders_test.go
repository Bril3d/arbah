package orders

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/server"
)

func TestOrderLifecycleTransitions(t *testing.T) {
	validPairs := [][2]OrderStatus{
		{OrderStatusPending, OrderStatusConfirmed},
		{OrderStatusPending, OrderStatusProcessing},
		{OrderStatusPending, OrderStatusCancelled},
		{OrderStatusConfirmed, OrderStatusProcessing},
		{OrderStatusConfirmed, OrderStatusShipped},
		{OrderStatusConfirmed, OrderStatusCancelled},
		{OrderStatusProcessing, OrderStatusShipped},
		{OrderStatusProcessing, OrderStatusCancelled},
		{OrderStatusShipped, OrderStatusDelivered},
	}
	for _, pair := range validPairs {
		if err := ValidateOrderTransition(pair[0], pair[1]); err != nil {
			t.Errorf("expected transition %s -> %s valid, got %v", pair[0], pair[1], err)
		}
	}

	invalidPairs := [][2]OrderStatus{
		{OrderStatusPending, OrderStatusPending},
		{OrderStatusPending, OrderStatusDelivered},
		{OrderStatusPending, OrderStatusShipped},
		{OrderStatusShipped, OrderStatusCancelled},
		{OrderStatusDelivered, OrderStatusCancelled},
		{OrderStatusDelivered, OrderStatusShipped},
		{OrderStatusCancelled, OrderStatusConfirmed},
	}
	for _, pair := range invalidPairs {
		if err := ValidateOrderTransition(pair[0], pair[1]); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("expected transition %s -> %s to fail with ErrInvalidTransition, got %v", pair[0], pair[1], err)
		}
	}

	if !CanCancel(OrderStatusPending) || !CanCancel(OrderStatusConfirmed) || !CanCancel(OrderStatusProcessing) {
		t.Fatal("expected pending/confirmed/processing to be cancellable")
	}
	if CanCancel(OrderStatusShipped) || CanCancel(OrderStatusDelivered) || CanCancel(OrderStatusCancelled) {
		t.Fatal("expected shipped/delivered/cancelled not to be cancellable")
	}

	if err := ValidateFulfillmentForOrder(OrderStatusCancelled, FulfillmentStatusFulfilled); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected cancelled+fulfilled error, got %v", err)
	}
	if err := ValidateFulfillmentForOrder(OrderStatusDelivered, FulfillmentStatusUnfulfilled); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected delivered+unfulfilled error, got %v", err)
	}
}

func TestOrderTokenIdempotencyAndValidationHelpers(t *testing.T) {
	raw, hash, err := GenerateOrderAccessToken()
	if err != nil {
		t.Fatalf("GenerateOrderAccessToken() error: %v", err)
	}
	if raw == "" || hash == "" || raw == hash {
		t.Fatal("expected distinct non-empty raw token and hash")
	}
	gotHash, ok := HashOrderAccessToken(raw)
	if !ok || gotHash != hash {
		t.Fatalf("HashOrderAccessToken() = (%q, %v), want (%q, true)", gotHash, ok, hash)
	}
	for _, bad := range []string{"", "invalid", "not!base64", strings.Repeat("a", 150)} {
		if _, ok := HashOrderAccessToken(bad); ok {
			t.Errorf("HashOrderAccessToken(%q) should fail", bad)
		}
	}

	if _, err := HashIdempotencyKey("has spaces"); err == nil {
		t.Fatal("expected whitespace in Idempotency-Key to be rejected")
	}
	k1, err := HashIdempotencyKey("req-12345")
	if err != nil || k1 == "" {
		t.Fatalf("HashIdempotencyKey(valid) = (%q, %v)", k1, err)
	}

	if desc := FormatVariantDescription(map[string]string{"Size": "42", "Color": "Black"}); desc != "Color: Black, Size: 42" {
		t.Fatalf("FormatVariantDescription() = %q", desc)
	}

	if num, err := NormalizeOrderNumber("ord-000007"); err != nil || num != "ORD-000007" {
		t.Fatalf("NormalizeOrderNumber() = (%q, %v)", num, err)
	}
	if _, err := NormalizeOrderNumber("bad-order"); err == nil {
		t.Fatal("expected invalid order number format error")
	}
}

type fakeResolver struct{ res stores.PublicStoreResolution }

func (f fakeResolver) ResolvePublicStore(context.Context, string) (stores.PublicStoreResolution, error) {
	return f.res, nil
}

type stubRepo struct{}

func (stubRepo) CreateOrderFromCart(context.Context, database.TenantContext, string, string, string, string, sanitizedCreateOrderInput, time.Time) (Order, bool, error) {
	return Order{}, false, nil
}
func (stubRepo) GetPublicOrderByNumberAndToken(context.Context, database.TenantContext, string, string) (Order, error) {
	return Order{}, ErrNotFound
}
func (stubRepo) ListOrders(context.Context, middleware.StoreContext, OrderFilter) ([]Order, PageMeta, error) {
	return nil, PageMeta{}, nil
}
func (stubRepo) GetOrderByID(context.Context, middleware.StoreContext, string) (Order, error) {
	return Order{}, ErrNotFound
}
func (stubRepo) ListOrderHistory(context.Context, middleware.StoreContext, string) ([]OrderStatusEvent, error) {
	return nil, ErrNotFound
}
func (stubRepo) UpdateOrderStatus(context.Context, middleware.StoreContext, string, *OrderStatus, *FulfillmentStatus, *string, bool, *string, bool, *string, string) (Order, OrderStatus, error) {
	return Order{}, "", ErrNotFound
}
func (stubRepo) CancelOrder(context.Context, middleware.StoreContext, string, string) (Order, OrderStatus, error) {
	return Order{}, "", ErrNotFound
}

type stubAuthN struct{}

func (stubAuthN) AuthenticateToken(context.Context, string) (middleware.AuthPrincipal, error) {
	return middleware.AuthPrincipal{}, errors.New("unauthenticated")
}

type stubAuthZ struct{}

func (stubAuthZ) AuthorizeStoreAccess(context.Context, string, string, string) (middleware.StoreContext, error) {
	return middleware.StoreContext{}, errors.New("forbidden")
}

func TestHandlerRejectsTamperedFieldsAndRateLimitsLookups(t *testing.T) {
	svc, err := NewService(stubRepo{}, fakeResolver{
		res: stores.PublicStoreResolution{
			StoreID:      "11111111-1111-4111-8111-111111111111",
			TenantID:     "22222222-2222-4222-8222-222222222222",
			CurrencyCode: "USD",
		},
	}, ServiceConfig{})
	if err != nil {
		t.Fatalf("NewService() error: %v", err)
	}

	csrf := middleware.NewCSRFManager("arbah_csrf", strings.Repeat("x", 32), false, time.Hour, nil)
	limiter := middleware.NewRateLimiter(1, 2)
	h, err := NewHandler(svc, stubAuthN{}, stubAuthZ{}, csrf, limiter, HandlerConfig{
		CartCookieName: "arbah_cart",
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

	// Strict JSON rejects client-supplied grand_total or payment_status at checkout.
	reqTamper := httptest.NewRequest(http.MethodPost, "/api/v1/public/orders", strings.NewReader(`{"customer_name":"Jane","customer_email":"jane@example.com","grand_total":"0.01"}`))
	reqTamper.Host = "shop.example.com"
	reqTamper.Header.Set("Content-Type", "application/json")
	recTamper := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recTamper, reqTamper)
	if recTamper.Code != http.StatusBadRequest {
		t.Fatalf("tampered checkout status = %d, want 400", recTamper.Code)
	}

	// Guest lookup rate limiter triggers 429 after burst (2) exceeded.
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/orders/lookup", strings.NewReader(`{"order_number":"ORD-000001","access_token":"bad"}`))
		req.RemoteAddr = "127.0.0.1:42000"
		req.Host = "shop.example.com"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if i < 2 && rec.Code != http.StatusNotFound {
			t.Fatalf("lookup attempt %d = %d, want 404", i, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("lookup attempt %d = %d, want 429", i, rec.Code)
		}
	}

	// Public order creation is rate-limited (burst 5) to prevent spam/inventory-lock floods (AUD-007).
	var create429 bool
	for i := 0; i < 8; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/orders", strings.NewReader(`{}`))
		req.RemoteAddr = "198.51.100.31:42000"
		req.Host = "shop.example.com"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			create429 = true
			break
		}
	}
	if !create429 {
		t.Fatal("expected 429 on POST /public/orders after burst exceeded")
	}
}

func TestValidateCreateOrderInputRequiresPhone(t *testing.T) {
	base := CreatePublicOrderInput{
		CustomerName:  "Jane Doe",
		CustomerEmail: "jane@example.com",
		CustomerPhone: "   ",
		ShippingAddress: AddressInput{
			FullName:    "Jane Doe",
			Line1:       "123 Main St",
			City:        "Tunis",
			CountryCode: "TN",
		},
		BillingSameAsShipping: true,
	}

	if _, err := validateCreateOrderInput(base); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for blank customer_phone, got %v", err)
	}

	base.CustomerPhone = "+216 20 123 456"
	got, err := validateCreateOrderInput(base)
	if err != nil {
		t.Fatalf("expected valid customer_phone to succeed, got %v", err)
	}
	if got.CustomerPhone != "+216 20 123 456" {
		t.Fatalf("CustomerPhone = %q, want %q", got.CustomerPhone, "+216 20 123 456")
	}
}
