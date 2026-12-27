package analytics

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/gin-gonic/gin"
)

func TestParseDateRangeAndTimezoneSemantics(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 30, 0, 0, time.UTC)

	// Default range: 30 days ending tomorrow 00:00 in Africa/Tunis (UTC+1).
	dr, err := ParseDateRange("", "", "Africa/Tunis", now, GranularityDay)
	if err != nil {
		t.Fatalf("default range failed: %v", err)
	}
	if dr.TimeZone != "Africa/Tunis" {
		t.Fatalf("TimeZone = %q, want Africa/Tunis", dr.TimeZone)
	}
	if dr.FromDate != "2026-11-28" || dr.ToDate != "2026-12-27" {
		t.Fatalf("unexpected default range: %s -> %s", dr.FromDate, dr.ToDate)
	}
	// Tunis midnight Dec 28 = Dec 27 23:00 UTC.
	if dr.To.UTC().Format(time.RFC3339) != "2026-12-27T23:00:00Z" {
		t.Fatalf("To UTC = %s, want 2026-12-27T23:00:00Z", dr.To.UTC().Format(time.RFC3339))
	}

	// Unknown timezone falls back cleanly to UTC.
	drFallback, err := ParseDateRange("2026-01-01", "2026-01-05", "Mars/Olympus", now, GranularityDay)
	if err != nil || drFallback.TimeZone != "UTC" {
		t.Fatalf("expected UTC fallback, got (%+v, %v)", drFallback, err)
	}

	// Reversed dates rejected.
	if _, err := ParseDateRange("2026-05-10", "2026-05-01", "UTC", now, GranularityDay); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for reversed range, got %v", err)
	}

	// Invalid date strings rejected.
	if _, err := ParseDateRange("not-a-date", "2026-05-01", "UTC", now, GranularityDay); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for malformed from, got %v", err)
	}

	// Exceeding max range rejected.
	if _, err := ParseDateRange("2025-01-01", "2026-05-01", "UTC", now, GranularityDay); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for >366d range, got %v", err)
	}

	// Hourly cap (7 days max).
	if _, err := ParseDateRange("2026-12-01", "2026-12-15", "UTC", now, GranularityHour); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for >7d hourly range, got %v", err)
	}

	// DST spring-forward boundary in America/New_York (2026-03-08 is a 23-hour day).
	drDST, err := ParseDateRange("2026-03-08", "2026-03-08", "America/New_York", now, GranularityDay)
	if err != nil {
		t.Fatalf("DST day range failed: %v", err)
	}
	if drDST.To.Sub(drDST.From) != 23*time.Hour {
		t.Fatalf("expected 23h DST spring-forward day, got %v", drDST.To.Sub(drDST.From))
	}

	// DST fall-back boundary in Europe/Berlin (2026-10-25 is a 25-hour day).
	drFall, err := ParseDateRange("2026-10-25", "2026-10-25", "Europe/Berlin", now, GranularityHour)
	if err != nil {
		t.Fatalf("DST fall-back day failed: %v", err)
	}
	if drFall.To.Sub(drFall.From) != 25*time.Hour {
		t.Fatalf("expected 25h DST fall-back day, got %v", drFall.To.Sub(drFall.From))
	}

	// Leap-year date (2024-02-29) and year-boundary range.
	drLeap, err := ParseDateRange("2024-02-28", "2024-03-01", "UTC", now, GranularityDay)
	if err != nil {
		t.Fatalf("leap-year range failed: %v", err)
	}
	if drLeap.To.Sub(drLeap.From) != 72*time.Hour {
		t.Fatalf("expected 72h across leap day, got %v", drLeap.To.Sub(drLeap.From))
	}
	drYear, err := ParseDateRange("2025-12-30", "2026-01-02", "Africa/Tunis", now, GranularityDay)
	if err != nil || drYear.To.Sub(drYear.From) != 96*time.Hour {
		t.Fatalf("year-boundary range failed: %+v %v", drYear, err)
	}
}

