package delivery

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// ProviderClientConfig contains decrypted store-specific credentials and non-secret config
// passed strictly in-memory when building a carrier client. Never log this struct.
type ProviderClientConfig struct {
	IntegrationID string
	TenantID      string
	StoreID       string
	Credentials   map[string]string
	Config        map[string]any
}

// ConnectionResult reports the outcome of testing a merchant's carrier credentials.
type ConnectionResult struct {
	OK      bool
	Message string
}

// CreateShipmentRequest contains normalized, server-validated shipment data sent to a carrier.
type CreateShipmentRequest struct {
	IdempotencyKey   string
	OrderID          string
	OrderNumber      string
	RecipientName    string
	RecipientPhone   string
	SecondaryPhone   string
	LocalityID       int
	AddressLine1     string
	AddressLine2     string
	City             string
	StateRegion      string
	PostalCode       string
	CountryCode      string
	Instructions     string
	PackageNotes     string
	IsFragile        bool
	AllowOpenPackage bool
	ExchangeCount    int
	CurrencyCode     string
	IsCOD            bool
	CODAmount        string
	ItemsSummary     string
	ItemCount        int
}

// CreateShipmentResult holds the carrier's normalized response on shipment creation.
type CreateShipmentResult struct {
	ExternalShipmentID string
	TrackingNumber     string
	ProviderStatus     string
	NormalizedStatus   string
	ShippingFee        string
	LabelURL           string
	LabelContentType   string
	LabelBytes         []byte
	OccurredAt         time.Time
}

// ShipmentSnapshot holds normalized status/COD details returned by GetShipment or TrackShipment.
type ShipmentSnapshot struct {
	ExternalShipmentID string
	TrackingNumber     string
	ProviderStatus     string
	ProviderStateCode  *int
	NormalizedStatus   string
	ShippingFee        string
	CODCollectedAmount string
	CODRemittedAmount  string
	CODStatus          string
	Events             []ProviderEvent
	SyncedAt           time.Time
}

// LabelResult holds a retrievable shipping label URL or raw document bytes.
type LabelResult struct {
	URL         string
	ContentType string
	Data        []byte
}

// ProviderEvent represents a normalized tracking or COD event emitted by a carrier.
type ProviderEvent struct {
	ProviderEventID    string
	ExternalShipmentID string
	TrackingNumber     string
	EventType          string
	ProviderStatus     string
	NormalizedStatus   string
	Message            string
	CODCollectedAmount string
	CODRemittedAmount  string
	OccurredAt         time.Time
	SafeMetadata       map[string]any
}

// WebhookRequest passes raw HTTP webhook input to a carrier's signature verifier & parser.
type WebhookRequest struct {
	Body    []byte
	Headers map[string]string
}

// Provider is the base contract implemented by every registered carrier (including unavailable ones).
type Provider interface {
	Info() ProviderInfo
	ValidateCredentials(creds map[string]string) error
	NewClient(cfg ProviderClientConfig) (Client, error)
}

// Client is a store-scoped carrier client initialized with decrypted credentials for one account.
type Client interface {
	TestConnection(ctx context.Context) (ConnectionResult, error)
}

// ShipmentCreator is implemented by carriers supporting shipment creation.
type ShipmentCreator interface {
	CreateShipment(ctx context.Context, req CreateShipmentRequest) (CreateShipmentResult, error)
}

// ShipmentGetter is implemented by carriers supporting shipment detail lookup.
type ShipmentGetter interface {
	GetShipment(ctx context.Context, externalShipmentID string) (ShipmentSnapshot, error)
}

// ShipmentCanceller is implemented by carriers supporting cancellation.
type ShipmentCanceller interface {
	CancelShipment(ctx context.Context, externalShipmentID string, reason string) error
}

// LabelFetcher is implemented by carriers supporting label retrieval.
type LabelFetcher interface {
	GetLabel(ctx context.Context, externalShipmentID string) (LabelResult, error)
}

// ShipmentTracker is implemented by carriers supporting active tracking synchronization.
type ShipmentTracker interface {
	TrackShipment(ctx context.Context, trackingNumber string, externalShipmentID string) (ShipmentSnapshot, error)
}

// LocalityFetcher is implemented by carriers exposing a structured locality reference dataset.
type LocalityFetcher interface {
	GetLocalities(ctx context.Context) ([]ProviderLocality, error)
}

// PickupCreator is implemented by carriers supporting manifest/pickup batch creation and printing.
type PickupCreator interface {
	RequestPickup(ctx context.Context, barCodes []string) (PickupResult, error)
	RequestPickupPrint(ctx context.Context, pickupID string) (string, error)
}

// WebhookVerifier is implemented by carriers with documented signed webhooks.
type WebhookVerifier interface {
	VerifyAndParseWebhook(ctx context.Context, req WebhookRequest, secret string) ([]ProviderEvent, error)
}

// Registry manages all supported delivery providers without giant switch statements.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

// NewRegistry builds a provider Registry pre-seeded with the given providers.
func NewRegistry(providers ...Provider) (*Registry, error) {
	r := &Registry{providers: make(map[string]Provider, len(providers))}
	for _, p := range providers {
		if err := r.Register(p); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// Register adds a provider keyed by its stable lowercase ID.
func (r *Registry) Register(p Provider) error {
	if p == nil {
		return fmt.Errorf("%w: nil provider", ErrInvalidInput)
	}
	info := p.Info()
	id := strings.ToLower(strings.TrimSpace(info.ID))
	if !providerIDRegex.MatchString(id) {
		return fmt.Errorf("%w: invalid provider id %q", ErrInvalidInput, info.ID)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.providers[id]; exists {
		return fmt.Errorf("%w: duplicate provider %q", ErrConflict, id)
	}
	r.providers[id] = p
	return nil
}

// Get resolves a registered provider by stable ID.
func (r *Registry) Get(providerID string) (Provider, error) {
	id := strings.ToLower(strings.TrimSpace(providerID))
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	if !ok {
		return nil, fmt.Errorf("%w: unknown provider %q", ErrNotFound, id)
	}
	return p, nil
}

// List returns metadata for all registered providers in deterministic alphabetical order.
func (r *Registry) List() []ProviderInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ProviderInfo, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, p.Info())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Implemented != out[j].Implemented {
			return out[i].Implemented
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// UnavailableProvider honestly represents a planned Tunisian carrier whose official API
// documentation or authorized credentials are not yet available. It never makes fake HTTP calls.
type UnavailableProvider struct {
	info ProviderInfo
}

// NewUnavailableProvider creates an unavailable placeholder provider registration.
func NewUnavailableProvider(info ProviderInfo) *UnavailableProvider {
	info.Implemented = false
	info.AvailabilityStatus = "coming_soon"
	info.Capabilities = ProviderCapabilities{}
	return &UnavailableProvider{info: info}
}

// Info returns honest metadata marking the provider unavailable.
func (p *UnavailableProvider) Info() ProviderInfo {
	return p.info
}

// ValidateCredentials always rejects with ErrProviderUnavailable so fake credentials are never saved.
func (p *UnavailableProvider) ValidateCredentials(_ map[string]string) error {
	return fmt.Errorf("%w: %s (%s)", ErrProviderUnavailable, p.info.Name, p.info.BlockedReason)
}

// NewClient always fails closed with ErrProviderUnavailable.
func (p *UnavailableProvider) NewClient(_ ProviderClientConfig) (Client, error) {
	return nil, fmt.Errorf("%w: %s", ErrProviderUnavailable, p.info.Name)
}
