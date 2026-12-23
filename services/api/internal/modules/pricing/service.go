package pricing

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

// Service orchestrates shipping, tax, discount management, and centralized pricing evaluation.
type Service struct {
	repo     Repository
	resolver StoreResolver
}

// NewService constructs a pricing Service.
func NewService(repo Repository, resolver StoreResolver) (*Service, error) {
	if repo == nil {
		return nil, errors.New("pricing: repository must not be nil")
	}
	if resolver == nil {
		return nil, errors.New("pricing: store resolver must not be nil")
	}
	return &Service{repo: repo, resolver: resolver}, nil
}

func (s *Service) GetSettings(ctx context.Context, sc middleware.StoreContext) (StorePricingSettings, error) {
	return s.repo.GetPricingSettings(ctx, sc)
}

func (s *Service) UpdateSettings(ctx context.Context, sc middleware.StoreContext, in UpdatePricingSettingsInput) (StorePricingSettings, error) {
	if in.TaxInclusive == nil && in.MissingWeightPolicy == nil && in.DefaultWeightGrams == nil {
		return StorePricingSettings{}, fmt.Errorf("%w: at least one setting field is required", ErrInvalidInput)
	}
	var clean UpdatePricingSettingsInput
	clean.TaxInclusive = in.TaxInclusive
	if in.MissingWeightPolicy != nil {
		p := strings.ToLower(strings.TrimSpace(*in.MissingWeightPolicy))
		switch p {
		case WeightPolicyZero, WeightPolicyDefault, WeightPolicyReject:
			clean.MissingWeightPolicy = &p
		default:
			return StorePricingSettings{}, fmt.Errorf("%w: missing_weight_policy must be zero, default, or reject", ErrInvalidInput)
		}
	}
	if in.DefaultWeightGrams != nil {
		if *in.DefaultWeightGrams < 0 {
			return StorePricingSettings{}, fmt.Errorf("%w: default_weight_grams must be non-negative", ErrInvalidInput)
		}
		clean.DefaultWeightGrams = in.DefaultWeightGrams
	}
	return s.repo.UpdatePricingSettings(ctx, sc, clean)
}

func (s *Service) ListShippingZones(ctx context.Context, sc middleware.StoreContext) ([]ShippingZone, error) {
	return s.repo.ListShippingZones(ctx, sc)
}

func (s *Service) CreateShippingZone(ctx context.Context, sc middleware.StoreContext, in CreateShippingZoneInput) (ShippingZone, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 120 {
		return ShippingZone{}, fmt.Errorf("%w: name must be 1-120 characters", ErrInvalidInput)
	}
	countries, err := normalizeStringSliceUpper(in.Countries, 2, true)
	if err != nil || len(countries) == 0 {
		return ShippingZone{}, fmt.Errorf("%w: at least one valid 2-letter country code is required", ErrInvalidInput)
	}
	regions, err := normalizeStringSliceUpper(in.Regions, 50, false)
	if err != nil {
		return ShippingZone{}, err
	}
	postals, err := normalizeStringSliceUpper(in.PostalPatterns, 32, false)
	if err != nil {
		return ShippingZone{}, err
	}
	return s.repo.CreateShippingZone(ctx, sc, CreateShippingZoneInput{
		Name:           name,
		Countries:      countries,
		Regions:        regions,
		PostalPatterns: postals,
		Priority:       in.Priority,
		Enabled:        in.Enabled,
	})
}