func TestParseGranularityPaginationAndThresholds(t *testing.T) {
	if g, err := ParseGranularity(""); err != nil || g != GranularityDay {
		t.Fatalf("default granularity = (%q, %v), want day", g, err)
	}
	for _, valid := range []string{"hour", "DAY", "week", "Month"} {
		if _, err := ParseGranularity(valid); err != nil {
			t.Fatalf("expected valid granularity %q, got %v", valid, err)
		}
	}
	if _, err := ParseGranularity("quarter"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for unsupported granularity, got %v", err)
	}

	if _, _, err := ParsePagination("1", "101", 10); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected limit >100 rejected, got %v", err)
	}
	if _, _, err := ParsePagination("0", "10", 10); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected page 0 rejected, got %v", err)
	}
	if _, err := ParseLowStockThreshold("0"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected threshold 0 rejected, got %v", err)
	}
	if _, err := ParseActivityLimit("51"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected activity limit 51 rejected, got %v", err)
	}
}

func TestExactMoneyAndCountComparisons(t *testing.T) {
	// Zero previous period never returns NaN/Inf/percentage.
	cZero := CompareMoney("150.00", "0.00")
	if cZero.Previous != "0.00" || cZero.Delta != "150.00" || cZero.ChangePercent != nil {
		t.Fatalf("unexpected zero-prev comparison: %+v", cZero)
	}

	// Exact decimal arithmetic: 0.30 vs 0.10 -> +0.20, +200.00%.
	cExact := CompareMoney("0.30", "0.10")
	if cExact.Delta != "0.20" || cExact.ChangePercent == nil || *cExact.ChangePercent != "200.00" {
		t.Fatalf("unexpected exact comparison: %+v", cExact)
	}

	// Negative delta.
	cNeg := CompareMoney("75.00", "100.00")
	if cNeg.Delta != "-25.00" || cNeg.ChangePercent == nil || *cNeg.ChangePercent != "-25.00" {
		t.Fatalf("unexpected negative comparison: %+v", cNeg)
	}

	// Count comparison zero prev.
	cntZero := CompareCount(5, 0)
	if cntZero.Delta != 5 || cntZero.ChangePercent != nil {
		t.Fatalf("unexpected zero count comparison: %+v", cntZero)
	}

	// Rate percent zero denom.
	if got := FormatRatePercent(3, 0); got != "0.00" {
		t.Fatalf("FormatRatePercent(3, 0) = %q, want 0.00", got)
	}
	if got := FormatRatePercent(1, 4); got != "25.00" {
		t.Fatalf("FormatRatePercent(1, 4) = %q, want 25.00", got)
	}
}

type stubRepo struct{}

func (stubRepo) GetStoreMeta(context.Context, string, string, string) (StoreMeta, error) {
	return StoreMeta{CurrencyCode: "TND", TimeZone: "Africa/Tunis"}, nil
}
func (stubRepo) GetOverviewMetrics(context.Context, string, string, string, DateRange) (OverviewMetrics, error) {
	return OverviewMetrics{
		GrossMerchandiseValue: "100.00",
		Discounts:             "0.00",
		NetSales:              "100.00",
		ShippingCharges:       "8.00",
		TaxTotal:              "0.00",
		GrossSales:            "108.00",
		ConfirmedSales:        "108.00",
		CollectedRevenue:      "0.00",
		PendingPaymentValue:   "108.00",
		PendingCODAmount:      "108.00",
		RefundedAmount:        "0.00",
		CancelledValue:        "0.00",
		AverageOrderValue:     "108.00",
		TotalOrders:           1,
		QualifyingOrders:      1,
		ConfirmedOrders:       1,
	}, nil
}
func (stubRepo) GetInventorySummary(context.Context, string, string, string, int) (InventorySummary, error) {
	return InventorySummary{TrackedItems: 4, LowStockCount: 1, LowStockThreshold: 5}, nil
}
func (stubRepo) GetRevenueSeries(context.Context, string, string, string, DateRange, Granularity) ([]RevenuePoint, error) {
	return []RevenuePoint{}, nil
}
func (stubRepo) GetCashFlow(context.Context, string, string, string, DateRange, Granularity) (*CashFlowResponse, error) {
	return &CashFlowResponse{
		Summary: CashFlowSummary{
			CollectionsTotal:             "100.00",
			RefundsTotal:                 "0.00",
			ReversalsTotal:               "0.00",
			FeesTotal:                    "0.00",
			AdjustmentsInflow:            "0.00",
			AdjustmentsOutflow:           "0.00",
			AdjustmentsNet:               "0.00",
			NetCashRetained:              "100.00",
			PendingCollectionsTotal:      "0.00",
			PendingCODTotal:              "0.00",
			PendingRefundsTotal:          "0.00",
			OutstandingRefundObligations: "0.00",
			CollectionCount:              1,
		},
		Points: []CashFlowPoint{},
	}, nil
}
func (stubRepo) GetOrderAnalytics(context.Context, string, string, string, DateRange, Granularity) (*OrderAnalyticsResponse, error) {
	return &OrderAnalyticsResponse{Trends: []OrderTrendPoint{}}, nil
}
func (stubRepo) GetProductPerformance(context.Context, string, string, string, ProductsFilter) ([]ProductPerformanceItem, int64, error) {
	return []ProductPerformanceItem{}, 0, nil
}
func (stubRepo) GetInventoryAlerts(context.Context, string, string, string, InventoryFilter) ([]InventoryAlertItem, int64, error) {
	return []InventoryAlertItem{}, 0, nil
}
func (stubRepo) GetRecentActivity(context.Context, string, string, string, int, int) ([]ActivityEntry, error) {
	return []ActivityEntry{}, nil
}

