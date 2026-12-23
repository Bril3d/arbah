// Package cart implements multi-tenant store-scoped guest shopping carts, server-side
// pricing recalculation, inventory availability checks, and RLS-enforced persistence.
package cart

import (
	"context"
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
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
	ID           string     `json:"id"`
	StoreID      string     `json:"store_id"`
	Status       CartStatus `json:"status"`
	CurrencyCode string     `json:"currency_code"`
	ItemCount    int        `json:"item_count"`
	Subtotal     string     `json:"subtotal"`
	Items        []CartItem `json:"items"`
	ExpiresAt    time.Time  `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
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

// MutationResult wraps the updated public Cart together with cookie directives handled at HTTP boundaries.
type MutationResult struct {
	Cart       Cart
	RawToken   string
	SetToken   bool
	ClearToken bool
}

type cartRecord struct {
	ID           string
	TenantID     string
	StoreID      string
	Status       CartStatus
	CurrencyCode string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	ExpiresAt    time.Time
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
	VariantSKU          *string
	VariantPrice        *string
	VariantCurrency     *string
	VariantStatus       *string
	VariantOptions      map[string]string
	TrackInventory      bool
	AvailableQuantity   int
	HasInventoryRecord  bool
	CurrentStoreCurCode string
}