func (s *Service) UpdateShippingZone(ctx context.Context, sc middleware.StoreContext, zoneID string, in UpdateShippingZoneInput) (ShippingZone, error) {
	normID, ok := stores.NormalizeUUID(zoneID)
	if !ok {
		return ShippingZone{}, fmt.Errorf("%w: valid zone id is required", ErrInvalidInput)
	}
	if in.Name == nil && in.Countries == nil && in.Regions == nil && in.PostalPatterns == nil && in.Priority == nil && in.Enabled == nil {
		return ShippingZone{}, fmt.Errorf("%w: at least one field is required", ErrInvalidInput)
	}
	var clean UpdateShippingZoneInput
	clean.Priority = in.Priority
	clean.Enabled = in.Enabled
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" || len([]rune(v)) > 120 {
			return ShippingZone{}, fmt.Errorf("%w: name must be 1-120 characters", ErrInvalidInput)
		}
		clean.Name = &v
	}
	if in.Countries != nil {
		c, err := normalizeStringSliceUpper(in.Countries, 2, true)
		if err != nil || len(c) == 0 {
			return ShippingZone{}, fmt.Errorf("%w: at least one valid 2-letter country code is required", ErrInvalidInput)
		}
		clean.Countries = c
	}
	if in.Regions != nil {
		r, err := normalizeStringSliceUpper(in.Regions, 50, false)
		if err != nil {
			return ShippingZone{}, err
		}
		clean.Regions = r
	}
	if in.PostalPatterns != nil {
		p, err := normalizeStringSliceUpper(in.PostalPatterns, 32, false)
		if err != nil {
			return ShippingZone{}, err
		}
		clean.PostalPatterns = p
	}
	return s.repo.UpdateShippingZone(ctx, sc, normID, clean)
}

func (s *Service) DeleteShippingZone(ctx context.Context, sc middleware.StoreContext, zoneID string) error {
	normID, ok := stores.NormalizeUUID(zoneID)
	if !ok {
		return fmt.Errorf("%w: valid zone id is required", ErrInvalidInput)
	}
	return s.repo.DeleteShippingZone(ctx, sc, normID)
}

func (s *Service) ListShippingMethods(ctx context.Context, sc middleware.StoreContext, zoneID *string) ([]ShippingMethod, error) {
	var zPtr *string
	if zoneID != nil && strings.TrimSpace(*zoneID) != "" {
		zid, ok := stores.NormalizeUUID(*zoneID)
		if !ok {
			return nil, fmt.Errorf("%w: valid zone_id is required", ErrInvalidInput)
		}
		zPtr = &zid
	}
	return s.repo.ListShippingMethods(ctx, sc, zPtr)
}

func (s *Service) CreateShippingMethod(ctx context.Context, sc middleware.StoreContext, in CreateShippingMethodInput) (ShippingMethod, error) {
	zoneID, ok := stores.NormalizeUUID(in.ZoneID)
	if !ok {
		return ShippingMethod{}, fmt.Errorf("%w: valid zone_id is required", ErrInvalidInput)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 120 {
		return ShippingMethod{}, fmt.Errorf("%w: name must be 1-120 characters", ErrInvalidInput)
	}
	desc := strings.TrimSpace(in.Description)
	if len([]rune(desc)) > 500 {
		return ShippingMethod{}, fmt.Errorf("%w: description must not exceed 500 characters", ErrInvalidInput)
	}
	normPrice, normCond, err := validateShippingMethodConfig(in.MethodType, in.Price, in.Conditions)
	if err != nil {
		return ShippingMethod{}, err
	}
	return s.repo.CreateShippingMethod(ctx, sc, CreateShippingMethodInput{
		ZoneID:      zoneID,
		Name:        name,
		Description: desc,
		MethodType:  strings.ToLower(strings.TrimSpace(in.MethodType)),
		Price:       normPrice,
		Conditions:  normCond,
		SortOrder:   in.SortOrder,
		Enabled:     in.Enabled,
	})
}

func (s *Service) UpdateShippingMethod(ctx context.Context, sc middleware.StoreContext, methodID string, in UpdateShippingMethodInput) (ShippingMethod, error) {
	normID, ok := stores.NormalizeUUID(methodID)
	if !ok {
		return ShippingMethod{}, fmt.Errorf("%w: valid shipping method id is required", ErrInvalidInput)
	}
	if in.Name == nil && in.Description == nil && in.Price == nil && in.Conditions == nil && in.SortOrder == nil && in.Enabled == nil {
		return ShippingMethod{}, fmt.Errorf("%w: at least one updatable field is required", ErrInvalidInput)
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" || len([]rune(v)) > 120 {
			return ShippingMethod{}, fmt.Errorf("%w: name must be 1-120 characters", ErrInvalidInput)
		}
		in.Name = &v
	}
	return s.repo.UpdateShippingMethod(ctx, sc, normID, in)
}

