// Package delivery implements multi-tenant, provider-independent carrier integrations,
// encrypted store credentials, shipment lifecycle management, event history, and
// COD carrier-collection tracking.
package delivery

import (
	"errors"
	"time"
)

// Normalized shipment statuses.
const (
	StatusPendingCreation = "pending_creation"
	StatusPending         = "pending"
	StatusCreated         = "created"
	StatusLabelGenerated  = "label_generated"
	StatusPendingPickup   = "pending_pickup"
	StatusPickedUp        = "picked_up"
	StatusInTransit       = "in_transit"
	StatusOutForDelivery  = "out_for_delivery"
	StatusDelivered       = "delivered"
	StatusDeliveryFailed  = "delivery_failed"
	StatusExchange        = "exchange"
	StatusException       = "exception"
	StatusUnknown         = "unknown"
	StatusReturned        = "returned"
	StatusCancelled       = "cancelled"
	StatusCreationFailed  = "creation_failed"
)

// Carrier COD collection and remittance lifecycle (distinct from customer payment ledger).
const (
	CODStatusNotApplicable                = "not_applicable"
	CODStatusPendingCollection            = "pending_collection"
	CODStatusCollected                    = "collected"
	CODStatusDiscrepancy                  = "discrepancy"
	CODStatusRemitted                     = "remitted"
	CODStatusFailed                       = "failed"
	CODStatusManualReconciliationRequired = "manual_reconciliation_required"
)

// Store integration connection statuses.
const (
	ConnectionUntested     = "untested"
	ConnectionConnected    = "connected"
	ConnectionFailed       = "failed"
	ConnectionDisconnected = "disconnected"
)

// Append-only shipment event types.
const (
	EventShipmentCreated        = "shipment_created"
	EventShipmentCreationFailed = "shipment_creation_failed"
	EventLabelGenerated         = "label_generated"
	EventPickedUp               = "picked_up"
	EventInTransit              = "in_transit"
	EventOutForDelivery         = "out_for_delivery"
	EventDelivered              = "delivered"
	EventDeliveryFailed         = "delivery_failed"
	EventReturned               = "returned"
	EventCancelled              = "cancelled"
	EventCODCollected           = "cod_collected"
	EventCODDiscrepancy         = "cod_discrepancy"
	EventCODRemitted            = "cod_remitted"
	EventProviderStatusChanged  = "provider_status_changed"
)

// Event sources.
const (
	SourceAPI          = "api"
	SourceWebhook      = "webhook"
	SourceTrackingSync = "tracking_sync"
	SourceMerchant     = "merchant"
	SourceSystem       = "system"
)

// Background job type identifier compatible with platform/jobs.Worker.
const JobTypeTrackingSync = "delivery.tracking_sync"

// Sentinel errors mapped by HTTP handlers.
var (
	ErrNotFound            = errors.New("delivery resource not found")
	ErrInvalidInput        = errors.New("invalid delivery input")
	ErrConflict            = errors.New("delivery conflict")
	ErrProviderUnavailable = errors.New("delivery provider is not implemented or unavailable")
	ErrUnsupportedOp       = errors.New("delivery provider does not support this operation")
	ErrInvalidSignature    = errors.New("invalid webhook signature")
	ErrProviderTransient   = errors.New("delivery provider temporarily unavailable")
	ErrProviderPermanent   = errors.New("delivery provider rejected request permanently")
	ErrEncryptionMissing   = errors.New("credential encryption is not configured")
	ErrOrderIneligible     = errors.New("order is not eligible for shipment creation")
)

// ProviderCapabilities advertises exactly what a carrier adapter supports.
type ProviderCapabilities struct {
	TestConnection     bool `json:"test_connection"`
	CreateShipment     bool `json:"create_shipment"`
	GetShipment        bool `json:"get_shipment"`
	CancelShipment     bool `json:"cancel_shipment"`
	GetLabel           bool `json:"get_label"`
	TrackShipment      bool `json:"track_shipment"`
	Webhooks           bool `json:"webhooks"`
	CODCollectionTrack bool `json:"cod_collection_tracking"`
	CODRemittanceTrack bool `json:"cod_remittance_tracking"`
	IdempotencyKeys    bool `json:"idempotency_keys"`
}

