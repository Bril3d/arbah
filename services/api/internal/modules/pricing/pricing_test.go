package pricing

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
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func strPtr(v string) *string { return &v }
func intPtr(v int) *int       { return &v }
func boolPtr(v bool) *bool    { return &v }

func TestParseRatePercentAndHalfUpRounding(t *testing.T) {
	str, ppm, err := ParseRatePercent("15.5", "rate")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if str != "15.5000" || ppm != 155_000 {
		t.Fatalf("got (%q, %d), want (15.5000, 155000)", str, ppm)
	}

	if _, _, err := ParseRatePercent("100.01", "rate"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for >100%%, got %v", err)
	}
	if _, _, err := ParseRatePercent("-5", "rate"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for negative rate, got %v", err)
	}

	// 1005 minor ($10.05) * 5% -> 50.25 -> rounds half-up to 50 minor.
	if got := RoundHalfUpMulDiv(1005, 50_000, rateScale); got != 50 {
		t.Fatalf("got %d, want 50", got)
	}
	// 1010 minor ($10.10) * 5% -> 50.5 -> rounds half-up to 51 minor.
	if got := RoundHalfUpMulDiv(1010, 50_000, rateScale); got != 51 {
		t.Fatalf("got %d, want 51", got)
	}
}

func TestMatchesPostalPatternAndZonesOverlap(t *testing.T) {
	if !MatchesPostalPattern("100*", "10012") {
		t.Fatalf("expected wildcard 100* to match 10012")
	}
	if MatchesPostalPattern("100*", "20001") {
		t.Fatalf("expected wildcard 100* not to match 20001")
	}
	if !MatchesPostalPattern("10000-10099", "10050") {
		t.Fatalf("expected range to match 10050")
	}
	if MatchesPostalPattern("10000-10099", "10100") {
		t.Fatalf("expected range not to match 10100")
	}

	a := ShippingZone{Enabled: true, Countries: []string{"US"}, Regions: []string{"CA"}}
	b := ShippingZone{Enabled: true, Countries: []string{"US"}, Regions: []string{"NY"}}
	if ZonesOverlap(a, b) {
		t.Fatalf("expected disjoint region zones not to overlap")
	}
	c := ShippingZone{Enabled: true, Countries: []string{"US"}}
	if !ZonesOverlap(a, c) {
		t.Fatalf("expected country-wide US zone to overlap US/CA zone")
	}
	d := ShippingZone{Enabled: false, Countries: []string{"US"}}
	if ZonesOverlap(a, d) {
		t.Fatalf("expected disabled zone not to overlap")
	}
}

