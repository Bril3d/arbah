// Package pricing implements multi-tenant store-scoped shipping zones & methods,
// tax rules, discount codes & automatic discounts, and the centralized server-side
// decimal pricing calculation engine shared by carts and orders.
package pricing

import (
	"context"
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

var (
	// ErrInvalidInput indicates invalid configuration, code format, rate, or destination input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the requested zone, method, tax rule, discount, or storefront was not found.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates duplicate discount code, overlapping shipping zone, or conflicting constraints.
	ErrConflict = errors.New("conflict")
	// ErrForbidden indicates unauthorized store/tenant access.
	ErrForbidden = errors.New("forbidden")
	// ErrShippingUnavailable indicates no enabled shipping zone/method applies to the destination or order.
	ErrShippingUnavailable = errors.New("shipping method unavailable for destination or order")
	// ErrMissingProductWeight indicates a weight-based method rejected items missing product weight.
	ErrMissingProductWeight = errors.New("product weight is required for selected shipping method")
	// ErrDiscountInvalid indicates a discount code is unknown, inactive, expired, or ineligible.
	ErrDiscountInvalid = errors.New("discount is not applicable")
	// ErrDiscountUsageExceeded indicates a discount's global or per-customer usage limit was reached.
	ErrDiscountUsageExceeded = errors.New("discount usage limit exceeded")
)

const (
	MethodFlatRate     = "flat_rate"
	MethodFree         = "free"
	MethodWeightBased  = "weight_based"
	MethodMinOrderFree = "min_order_free"

	WeightPolicyZero    = "zero"
	WeightPolicyDefault = "default"
	WeightPolicyReject  = "reject"

	DiscountPercentage   = "percentage"
	DiscountFixedAmount  = "fixed_amount"
	DiscountFreeShipping = "free_shipping"

	TaxAppliesAll        = "all"
	TaxAppliesProducts   = "products"
	TaxAppliesCategories = "categories"
)

// StoreResolver resolves a verified storefront host to store & tenant context.
type StoreResolver interface {
	ResolvePublicStore(ctx context.Context, host string) (stores.PublicStoreResolution, error)
}

// StorePricingSettings controls store-wide tax inclusivity and missing product weight handling.
type StorePricingSettings struct {
	StoreID             string    `json:"store_id"`
	TaxInclusive        bool      `json:"tax_inclusive"`
	MissingWeightPolicy string    `json:"missing_weight_policy"`
	DefaultWeightGrams  int       `json:"default_weight_grams"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// ShippingZone represents a geographic shipping destination zone for a store.
type ShippingZone struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id"`
	StoreID        string    `json:"store_id"`
	Name           string    `json:"name"`
	Countries      []string  `json:"countries"`
	Regions        []string  `json:"regions"`
	PostalPatterns []string  `json:"postal_patterns"`
	Priority       int       `json:"priority"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// WeightTier defines an optional weight ceiling and price for weight-based shipping.
type WeightTier struct {
	MaxWeightGrams int    `json:"max_weight_grams"`
	Price          string `json:"price"`
}

// ShippingConditions defines typed conditions parsed from shipping_methods.conditions JSONB.
type ShippingConditions struct {
	MinOrderAmount string       `json:"min_order_amount,omitempty"`
	MaxOrderAmount string       `json:"max_order_amount,omitempty"`
	MinWeightGrams *int         `json:"min_weight_grams,omitempty"`
	MaxWeightGrams *int         `json:"max_weight_grams,omitempty"`
	BaseWeightGram *int         `json:"base_weight_grams,omitempty"`
	PerKgPrice     string       `json:"per_kg_price,omitempty"`
	Tiers          []WeightTier `json:"tiers,omitempty"`
	RequireMinimum bool         `json:"require_minimum,omitempty"`
}

// ShippingMethod represents a store shipping rate option within a ShippingZone.
type ShippingMethod struct {
	ID           string             `json:"id"`
	TenantID     string             `json:"tenant_id"`
	StoreID      string             `json:"store_id"`
	ZoneID       string             `json:"zone_id"`
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	MethodType   string             `json:"method_type"`
	Price        string             `json:"price"`
	CurrencyCode string             `json:"currency_code"`
	Conditions   ShippingConditions `json:"conditions"`
	SortOrder    int                `json:"sort_order"`
	Enabled      bool               `json:"enabled"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

// PublicShippingMethod exposes safe storefront shipping option details without tenant IDs.
type PublicShippingMethod struct {
	ID            string             `json:"id"`
	ZoneID        string             `json:"zone_id"`
	ZoneName      string             `json:"zone_name"`
	Name          string             `json:"name"`
	Description   string             `json:"description"`
	MethodType    string             `json:"method_type"`
	BasePrice     string             `json:"base_price"`
	EstimatedCost string             `json:"estimated_cost,omitempty"`
	CurrencyCode  string             `json:"currency_code"`
	Conditions    ShippingConditions `json:"conditions"`
}

// TaxRule defines a store-configured tax rate scoped by country, region, postal, and product/category.
type TaxRule struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	StoreID         string    `json:"store_id"`
	Name            string    `json:"name"`
	RatePercent     string    `json:"rate_percent"`
	CountryCode     string    `json:"country_code"`
	RegionCode      string    `json:"region_code,omitempty"`
	PostalPattern   string    `json:"postal_pattern,omitempty"`
	AppliesTo       string    `json:"applies_to"`
	ProductIDs      []string  `json:"product_ids,omitempty"`
	CategoryIDs     []string  `json:"category_ids,omitempty"`
	ApplyToShipping bool      `json:"apply_to_shipping"`
	Priority        int       `json:"priority"`
	Enabled         bool      `json:"enabled"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Discount represents a store-scoped coupon code or automatic discount rule.
type Discount struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenant_id"`
	StoreID             string     `json:"store_id"`
	Code                *string    `json:"code,omitempty"`
	IsAutomatic         bool       `json:"is_automatic"`
	Description         string     `json:"description"`
	DiscountType        string     `json:"discount_type"`
	Value               string     `json:"value"`
	CurrencyCode        *string    `json:"currency_code,omitempty"`
	MinOrderAmount      *string    `json:"min_order_amount,omitempty"`
	MaxDiscountAmount   *string    `json:"max_discount_amount,omitempty"`
	UsageLimit          *int       `json:"usage_limit,omitempty"`
	PerCustomerLimit    *int       `json:"per_customer_limit,omitempty"`
	UsageCount          int        `json:"usage_count"`
	Stackable           bool       `json:"stackable"`
	StartsAt            *time.Time `json:"starts_at,omitempty"`
	ExpiresAt           *time.Time `json:"expires_at,omitempty"`
	IsActive            bool       `json:"is_active"`
	EligibleProductIDs  []string   `json:"eligible_product_ids,omitempty"`
	EligibleCategoryIDs []string   `json:"eligible_category_ids,omitempty"`
	ExcludedProductIDs  []string   `json:"excluded_product_ids,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// Destination specifies shipping/tax destination components for rate evaluation.
type Destination struct {
	CountryCode string `json:"country_code"`
	RegionCode  string `json:"region_code,omitempty"`
	PostalCode  string `json:"postal_code,omitempty"`
}

// LineItemInput passes authoritative product/variant pricing and weight into the pricing engine.
type LineItemInput struct {
	ItemID      string
	ProductID   string
	VariantID   *string
	CategoryIDs []string
	UnitPrice   string
	Quantity    int
	WeightGrams *int
}

// EvaluateRequest triggers a deterministic server-side calculation across discounts, shipping, and tax.
type EvaluateRequest struct {
	StoreID          string
	CurrencyCode     string
	Lines            []LineItemInput
	Destination      *Destination
	ShippingMethodID *string
	DiscountCode     *string
	CustomerEmail    string
	RequireShipping  bool
	Now              time.Time
}

// LineBreakdown captures per-line discount, taxable base, tax rate, and calculated tax minor values.
type LineBreakdown struct {
	ItemID         string `json:"item_id"`
	ProductID      string `json:"product_id"`
	DiscountAmount string `json:"discount_amount"`
	TaxableAmount  string `json:"taxable_amount"`
	TaxRatePercent string `json:"tax_rate_percent"`
	TaxAmount      string `json:"tax_amount"`
}

// AppliedDiscountSnapshot records one applied discount for breakdown display and order snapshots.
type AppliedDiscountSnapshot struct {
	DiscountID   string  `json:"discount_id"`
	Code         *string `json:"code,omitempty"`
	IsAutomatic  bool    `json:"is_automatic"`
	DiscountType string  `json:"discount_type"`
	Target       string  `json:"target"` // merchandise or shipping
	Description  string  `json:"description,omitempty"`
	Amount       string  `json:"amount"`
}

// AppliedTaxSnapshot records one aggregated tax rate and amount applied for order snapshots.
type AppliedTaxSnapshot struct {
	TaxRuleID     string `json:"tax_rule_id"`
	Name          string `json:"name"`
	RatePercent   string `json:"rate_percent"`
	TaxableAmount string `json:"taxable_amount"`
	TaxAmount     string `json:"tax_amount"`
}

// PriceBreakdown contains full server-calculated totals shared identically by carts and orders.
type PriceBreakdown struct {
	CurrencyCode        string                    `json:"currency_code"`
	TaxInclusive        bool                      `json:"tax_inclusive"`
	ProductSubtotal     string                    `json:"product_subtotal"`
	MerchandiseDiscount string                    `json:"merchandise_discount"`
	ShippingMethodID    *string                   `json:"shipping_method_id,omitempty"`
	ShippingMethodName  string                    `json:"shipping_method_name,omitempty"`
	ShippingSubtotal    string                    `json:"shipping_subtotal"`
	ShippingDiscount    string                    `json:"shipping_discount"`
	ShippingTotal       string                    `json:"shipping_total"`
	DiscountTotal       string                    `json:"discount_total"`
	TaxableAmount       string                    `json:"taxable_amount"`
	TaxTotal            string                    `json:"tax_total"`
	GrandTotal          string                    `json:"grand_total"`
	Lines               []LineBreakdown           `json:"lines,omitempty"`
	AppliedDiscounts    []AppliedDiscountSnapshot `json:"applied_discounts,omitempty"`
	AppliedTaxes        []AppliedTaxSnapshot      `json:"applied_taxes,omitempty"`
}

// Inputs for store management APIs.
type CreateShippingZoneInput struct {
	Name           string
	Countries      []string
	Regions        []string
	PostalPatterns []string
	Priority       int
	Enabled        *bool
}

type UpdateShippingZoneInput struct {
	Name           *string
	Countries      []string
	Regions        []string
	PostalPatterns []string
	Priority       *int
	Enabled        *bool
}

type CreateShippingMethodInput struct {
	ZoneID      string
	Name        string
	Description string
	MethodType  string
	Price       string
	Conditions  ShippingConditions
	SortOrder   int
	Enabled     *bool
}

type UpdateShippingMethodInput struct {
	Name        *string
	Description *string
	Price       *string
	Conditions  *ShippingConditions
	SortOrder   *int
	Enabled     *bool
}

type UpdatePricingSettingsInput struct {
	TaxInclusive        *bool
	MissingWeightPolicy *string
	DefaultWeightGrams  *int
}

type CreateTaxRuleInput struct {
	Name            string
	RatePercent     string
	CountryCode     string
	RegionCode      string
	PostalPattern   string
	AppliesTo       string
	ProductIDs      []string
	CategoryIDs     []string
	ApplyToShipping bool
	Priority        int
	Enabled         *bool
}

type UpdateTaxRuleInput struct {
	Name            *string
	RatePercent     *string
	CountryCode     *string
	RegionCode      *string
	PostalPattern   *string
	AppliesTo       *string
	ProductIDs      []string
	CategoryIDs     []string
	ApplyToShipping *bool
	Priority        *int
	Enabled         *bool
}

type CreateDiscountInput struct {
	Code                *string
	IsAutomatic         bool
	Description         string
	DiscountType        string
	Value               string
	MinOrderAmount      *string
	MaxDiscountAmount   *string
	UsageLimit          *int
	PerCustomerLimit    *int
	Stackable           bool
	StartsAt            *time.Time
	ExpiresAt           *time.Time
	IsActive            *bool
	EligibleProductIDs  []string
	EligibleCategoryIDs []string
	ExcludedProductIDs  []string
}

type UpdateDiscountInput struct {
	Description         *string
	Value               *string
	MinOrderAmount      *string
	ClearMinOrder       bool
	MaxDiscountAmount   *string
	ClearMaxDiscount    bool
	UsageLimit          *int
	ClearUsageLimit     bool
	PerCustomerLimit    *int
	ClearPerCustomer    bool
	Stackable           *bool
	StartsAt            *time.Time
	ClearStartsAt       bool
	ExpiresAt           *time.Time
	ClearExpiresAt      bool
	IsActive            *bool
	EligibleProductIDs  []string
	ReplaceEligProducts bool
	EligibleCategoryIDs []string
	ReplaceEligCats     bool
	ExcludedProductIDs  []string
	ReplaceExclProducts bool
}