func (s *Service) DeleteShippingMethod(ctx context.Context, sc middleware.StoreContext, methodID string) error {
	normID, ok := stores.NormalizeUUID(methodID)
	if !ok {
		return fmt.Errorf("%w: valid shipping method id is required", ErrInvalidInput)
	}
	return s.repo.DeleteShippingMethod(ctx, sc, normID)
}

func (s *Service) ListTaxRules(ctx context.Context, sc middleware.StoreContext) ([]TaxRule, error) {
	return s.repo.ListTaxRules(ctx, sc)
}

func (s *Service) CreateTaxRule(ctx context.Context, sc middleware.StoreContext, in CreateTaxRuleInput) (TaxRule, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 120 {
		return TaxRule{}, fmt.Errorf("%w: name must be 1-120 characters", ErrInvalidInput)
	}
	rateStr, _, err := ParseRatePercent(in.RatePercent, "rate_percent")
	if err != nil {
		return TaxRule{}, err
	}
	country, err := NormalizeCountryCode(in.CountryCode, "country_code")
	if err != nil {
		return TaxRule{}, err
	}
	appliesTo := strings.ToLower(strings.TrimSpace(in.AppliesTo))
	if appliesTo == "" {
		appliesTo = TaxAppliesAll
	}
	switch appliesTo {
	case TaxAppliesAll, TaxAppliesProducts, TaxAppliesCategories:
	default:
		return TaxRule{}, fmt.Errorf("%w: applies_to must be all, products, or categories", ErrInvalidInput)
	}
	pids, err := normalizeUUIDSlice(in.ProductIDs, "product_ids")
	if err != nil {
		return TaxRule{}, err
	}
	cids, err := normalizeUUIDSlice(in.CategoryIDs, "category_ids")
	if err != nil {
		return TaxRule{}, err
	}
	if appliesTo == TaxAppliesProducts && len(pids) == 0 {
		return TaxRule{}, fmt.Errorf("%w: product_ids required when applies_to=products", ErrInvalidInput)
	}
	if appliesTo == TaxAppliesCategories && len(cids) == 0 {
		return TaxRule{}, fmt.Errorf("%w: category_ids required when applies_to=categories", ErrInvalidInput)
	}

	return s.repo.CreateTaxRule(ctx, sc, CreateTaxRuleInput{
		Name:            name,
		RatePercent:     rateStr,
		CountryCode:     country,
		RegionCode:      strings.ToUpper(strings.TrimSpace(in.RegionCode)),
		PostalPattern:   strings.ToUpper(strings.TrimSpace(in.PostalPattern)),
		AppliesTo:       appliesTo,
		ProductIDs:      pids,
		CategoryIDs:     cids,
		ApplyToShipping: in.ApplyToShipping,
		Priority:        in.Priority,
		Enabled:         in.Enabled,
	})
}