func TestCalculateExclusiveTaxAndDiscounts(t *testing.T) {
	zoneID := "00000000-0000-0000-0000-000000000010"
	methodID := "00000000-0000-0000-0000-000000000020"
	prodA := "00000000-0000-0000-0000-000000000101"
	prodB := "00000000-0000-0000-0000-000000000102"
	catFood := "00000000-0000-0000-0000-000000000201"
	catElec := "00000000-0000-0000-0000-000000000202"

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	data := calcSnapshotData{
		Settings: StorePricingSettings{
			TaxInclusive:        false,
			MissingWeightPolicy: WeightPolicyZero,
		},
		Zones: []ShippingZone{
			{ID: zoneID, Name: "US National", Countries: []string{"US"}, Enabled: true},
		},
		MethodsByZone: map[string][]ShippingMethod{
			zoneID: {
				{
					ID:           methodID,
					ZoneID:       zoneID,
					Name:         "Standard Ground",
					MethodType:   MethodFlatRate,
					Price:        "10.00",
					CurrencyCode: "USD",
					Enabled:      true,
				},
			},
		},
		TaxRules: []TaxRule{
			{
				ID:              "tax-us",
				Name:            "US Base Tax",
				RatePercent:     "10.0000",
				CountryCode:     "US",
				AppliesTo:       TaxAppliesAll,
				ApplyToShipping: true,
				Enabled:         true,
			},
			{
				ID:          "tax-food",
				Name:        "Food Reduced Tax",
				RatePercent: "5.0000",
				CountryCode: "US",
				AppliesTo:   TaxAppliesCategories,
				CategoryIDs: []string{catFood},
				Enabled:     true,
			},
		},
		CodeDiscount: &Discount{
			ID:                 "disc-save20",
			Code:               strPtr("SAVE20"),
			DiscountType:       DiscountPercentage,
			Value:              "20.00",
			MaxDiscountAmount:  strPtr("15.00"),
			ExcludedProductIDs: []string{prodB},
			IsActive:           true,
		},
	}

	req := EvaluateRequest{
		CurrencyCode: "USD",
		Lines: []LineItemInput{
			{ItemID: "i1", ProductID: prodA, CategoryIDs: []string{catElec}, UnitPrice: "100.00", Quantity: 1}, // excluded=false -> 20% = 20 -> capped at 15.00 -> net 85.00 @ 10% = 8.50
			{ItemID: "i2", ProductID: prodB, CategoryIDs: []string{catFood}, UnitPrice: "20.00", Quantity: 1},  // excluded=true  -> 0.00 off -> net 20.00 @ 5% = 1.00
		},
		Destination:      &Destination{CountryCode: "US"},
		ShippingMethodID: &methodID, // $10.00 @ 10% shipping tax = $1.00
		DiscountCode:     strPtr("SAVE20"),
		RequireShipping:  true,
		Now:              now,
	}

	pb, err := Calculate(req, data)
	if err != nil {
		t.Fatalf("Calculate failed: %v", err)
	}
	if pb.ProductSubtotal != "120.00" {
		t.Fatalf("ProductSubtotal = %s, want 120.00", pb.ProductSubtotal)
	}
	if pb.MerchandiseDiscount != "15.00" {
		t.Fatalf("MerchandiseDiscount = %s, want 15.00", pb.MerchandiseDiscount)
	}
	if pb.ShippingTotal != "10.00" {
		t.Fatalf("ShippingTotal = %s, want 10.00", pb.ShippingTotal)
	}
	// Tax: 8.50 (prodA 10%) + 1.00 (prodB 5%) + 1.00 (shipping 10%) = 10.50
	if pb.TaxTotal != "10.50" {
		t.Fatalf("TaxTotal = %s, want 10.50", pb.TaxTotal)
	}
	// GrandTotal: (120.00 - 15.00) + 10.00 + 10.50 = 125.50
	if pb.GrandTotal != "125.50" {
		t.Fatalf("GrandTotal = %s, want 125.50", pb.GrandTotal)
	}
}

func TestCalculateTaxInclusiveAndAntiStacking(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	prod := "00000000-0000-0000-0000-000000000101"

	data := calcSnapshotData{
		Settings: StorePricingSettings{TaxInclusive: true},
		TaxRules: []TaxRule{
			{ID: "vat", Name: "VAT 15%", RatePercent: "15.0000", CountryCode: "AE", AppliesTo: TaxAppliesAll, Enabled: true},
		},
		AutoDiscounts: []Discount{
			{ID: "auto-1", IsAutomatic: true, DiscountType: DiscountFixedAmount, Value: "5.00", IsActive: true, Stackable: false},
			{ID: "auto-2", IsAutomatic: true, DiscountType: DiscountFixedAmount, Value: "12.00", IsActive: true, Stackable: false},
		},
		CodeDiscount: &Discount{
			ID: "code-1", Code: strPtr("TENOFF"), DiscountType: DiscountFixedAmount, Value: "10.00", IsActive: true, Stackable: false,
		},
	}

	// Non-stackable coupon blocks automatic discounts even if auto-2 is larger ($12 vs $10).
	pb, err := Calculate(EvaluateRequest{
		CurrencyCode: "AED",
		Lines:        []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "125.00", Quantity: 1}},
		Destination:  &Destination{CountryCode: "AE"},
		DiscountCode: strPtr("TENOFF"),
		Now:          now,
	}, data)
	if err != nil {
		t.Fatalf("Calculate failed: %v", err)
	}
	// Net price inclusive of 15% VAT = 125 - 10 = 115.00 -> embedded VAT = 15.00, taxable = 100.00, GrandTotal = 115.00.
	if pb.DiscountTotal != "10.00" || pb.TaxableAmount != "100.00" || pb.TaxTotal != "15.00" || pb.GrandTotal != "115.00" {
		t.Fatalf("unexpected tax-inclusive breakdown: %+v", pb)
	}

	// Without coupon, highest non-stackable auto discount ($12) wins cleanly over $5.
	data.CodeDiscount = nil
	pbAuto, err := Calculate(EvaluateRequest{
		CurrencyCode: "AED",
		Lines:        []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "100.00", Quantity: 1}},
		Destination:  &Destination{CountryCode: "AE"},
		Now:          now,
	}, data)
	if err != nil {
		t.Fatalf("Calculate failed: %v", err)
	}
	if pbAuto.DiscountTotal != "12.00" {
		t.Fatalf("expected best automatic discount 12.00, got %s", pbAuto.DiscountTotal)
	}
}