// CredentialField describes a non-secret metadata spec for a provider's connect form.
type CredentialField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"` // "secret" | "text" | "select"
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
}

// ProviderInfo is the public/merchant-facing description of a supported carrier.
type ProviderInfo struct {
	ID                 string               `json:"id"`
	Name               string               `json:"name"`
	Country            string               `json:"country"`
	Description        string               `json:"description"`
	WebsiteURL         string               `json:"website_url,omitempty"`
	DocsURL            string               `json:"docs_url,omitempty"`
	Implemented        bool                 `json:"implemented"`
	AvailabilityStatus string               `json:"availability_status"` // "available" | "coming_soon"
	BlockedReason      string               `json:"blocked_reason,omitempty"`
	CredentialHelp     string               `json:"credential_help,omitempty"`
	CredentialFields   []CredentialField    `json:"credential_fields,omitempty"`
	Capabilities       ProviderCapabilities `json:"capabilities"`
}

// DeliveryIntegration represents a store-owned carrier account (never includes raw secrets).
type DeliveryIntegration struct {
	ID                  string         `json:"id"`
	TenantID            string         `json:"tenant_id"`
	StoreID             string         `json:"store_id"`
	ProviderID          string         `json:"provider_id"`
	Name                string         `json:"name"`
	CredentialsCipher   string         `json:"-"`
	CredentialsKeyID    string         `json:"-"`
	WebhookSecretHash   string         `json:"-"`
	CredentialsPresent  bool           `json:"credentials_configured"`
	CredentialsSummary  string         `json:"credentials_summary"`
	Config              map[string]any `json:"config"`
	Enabled             bool           `json:"enabled"`
	ConnectionStatus    string         `json:"connection_status"`
	LastTestedAt        *time.Time     `json:"last_tested_at,omitempty"`
	LastTestSucceededAt *time.Time     `json:"last_test_succeeded_at,omitempty"`
	LastError           string         `json:"last_error,omitempty"`
	CreatedBy           *string        `json:"created_by,omitempty"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

// Shipment represents one carrier package for an order.
type Shipment struct {
	ID                  string          `json:"id"`
	TenantID            string          `json:"tenant_id"`
	StoreID             string          `json:"store_id"`
	OrderID             string          `json:"order_id"`
	OrderNumber         string          `json:"order_number,omitempty"`
	IntegrationID       string          `json:"integration_id"`
	IntegrationName     string          `json:"integration_name,omitempty"`
	ProviderID          string          `json:"provider_id"`
	IdempotencyKeyHash  string          `json:"-"`
	ExternalShipmentID  *string         `json:"external_shipment_id,omitempty"`
	TrackingNumber      *string         `json:"tracking_number,omitempty"`
	ProviderStatus      string          `json:"provider_status"`
	Status              string          `json:"status"`
	CurrencyCode        string          `json:"currency_code"`
	ShippingFee         *string         `json:"shipping_fee,omitempty"`
	CODExpectedAmount   string          `json:"cod_expected_amount"`
	CODCollectedAmount  *string         `json:"cod_collected_amount,omitempty"`
	CODRemittedAmount   *string         `json:"cod_remitted_amount,omitempty"`
	CODStatus           string          `json:"cod_status"`
	LabelURL            *string         `json:"label_url,omitempty"`
	LabelStorageKey     *string         `json:"-"`
	LabelContentType    *string         `json:"label_content_type,omitempty"`
	LocalityID          *int            `json:"locality_id,omitempty"`
	IsFragile           bool            `json:"is_fragile"`
	AllowOpenPackage    bool            `json:"allow_open_package"`
	ExchangeCount       int             `json:"exchange_count"`
	PackageNotes        string          `json:"package_notes,omitempty"`
	ProviderStateCode   *int            `json:"provider_state_code,omitempty"`
	PickupBatchID       *string         `json:"pickup_batch_id,omitempty"`
	AttemptCount        int             `json:"attempt_count"`
	NeedsReconciliation bool            `json:"needs_reconciliation,omitempty"`
	LastError           string          `json:"last_error,omitempty"`
	LastSyncedAt        *time.Time      `json:"last_synced_at,omitempty"`
	ShippedAt           *time.Time      `json:"shipped_at,omitempty"`
	DeliveredAt         *time.Time      `json:"delivered_at,omitempty"`
	CancelledAt         *time.Time      `json:"cancelled_at,omitempty"`
	CreatedBy           *string         `json:"created_by,omitempty"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
	Events              []ShipmentEvent `json:"events,omitempty"`
}

