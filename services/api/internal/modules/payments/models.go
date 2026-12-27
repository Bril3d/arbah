// Package payments implements provider-independent multi-tenant payment methods,
// payment records, immutable payment events, Cash on Delivery (COD) collection,
// manual COD refunds, and a verified webhook processing boundary.
package payments

import (
	"context"
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

var (
	// ErrInvalidInput indicates malformed payment configuration, amount, or identifier input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the target payment method, payment, or storefront was not found in scope.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates a uniqueness or duplicate collection/transaction conflict.
	ErrConflict = errors.New("conflict")
	// ErrForbidden indicates insufficient role permission or forbidden cross-store operation.
	ErrForbidden = errors.New("forbidden")
	// ErrMethodUnavailable indicates the requested payment method is disabled or unconfigured.
	ErrMethodUnavailable = errors.New("payment method unavailable")
	// ErrInvalidTransition indicates an invalid payment state transition (e.g. duplicate COD confirmation).
	ErrInvalidTransition = errors.New("invalid payment transition")
	// ErrInvalidSignature indicates failed webhook signature verification.
	ErrInvalidSignature = errors.New("invalid webhook signature")
	// ErrUnsupportedProvider indicates no provider adapter is registered for the requested provider.
	ErrUnsupportedProvider = errors.New("unsupported payment provider")
	// ErrAmountMismatch indicates webhook/provider amount or currency differs from the authoritative order.
	ErrAmountMismatch = errors.New("payment amount or currency mismatch")
)

const (
	ProviderCOD   = "cod"
	MethodTypeCOD = "cod"
)

// PaymentStatus represents provider-normalized payment lifecycle states.
type PaymentStatus string

const (
	PaymentStatusPending           PaymentStatus = "pending"
	PaymentStatusAuthorized        PaymentStatus = "authorized"
	PaymentStatusPaid              PaymentStatus = "paid"
	PaymentStatusFailed            PaymentStatus = "failed"
	PaymentStatusCancelled         PaymentStatus = "cancelled"
	PaymentStatusRefundPending     PaymentStatus = "refund_pending"
	PaymentStatusRefunded          PaymentStatus = "refunded"
	PaymentStatusPartiallyRefunded PaymentStatus = "partially_refunded"
)

// StoreResolver resolves an incoming verified storefront host to its store & tenant context.
type StoreResolver interface {
	ResolvePublicStore(ctx context.Context, host string) (stores.PublicStoreResolution, error)
}

// PaymentMethod represents a store-scoped payment method configuration (non-secret settings only).
type PaymentMethod struct {
	ID            string         `json:"id"`
	TenantID      string         `json:"tenant_id"`
	StoreID       string         `json:"store_id"`
	Provider      string         `json:"provider"`
	MethodType    string         `json:"method_type"`
	DisplayName   string         `json:"display_name"`
	Enabled       bool           `json:"enabled"`
	Configuration map[string]any `json:"configuration"`
	SortOrder     int            `json:"sort_order"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// PublicPaymentMethod exposes only enabled storefront payment method details without tenant IDs.
type PublicPaymentMethod struct {
	ID            string         `json:"id"`
	StoreID       string         `json:"store_id"`
	Provider      string         `json:"provider"`
	MethodType    string         `json:"method_type"`
	DisplayName   string         `json:"display_name"`
	Configuration map[string]any `json:"configuration"`
	SortOrder     int            `json:"sort_order"`
}

// PaymentEvent represents one append-only payment lifecycle or webhook event.
type PaymentEvent struct {
	ID             string         `json:"id"`
	PaymentID      string         `json:"payment_id"`
	EventType      string         `json:"event_type"`
	EventReference *string        `json:"event_reference,omitempty"`
	ActorUserID    *string        `json:"actor_user_id,omitempty"`
	Metadata       map[string]any `json:"metadata"`
	CreatedAt      time.Time      `json:"created_at"`
}

// Payment represents an order-linked store payment transaction without sensitive cardholder data.
type Payment struct {
	ID                        string         `json:"id"`
	TenantID                  string         `json:"tenant_id"`
	StoreID                   string         `json:"store_id"`
	OrderID                   string         `json:"order_id"`
	OrderNumber               string         `json:"order_number,omitempty"`
	PaymentMethodID           *string        `json:"payment_method_id,omitempty"`
	Provider                  string         `json:"provider"`
	PaymentMethod             string         `json:"payment_method"`
	Amount                    string         `json:"amount"`
	RefundedAmount            string         `json:"refunded_amount"`
	CurrencyCode              string         `json:"currency_code"`
	Status                    PaymentStatus  `json:"status"`
	ProviderTransactionRef    *string        `json:"provider_transaction_ref,omitempty"`
	CollectedBy               *string        `json:"collected_by,omitempty"`
	CollectedAt               *time.Time     `json:"collected_at,omitempty"`
	CollectionNote            string         `json:"collection_note,omitempty"`
	RefundRequired            bool           `json:"refund_required"`
	RemainingRefundableAmount string         `json:"remaining_refundable_amount,omitempty"`
	PendingRefundAmount       string         `json:"pending_refund_amount,omitempty"`
	PendingReversalAmount     string         `json:"pending_reversal_amount,omitempty"`
	ReversedAmount            string         `json:"reversed_amount,omitempty"`
	EffectivePaymentState     string         `json:"effective_payment_state,omitempty"`
	LegacyPreLedger           bool           `json:"legacy_pre_ledger,omitempty"`
	Events                    []PaymentEvent `json:"events,omitempty"`
	CreatedAt                 time.Time      `json:"created_at"`
	UpdatedAt                 time.Time      `json:"updated_at"`
}

// CreatePaymentMethodInput defines parameters to create a store payment method.
type CreatePaymentMethodInput struct {
	Provider      string
	MethodType    string
	DisplayName   string
	Enabled       bool
	Configuration map[string]any
	SortOrder     int
}

// UpdatePaymentMethodInput defines permitted updates to a store payment method.
type UpdatePaymentMethodInput struct {
	DisplayName   *string
	Enabled       *bool
	Configuration map[string]any
	SortOrder     *int
}

// ConfirmCODInput holds optional cash collection confirmation details recorded by authorized staff.
type ConfirmCODInput struct {
	Note           string
	IdempotencyKey string
}

// RefundPaymentInput holds explicit authorized refund parameters (e.g. manual COD refund).
type RefundPaymentInput struct {
	Amount         string
	Reason         string
	IdempotencyKey string
}

// PaymentFilter holds paginated store payment listing filters.
type PaymentFilter struct {
	Page     int
	Limit    int
	Status   string
	Provider string
	OrderID  string
}

// PageMeta describes paginated listing metadata.
type PageMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// ToOrderPaymentStatus normalizes a payment status into the orders module's PaymentStatus.
func ToOrderPaymentStatus(s PaymentStatus) orders.PaymentStatus {
	switch s {
	case PaymentStatusPaid:
		return orders.PaymentStatusPaid
	case PaymentStatusFailed:
		return orders.PaymentStatusFailed
	case PaymentStatusRefunded:
		return orders.PaymentStatusRefunded
	case PaymentStatusPartiallyRefunded:
		return orders.PaymentStatusPartiallyRefunded
	case PaymentStatusCancelled:
		return orders.PaymentStatusUnpaid
	default:
		return orders.PaymentStatusPending
	}
}