func TestCalculateWeightShippingAndPolicies(t *testing.T) {
	zoneID := "00000000-0000-0000-0000-000000000010"
	methodID := "00000000-0000-0000-0000-000000000020"
	prod := "00000000-0000-0000-0000-000000000101"

	baseData := func(policy string, defaultWeight int) calcSnapshotData {
		return calcSnapshotData{
			Settings: StorePricingSettings{
				MissingWeightPolicy: policy,
				DefaultWeightGrams:  defaultWeight,
			},
			Zones: []ShippingZone{{ID: zoneID, Name: "Zone", Countries: []string{"GB"}, Enabled: true}},
			MethodsByZone: map[string][]ShippingMethod{
				zoneID: {{
					ID:           methodID,
					ZoneID:       zoneID,
					Name:         "Weight Express",
					MethodType:   MethodWeightBased,
					Price:        "5.00",
					CurrencyCode: "GBP",
					Conditions: ShippingConditions{
						BaseWeightGram: intPtr(1000),
						PerKgPrice:     "2.50",
					},
					Enabled: true,
				}},
			},
		}
	}

	// Reject policy rejects line missing weight.
	_, err := Calculate(EvaluateRequest{
		CurrencyCode:     "GBP",
		Lines:            []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "50.00", Quantity: 1}},
		Destination:      &Destination{CountryCode: "GB"},
		ShippingMethodID: &methodID,
		RequireShipping:  true,
	}, baseData(WeightPolicyReject, 0))
	if !errors.Is(err, ErrMissingProductWeight) {
		t.Fatalf("expected ErrMissingProductWeight, got %v", err)
	}

	// Default policy uses 750g * 2 qty = 1500g total -> 500g extra * 2.50/1000g = 1.25 => 5.00 + 1.25 = 6.25.
	pb, err := Calculate(EvaluateRequest{
		CurrencyCode:     "GBP",
		Lines:            []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "50.00", Quantity: 2}},
		Destination:      &Destination{CountryCode: "GB"},
		ShippingMethodID: &methodID,
		RequireShipping:  true,
	}, baseData(WeightPolicyDefault, 750))
	if err != nil {
		t.Fatalf("unexpected error with default weight policy: %v", err)
	}
	if pb.ShippingTotal != "6.25" {
		t.Fatalf("ShippingTotal = %s, want 6.25", pb.ShippingTotal)
	}

	// Tiered weight-based shipping test with explicit line weight.
	tierData := calcSnapshotData{
		Zones: []ShippingZone{{ID: zoneID, Name: "Zone", Countries: []string{"GB"}, Enabled: true}},
		MethodsByZone: map[string][]ShippingMethod{
			zoneID: {{
				ID:           methodID,
				ZoneID:       zoneID,
				Name:         "Tiered",
				MethodType:   MethodWeightBased,
				Price:        "0.00",
				CurrencyCode: "GBP",
				Conditions: ShippingConditions{
					Tiers: []WeightTier{
						{MaxWeightGrams: 1000, Price: "4.00"},
						{MaxWeightGrams: 3000, Price: "9.50"},
					},
				},
				Enabled: true,
			}},
		},
	}
	pbTier, err := Calculate(EvaluateRequest{
		CurrencyCode:     "GBP",
		Lines:            []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "50.00", Quantity: 2, WeightGrams: intPtr(800)}},
		Destination:      &Destination{CountryCode: "GB"},
		ShippingMethodID: &methodID,
		RequireShipping:  true,
	}, tierData)
	if err != nil || pbTier.ShippingTotal != "9.50" {
		t.Fatalf("expected tier 9.50 for 1600g, got %+v err=%v", pbTier, err)
	}
}