// ShipmentEvent is an immutable audit record of a shipment state or COD transition.
type ShipmentEvent struct {
	ID               string         `json:"id"`
	TenantID         string         `json:"tenant_id"`
	StoreID          string         `json:"store_id"`
	ShipmentID       string         `json:"shipment_id"`
	EventType        string         `json:"event_type"`
	NormalizedStatus *string        `json:"normalized_status,omitempty"`
	ProviderStatus   string         `json:"provider_status"`
	ProviderEventID  *string        `json:"provider_event_id,omitempty"`
	Source           string         `json:"source"`
	Message          string         `json:"message,omitempty"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	OccurredAt       time.Time      `json:"occurred_at"`
	CreatedAt        time.Time      `json:"created_at"`
}

// OrderDeliverySnapshot holds server-authoritative order fields needed for shipment creation.
type OrderDeliverySnapshot struct {
	OrderID           string
	OrderNumber       string
	OrderStatus       string
	FulfillmentStatus string
	PaymentStatus     string
	CustomerName      string
	CustomerPhone     string
	CurrencyCode      string
	ShippingTotal     string
	GrandTotal        string
	IsCOD             bool
	CODAmountDue      string
	AddressLine1      string
	AddressLine2      string
	City              string
	StateRegion       string
	PostalCode        string
	CountryCode       string
	Instructions      string
	ItemCount         int
	ItemsSummary      string
}

// ListShipmentsFilter holds pagination and filter parameters for merchant shipment listing.
type ListShipmentsFilter struct {
	Query      string
	ProviderID string
	Status     string
	CODStatus  string
	OrderID    string
	From       *time.Time
	To         *time.Time
	Page       int
	Limit      int
}

// ProviderLocality represents a cached carrier locality reference entry (non-tenant, zero PII).
type ProviderLocality struct {
	ProviderID      string    `json:"provider_id"`
	LocalityID      int       `json:"locality_id"`
	LocalityName    string    `json:"locality_name"`
	DelegationName  string    `json:"delegation_name"`
	GovernorateName string    `json:"governorate_name"`
	SyncedAt        time.Time `json:"synced_at,omitempty"`
}

// ListLocalitiesFilter controls cached locality search/filtering.
type ListLocalitiesFilter struct {
	Query       string
	Governorate string
	Limit       int
}

// PickupBatch represents a store-owned carrier pickup manifest batch.
type PickupBatch struct {
	ID               string         `json:"id"`
	TenantID         string         `json:"tenant_id"`
	StoreID          string         `json:"store_id"`
	IntegrationID    string         `json:"integration_id"`
	ProviderID       string         `json:"provider_id"`
	ProviderPickupID *string        `json:"provider_pickup_id,omitempty"`
	Status           string         `json:"status"`
	ReceiptURL       *string        `json:"receipt_url,omitempty"`
	ShipmentCount    int            `json:"shipment_count"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	LastError        string         `json:"last_error,omitempty"`
	CreatedBy        *string        `json:"created_by,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
}

// PickupResult holds the carrier's response to requesting a pickup manifest.
type PickupResult struct {
	ProviderPickupID string
	ReceiptURL       string
	Message          string
}

// CreatePickupInput requests a carrier pickup batch for one or more pending shipments.
type CreatePickupInput struct {
	IntegrationID string   `json:"integration_id"`
	ShipmentIDs   []string `json:"shipment_ids"`
}

// TrackingDueShipment identifies a non-terminal shipment due for background tracking sync.
type TrackingDueShipment struct {
	ShipmentID    string
	TenantID      string
	StoreID       string
	IntegrationID string
	ProviderID    string
}

// PaginationMeta matches repository pagination response format.
type PaginationMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// StatusRank orders shipment progression to prevent out-of-order events from regressing state.
func StatusRank(status string) int {
	switch status {
	case StatusPendingCreation, StatusCreationFailed:
		return 0
	case StatusUnknown:
		return 5
	case StatusPending, StatusCreated:
		return 10
	case StatusLabelGenerated:
		return 20
	case StatusPendingPickup:
		return 25
	case StatusPickedUp:
		return 30
	case StatusInTransit:
		return 40
	case StatusOutForDelivery:
		return 50
	case StatusDeliveryFailed, StatusException:
		return 55
	case StatusExchange:
		return 60
	case StatusDelivered, StatusReturned, StatusCancelled:
		return 100
	default:
		return -1
	}
}

// CanAdvanceStatus reports whether transitioning from current to next is valid (no regressions
// from terminal states or backwards along the forward lifecycle).
func CanAdvanceStatus(current, next string) bool {
	if current == next {
		return false
	}
	// Unknown provider states are recorded as immutable events without overwriting known status.
	if next == StatusUnknown {
		return false
	}
	curRank := StatusRank(current)
	nextRank := StatusRank(next)
	if curRank < 0 || nextRank < 0 {
		return false
	}
	// Terminal states cannot regress or switch to another terminal state.
	if curRank >= 100 {
		return false
	}
	// A delivery attempt failure or exception can transition back into active delivery or terminal outcomes.
	if (current == StatusDeliveryFailed || current == StatusException) &&
		(next == StatusOutForDelivery || next == StatusInTransit || next == StatusExchange || next == StatusDelivered || next == StatusReturned || next == StatusCancelled) {
		return true
	}
	// An exchange parcel can move back to transit, exception, delivered, or returned.
	if current == StatusExchange &&
		(next == StatusInTransit || next == StatusException || next == StatusDelivered || next == StatusReturned) {
		return true
	}
	// Cancellation is only permitted before pickup/delivery.
	if next == StatusCancelled {
		return curRank < StatusRank(StatusPickedUp)
	}
	return nextRank > curRank
}

// EventTypeForStatus maps a normalized shipment status to its append-only event type.
func EventTypeForStatus(status string) string {
	switch status {
	case StatusPending, StatusCreated:
		return EventShipmentCreated
	case StatusCreationFailed:
		return EventShipmentCreationFailed
	case StatusLabelGenerated:
		return EventLabelGenerated
	case StatusPickedUp:
		return EventPickedUp
	case StatusInTransit:
		return EventInTransit
	case StatusOutForDelivery:
		return EventOutForDelivery
	case StatusDelivered:
		return EventDelivered
	case StatusDeliveryFailed:
		return EventDeliveryFailed
	case StatusReturned:
		return EventReturned
	case StatusCancelled:
		return EventCancelled
	default:
		return EventProviderStatusChanged
	}
}

// IsTerminalShipmentStatus reports whether no further lifecycle progression is expected.
func IsTerminalShipmentStatus(status string) bool {
	return status == StatusDelivered || status == StatusReturned || status == StatusCancelled
}

// StalePendingReconciliationAge is the age after which a pending_creation shipment
// requires operator reconciliation with the carrier before attempting replacement.
const StalePendingReconciliationAge = 2 * time.Minute

// CODReconciliationInput records a merchant-confirmed carrier COD collection or remittance
// without modifying the authoritative customer payment ledger.
type CODReconciliationInput struct {
	CollectedAmount string `json:"collected_amount"`
	RemittedAmount  string `json:"remitted_amount"`
	// Mode is "add" (accumulate partial payment/remittance delta) or "set" (cumulative total).
	Mode           string `json:"mode"`
	EventReference string `json:"event_reference"`
	Note           string `json:"note"`
}

// TrackingSyncJobPayload defines the JSON payload for background tracking refresh jobs.
type TrackingSyncJobPayload struct {
	TenantID      string `json:"tenant_id,omitempty"`
	StoreID       string `json:"store_id,omitempty"`
	ShipmentID    string `json:"shipment_id"`
	IntegrationID string `json:"integration_id"`
}
