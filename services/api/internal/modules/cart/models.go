// Package cart implements multi-tenant store-scoped guest shopping carts, server-side
// pricing recalculation, inventory availability checks, and RLS-enforced persistence.
package cart

import (
	"context"
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/jackc/pgx/v5"
)

var (
	// ErrInvalidInput indicates malformed cart input, mismatched product/variant types, or out-of-bounds quantity.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the target product, variant, cart item, or verified storefront does not exist in scope.
	ErrNotFound = errors.New("not found")
	// ErrCartTokenInvalid indicates a presented cart cookie token is malformed or does not exist for this store.
	ErrCartTokenInvalid = errors.New("invalid cart token")
	// ErrCartExpired indicates the cart's expiration timestamp has passed and it cannot be read or modified.
	ErrCartExpired = errors.New("cart expired")
	// ErrInsufficientStock indicates requested item quantity exceeds currently available inventory.
	ErrInsufficientStock = errors.New("insufficient stock")
	// ErrConflict indicates a concurrency or uniqueness state conflict.
	ErrConflict = errors.New("conflict")
	// ErrShippingUnavailable indicates no enabled shipping zone/method applies to the destination or cart.
	ErrShippingUnavailable = errors.New("shipping method unavailable for destination or cart")
	// ErrMissingProductWeight indicates weight-based shipping rejected items missing product weight.
	ErrMissingProductWeight = errors.New("product weight is required for selected shipping method")
	// ErrDiscountInvalid indicates a supplied discount code is unknown, inactive, expired, or ineligible.
	ErrDiscountInvalid = errors.New("discount is not applicable")
	// ErrDiscountUsageExceeded indicates a discount's usage limit has been reached.
	ErrDiscountUsageExceeded = errors.New("discount usage limit exceeded")
)

// CartStatus represents the lifecycle state of a shopping cart.
type CartStatus string

const (
	CartStatusActive    CartStatus = "active"
	CartStatusExpired   CartStatus = "expired"
	CartStatusConverted CartStatus = "converted"
)

// StoreResolver resolves an incoming verified storefront host to its store & tenant context.
type StoreResolver interface {
	ResolvePublicStore(ctx context.Context, host string) (stores.PublicStoreResolution, error)
}

// PricingEvaluator calculates server-side discounts, shipping estimates, and taxes inside a cart transaction.
type PricingEvaluator interface {
	EvaluateInTx(ctx context.Context, tx pgx.Tx, req pricing.EvaluateRequest, lockDiscounts bool) (pricing.PriceBreakdown, error)
	ListShippingMethodsInTx(ctx context.Context, tx pgx.Tx, storeID string, dest pricing.Destination, merchSubtotalMinor int64, weightLines []pricing.LineItemInput) (*pricing.ShippingZone, []pricing.PublicShippingMethod, error)
}

// CartItem represents a server-priced line item in a guest shopping cart.
type CartItem struct {
	ID                string            `json:"id"`
	ProductID         string            `json:"product_id"`
	VariantID         *string           `json:"variant_id,omitempty"`
	Name              string            `json:"name"`
	ProductSlug       string            `json:"product_slug"`
	SKU               string            `json:"sku"`
	ImageURL          *string           `json:"image_url"`
	VariantOptions    map[string]string `json:"variant_options,omitempty"`
	UnitPrice         string            `json:"unit_price"`
	AddedUnitPrice    string            `json:"added_unit_price"`
	PriceChanged      bool              `json:"price_changed"`
	CurrencyCode      string            `json:"currency_code"`
	Quantity          int               `json:"quantity"`
	LineSubtotal      string            `json:"line_subtotal"`
	Available         bool              `json:"available"`
	UnavailableReason *string           `json:"unavailable_reason,omitempty"`
	InStock           bool              `json:"in_stock"`
	AvailableQuantity *int              `json:"available_quantity,omitempty"`
}

// Cart represents the public shopping cart view without tenant IDs or token secrets.
type Cart struct {
	ID                        string                  `json:"id"`
	StoreID                   string                  `json:"store_id"`
	Status                    CartStatus              `json:"status"`
	CurrencyCode              string                  `json:"currency_code"`
	ItemCount                 int                     `json:"item_count"`
	Subtotal                  string                  `json:"subtotal"`
	DiscountTotal             string                  `json:"discount_total"`
	ShippingTotal             string                  `json:"shipping_total"`
	TaxTotal                  string                  `json:"tax_total"`
	TaxInclusive              bool                    `json:"tax_inclusive"`
	GrandTotal                string                  `json:"grand_total"`
	AppliedDiscountCode       *string                 `json:"applied_discount_code,omitempty"`
	DiscountFeedback          string                  `json:"discount_feedback,omitempty"`
	EstimatedDestination      *pricing.Destination    `json:"estimated_destination,omitempty"`
	EstimatedShippingMethodID *string                 `json:"estimated_shipping_method_id,omitempty"`
	Pricing                   *pricing.PriceBreakdown `json:"pricing,omitempty"`
	Items                     []CartItem              `json:"items"`
	ExpiresAt                 time.Time               `json:"expires_at"`
	CreatedAt                 time.Time               `json:"created_at"`
	UpdatedAt                 time.Time               `json:"updated_at"`
}

// AddItemInput specifies a product (and optional variant) plus quantity to add to cart.
type AddItemInput struct {
	ProductID string
	VariantID *string
	Quantity  int
}

// UpdateItemInput specifies a replacement quantity for an existing cart item.
type UpdateItemInput struct {
	Quantity int
}

// ApplyDiscountInput specifies a discount code to validate against the current cart.
type ApplyDiscountInput struct {
	Code string
}

// EstimateShippingInput specifies shipping destination and optional method selection for cart estimates.
type EstimateShippingInput struct {
	CountryCode      string
	RegionCode       string
	PostalCode       string
	ShippingMethodID *string
}

// EstimateShippingResult pairs the updated Cart with applicable public shipping options for the destination.
type EstimateShippingResult struct {
	Cart            Cart
	Zone            *pricing.ShippingZone
	ShippingMethods []pricing.PublicShippingMethod
	RawToken        string
	SetToken        bool
	ClearToken      bool
}

// MutationResult wraps the updated public Cart together with cookie directives handled at HTTP boundaries.
type MutationResult struct {
	Cart       Cart
	RawToken   string
	SetToken   bool
	ClearToken bool
}

type cartRecord struct {
	ID                        string
	TenantID                  string
	StoreID                   string
	Status                    CartStatus
	CurrencyCode              string
	AppliedDiscountCode       *string
	EstimatedShippingMethodID *string
	EstimatedCountryCode      *string
	EstimatedRegionCode       string
	EstimatedPostalCode       string
	Breakdown                 *pricing.PriceBreakdown
	DiscountFeedback          string
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
	ExpiresAt                 time.Time
}

type cartLineRecord struct {
	ID                  string
	ProductID           string
	VariantID           *string
	Quantity            int
	AddedUnitPrice      string
	AddedCurrencyCode   string
	ProductName         string
	ProductSlug         string
	ProductStatus       string
	ProductType         string
	ProductSKU          *string
	ProductPrice        *string
	ProductCurrency     string
	ProductWeightGrams  *int
	VariantSKU          *string
	VariantPrice        *string
	VariantCurrency     *string
	VariantWeightGrams  *int
	VariantStatus       *string
	VariantOptions      map[string]string
	CategoryIDs         []string
	TrackInventory      bool
	AllowNegative       bool
	AvailableQuantity   int
	HasInventoryRecord  bool
	CurrentStoreCurCode string
}