func TestCalculateFreeShippingAndMinOrderFree(t *testing.T) {
	zoneID := "00000000-0000-0000-0000-000000000010"
	flatID := "00000000-0000-0000-0000-000000000021"
	minFreeID := "00000000-0000-0000-0000-000000000022"
	prod := "00000000-0000-0000-0000-000000000101"

	data := calcSnapshotData{
		Zones: []ShippingZone{{ID: zoneID, Name: "Zone", Countries: []string{"US"}, Enabled: true}},
		MethodsByZone: map[string][]ShippingMethod{
			zoneID: {
				{ID: flatID, ZoneID: zoneID, Name: "Flat", MethodType: MethodFlatRate, Price: "12.00", CurrencyCode: "USD", Enabled: true},
				{ID: minFreeID, ZoneID: zoneID, Name: "Free over 50", MethodType: MethodMinOrderFree, Price: "8.00", CurrencyCode: "USD", Conditions: ShippingConditions{MinOrderAmount: "50.00"}, Enabled: true},
			},
		},
		CodeDiscount: &Discount{
			ID: "free-ship", Code: strPtr("FREESHIP"), DiscountType: DiscountFreeShipping, IsActive: true,
		},
	}

	// Free-shipping discount zeroes out Flat shipping ($12 -> $0 discount = $12 off shipping).
	pb, err := Calculate(EvaluateRequest{
		CurrencyCode:     "USD",
		Lines:            []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "30.00", Quantity: 1}},
		Destination:      &Destination{CountryCode: "US"},
		ShippingMethodID: &flatID,
		DiscountCode:     strPtr("FREESHIP"),
		RequireShipping:  true,
	}, data)
	if err != nil {
		t.Fatalf("Calculate failed: %v", err)
	}
	if pb.ShippingSubtotal != "12.00" || pb.ShippingDiscount != "12.00" || pb.ShippingTotal != "0.00" || pb.GrandTotal != "30.00" {
		t.Fatalf("unexpected free shipping discount result: %+v", pb)
	}

	// Without coupon, min_order_free charges $8 below $50 and $0 at >= $50.
	data.CodeDiscount = nil
	pbLow, err := Calculate(EvaluateRequest{
		CurrencyCode:     "USD",
		Lines:            []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "40.00", Quantity: 1}},
		Destination:      &Destination{CountryCode: "US"},
		ShippingMethodID: &minFreeID,
		RequireShipping:  true,
	}, data)
	if err != nil || pbLow.ShippingTotal != "8.00" {
		t.Fatalf("expected 8.00 below threshold, got %+v err=%v", pbLow, err)
	}
	pbHigh, err := Calculate(EvaluateRequest{
		CurrencyCode:     "USD",
		Lines:            []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "60.00", Quantity: 1}},
		Destination:      &Destination{CountryCode: "US"},
		ShippingMethodID: &minFreeID,
		RequireShipping:  true,
	}, data)
	if err != nil || pbHigh.ShippingTotal != "0.00" {
		t.Fatalf("expected 0.00 at/above threshold, got %+v err=%v", pbHigh, err)
	}
}

