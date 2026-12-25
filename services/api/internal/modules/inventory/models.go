// Package inventory implements multi-tenant store-scoped inventory items,
// concurrency-safe stock adjustments, and immutable inventory movement history.
package inventory

import (
	"errors"
	"time"
)

var (
	// ErrInvalidInput indicates malformed or out-of-policy inventory request data.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the product, variant, or inventory item does not exist in scope.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates an inventory invariant conflict such as negative stock violation.
	ErrConflict = errors.New("conflict")
)

// InventoryItem represents current stock levels and tracking settings for a product or variant.
type InventoryItem struct {
	ID                string    `json:"id"`
	TenantID          string    `json:"tenant_id"`
	StoreID           string    `json:"store_id"`
	ProductID         string    `json:"product_id"`
	VariantID         *string   `json:"variant_id,omitempty"`
	VariantSKU        *string   `json:"variant_sku,omitempty"`
	StockQuantity     int       `json:"stock_quantity"`
	ReservedQuantity  int       `json:"reserved_quantity"`
	AvailableQuantity int       `json:"available_quantity"`
	TrackInventory    bool      `json:"track_inventory"`
	AllowNegative     bool      `json:"allow_negative"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// InventoryMovement represents one immutable audit entry for a stock level change.
type InventoryMovement struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	StoreID         string    `json:"store_id"`
	InventoryItemID string    `json:"inventory_item_id"`
	ProductID       string    `json:"product_id"`
	VariantID       *string   `json:"variant_id,omitempty"`
	Delta           int       `json:"delta"`
	QuantityBefore  int       `json:"quantity_before"`
	QuantityAfter   int       `json:"quantity_after"`
	ReservedBefore  *int      `json:"reserved_before,omitempty"`
	ReservedAfter   *int      `json:"reserved_after,omitempty"`
	MovementType    string    `json:"movement_type"`
	OrderID         *string   `json:"order_id,omitempty"`
	Reason          string    `json:"reason"`
	PerformedBy     string    `json:"performed_by,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// AdjustInventoryInput specifies a stock delta and audit reason.
type AdjustInventoryInput struct {
	VariantID *string
	Delta     int
	Reason    string
}

// UpdateConfigInput updates inventory tracking rules for a product or variant item.
type UpdateConfigInput struct {
	VariantID      *string
	TrackInventory *bool
	AllowNegative  *bool
}

// AdjustmentResult returns both the updated inventory item and the recorded immutable movement.
type AdjustmentResult struct {
	Item     InventoryItem     `json:"item"`
	Movement InventoryMovement `json:"movement"`
}

// PageMeta describes paginated movement history metadata.
type PageMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}