type stubAuthn struct{}

func (stubAuthn) AuthenticateToken(_ context.Context, tok string) (middleware.AuthPrincipal, error) {
	if tok == "owner-tok" {
		return middleware.AuthPrincipal{UserID: "11111111-1111-1111-1111-111111111111"}, nil
	}
	if tok == "staff-tok" {
		return middleware.AuthPrincipal{UserID: "22222222-2222-2222-2222-222222222222"}, nil
	}
	return middleware.AuthPrincipal{}, errors.New("invalid token")
}

type stubAuthz struct{}

func (stubAuthz) AuthorizeStoreAccess(_ context.Context, userID, storeID, perm string) (middleware.StoreContext, error) {
	role := identity.RoleStaff
	if userID == "11111111-1111-1111-1111-111111111111" {
		role = identity.RoleOwner
	}
	if !identity.HasPermission(role, identity.Permission(perm)) {
		return middleware.StoreContext{}, errors.New("forbidden")
	}
	return middleware.StoreContext{
		TenantID: "33333333-3333-3333-3333-333333333333",
		StoreID:  storeID,
		UserID:   userID,
		Role:     string(role),
	}, nil
}

func TestAnalyticsHandlerRBACAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc, err := NewService(stubRepo{})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	h, err := NewHandler(svc, stubAuthn{}, stubAuthz{}, "arbah_session")
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}
	router := gin.New()
	h.RegisterRoutes(router.Group("/api/v1"))

	storeID := "44444444-4444-4444-4444-444444444444"

	// Unauthenticated -> 401.
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/admin/analytics/overview", nil)
	reqUnauth.Header.Set(middleware.StoreIDHeader, storeID)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", recUnauth.Code)
	}

	// Staff member -> 403 (requires store:manage).
	reqStaff := httptest.NewRequest(http.MethodGet, "/api/v1/admin/analytics/overview", nil)
	reqStaff.Header.Set(middleware.StoreIDHeader, storeID)
	reqStaff.AddCookie(&http.Cookie{Name: "arbah_session", Value: "staff-tok"})
	recStaff := httptest.NewRecorder()
	router.ServeHTTP(recStaff, reqStaff)
	if recStaff.Code != http.StatusForbidden {
		t.Fatalf("staff status = %d, want 403", recStaff.Code)
	}

	// Owner -> 200 with no-store Cache-Control.
	reqOwner := httptest.NewRequest(http.MethodGet, "/api/v1/admin/analytics/overview", nil)
	reqOwner.Header.Set(middleware.StoreIDHeader, storeID)
	reqOwner.AddCookie(&http.Cookie{Name: "arbah_session", Value: "owner-tok"})
	recOwner := httptest.NewRecorder()
	router.ServeHTTP(recOwner, reqOwner)
	if recOwner.Code != http.StatusOK {
		t.Fatalf("owner status = %d, want 200 (%s)", recOwner.Code, recOwner.Body.String())
	}
	if recOwner.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", recOwner.Header().Get("Cache-Control"))
	}

	// Invalid granularity -> 400.
	reqBad := httptest.NewRequest(http.MethodGet, "/api/v1/admin/analytics/revenue?granularity=decade", nil)
	reqBad.Header.Set(middleware.StoreIDHeader, storeID)
	reqBad.AddCookie(&http.Cookie{Name: "arbah_session", Value: "owner-tok"})
	recBad := httptest.NewRecorder()
	router.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("bad granularity status = %d, want 400", recBad.Code)
	}
}