func TestCalculateAutomaticDiscountPerCustomerLimitAndAntiStacking(t *testing.T) {
	prod := "prod-1"
	zoneID := "zone-1"
	shipID := "ship-1"
	perCust := 1

	baseData := calcSnapshotData{
		Settings: StorePricingSettings{MissingWeightPolicy: WeightPolicyZero},
		Zones:    []ShippingZone{{ID: zoneID, Name: "US", Countries: []string{"US"}, Enabled: true}},
		MethodsByZone: map[string][]ShippingMethod{
			zoneID: {{ID: shipID, ZoneID: zoneID, Name: "Flat", MethodType: MethodFlatRate, Price: "10.00", CurrencyCode: "USD", Enabled: true}},
		},
	}

	// AUD-015: Automatic discount respects per_customer_limit when customer email is provided.
	autoLimited := Discount{
		ID:               "auto-1",
		IsAutomatic:      true,
		DiscountType:     DiscountFixedAmount,
		Value:            "15.00",
		PerCustomerLimit: &perCust,
		IsActive:         true,
	}
	d1 := baseData
	d1.AutoDiscounts = []Discount{autoLimited}
	d1.PerCustUsedByID = map[string]int{"auto-1": 1}
	pbUsed, err := Calculate(EvaluateRequest{
		CurrencyCode:  "USD",
		CustomerEmail: "repeat@example.com",
		Lines:         []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "100.00", Quantity: 1}},
	}, d1)
	if err != nil {
		t.Fatalf("Calculate(auto exhausted) error: %v", err)
	}
	if pbUsed.MerchandiseDiscount != "0.00" {
		t.Fatalf("AUD-015 expected exhausted auto discount = 0.00, got %s", pbUsed.MerchandiseDiscount)
	}

	// AUD-017: Non-stackable free_shipping code blocks automatic merchandise discounts.
	freeShipNonStack := Discount{
		ID:           "code-fs",
		DiscountType: DiscountFreeShipping,
		Stackable:    false,
		IsActive:     true,
	}
	autoMerch := Discount{
		ID:           "auto-m",
		IsAutomatic:  true,
		DiscountType: DiscountFixedAmount,
		Value:        "20.00",
		Stackable:    true,
		IsActive:     true,
	}
	d2 := baseData
	d2.CodeDiscount = &freeShipNonStack
	d2.AutoDiscounts = []Discount{autoMerch}
	pbFS, err := Calculate(EvaluateRequest{
		CurrencyCode:     "USD",
		Lines:            []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "100.00", Quantity: 1}},
		Destination:      &Destination{CountryCode: "US"},
		ShippingMethodID: &shipID,
		RequireShipping:  true,
	}, d2)
	if err != nil {
		t.Fatalf("Calculate(non-stackable free_shipping) error: %v", err)
	}
	if pbFS.ShippingDiscount != "10.00" || pbFS.MerchandiseDiscount != "0.00" {
		t.Fatalf("AUD-017 expected free shipping (10.00) with 0.00 merch discount, got ship=%s merch=%s", pbFS.ShippingDiscount, pbFS.MerchandiseDiscount)
	}

	// AUD-017: Competing stackable bundle (5 + 6 = 11) beats single non-stackable (10);
	// single non-stackable (25) beats stackable bundle (5 + 6 = 11).
	d3 := baseData
	d3.AutoDiscounts = []Discount{
		{ID: "a-s1", IsAutomatic: true, DiscountType: DiscountFixedAmount, Value: "5.00", Stackable: true, IsActive: true},
		{ID: "a-s2", IsAutomatic: true, DiscountType: DiscountFixedAmount, Value: "6.00", Stackable: true, IsActive: true},
		{ID: "a-ns", IsAutomatic: true, DiscountType: DiscountFixedAmount, Value: "10.00", Stackable: false, IsActive: true},
	}
	pbBundle, err := Calculate(EvaluateRequest{
		CurrencyCode: "USD",
		Lines:        []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "100.00", Quantity: 1}},
	}, d3)
	if err != nil || pbBundle.MerchandiseDiscount != "11.00" {
		t.Fatalf("AUD-017 expected stackable bundle 11.00, got %s err=%v", pbBundle.MerchandiseDiscount, err)
	}

	d3.AutoDiscounts[2].Value = "25.00"
	pbSingle, err := Calculate(EvaluateRequest{
		CurrencyCode: "USD",
		Lines:        []LineItemInput{{ItemID: "i1", ProductID: prod, UnitPrice: "100.00", Quantity: 1}},
	}, d3)
	if err != nil || pbSingle.MerchandiseDiscount != "25.00" {
		t.Fatalf("AUD-017 expected best non-stackable 25.00, got %s err=%v", pbSingle.MerchandiseDiscount, err)
	}
}

// --- Handler RBAC & routing smoke tests ---

type stubResolver struct{}

func (stubResolver) ResolvePublicStore(_ context.Context, _ string) (stores.PublicStoreResolution, error) {
	return stores.PublicStoreResolution{
		StoreID:      "00000000-0000-0000-0000-000000000002",
		TenantID:     "00000000-0000-0000-0000-000000000001",
		CurrencyCode: "USD",
	}, nil
}

type stubAuthn struct{}

