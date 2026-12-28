// Package catalog implements multi-tenant store-scoped categories, simple and variable
// products, product variants, pricing validation, and public storefront catalog resolution.
package catalog

import (
	"context"
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

var (
	// ErrInvalidInput indicates malformed or out-of-policy catalog input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the requested category, product, variant, or storefront was not found in scope.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates a uniqueness or invariant violation (e.g. duplicate slug/SKU, cycle, variant on simple product).
	ErrConflict = errors.New("conflict")
	// ErrForbidden indicates unauthorized cross-store/cross-tenant or insufficient-role access.
	ErrForbidden = errors.New("forbidden")
)

// ProductStatus represents the visibility lifecycle of a product.
type ProductStatus string

const (
	ProductStatusDraft    ProductStatus = "draft"
	ProductStatusActive   ProductStatus = "active"
	ProductStatusArchived ProductStatus = "archived"
)

// ProductType distinguishes single-SKU products from variant-backed products.
type ProductType string

const (
	ProductTypeSimple   ProductType = "simple"
	ProductTypeVariable ProductType = "variable"
)

// VariantStatus represents the lifecycle state of a product variant.
type VariantStatus string

const (
	VariantStatusActive   VariantStatus = "active"
	VariantStatusArchived VariantStatus = "archived"
)

// StoreResolver resolves an incoming verified storefront host to its store & tenant context.
type StoreResolver interface {
	ResolvePublicStore(ctx context.Context, host string) (stores.PublicStoreResolution, error)
}

// Category represents a hierarchical store-scoped product category.
type Category struct {
	ID           string                         `json:"id"`
	TenantID     string                         `json:"tenant_id"`
	StoreID      string                         `json:"store_id"`
	ParentID     *string                        `json:"parent_id,omitempty"`
	Name         string                         `json:"name"`
	Slug         string                         `json:"slug"`
	Description  string                         `json:"description"`
	ImageURL     *string                        `json:"image_url,omitempty"`
	SortOrder    int                            `json:"sort_order"`
	IsActive     bool                           `json:"is_active"`
	Translations map[string]CategoryTranslation `json:"translations,omitempty"`
	CreatedAt    time.Time                      `json:"created_at"`
	UpdatedAt    time.Time                      `json:"updated_at"`
}

// ProductVariant represents one option combination SKU and price on a variable product.
type ProductVariant struct {
	ID             string            `json:"id"`
	TenantID       string            `json:"tenant_id"`
	StoreID        string            `json:"store_id"`
	ProductID      string            `json:"product_id"`
	SKU            string            `json:"sku"`
	Price          string            `json:"price"`
	CompareAtPrice *string           `json:"compare_at_price,omitempty"`
	CurrencyCode   string            `json:"currency_code"`
	WeightGrams    *int              `json:"weight_grams,omitempty"`
	Status         VariantStatus     `json:"status"`
	Options        map[string]string `json:"options"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// ProductMediaVariant represents a responsive WebP variant attached to a product image.
type ProductMediaVariant struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	MimeType      string `json:"mime_type"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	FileSizeBytes int64  `json:"file_size_bytes,omitempty"`
}

// ProductMedia represents a verified store media asset attached to a product.
type ProductMedia struct {
	ID            string                `json:"id"`
	MediaID       string                `json:"media_id"`
	ProductID     string                `json:"product_id"`
	URL           string                `json:"url"`
	AltText       string                `json:"alt_text"`
	MimeType      string                `json:"mime_type"`
	Width         *int                  `json:"width,omitempty"`
	Height        *int                  `json:"height,omitempty"`
	FileSizeBytes int64                 `json:"file_size_bytes"`
	Position      int                   `json:"position"`
	IsPrimary     bool                  `json:"is_primary"`
	Variants      []ProductMediaVariant `json:"variants,omitempty"`
	CreatedAt     time.Time             `json:"created_at"`
}

// AttachProductMediaInput links an existing ready store media record to a product.
type AttachProductMediaInput struct {
	MediaID   string
	Position  *int
	IsPrimary *bool
}

// UpdateProductMediaInput updates ordering or primary flag on a product-media link.
type UpdateProductMediaInput struct {
	Position  *int
	IsPrimary *bool
}

// Product represents an administrative store-scoped simple or variable product.
type Product struct {
	ID               string                        `json:"id"`
	TenantID         string                        `json:"tenant_id"`
	StoreID          string                        `json:"store_id"`
	Name             string                        `json:"name"`
	Slug             string                        `json:"slug"`
	Description      string                        `json:"description"`
	ShortDescription string                        `json:"short_description"`
	Status           ProductStatus                 `json:"status"`
	ProductType      ProductType                   `json:"product_type"`
	Brand            *string                       `json:"brand,omitempty"`
	SKU              *string                       `json:"sku,omitempty"`
	Price            *string                       `json:"price,omitempty"`
	CompareAtPrice   *string                       `json:"compare_at_price,omitempty"`
	CurrencyCode     string                        `json:"currency_code"`
	WeightGrams      *int                          `json:"weight_grams,omitempty"`
	SEOTitle         string                        `json:"seo_title"`
	SEODescription   string                        `json:"seo_description"`
	Translations     map[string]ProductTranslation `json:"translations,omitempty"`
	Categories       []Category                    `json:"categories,omitempty"`
	Variants         []ProductVariant              `json:"variants,omitempty"`
	Images           []ProductMedia                `json:"images,omitempty"`
	CreatedAt        time.Time                     `json:"created_at"`
	UpdatedAt        time.Time                     `json:"updated_at"`
}

// PublicCategory omits internal tenant IDs and timestamps for storefront visitors.
type PublicCategory struct {
	ID           string                         `json:"id"`
	ParentID     *string                        `json:"parent_id,omitempty"`
	Name         string                         `json:"name"`
	Slug         string                         `json:"slug"`
	Description  string                         `json:"description"`
	ImageURL     *string                        `json:"image_url,omitempty"`
	SortOrder    int                            `json:"sort_order"`
	Translations map[string]CategoryTranslation `json:"translations,omitempty"`
}

// PublicVariant exposes safe active variant pricing and stock availability publicly.
type PublicVariant struct {
	ID                string            `json:"id"`
	SKU               string            `json:"sku"`
	Price             string            `json:"price"`
	CompareAtPrice    *string           `json:"compare_at_price,omitempty"`
	CurrencyCode      string            `json:"currency_code"`
	WeightGrams       *int              `json:"weight_grams,omitempty"`
	Options           map[string]string `json:"options"`
	InStock           bool              `json:"in_stock"`
	AvailableQuantity *int              `json:"available_quantity,omitempty"`
}

// PublicProduct exposes safe active product details publicly without tenant_id or internal logs.
type PublicProduct struct {
	ID                string                        `json:"id"`
	StoreID           string                        `json:"store_id"`
	Name              string                        `json:"name"`
	Slug              string                        `json:"slug"`
	Description       string                        `json:"description"`
	ShortDescription  string                        `json:"short_description"`
	ProductType       ProductType                   `json:"product_type"`
	Brand             *string                       `json:"brand,omitempty"`
	SKU               *string                       `json:"sku,omitempty"`
	Price             *string                       `json:"price,omitempty"`
	CompareAtPrice    *string                       `json:"compare_at_price,omitempty"`
	MinPrice          *string                       `json:"min_price,omitempty"`
	MaxPrice          *string                       `json:"max_price,omitempty"`
	CurrencyCode      string                        `json:"currency_code"`
	WeightGrams       *int                          `json:"weight_grams,omitempty"`
	SEOTitle          string                        `json:"seo_title"`
	SEODescription    string                        `json:"seo_description"`
	Translations      map[string]ProductTranslation `json:"translations,omitempty"`
	Categories        []PublicCategory              `json:"categories,omitempty"`
	Variants          []PublicVariant               `json:"variants,omitempty"`
	ImageURL          *string                       `json:"image_url,omitempty"`
	ImageAlt          *string                       `json:"image_alt,omitempty"`
	ImageWidth        *int                          `json:"image_width,omitempty"`
	ImageHeight       *int                          `json:"image_height,omitempty"`
	ImageVariants     []ProductMediaVariant         `json:"image_variants,omitempty"`
	Images            []ProductMedia                `json:"images,omitempty"`
	InStock           bool                          `json:"in_stock"`
	AvailableQuantity *int                          `json:"available_quantity,omitempty"`
}

// PageMeta describes paginated listing metadata.
type PageMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// ProductFilter holds validated search, filter, sort, and pagination parameters.
type ProductFilter struct {
	Page         int
	Limit        int
	Search       string
	CategorySlug string
	Status       string
	Sort         string
	MinPrice     *string
	MaxPrice     *string
}

// CreateCategoryInput defines fields to create a store category.
type CreateCategoryInput struct {
	ParentID    *string
	Name        string
	Slug        string
	Description string
	ImageURL    *string
	SortOrder   int
	IsActive    *bool
}

// UpdateCategoryInput defines partial updates to a store category.
type UpdateCategoryInput struct {
	ParentID    *string
	ClearParent bool
	Name        *string
	Slug        *string
	Description *string
	ImageURL    *string
	ClearImage  bool
	SortOrder   *int
	IsActive    *bool
}

// CreateProductInput defines fields to create a simple or variable product atomically.
type CreateProductInput struct {
	Name             string
	Slug             string
	Description      string
	ShortDescription string
	Status           string
	ProductType      string
	Brand            *string
	SKU              *string
	Price            *string
	CompareAtPrice   *string
	WeightGrams      *int
	SEOTitle         string
	SEODescription   string
	CategoryIDs      []string
	InitialStock     int
	TrackInventory   *bool
	AllowNegative    *bool
}

// UpdateProductInput defines permitted partial product updates (product_type is immutable).
type UpdateProductInput struct {
	Name                *string
	Slug                *string
	Description         *string
	ShortDescription    *string
	Status              *string
	Brand               *string
	ClearBrand          bool
	SKU                 *string
	Price               *string
	CompareAtPrice      *string
	ClearCompareAtPrice bool
	WeightGrams         *int
	ClearWeight         bool
	SEOTitle            *string
	SEODescription      *string
	CategoryIDs         []string
	ReplaceCategories   bool
}

// CreateVariantInput defines fields to add a variant and its initial inventory item to a variable product.
type CreateVariantInput struct {
	SKU            string
	Price          string
	CompareAtPrice *string
	WeightGrams    *int
	Status         string
	Options        map[string]string
	InitialStock   int
	TrackInventory *bool
	AllowNegative  *bool
}

// UpdateVariantInput defines partial updates to an existing variant.
type UpdateVariantInput struct {
	SKU                 *string
	Price               *string
	CompareAtPrice      *string
	ClearCompareAtPrice bool
	WeightGrams         *int
	ClearWeight         bool
	Status              *string
	Options             map[string]string
}