func (s *Service) UpdateTaxRule(ctx context.Context, sc middleware.StoreContext, ruleID string, in UpdateTaxRuleInput) (TaxRule, error) {
	normID, ok := stores.NormalizeUUID(ruleID)
	if !ok {
		return TaxRule{}, fmt.Errorf("%w: valid tax rule id is required", ErrInvalidInput)
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" || len([]rune(v)) > 120 {
			return TaxRule{}, fmt.Errorf("%w: name must be 1-120 characters", ErrInvalidInput)
		}
		in.Name = &v
	}
	if in.RatePercent != nil {
		r, _, err := ParseRatePercent(*in.RatePercent, "rate_percent")
		if err != nil {
			return TaxRule{}, err
		}
		in.RatePercent = &r
	}
	if in.CountryCode != nil {
		c, err := NormalizeCountryCode(*in.CountryCode, "country_code")
		if err != nil {
			return TaxRule{}, err
		}
		in.CountryCode = &c
	}
	if in.RegionCode != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.RegionCode))
		in.RegionCode = &v
	}
	if in.PostalPattern != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.PostalPattern))
		in.PostalPattern = &v
	}
	if in.AppliesTo != nil {
		a := strings.ToLower(strings.TrimSpace(*in.AppliesTo))
		if a != TaxAppliesAll && a != TaxAppliesProducts && a != TaxAppliesCategories {
			return TaxRule{}, fmt.Errorf("%w: applies_to must be all, products, or categories", ErrInvalidInput)
		}
		in.AppliesTo = &a
	}
	if in.ProductIDs != nil {
		pids, err := normalizeUUIDSlice(in.ProductIDs, "product_ids")
		if err != nil {
			return TaxRule{}, err
		}
		in.ProductIDs = pids
	}
	if in.CategoryIDs != nil {
		cids, err := normalizeUUIDSlice(in.CategoryIDs, "category_ids")
		if err != nil {
			return TaxRule{}, err
		}
		in.CategoryIDs = cids
	}
	return s.repo.UpdateTaxRule(ctx, sc, normID, in)
}

func (s *Service) DeleteTaxRule(ctx context.Context, sc middleware.StoreContext, ruleID string) error {
	normID, ok := stores.NormalizeUUID(ruleID)
	if !ok {
		return fmt.Errorf("%w: valid tax rule id is required", ErrInvalidInput)
	}
	return s.repo.DeleteTaxRule(ctx, sc, normID)
}

func (s *Service) ListDiscounts(ctx context.Context, sc middleware.StoreContext) ([]Discount, error) {
	return s.repo.ListDiscounts(ctx, sc)
}