func (stubAuthn) AuthenticateToken(_ context.Context, raw string) (middleware.AuthPrincipal, error) {
	if raw == "valid" {
		return middleware.AuthPrincipal{UserID: "user-1", Email: "u@example.com"}, nil
	}
	return middleware.AuthPrincipal{}, errors.New("unauthenticated")
}

type stubAuthz struct {
	permAllow map[string]bool
}

func (a *stubAuthz) AuthorizeStoreAccess(_ context.Context, _, storeID, perm string) (middleware.StoreContext, error) {
	if !a.permAllow[perm] {
		return middleware.StoreContext{}, errors.New("forbidden")
	}
	return middleware.StoreContext{TenantID: "t1", StoreID: storeID, UserID: "user-1", Role: string(identity.RoleStaff)}, nil
}

type nopPricingRepo struct{}

func (nopPricingRepo) GetPricingSettings(context.Context, middleware.StoreContext) (StorePricingSettings, error) {
	return StorePricingSettings{}, nil
}
func (nopPricingRepo) UpdatePricingSettings(context.Context, middleware.StoreContext, UpdatePricingSettingsInput) (StorePricingSettings, error) {
	return StorePricingSettings{}, nil
}
func (nopPricingRepo) ListShippingZones(context.Context, middleware.StoreContext) ([]ShippingZone, error) {
	return []ShippingZone{{ID: "z1", Name: "US"}}, nil
}
func (nopPricingRepo) CreateShippingZone(context.Context, middleware.StoreContext, CreateShippingZoneInput) (ShippingZone, error) {
	return ShippingZone{}, nil
}
func (nopPricingRepo) UpdateShippingZone(context.Context, middleware.StoreContext, string, UpdateShippingZoneInput) (ShippingZone, error) {
	return ShippingZone{}, nil
}
func (nopPricingRepo) DeleteShippingZone(context.Context, middleware.StoreContext, string) error {
	return nil
}
func (nopPricingRepo) ListShippingMethods(context.Context, middleware.StoreContext, *string) ([]ShippingMethod, error) {
	return nil, nil
}
func (nopPricingRepo) CreateShippingMethod(context.Context, middleware.StoreContext, CreateShippingMethodInput) (ShippingMethod, error) {
	return ShippingMethod{}, nil
}
func (nopPricingRepo) UpdateShippingMethod(context.Context, middleware.StoreContext, string, UpdateShippingMethodInput) (ShippingMethod, error) {
	return ShippingMethod{}, nil
}
func (nopPricingRepo) DeleteShippingMethod(context.Context, middleware.StoreContext, string) error {
	return nil
}
func (nopPricingRepo) ListTaxRules(context.Context, middleware.StoreContext) ([]TaxRule, error) {
	return nil, nil
}
func (nopPricingRepo) CreateTaxRule(context.Context, middleware.StoreContext, CreateTaxRuleInput) (TaxRule, error) {
	return TaxRule{}, nil
}
func (nopPricingRepo) UpdateTaxRule(context.Context, middleware.StoreContext, string, UpdateTaxRuleInput) (TaxRule, error) {
	return TaxRule{}, nil
}
func (nopPricingRepo) DeleteTaxRule(context.Context, middleware.StoreContext, string) error {
	return nil
}
func (nopPricingRepo) ListDiscounts(context.Context, middleware.StoreContext) ([]Discount, error) {
	return nil, nil
}
func (nopPricingRepo) CreateDiscount(context.Context, middleware.StoreContext, CreateDiscountInput) (Discount, error) {
	return Discount{}, nil
}
func (nopPricingRepo) UpdateDiscount(context.Context, middleware.StoreContext, string, UpdateDiscountInput) (Discount, error) {
	return Discount{}, nil
}
func (nopPricingRepo) DeleteDiscount(context.Context, middleware.StoreContext, string) error {
	return nil
}
func (nopPricingRepo) ListPublicShippingMethods(context.Context, database.TenantContext, Destination, int64, []LineItemInput) (*ShippingZone, []PublicShippingMethod, error) {
	return &ShippingZone{ID: "z1", Name: "US"}, []PublicShippingMethod{{ID: "m1", ZoneID: "z1", ZoneName: "US", Name: "Flat", MethodType: MethodFlatRate, BasePrice: "5.00", EstimatedCost: "5.00", CurrencyCode: "USD"}}, nil
}
func (nopPricingRepo) ListShippingMethodsInTx(context.Context, pgx.Tx, string, Destination, int64, []LineItemInput) (*ShippingZone, []PublicShippingMethod, error) {
	return &ShippingZone{ID: "z1", Name: "US"}, []PublicShippingMethod{{ID: "m1", ZoneID: "z1", ZoneName: "US", Name: "Flat", MethodType: MethodFlatRate, BasePrice: "5.00", EstimatedCost: "5.00", CurrencyCode: "USD"}}, nil
}
func (nopPricingRepo) HasEnabledShippingZonesInTx(context.Context, pgx.Tx) (bool, error) {
	return false, nil
}
func (nopPricingRepo) EvaluateInTx(context.Context, pgx.Tx, EvaluateRequest, bool) (PriceBreakdown, error) {
	return PriceBreakdown{}, nil
}
func (nopPricingRepo) RecordOrderDiscountRedemptionsInTx(context.Context, pgx.Tx, string, string, string, string, []AppliedDiscountSnapshot) error {
	return nil
}
func (nopPricingRepo) ReleaseOrderDiscountRedemptionsInTx(context.Context, pgx.Tx, string) error {
	return nil
}

