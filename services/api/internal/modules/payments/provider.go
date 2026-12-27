package payments

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
)

// InitiationRequest carries server-calculated order details for payment initiation.
type InitiationRequest struct {
	StoreID       string
	OrderID       string
	OrderNumber   string
	MethodType    string
	Amount        string
	CurrencyCode  string
	Configuration map[string]any
}

// InitiationResult describes provider-neutral payment initiation output.
type InitiationResult struct {
	Provider               string
	MethodType             string
	Status                 PaymentStatus
	OrderPaymentStatus     orders.PaymentStatus
	ProviderTransactionRef *string
	RequiresAction         bool
	ActionType             string
	Metadata               map[string]any
}

// VerificationRequest carries expected order totals for server-side verification against provider data.
type VerificationRequest struct {
	StoreID                string
	PaymentID              string
	ExpectedAmount         string
	ExpectedCurrencyCode   string
	ReportedAmount         string
	ReportedCurrencyCode   string
	ProviderTransactionRef *string
}

// VerificationResult summarizes verified provider outcome.
type VerificationResult struct {
	Verified               bool
	NormalizedStatus       PaymentStatus
	OrderPaymentStatus     orders.PaymentStatus
	ProviderTransactionRef *string
}

// RefundRequest carries validated refund details for RefundProvider implementations.
type RefundRequest struct {
	StoreID                string
	PaymentID              string
	OrderID                string
	ProviderTransactionRef *string
	Amount                 string
	CurrencyCode           string
	Reason                 string
	PreviouslyRefunded     string
	TotalCapturedAmount    string
}

// RefundResult describes provider refund execution or authorized manual refund recording.
type RefundResult struct {
	Status             PaymentStatus
	OrderPaymentStatus orders.PaymentStatus
	NewRefundedTotal   string
	ProviderRefundRef  *string
	EventType          string
	SafeMetadata       map[string]any
}

// NormalizedWebhookEvent captures verified, provider-neutral webhook payload data.
type NormalizedWebhookEvent struct {
	EventReference         string
	EventType              string
	PaymentID              string
	ProviderTransactionRef string
	Amount                 string
	RefundAmount           string
	CurrencyCode           string
	Status                 PaymentStatus
	FeeAmount              string
	OccurredAt             *time.Time
	Metadata               map[string]any
}

// ProviderCapabilities declares what features a future online gateway (e.g. Flouci, Konnect)
// genuinely supports so core workflows never assume uniform webhook or refund semantics.
type ProviderCapabilities struct {
	SupportsPartialRefunds bool
	SupportsWebhooks       bool
	SupportsStatusPolling  bool
	SupportsReversals      bool
	ReportsProviderFees    bool
	RequiresRedirect       bool
}

// CapabilityProvider is optionally implemented by Provider adapters to declare capabilities.
type CapabilityProvider interface {
	Capabilities() ProviderCapabilities
}

// StatusVerifier is optionally implemented by providers supporting server-side status lookup
// after customer redirect (never trust browser redirects as proof of payment).
type StatusVerifier interface {
	FetchPaymentStatus(ctx context.Context, providerRef string) (VerificationResult, error)
}

// RefundStatusChecker is optionally implemented by providers with asynchronous refund settlement.
type RefundStatusChecker interface {
	FetchRefundStatus(ctx context.Context, providerRefundRef string) (RefundResult, error)
}

// FeeReporter is optionally implemented by providers supplying authoritative transaction fee data.
type FeeReporter interface {
	ExtractFeeAmount(ctx context.Context, payload []byte) (amount string, currencyCode string, hasFee bool, err error)
}

// Provider defines the provider-independent payment integration boundary.
type Provider interface {
	Name() string
	SupportsMethod(methodType string) bool
	InitiatePayment(ctx context.Context, req InitiationRequest) (InitiationResult, error)
	VerifyPayment(ctx context.Context, req VerificationRequest) (VerificationResult, error)
}

// RefundProvider is implemented by providers supporting refunds or authorized manual refund recording.
type RefundProvider interface {
	RefundPayment(ctx context.Context, req RefundRequest) (RefundResult, error)
}

// WebhookVerifier defines the signature verification and payload normalization contract
// for future online payment webhooks.
type WebhookVerifier interface {
	ProviderName() string
	VerifySignature(payload []byte, headers map[string]string, webhookSecret string) error
	ParseEvent(ctx context.Context, payload []byte) (NormalizedWebhookEvent, error)
}

// ProviderRegistry stores registered payment provider adapters and webhook verifiers cleanly.
type ProviderRegistry struct {
	mu        sync.RWMutex
	providers map[string]Provider
	verifiers map[string]WebhookVerifier
}

// NewProviderRegistry creates a ProviderRegistry seeded with supplied providers.
func NewProviderRegistry(initial ...Provider) (*ProviderRegistry, error) {
	reg := &ProviderRegistry{
		providers: make(map[string]Provider),
		verifiers: make(map[string]WebhookVerifier),
	}
	for _, p := range initial {
		if err := reg.RegisterProvider(p); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

// RegisterProvider registers a Provider (and optional WebhookVerifier if implemented).
func (r *ProviderRegistry) RegisterProvider(p Provider) error {
	if p == nil {
		return fmt.Errorf("%w: provider must not be nil", ErrInvalidInput)
	}
	name := strings.ToLower(strings.TrimSpace(p.Name()))
	if name == "" {
		return fmt.Errorf("%w: provider name must not be blank", ErrInvalidInput)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[name] = p
	if wv, ok := p.(WebhookVerifier); ok {
		r.verifiers[name] = wv
	}
	return nil
}

// RegisterWebhookVerifier registers a WebhookVerifier independently if needed.
func (r *ProviderRegistry) RegisterWebhookVerifier(wv WebhookVerifier) error {
	if wv == nil {
		return fmt.Errorf("%w: webhook verifier must not be nil", ErrInvalidInput)
	}
	name := strings.ToLower(strings.TrimSpace(wv.ProviderName()))
	if name == "" {
		return fmt.Errorf("%w: verifier provider name must not be blank", ErrInvalidInput)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.verifiers[name] = wv
	return nil
}

// GetProvider resolves a registered Provider by name.
func (r *ProviderRegistry) GetProvider(name string) (Provider, error) {
	if r == nil {
		return nil, ErrUnsupportedProvider
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil, fmt.Errorf("%w: provider %q is not registered", ErrUnsupportedProvider, name)
	}
	return p, nil
}

// GetWebhookVerifier resolves a registered WebhookVerifier by provider name.
func (r *ProviderRegistry) GetWebhookVerifier(name string) (WebhookVerifier, error) {
	if r == nil {
		return nil, ErrUnsupportedProvider
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	wv, ok := r.verifiers[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil, fmt.Errorf("%w: webhook verifier for %q is not registered", ErrUnsupportedProvider, name)
	}
	return wv, nil
}