func (s *Service) CreateDiscount(ctx context.Context, sc middleware.StoreContext, in CreateDiscountInput) (Discount, error) {
	dType := strings.ToLower(strings.TrimSpace(in.DiscountType))
	switch dType {
	case DiscountPercentage, DiscountFixedAmount, DiscountFreeShipping:
	default:
		return Discount{}, fmt.Errorf("%w: discount_type must be percentage, fixed_amount, or free_shipping", ErrInvalidInput)
	}

	var codePtr *string
	if in.IsAutomatic {
		if in.Code != nil && strings.TrimSpace(*in.Code) != "" {
			return Discount{}, fmt.Errorf("%w: automatic discounts must not have a code", ErrInvalidInput)
		}
		if dType == DiscountFreeShipping {
			return Discount{}, fmt.Errorf("%w: free_shipping requires a discount code", ErrInvalidInput)
		}
	} else {
		if in.Code == nil || strings.TrimSpace(*in.Code) == "" {
			return Discount{}, fmt.Errorf("%w: code is required for coupon discounts", ErrInvalidInput)
		}
		c, err := NormalizeDiscountCode(*in.Code)
		if err != nil {
			return Discount{}, err
		}
		codePtr = &c
	}

	var valStr string
	switch dType {
	case DiscountPercentage:
		sVal, ppm, err := ParseRatePercent(in.Value, "value")
		if err != nil || ppm <= 0 {
			return Discount{}, fmt.Errorf("%w: percentage discount value must be > 0 and <= 100", ErrInvalidInput)
		}
		_ = sVal
		// Store numeric(12,2) cleanly.
		formatted, _, err := catalog.ParseDecimalPrice(in.Value, "value")
		if err != nil {
			return Discount{}, err
		}
		valStr = formatted
	case DiscountFixedAmount:
		formatted, minor, err := catalog.ParseDecimalPrice(in.Value, "value")
		if err != nil || minor <= 0 {
			return Discount{}, fmt.Errorf("%w: fixed_amount discount value must be > 0", ErrInvalidInput)
		}
		valStr = formatted
	case DiscountFreeShipping:
		valStr = "0.00"
	}

	var minPtr *string
	if in.MinOrderAmount != nil && strings.TrimSpace(*in.MinOrderAmount) != "" {
		sMin, _, err := catalog.ParseDecimalPrice(*in.MinOrderAmount, "min_order_amount")
		if err != nil {
			return Discount{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		minPtr = &sMin
	}
	var maxPtr *string
	if in.MaxDiscountAmount != nil && strings.TrimSpace(*in.MaxDiscountAmount) != "" {
		sMax, minor, err := catalog.ParseDecimalPrice(*in.MaxDiscountAmount, "max_discount_amount")
		if err != nil || minor <= 0 {
			return Discount{}, fmt.Errorf("%w: max_discount_amount must be positive", ErrInvalidInput)
		}
		maxPtr = &sMax
	}
	if in.UsageLimit != nil && *in.UsageLimit <= 0 {
		return Discount{}, fmt.Errorf("%w: usage_limit must be positive", ErrInvalidInput)
	}
	if in.PerCustomerLimit != nil && *in.PerCustomerLimit <= 0 {
		return Discount{}, fmt.Errorf("%w: per_customer_limit must be positive", ErrInvalidInput)
	}
	if in.StartsAt != nil && in.ExpiresAt != nil && !in.ExpiresAt.After(*in.StartsAt) {
		return Discount{}, fmt.Errorf("%w: expires_at must be after starts_at", ErrInvalidInput)
	}

	ep, err := normalizeUUIDSlice(in.EligibleProductIDs, "eligible_product_ids")
	if err != nil {
		return Discount{}, err
	}
	ec, err := normalizeUUIDSlice(in.EligibleCategoryIDs, "eligible_category_ids")
	if err != nil {
		return Discount{}, err
	}
	xp, err := normalizeUUIDSlice(in.ExcludedProductIDs, "excluded_product_ids")
	if err != nil {
		return Discount{}, err
	}

	return s.repo.CreateDiscount(ctx, sc, CreateDiscountInput{
		Code:                codePtr,
		IsAutomatic:         in.IsAutomatic,
		Description:         strings.TrimSpace(in.Description),
		DiscountType:        dType,
		Value:               valStr,
		MinOrderAmount:      minPtr,
		MaxDiscountAmount:   maxPtr,
		UsageLimit:          in.UsageLimit,
		PerCustomerLimit:    in.PerCustomerLimit,
		Stackable:           in.Stackable,
		StartsAt:            in.StartsAt,
		ExpiresAt:           in.ExpiresAt,
		IsActive:            in.IsActive,
		EligibleProductIDs:  ep,
		EligibleCategoryIDs: ec,
		ExcludedProductIDs:  xp,
	})
}

func (s *Service) UpdateDiscount(ctx context.Context, sc middleware.StoreContext, discountID string, in UpdateDiscountInput) (Discount, error) {
	normID, ok := stores.NormalizeUUID(discountID)
	if !ok {
		return Discount{}, fmt.Errorf("%w: valid discount id is required", ErrInvalidInput)
	}
	if in.Value != nil {
		sVal, _, err := catalog.ParseDecimalPrice(*in.Value, "value")
		if err != nil {
			return Discount{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		in.Value = &sVal
	}
	if in.MinOrderAmount != nil {
		sMin, _, err := catalog.ParseDecimalPrice(*in.MinOrderAmount, "min_order_amount")
		if err != nil {
			return Discount{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		in.MinOrderAmount = &sMin
	}
	if in.MaxDiscountAmount != nil {
		sMax, minor, err := catalog.ParseDecimalPrice(*in.MaxDiscountAmount, "max_discount_amount")
		if err != nil || minor <= 0 {
			return Discount{}, fmt.Errorf("%w: max_discount_amount must be positive", ErrInvalidInput)
		}
		in.MaxDiscountAmount = &sMax
	}
	if in.ReplaceEligProducts {
		ep, err := normalizeUUIDSlice(in.EligibleProductIDs, "eligible_product_ids")
		if err != nil {
			return Discount{}, err
		}
		in.EligibleProductIDs = ep
	}
	if in.ReplaceEligCats {
		ec, err := normalizeUUIDSlice(in.EligibleCategoryIDs, "eligible_category_ids")
		if err != nil {
			return Discount{}, err
		}
		in.EligibleCategoryIDs = ec
	}
	if in.ReplaceExclProducts {
		xp, err := normalizeUUIDSlice(in.ExcludedProductIDs, "excluded_product_ids")
		if err != nil {
			return Discount{}, err
		}
		in.ExcludedProductIDs = xp
	}
	return s.repo.UpdateDiscount(ctx, sc, normID, in)
}

func (s *Service) DeleteDiscount(ctx context.Context, sc middleware.StoreContext, discountID string) error {
	normID, ok := stores.NormalizeUUID(discountID)
	if !ok {
		return fmt.Errorf("%w: valid discount id is required", ErrInvalidInput)
	}
	return s.repo.DeleteDiscount(ctx, sc, normID)
}

// ListPublicShippingMethods resolves enabled methods for a verified storefront and destination.
func (s *Service) ListPublicShippingMethods(ctx context.Context, host string, dest Destination) (*ShippingZone, []PublicShippingMethod, error) {
	res, err := s.resolveStore(ctx, host)
	if err != nil {
		return nil, nil, err
	}
	normDest, err := NormalizeDestination(dest)
	if err != nil {
		return nil, nil, err
	}
	return s.repo.ListPublicShippingMethods(
		ctx,
		database.TenantContext{TenantID: res.TenantID, StoreID: res.StoreID},
		normDest,
		0,
		nil,
	)
}

// ListShippingMethodsInTx exposes destination zone & rate listing inside an active RLS transaction.
func (s *Service) ListShippingMethodsInTx(
	ctx context.Context,
	tx pgx.Tx,
	storeID string,
	dest Destination,
	merchSubtotalMinor int64,
	weightLines []LineItemInput,
) (*ShippingZone, []PublicShippingMethod, error) {
	normDest, err := NormalizeDestination(dest)
	if err != nil {
		return nil, nil, err
	}
	return s.repo.ListShippingMethodsInTx(ctx, tx, storeID, normDest, merchSubtotalMinor, weightLines)
}

// HasEnabledShippingZonesInTx reports whether the active store has configured shipping zones.
func (s *Service) HasEnabledShippingZonesInTx(ctx context.Context, tx pgx.Tx) (bool, error) {
	return s.repo.HasEnabledShippingZonesInTx(ctx, tx)
}

// EvaluateInTx exposes the centralized pricing service inside an existing cart/order transaction.
func (s *Service) EvaluateInTx(ctx context.Context, tx pgx.Tx, req EvaluateRequest, lockDiscounts bool) (PriceBreakdown, error) {
	return s.repo.EvaluateInTx(ctx, tx, req, lockDiscounts)
}

// RecordOrderDiscountRedemptionsInTx consumes discount usage counters atomically with order creation.
func (s *Service) RecordOrderDiscountRedemptionsInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, customerEmail string, applied []AppliedDiscountSnapshot) error {
	return s.repo.RecordOrderDiscountRedemptionsInTx(ctx, tx, tenantID, storeID, orderID, customerEmail, applied)
}

// ReleaseOrderDiscountRedemptionsInTx releases discount usage counters once upon order cancellation.
func (s *Service) ReleaseOrderDiscountRedemptionsInTx(ctx context.Context, tx pgx.Tx, orderID string) error {
	return s.repo.ReleaseOrderDiscountRedemptionsInTx(ctx, tx, orderID)
}

func (s *Service) resolveStore(ctx context.Context, host string) (stores.PublicStoreResolution, error) {
	res, err := s.resolver.ResolvePublicStore(ctx, host)
	if err != nil {
		if errors.Is(err, stores.ErrInvalidInput) {
			return stores.PublicStoreResolution{}, ErrInvalidInput
		}
		if errors.Is(err, stores.ErrNotFound) {
			return stores.PublicStoreResolution{}, ErrNotFound
		}
		return stores.PublicStoreResolution{}, err
	}
	return res, nil
}