func TestPricingHandlerPublicAndRBAC(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc, err := NewService(nopPricingRepo{}, stubResolver{})
	if err != nil {
		t.Fatal(err)
	}
	csrf := middleware.NewCSRFManager("arbah_csrf", "test-secret-0123456789abcdef012345", false, time.Hour, []string{"http://localhost:3000"})
	authz := &stubAuthz{permAllow: map[string]bool{string(identity.PermStoreRead): true}}
	h, err := NewHandler(svc, stubAuthn{}, authz, csrf, HandlerConfig{})
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.GET("/csrf", func(c *gin.Context) {
		tok, err := csrf.IssueToken(c)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.String(http.StatusOK, tok)
	})
	h.RegisterRoutes(r.Group("/api/v1"))

	// Issue a valid signed CSRF cookie & token.
	wCSRF := httptest.NewRecorder()
	r.ServeHTTP(wCSRF, httptest.NewRequest(http.MethodGet, "/csrf", nil))
	csrfToken := wCSRF.Body.String()

	// Public shipping methods succeeds without auth.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/shipping-methods?country_code=US", nil)
	req.Host = "shop.example.com"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("public shipping-methods status = %d body=%s", w.Code, w.Body.String())
	}
	var pubResp struct {
		ShippingMethods []PublicShippingMethod `json:"shipping_methods"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pubResp); err != nil || len(pubResp.ShippingMethods) != 1 {
		t.Fatalf("unexpected public response: %s err=%v", w.Body.String(), err)
	}

	// Read allowed with PermStoreRead.
	reqRead := httptest.NewRequest(http.MethodGet, "/api/v1/shipping/zones", nil)
	reqRead.AddCookie(&http.Cookie{Name: "arbah_session", Value: "valid"})
	reqRead.Header.Set("X-Store-ID", "00000000-0000-0000-0000-000000000002")
	wRead := httptest.NewRecorder()
	r.ServeHTTP(wRead, reqRead)
	if wRead.Code != http.StatusOK {
		t.Fatalf("GET /shipping/zones status = %d body=%s", wRead.Code, wRead.Body.String())
	}

	// Write denied (403) when only PermStoreRead is granted.
	reqWrite := httptest.NewRequest(http.MethodPost, "/api/v1/discounts", bytes.NewBufferString(`{}`))
	reqWrite.AddCookie(&http.Cookie{Name: "arbah_session", Value: "valid"})
	reqWrite.AddCookie(&http.Cookie{Name: "arbah_csrf", Value: csrfToken})
	reqWrite.Header.Set("X-CSRF-Token", csrfToken)
	reqWrite.Header.Set("X-Store-ID", "00000000-0000-0000-0000-000000000002")
	wWrite := httptest.NewRecorder()
	r.ServeHTTP(wWrite, reqWrite)
	if wWrite.Code != http.StatusForbidden {
		t.Fatalf("POST /discounts status = %d body=%s, want 403", wWrite.Code, wWrite.Body.String())
	}
}
