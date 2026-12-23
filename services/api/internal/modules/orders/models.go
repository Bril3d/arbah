// Package orders implements multi-tenant store-scoped order creation, immutable order
// snapshots, transactional inventory reservations, lifecycle state transitions,
// merchant order management, and secure guest order access.
package orders

import (
	"context"
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

var (
	// ErrInvalidInput indicates malformed customer, address, status, or identifier input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the target order or verified storefront was not found in scope.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates a uniqueness or state conflict (e.g. cart already converted).
	ErrConflict = errors.New("conflict")
	// ErrForbidden indicates unauthorized access or insufficient role permission.
	ErrForbidden = errors.New("forbidden")
	// ErrCartRequired indicates a missing, invalid, inactive, or expired guest cart cookie.
	ErrCartRequired = errors.New("valid active cart is required")
	// ErrEmptyCart indicates order submission was attempted on an empty cart.
	ErrEmptyCart = errors.New("cart is empty")
	// ErrInsufficientStock indicates live available inventory is insufficient for one or more items.
	ErrInsufficientStock = errors.New("insufficient stock")
	// ErrInvalidTransition indicates a disallowed order or fulfillment status transition.
	ErrInvalidTransition = errors.New("invalid status transition")
	// ErrIdempotencyConflict indicates an Idempotency-Key was reused with a different payload.
	ErrIdempotencyConflict = errors.New("idempotency key conflict")
	// ErrShippingUnavailable indicates the shipping destination or method cannot fulfill the order.
	ErrShippingUnavailable = errors.New("shipping method unavailable for destination or order")
	// ErrMissingProductWeight indicates weight-based shipping rejected items missing product weight.
	ErrMissingProductWeight = errors.New("product weight is required for selected shipping method")
	// ErrDiscountInvalid indicates a supplied discount code is unknown, inactive, expired, or ineligible.
	ErrDiscountInvalid = errors.New("discount is not applicable")
	// ErrDiscountUsageExceeded indicates a discount's usage limit has been reached.
	ErrDiscountUsageExceeded = errors.New("discount usage limit exceeded")
)

// OrderStatus tracks the operational lifecycle state of an order.
type OrderStatus string

const (
	OrderStatusPending    OrderStatus = "pending"
	OrderStatusConfirmed  OrderStatus = "confirmed"
	OrderStatusProcessing OrderStatus = "processing"
	OrderStatusShipped    OrderStatus = "shipped"
	OrderStatusDelivered  OrderStatus = "delivered"
	OrderStatusCancelled  OrderStatus = "cancelled"
)

// PaymentStatus tracks payment state independently of operational order status.
type PaymentStatus string

const (
	PaymentStatusUnpaid            PaymentStatus = "unpaid"
	PaymentStatusPending           PaymentStatus = "pending"
	PaymentStatusPaid              PaymentStatus = "paid"
	PaymentStatusFailed            PaymentStatus = "failed"
	PaymentStatusRefunded          PaymentStatus = "refunded"
	PaymentStatusPartiallyRefunded PaymentStatus = "partially_refunded"
)

// FulfillmentStatus tracks physical fulfillment state independently of payment status.
type FulfillmentStatus string

const (
	FulfillmentStatusUnfulfilled        FulfillmentStatus = "unfulfilled"
	FulfillmentStatusPartiallyFulfilled FulfillmentStatus = "partially_fulfilled"
	FulfillmentStatusFulfilled          FulfillmentStatus = "fulfilled"
)

// ActorType identifies what triggered a status history event.
type ActorType string

const (
	ActorCustomer ActorType = "customer"
	ActorStaff    ActorType = "staff"
	ActorSystem   ActorType = "system"
)

// StoreResolver resolves an incoming verified storefront host to its store & tenant context.
type StoreResolver interface {
	ResolvePublicStore(ctx context.Context, host string) (stores.PublicStoreResolution, error)
}

// OrderAddress holds an immutable shipping or billing address snapshot on an order.
type OrderAddress struct {
	AddressType  string `json:"address_type"`
	FullName     string `json:"full_name"`
	Phone        string `json:"phone,omitempty"`
	Line1        string `json:"line1"`
	Line2        string `json:"line2,omitempty"`
	City         string `json:"city"`
	StateRegion  string `json:"state_region,omitempty"`
	PostalCode   string `json:"postal_code,omitempty"`
	CountryCode  string `json:"country_code"`
	Instructions string `json:"instructions,omitempty"`
}

// OrderItem holds an immutable purchase line snapshot captured at order placement.
type OrderItem struct {
	ID                 string            `json:"id"`
	ProductID          *string           `json:"product_id,omitempty"`
	VariantID          *string           `json:"variant_id,omitempty"`
	ProductName        string            `json:"product_name"`
	SKU                string            `json:"sku"`
	VariantDescription string            `json:"variant_description,omitempty"`
	VariantOptions     map[string]string `json:"variant_options,omitempty"`
	ImageURL           *string           `json:"image_url"`
	UnitPrice          string            `json:"unit_price"`
	CurrencyCode       string            `json:"currency_code"`
	Quantity           int               `json:"quantity"`
	LineSubtotal       string            `json:"line_subtotal"`
	DiscountAmount     string            `json:"discount_amount"`
	TaxRatePercent     string            `json:"tax_rate_percent"`
	TaxAmount          string            `json:"tax_amount"`
	CreatedAt          time.Time         `json:"created_at"`
}

// OrderStatusEvent represents one append-only lifecycle transition audit record.
type OrderStatusEvent struct {
	ID                        string             `json:"id"`
	ActorType                 ActorType          `json:"actor_type"`
	ActorUserID               *string            `json:"actor_user_id,omitempty"`
	EventType                 string             `json:"event_type"`
	PreviousOrderStatus       *OrderStatus       `json:"previous_order_status,omitempty"`
	NewOrderStatus            OrderStatus        `json:"new_order_status"`
	PreviousFulfillmentStatus *FulfillmentStatus `json:"previous_fulfillment_status,omitempty"`
	NewFulfillmentStatus      *FulfillmentStatus `json:"new_fulfillment_status,omitempty"`
	Reason                    string             `json:"reason,omitempty"`
	CreatedAt                 time.Time          `json:"created_at"`
}

// Order represents a full store-scoped administrative order view.
type Order struct {
	ID                 string                            `json:"id"`
	TenantID           string                            `json:"tenant_id"`
	StoreID            string                            `json:"store_id"`
	CartID             string                            `json:"cart_id"`
	OrderNumber        string                            `json:"order_number"`
	CustomerName       string                            `json:"customer_name"`
	CustomerEmail      string                            `json:"customer_email"`
	CustomerPhone      string                            `json:"customer_phone,omitempty"`
	CurrencyCode       string                            `json:"currency_code"`
	Subtotal           string                            `json:"subtotal"`
	DiscountTotal      string                            `json:"discount_total"`
	TaxTotal           string                            `json:"tax_total"`
	ShippingTotal      string                            `json:"shipping_total"`
	GrandTotal         string                            `json:"grand_total"`
	TaxInclusive       bool                              `json:"tax_inclusive"`
	ShippingMethodID   *string                           `json:"shipping_method_id,omitempty"`
	ShippingMethodName string                            `json:"shipping_method_name,omitempty"`
	AppliedDiscounts   []pricing.AppliedDiscountSnapshot `json:"applied_discounts,omitempty"`
	AppliedTaxes       []pricing.AppliedTaxSnapshot      `json:"applied_taxes,omitempty"`
	OrderStatus        OrderStatus                       `json:"order_status"`
	PaymentStatus      PaymentStatus                     `json:"payment_status"`
	FulfillmentStatus  FulfillmentStatus                 `json:"fulfillment_status"`
	RefundRequired     bool                              `json:"refund_required"`
	CustomerNote       string                            `json:"customer_note,omitempty"`
	TrackingNumber     *string                           `json:"tracking_number,omitempty"`
	ShippingCarrier    *string                           `json:"shipping_carrier,omitempty"`
	FulfillmentNote    string                            `json:"fulfillment_note,omitempty"`
	Items              []OrderItem                       `json:"items,omitempty"`
	Addresses          []OrderAddress                    `json:"addresses,omitempty"`
	History            []OrderStatusEvent                `json:"history,omitempty"`
	CreatedAt          time.Time                         `json:"created_at"`
	UpdatedAt          time.Time                         `json:"updated_at"`
}

// PublicStatusEvent represents a sanitized timeline entry for guest order visibility.
type PublicStatusEvent struct {
	EventType         string             `json:"event_type"`
	OrderStatus       OrderStatus        `json:"order_status"`
	FulfillmentStatus *FulfillmentStatus `json:"fulfillment_status,omitempty"`
	Reason            string             `json:"reason,omitempty"`
	CreatedAt         time.Time          `json:"created_at"`
}

// PublicOrder exposes safe customer-facing order confirmation and lookup fields
// without tenant_id, cart_id, staff user IDs, or token hashes.
type PublicOrder struct {
	StoreID            string                            `json:"store_id"`
	OrderNumber        string                            `json:"order_number"`
	CustomerName       string                            `json:"customer_name"`
	CurrencyCode       string                            `json:"currency_code"`
	Subtotal           string                            `json:"subtotal"`
	DiscountTotal      string                            `json:"discount_total"`
	TaxTotal           string                            `json:"tax_total"`
	ShippingTotal      string                            `json:"shipping_total"`
	GrandTotal         string                            `json:"grand_total"`
	TaxInclusive       bool                              `json:"tax_inclusive"`
	ShippingMethodID   *string                           `json:"shipping_method_id,omitempty"`
	ShippingMethodName string                            `json:"shipping_method_name,omitempty"`
	AppliedDiscounts   []pricing.AppliedDiscountSnapshot `json:"applied_discounts,omitempty"`
	AppliedTaxes       []pricing.AppliedTaxSnapshot      `json:"applied_taxes,omitempty"`
	OrderStatus        OrderStatus                       `json:"order_status"`
	PaymentStatus      PaymentStatus                     `json:"payment_status"`
	FulfillmentStatus  FulfillmentStatus                 `json:"fulfillment_status"`
	RefundRequired     bool                              `json:"refund_required"`
	CustomerNote       string                            `json:"customer_note,omitempty"`
	TrackingNumber     *string                           `json:"tracking_number,omitempty"`
	ShippingCarrier    *string                           `json:"shipping_carrier,omitempty"`
	Items              []OrderItem                       `json:"items"`
	Addresses          []OrderAddress                    `json:"addresses"`
	Timeline           []PublicStatusEvent               `json:"timeline,omitempty"`
	CreatedAt          time.Time                         `json:"created_at"`
	UpdatedAt          time.Time                         `json:"updated_at"`
}

// PublicOrderStatusView exposes lightweight customer order status tracking information.
type PublicOrderStatusView struct {
	OrderNumber       string              `json:"order_number"`
	OrderStatus       OrderStatus         `json:"order_status"`
	PaymentStatus     PaymentStatus       `json:"payment_status"`
	FulfillmentStatus FulfillmentStatus   `json:"fulfillment_status"`
	RefundRequired    bool                `json:"refund_required"`
	TrackingNumber    *string             `json:"tracking_number,omitempty"`
	ShippingCarrier   *string             `json:"shipping_carrier,omitempty"`
	Timeline          []PublicStatusEvent `json:"timeline,omitempty"`
	UpdatedAt         time.Time           `json:"updated_at"`
}

// AddressInput describes customer shipping or billing address input at checkout submission.
type AddressInput struct {
	FullName     string `json:"full_name"`
	Phone        string `json:"phone"`
	Line1        string `json:"line1"`
	Line2        string `json:"line2"`
	City         string `json:"city"`
	StateRegion  string `json:"state_region"`
	PostalCode   string `json:"postal_code"`
	CountryCode  string `json:"country_code"`
	Instructions string `json:"instructions"`
}

// CreatePublicOrderInput holds guest checkout details submitted to convert a cart into an order.
type CreatePublicOrderInput struct {
	CustomerName          string
	CustomerEmail         string
	CustomerPhone         string
	CustomerNote          string
	PaymentMethod         string
	ShippingMethodID      *string
	DiscountCode          *string
	ShippingAddress       AddressInput
	BillingSameAsShipping bool
	BillingAddress        *AddressInput
	IdempotencyKey        string
}

// CreatePublicOrderResult wraps the created (or idempotently replayed) order confirmation.
type CreatePublicOrderResult struct {
	Order               PublicOrder
	GuestAccessToken    string
	IdempotencyReplayed bool
}

// UpdateOrderStatusInput describes permitted merchant status and fulfillment updates.
type UpdateOrderStatusInput struct {
	OrderStatus       *string
	FulfillmentStatus *string
	TrackingNumber    *string
	ClearTracking     bool
	ShippingCarrier   *string
	ClearCarrier      bool
	FulfillmentNote   *string
	Reason            string
}

// CancelOrderInput specifies the reason when an owner/admin cancels an eligible order.
type CancelOrderInput struct {
	Reason string
}

// OrderFilter holds paginated merchant order listing parameters.
type OrderFilter struct {
	Page              int
	Limit             int
	OrderStatus       string
	PaymentStatus     string
	FulfillmentStatus string
	Search            string
}

// PageMeta describes paginated listing metadata.
type PageMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}
