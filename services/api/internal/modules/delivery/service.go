package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/crypto"
)

// MetricsObserver records low-cardinality operational metrics without PII or secrets.
type MetricsObserver interface {
	ObserveDeliveryShipment(providerID, outcome string, dur time.Duration)
	ObserveDeliveryWebhook(providerID, outcome string)
	ObserveDeliveryTrackingSyncFailure(providerID string)
}

// CreateIntegrationInput carries merchant-submitted carrier account details.
type CreateIntegrationInput struct {
	ProviderID    string            `json:"provider_id"`
	Name          string            `json:"name"`
	Credentials   map[string]string `json:"credentials"`
	WebhookSecret string            `json:"webhook_secret"`
	Config        map[string]any    `json:"config"`
	Enabled       *bool             `json:"enabled"`
}

// UpdateIntegrationInput supports rotating credentials, editing config/name, and toggling enabled.
type UpdateIntegrationInput struct {
	Name          *string           `json:"name"`
	Credentials   map[string]string `json:"credentials"`
	WebhookSecret *string           `json:"webhook_secret"`
	Config        map[string]any    `json:"config"`
	Enabled       *bool             `json:"enabled"`
}

// CreateShipmentInput requests creating a shipment for an order using a store-owned carrier account.
type CreateShipmentInput struct {
	IntegrationID  string `json:"integration_id"`
	IdempotencyKey string `json:"idempotency_key"`
}

// Service coordinates credential encryption, provider clients, shipments, COD tracking, and webhooks.
type Service struct {
	repo     Repository
	registry *Registry
	sealer   crypto.Sealer
	observer MetricsObserver
	now      func() time.Time
}

// NewService constructs a delivery Service. When sealer is nil, UnconfiguredSealer fails closed.
func NewService(repo Repository, registry *Registry, sealer crypto.Sealer) (*Service, error) {
	if repo == nil {
		return nil, errors.New("delivery: repository must not be nil")
	}
	if registry == nil {
		return nil, errors.New("delivery: registry must not be nil")
	}
	if sealer == nil {
		sealer = crypto.UnconfiguredSealer{}
	}
	return &Service{
		repo:     repo,
		registry: registry,
		sealer:   sealer,
		now:      func() time.Time { return time.Now().UTC() },
	}, nil
}

// SetMetricsObserver attaches an optional low-cardinality Prometheus metrics recorder.
func (s *Service) SetMetricsObserver(obs MetricsObserver) {
	s.observer = obs
}

func integrationAAD(tenantID, storeID, integrationID string) []byte {
	return []byte(tenantID + ":" + storeID + ":" + integrationID)
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ListProviders returns all registered carriers with honest availability and capability declarations.
func (s *Service) ListProviders() []ProviderInfo {
	return s.registry.List()
}

// ListIntegrations lists store-owned carrier integrations with credentials strictly masked.
func (s *Service) ListIntegrations(ctx context.Context, sc middleware.StoreContext) ([]DeliveryIntegration, error) {
	return s.repo.ListIntegrations(ctx, sc)
}

// CreateIntegration validates, tests, encrypts, and stores a merchant's own carrier account.
func (s *Service) CreateIntegration(ctx context.Context, sc middleware.StoreContext, input CreateIntegrationInput) (DeliveryIntegration, error) {
	provider, err := s.registry.Get(input.ProviderID)
	if err != nil {
		return DeliveryIntegration{}, err
	}
	info := provider.Info()
	if !info.Implemented {
		return DeliveryIntegration{}, fmt.Errorf("%w: %s (%s)", ErrProviderUnavailable, info.Name, info.BlockedReason)
	}
	name, err := normalizeIntegrationName(input.Name)
	if err != nil {
		return DeliveryIntegration{}, err
	}
	creds, err := normalizeCredentialsMap(input.Credentials)
	if err != nil {
		return DeliveryIntegration{}, err
	}
	if err := provider.ValidateCredentials(creds); err != nil {
		return DeliveryIntegration{}, fmt.Errorf("%w: %s", ErrInvalidInput, SanitizeError(err.Error()))
	}
	cfg, err := sanitizeConfigMap(input.Config)
	if err != nil {
		return DeliveryIntegration{}, err
	}

	integrationID, err := stores.NewUUIDv4()
	if err != nil {
		return DeliveryIntegration{}, err
	}

	// Encrypt credentials bound via AAD to (tenant_id, store_id, integration_id).
	plain, err := json.Marshal(creds)
	if err != nil {
		return DeliveryIntegration{}, err
	}
	cipherText, keyID, err := s.sealer.Seal(plain, integrationAAD(sc.TenantID, sc.StoreID, integrationID))
	if err != nil {
		if errors.Is(err, crypto.ErrEncryptionUnavailable) {
			return DeliveryIntegration{}, ErrEncryptionMissing
		}
		return DeliveryIntegration{}, err
	}

	whHash := ""
	if ws := strings.TrimSpace(input.WebhookSecret); ws != "" {
		if len(ws) < 16 || len(ws) > 512 {
			return DeliveryIntegration{}, fmt.Errorf("%w: webhook_secret must be between 16 and 512 characters", ErrInvalidInput)
		}
		whHash = sha256Hex(ws)
	}

	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	return s.repo.CreateIntegration(ctx, sc, CreateIntegrationParams{
		ID:                integrationID,
		ProviderID:        info.ID,
		Name:              name,
		CredentialsCipher: cipherText,
		CredentialsKeyID:  keyID,
		WebhookSecretHash: whHash,
		Config:            cfg,
		Enabled:           enabled,
		ConnectionStatus:  ConnectionUntested,
	})
}

// UpdateIntegration updates metadata, toggles enabled state, or rotates encrypted credentials.
func (s *Service) UpdateIntegration(ctx context.Context, sc middleware.StoreContext, id string, input UpdateIntegrationInput) (DeliveryIntegration, error) {
	normID, ok := normalizeUUID(id)
	if !ok {
		return DeliveryIntegration{}, fmt.Errorf("%w: valid integration id is required", ErrInvalidInput)
	}
	existing, err := s.repo.GetIntegration(ctx, sc, normID)
	if err != nil {
		return DeliveryIntegration{}, err
	}
	provider, err := s.registry.Get(existing.ProviderID)
	if err != nil {
		return DeliveryIntegration{}, err
	}

	var params UpdateIntegrationParams
	if input.Name != nil {
		n, nErr := normalizeIntegrationName(*input.Name)
		if nErr != nil {
			return DeliveryIntegration{}, nErr
		}
		params.Name = &n
	}
	if input.Enabled != nil {
		params.Enabled = input.Enabled
	}
	if input.Config != nil {
		c, cErr := sanitizeConfigMap(input.Config)
		if cErr != nil {
			return DeliveryIntegration{}, cErr
		}
		params.Config = c
	}
	if len(input.Credentials) > 0 {
		if !provider.Info().Implemented {
			return DeliveryIntegration{}, ErrProviderUnavailable
		}
		creds, cErr := normalizeCredentialsMap(input.Credentials)
		if cErr != nil {
			return DeliveryIntegration{}, cErr
		}
		if err := provider.ValidateCredentials(creds); err != nil {
			return DeliveryIntegration{}, fmt.Errorf("%w: %s", ErrInvalidInput, SanitizeError(err.Error()))
		}
		plain, mErr := json.Marshal(creds)
		if mErr != nil {
			return DeliveryIntegration{}, mErr
		}
		ct, keyID, sErr := s.sealer.Seal(plain, integrationAAD(sc.TenantID, sc.StoreID, normID))
		if sErr != nil {
			if errors.Is(sErr, crypto.ErrEncryptionUnavailable) {
				return DeliveryIntegration{}, ErrEncryptionMissing
			}
			return DeliveryIntegration{}, sErr
		}
		params.CredentialsCipher = &ct
		params.CredentialsKeyID = &keyID
	}
	if input.WebhookSecret != nil {
		ws := strings.TrimSpace(*input.WebhookSecret)
		if ws == "" {
			empty := ""
			params.WebhookSecretHash = &empty
		} else {
			if len(ws) < 16 || len(ws) > 512 {
				return DeliveryIntegration{}, fmt.Errorf("%w: webhook_secret must be between 16 and 512 characters", ErrInvalidInput)
			}
			h := sha256Hex(ws)
			params.WebhookSecretHash = &h
		}
	}

	return s.repo.UpdateIntegration(ctx, sc, normID, params)
}

// TestConnection decrypts a store's credentials and verifies connectivity without creating a shipment.
func (s *Service) TestConnection(ctx context.Context, sc middleware.StoreContext, id string) (DeliveryIntegration, ConnectionResult, error) {
	normID, ok := normalizeUUID(id)
	if !ok {
		return DeliveryIntegration{}, ConnectionResult{}, fmt.Errorf("%w: valid integration id is required", ErrInvalidInput)
	}
	di, provider, client, err := s.buildClientForIntegration(ctx, sc, normID, false)
	if err != nil {
		return DeliveryIntegration{}, ConnectionResult{}, err
	}

	start := s.now()
	res, testErr := client.TestConnection(ctx)
	dur := s.now().Sub(start)
	if s.observer != nil {
		outcome := "ok"
		if testErr != nil || !res.OK {
			outcome = "error"
		}
		s.observer.ObserveDeliveryShipment(provider.Info().ID, "test_"+outcome, dur)
	}

	testedAt := s.now()
	if testErr != nil || !res.OK {
		msg := res.Message
		if testErr != nil {
			msg = testErr.Error()
		}
		safeMsg := SanitizeError(msg)
		updated, _ := s.repo.RecordConnectionTest(ctx, sc, di.ID, ConnectionFailed, safeMsg, testedAt, false)
		return updated, ConnectionResult{OK: false, Message: safeMsg}, nil
	}
	updated, uErr := s.repo.RecordConnectionTest(ctx, sc, di.ID, ConnectionConnected, "", testedAt, true)
	if uErr != nil {
		return DeliveryIntegration{}, ConnectionResult{}, uErr
	}
	return updated, ConnectionResult{OK: true, Message: SanitizeError(res.Message)}, nil
}

// DisconnectIntegration securely wipes stored credentials and disables the integration.
func (s *Service) DisconnectIntegration(ctx context.Context, sc middleware.StoreContext, id string) (DeliveryIntegration, error) {
	normID, ok := normalizeUUID(id)
	if !ok {
		return DeliveryIntegration{}, fmt.Errorf("%w: valid integration id is required", ErrInvalidInput)
	}
	return s.repo.DisconnectIntegration(ctx, sc, normID)
}

// DeleteIntegration removes an unused integration (returns ErrConflict if shipments exist).
func (s *Service) DeleteIntegration(ctx context.Context, sc middleware.StoreContext, id string) error {
	normID, ok := normalizeUUID(id)
	if !ok {
		return fmt.Errorf("%w: valid integration id is required", ErrInvalidInput)
	}
	return s.repo.DeleteIntegration(ctx, sc, normID)
}

// ListShipments returns paginated store-scoped shipments.
func (s *Service) ListShipments(ctx context.Context, sc middleware.StoreContext, f ListShipmentsFilter) ([]Shipment, PaginationMeta, error) {
	if f.Status != "" {
		ns, err := normalizeShipmentStatus(f.Status)
		if err != nil {
			return nil, PaginationMeta{}, err
		}
		f.Status = ns
	}
	if f.CODStatus != "" {
		nc, err := normalizeCODStatus(f.CODStatus)
		if err != nil {
			return nil, PaginationMeta{}, err
		}
		f.CODStatus = nc
	}
	if f.OrderID != "" {
		nid, ok := normalizeUUID(f.OrderID)
		if !ok {
			return nil, PaginationMeta{}, fmt.Errorf("%w: invalid order_id filter", ErrInvalidInput)
		}
		f.OrderID = nid
	}
	return s.repo.ListShipments(ctx, sc, f)
}

// GetShipment returns one store-scoped shipment with full append-only event history.
func (s *Service) GetShipment(ctx context.Context, sc middleware.StoreContext, id string) (Shipment, error) {
	normID, ok := normalizeUUID(id)
	if !ok {
		return Shipment{}, fmt.Errorf("%w: valid shipment id is required", ErrInvalidInput)
	}
	return s.repo.GetShipment(ctx, sc, normID)
}

// CreateShipment validates the order and integration, persists an idempotent pending shipment,
// calls the carrier adapter, and updates order fulfillment ONLY on verified success.
func (s *Service) CreateShipment(ctx context.Context, sc middleware.StoreContext, orderID string, input CreateShipmentInput) (Shipment, bool, error) {
	normOrderID, ok := normalizeUUID(orderID)
	if !ok {
		return Shipment{}, false, fmt.Errorf("%w: valid order id is required", ErrInvalidInput)
	}
	normIntID, ok := normalizeUUID(input.IntegrationID)
	if !ok {
		return Shipment{}, false, fmt.Errorf("%w: valid integration_id is required", ErrInvalidInput)
	}
	rawIdemp := strings.TrimSpace(input.IdempotencyKey)
	if rawIdemp == "" {
		// Active-aware attempt key:
		// - While an active shipment exists for (order, integration), return it idempotently (prevents double clicks).
		// - When the latest attempt is creation_failed or cancelled, derive a monotonic attempt key so
		//   legitimate retry/replacement works while preserving the UNIQUE (store_id, idempotency_key_hash) constraint.
		latest, count, lErr := s.repo.GetLatestShipmentAttempt(ctx, sc, normOrderID, normIntID)
		if lErr != nil {
			return Shipment{}, false, lErr
		}
		if latest != nil && latest.Status != StatusCreationFailed && latest.Status != StatusCancelled {
			return *latest, false, nil
		}
		if count > 0 {
			rawIdemp = fmt.Sprintf("order:%s:integration:%s:attempt:%d", normOrderID, normIntID, count+1)
		} else {
			rawIdemp = fmt.Sprintf("order:%s:integration:%s", normOrderID, normIntID)
		}
	}
	if len(rawIdemp) > maxIdempotencyKeyLen {
		return Shipment{}, false, fmt.Errorf("%w: idempotency_key too long", ErrInvalidInput)
	}

	di, provider, client, err := s.buildClientForIntegration(ctx, sc, normIntID, true)
	if err != nil {
		return Shipment{}, false, err
	}
	creator, ok := client.(ShipmentCreator)
	if !ok || !provider.Info().Capabilities.CreateShipment {
		return Shipment{}, false, fmt.Errorf("%w: %s does not support shipment creation", ErrUnsupportedOp, provider.Info().Name)
	}

	snap, err := s.repo.GetOrderDeliverySnapshot(ctx, sc, normOrderID)
	if err != nil {
		return Shipment{}, false, err
	}
	if err := validateOrderForShipment(snap); err != nil {
		return Shipment{}, false, err
	}

	codStatus := CODStatusNotApplicable
	if snap.IsCOD {
		codStatus, err = EvaluateCODStatus(snap.CODAmountDue, "", "", provider.Info().Capabilities.CODCollectionTrack)
		if err != nil {
			return Shipment{}, false, err
		}
	}

	shipmentID, err := stores.NewUUIDv4()
	if err != nil {
		return Shipment{}, false, err
	}
	idempHash := sha256Hex(rawIdemp)
	pending, inserted, err := s.repo.CreateOrGetPendingShipment(ctx, sc, CreateShipmentParams{
		ID:                 shipmentID,
		OrderID:            snap.OrderID,
		IntegrationID:      di.ID,
		ProviderID:         di.ProviderID,
		IdempotencyKeyHash: idempHash,
		CurrencyCode:       snap.CurrencyCode,
		CODExpectedAmount:  snap.CODAmountDue,
		CODStatus:          codStatus,
	})
	if err != nil {
		return Shipment{}, false, err
	}
	if !inserted {
		// Safe idempotent replay — never call the carrier again for an existing fulfillment operation.
		return pending, false, nil
	}

	start := s.now()
	res, callErr := creator.CreateShipment(ctx, CreateShipmentRequest{
		IdempotencyKey: rawIdemp,
		OrderID:        snap.OrderID,
		OrderNumber:    snap.OrderNumber,
		RecipientName:  snap.CustomerName,
		RecipientPhone: snap.CustomerPhone,
		AddressLine1:   snap.AddressLine1,
		AddressLine2:   snap.AddressLine2,
		City:           snap.City,
		StateRegion:    snap.StateRegion,
		PostalCode:     snap.PostalCode,
		CountryCode:    snap.CountryCode,
		Instructions:   snap.Instructions,
		CurrencyCode:   snap.CurrencyCode,
		IsCOD:          snap.IsCOD,
		CODAmount:      snap.CODAmountDue,
		ItemsSummary:   snap.ItemsSummary,
		ItemCount:      snap.ItemCount,
	})
	dur := s.now().Sub(start)

	if callErr != nil {
		if s.observer != nil {
			s.observer.ObserveDeliveryShipment(di.ProviderID, "failed", dur)
		}
		failed, _ := s.repo.MarkShipmentCreationFailed(ctx, sc, pending.ID, callErr.Error())
		if errors.Is(callErr, ErrProviderTransient) {
			return failed, true, fmt.Errorf("%w: %s", ErrProviderTransient, SanitizeError(callErr.Error()))
		}
		return failed, true, fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(callErr.Error()))
	}

	normStatus := res.NormalizedStatus
	if normStatus == "" {
		normStatus = StatusCreated
	}
	if _, err := normalizeShipmentStatus(normStatus); err != nil {
		normStatus = StatusCreated
	}

	finalized, err := s.repo.FinalizeShipmentCreation(ctx, sc, FinalizeShipmentCreationParams{
		ShipmentID:         pending.ID,
		OrderID:            snap.OrderID,
		ExternalShipmentID: res.ExternalShipmentID,
		TrackingNumber:     res.TrackingNumber,
		ProviderStatus:     res.ProviderStatus,
		NormalizedStatus:   normStatus,
		ShippingFee:        res.ShippingFee,
		LabelURL:           res.LabelURL,
		LabelContentType:   res.LabelContentType,
		CarrierDisplayName: provider.Info().Name,
		OccurredAt:         res.OccurredAt,
	})
	if s.observer != nil {
		outcome := "ok"
		if err != nil {
			outcome = "persist_error"
		}
		s.observer.ObserveDeliveryShipment(di.ProviderID, outcome, dur)
	}
	return finalized, true, err
}

// TrackShipment synchronizes shipment status and optional COD collection/remittance from the carrier.
func (s *Service) TrackShipment(ctx context.Context, sc middleware.StoreContext, shipmentID string) (Shipment, error) {
	normID, ok := normalizeUUID(shipmentID)
	if !ok {
		return Shipment{}, fmt.Errorf("%w: valid shipment id is required", ErrInvalidInput)
	}
	sh, err := s.repo.GetShipment(ctx, sc, normID)
	if err != nil {
		return Shipment{}, err
	}
	_, provider, client, err := s.buildClientForIntegration(ctx, sc, sh.IntegrationID, true)
	if err != nil {
		return Shipment{}, err
	}
	tracker, ok := client.(ShipmentTracker)
	if !ok || !provider.Info().Capabilities.TrackShipment {
		return Shipment{}, fmt.Errorf("%w: %s does not support active tracking", ErrUnsupportedOp, provider.Info().Name)
	}
	trk := ""
	if sh.TrackingNumber != nil {
		trk = *sh.TrackingNumber
	}
	extID := ""
	if sh.ExternalShipmentID != nil {
		extID = *sh.ExternalShipmentID
	}

	snap, err := tracker.TrackShipment(ctx, trk, extID)
	if err != nil {
		if s.observer != nil {
			s.observer.ObserveDeliveryTrackingSyncFailure(sh.ProviderID)
		}
		return Shipment{}, fmt.Errorf("%w: %s", classifyProviderErr(err), SanitizeError(err.Error()))
	}

	codStatus := ""
	if snap.CODCollectedAmount != "" || snap.CODRemittedAmount != "" {
		codStatus, _ = EvaluateCODStatus(sh.CODExpectedAmount, snap.CODCollectedAmount, snap.CODRemittedAmount, provider.Info().Capabilities.CODCollectionTrack)
	}
	if snap.CODStatus != "" {
		if nc, nErr := normalizeCODStatus(snap.CODStatus); nErr == nil {
			codStatus = nc
		}
	}

	evType := EventTypeForStatus(snap.NormalizedStatus)
	updated, _, err := s.repo.ApplyShipmentEvent(ctx, sc, ApplyShipmentEventParams{
		ShipmentID:         sh.ID,
		EventType:          evType,
		ProviderStatus:     snap.ProviderStatus,
		NormalizedStatus:   snap.NormalizedStatus,
		Source:             SourceTrackingSync,
		Message:            "Tracking refreshed from carrier",
		ShippingFee:        snap.ShippingFee,
		CODCollectedAmount: snap.CODCollectedAmount,
		CODRemittedAmount:  snap.CODRemittedAmount,
		CODStatus:          codStatus,
		OccurredAt:         snap.SyncedAt,
		SyncOrder:          true,
		CarrierDisplayName: provider.Info().Name,
	})
	return updated, err
}

// GetLabel fetches or refreshes a carrier shipping label when supported.
func (s *Service) GetLabel(ctx context.Context, sc middleware.StoreContext, shipmentID string) (LabelResult, error) {
	normID, ok := normalizeUUID(shipmentID)
	if !ok {
		return LabelResult{}, fmt.Errorf("%w: valid shipment id is required", ErrInvalidInput)
	}
	sh, err := s.repo.GetShipment(ctx, sc, normID)
	if err != nil {
		return LabelResult{}, err
	}
	if sh.LabelURL != nil && *sh.LabelURL != "" {
		ct := ""
		if sh.LabelContentType != nil {
			ct = *sh.LabelContentType
		}
		return LabelResult{URL: *sh.LabelURL, ContentType: ct}, nil
	}
	_, provider, client, err := s.buildClientForIntegration(ctx, sc, sh.IntegrationID, true)
	if err != nil {
		return LabelResult{}, err
	}
	fetcher, ok := client.(LabelFetcher)
	if !ok || !provider.Info().Capabilities.GetLabel {
		return LabelResult{}, fmt.Errorf("%w: %s does not support label retrieval", ErrUnsupportedOp, provider.Info().Name)
	}
	extID := ""
	if sh.ExternalShipmentID != nil {
		extID = *sh.ExternalShipmentID
	}
	res, err := fetcher.GetLabel(ctx, extID)
	if err != nil {
		return LabelResult{}, fmt.Errorf("%w: %s", classifyProviderErr(err), SanitizeError(err.Error()))
	}
	if res.URL != "" {
		_, _ = s.repo.UpdateShipmentLabel(ctx, sc, sh.ID, res.URL, res.ContentType)
	}
	return res, nil
}

// CancelShipment cancels an eligible pre-pickup shipment with the carrier when supported.
func (s *Service) CancelShipment(ctx context.Context, sc middleware.StoreContext, shipmentID, reason string) (Shipment, error) {
	normID, ok := normalizeUUID(shipmentID)
	if !ok {
		return Shipment{}, fmt.Errorf("%w: valid shipment id is required", ErrInvalidInput)
	}
	sh, err := s.repo.GetShipment(ctx, sc, normID)
	if err != nil {
		return Shipment{}, err
	}
	if !CanAdvanceStatus(sh.Status, StatusCancelled) {
		return Shipment{}, fmt.Errorf("%w: shipment in status %s cannot be cancelled", ErrConflict, sh.Status)
	}
	_, provider, client, err := s.buildClientForIntegration(ctx, sc, sh.IntegrationID, true)
	if err != nil {
		return Shipment{}, err
	}
	canceller, ok := client.(ShipmentCanceller)
	if !ok || !provider.Info().Capabilities.CancelShipment {
		return Shipment{}, fmt.Errorf("%w: %s does not support shipment cancellation", ErrUnsupportedOp, provider.Info().Name)
	}
	extID := ""
	if sh.ExternalShipmentID != nil {
		extID = *sh.ExternalShipmentID
	}
	if err := canceller.CancelShipment(ctx, extID, strings.TrimSpace(reason)); err != nil {
		return Shipment{}, fmt.Errorf("%w: %s", classifyProviderErr(err), SanitizeError(err.Error()))
	}
	updated, _, err := s.repo.ApplyShipmentEvent(ctx, sc, ApplyShipmentEventParams{
		ShipmentID:         sh.ID,
		EventType:          EventCancelled,
		NormalizedStatus:   StatusCancelled,
		ProviderStatus:     "cancelled",
		Source:             SourceMerchant,
		Message:            SanitizeError(reason),
		OccurredAt:         s.now(),
		SyncOrder:          false,
		CarrierDisplayName: provider.Info().Name,
	})
	return updated, err
}

// ProcessWebhook resolves the integration safely via SECURITY DEFINER, verifies the provider's
// signature strictly, deduplicates events, and guards against out-of-order regressions.
func (s *Service) ProcessWebhook(ctx context.Context, providerID, integrationID, signingSecret string, req WebhookRequest) (int, error) {
	normIntID, ok := normalizeUUID(integrationID)
	if !ok {
		return 0, fmt.Errorf("%w: invalid integration id", ErrInvalidInput)
	}
	provider, err := s.registry.Get(providerID)
	if err != nil {
		return 0, err
	}
	info := provider.Info()
	if !info.Implemented || !info.Capabilities.Webhooks {
		return 0, fmt.Errorf("%w: %s webhooks are not available", ErrUnsupportedOp, info.Name)
	}
	verifier, ok := provider.(WebhookVerifier)
	if !ok {
		return 0, fmt.Errorf("%w: %s does not implement webhook verification", ErrUnsupportedOp, info.Name)
	}

	target, err := s.repo.ResolveIntegrationForWebhook(ctx, info.ID, normIntID)
	if err != nil {
		if s.observer != nil {
			s.observer.ObserveDeliveryWebhook(info.ID, "not_found")
		}
		return 0, err
	}
	sc := middleware.StoreContext{
		TenantID: target.TenantID,
		StoreID:  target.StoreID,
	}

	if strings.TrimSpace(signingSecret) == "" {
		di, gErr := s.repo.GetIntegration(ctx, sc, target.IntegrationID)
		if gErr != nil {
			return 0, gErr
		}
		plain, oErr := s.sealer.Open(di.CredentialsCipher, integrationAAD(sc.TenantID, sc.StoreID, di.ID))
		if oErr != nil {
			return 0, ErrInvalidSignature
		}
		var creds map[string]string
		if jErr := json.Unmarshal(plain, &creds); jErr == nil {
			signingSecret = strings.TrimSpace(creds["webhook_secret"])
		}
	}

	if strings.TrimSpace(signingSecret) == "" {
		if s.observer != nil {
			s.observer.ObserveDeliveryWebhook(info.ID, "missing_secret")
		}
		return 0, fmt.Errorf("%w: webhook signing secret not configured", ErrInvalidSignature)
	}

	events, err := verifier.VerifyAndParseWebhook(ctx, req, signingSecret)
	if err != nil {
		if s.observer != nil {
			s.observer.ObserveDeliveryWebhook(info.ID, "invalid_signature")
		}
		return 0, fmt.Errorf("%w: %s", ErrInvalidSignature, SanitizeError(err.Error()))
	}

	applied := 0
	for _, ev := range events {
		sh, fErr := s.repo.GetShipmentByExternalOrTracking(ctx, sc, target.IntegrationID, ev.ExternalShipmentID, ev.TrackingNumber)
		if fErr != nil {
			continue
		}
		codStatus := ""
		if ev.CODCollectedAmount != "" || ev.CODRemittedAmount != "" {
			codStatus, _ = EvaluateCODStatus(sh.CODExpectedAmount, ev.CODCollectedAmount, ev.CODRemittedAmount, info.Capabilities.CODCollectionTrack)
		}
		evType := ev.EventType
		if evType == "" {
			if codStatus == CODStatusRemitted {
				evType = EventCODRemitted
			} else if codStatus == CODStatusDiscrepancy {
				evType = EventCODDiscrepancy
			} else if codStatus == CODStatusCollected {
				evType = EventCODCollected
			} else {
				evType = EventTypeForStatus(ev.NormalizedStatus)
			}
		}
		_, inserted, aErr := s.repo.ApplyShipmentEvent(ctx, sc, ApplyShipmentEventParams{
			ShipmentID:         sh.ID,
			EventType:          evType,
			ProviderEventID:    ev.ProviderEventID,
			ProviderStatus:     ev.ProviderStatus,
			NormalizedStatus:   ev.NormalizedStatus,
			Source:             SourceWebhook,
			Message:            ev.Message,
			Metadata:           ev.SafeMetadata,
			CODCollectedAmount: ev.CODCollectedAmount,
			CODRemittedAmount:  ev.CODRemittedAmount,
			CODStatus:          codStatus,
			OccurredAt:         ev.OccurredAt,
			SyncOrder:          true,
			CarrierDisplayName: info.Name,
		})
		if aErr != nil {
			if s.observer != nil {
				s.observer.ObserveDeliveryWebhook(info.ID, "error")
			}
			return applied, aErr
		}
		if inserted {
			applied++
		}
	}
	if s.observer != nil {
		s.observer.ObserveDeliveryWebhook(info.ID, "ok")
	}
	return applied, nil
}

// ReconcileShipmentCOD records a merchant-verified carrier COD collection or remittance
// (supports cumulative "set" or additive partial "add" deltas) with an immutable audit event.
// Does NOT insert rows into the customer payment_transactions ledger.
func (s *Service) ReconcileShipmentCOD(ctx context.Context, sc middleware.StoreContext, shipmentID string, input CODReconciliationInput) (Shipment, bool, error) {
	normID, ok := normalizeUUID(shipmentID)
	if !ok {
		return Shipment{}, false, fmt.Errorf("%w: valid shipment id is required", ErrInvalidInput)
	}
	sh, err := s.repo.GetShipment(ctx, sc, normID)
	if err != nil {
		return Shipment{}, false, err
	}
	expMinor, err := parseMoneyMinor(sh.CODExpectedAmount)
	if err != nil {
		return Shipment{}, false, err
	}
	if expMinor == 0 {
		return Shipment{}, false, fmt.Errorf("%w: shipment has no expected COD amount", ErrConflict)
	}
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	if mode == "" {
		mode = "add"
	}
	if mode != "add" && mode != "set" {
		return Shipment{}, false, fmt.Errorf("%w: mode must be add or set", ErrInvalidInput)
	}
	colIn := strings.TrimSpace(input.CollectedAmount)
	remIn := strings.TrimSpace(input.RemittedAmount)
	if colIn == "" && remIn == "" {
		return Shipment{}, false, fmt.Errorf("%w: collected_amount or remitted_amount is required", ErrInvalidInput)
	}

	curColMinor := int64(0)
	if sh.CODCollectedAmount != nil {
		curColMinor, err = parseMoneyMinor(*sh.CODCollectedAmount)
		if err != nil {
			return Shipment{}, false, err
		}
	}
	curRemMinor := int64(0)
	if sh.CODRemittedAmount != nil {
		curRemMinor, err = parseMoneyMinor(*sh.CODRemittedAmount)
		if err != nil {
			return Shipment{}, false, err
		}
	}

	nextColStr := ""
	if colIn != "" {
		d, pErr := parseMoneyMinor(colIn)
		if pErr != nil {
			return Shipment{}, false, pErr
		}
		if mode == "add" {
			nextColStr = formatMoneyMinor(curColMinor + d)
		} else {
			nextColStr = formatMoneyMinor(d)
		}
	} else if sh.CODCollectedAmount != nil {
		nextColStr = formatMoneyMinor(curColMinor)
	}

	nextRemStr := ""
	if remIn != "" {
		d, pErr := parseMoneyMinor(remIn)
		if pErr != nil {
			return Shipment{}, false, pErr
		}
		if mode == "add" {
			nextRemStr = formatMoneyMinor(curRemMinor + d)
		} else {
			nextRemStr = formatMoneyMinor(d)
		}
	} else if sh.CODRemittedAmount != nil {
		nextRemStr = formatMoneyMinor(curRemMinor)
	}

	nextCODStatus, err := EvaluateCODStatus(sh.CODExpectedAmount, nextColStr, nextRemStr, true)
	if err != nil {
		return Shipment{}, false, err
	}
	evType := EventCODCollected
	if nextCODStatus == CODStatusRemitted {
		evType = EventCODRemitted
	} else if nextCODStatus == CODStatusDiscrepancy {
		evType = EventCODDiscrepancy
	} else if remIn != "" {
		evType = EventCODRemitted
	}

	msg := strings.TrimSpace(input.Note)
	if msg == "" {
		msg = fmt.Sprintf("Manual COD reconciliation (%s)", mode)
	}
	return s.repo.ApplyShipmentEvent(ctx, sc, ApplyShipmentEventParams{
		ShipmentID:         sh.ID,
		EventType:          evType,
		ProviderEventID:    strings.TrimSpace(input.EventReference),
		ProviderStatus:     sh.ProviderStatus,
		Source:             SourceMerchant,
		Message:            msg,
		Metadata:           map[string]any{"mode": mode, "collected_total": nextColStr, "remitted_total": nextRemStr},
		CODCollectedAmount: nextColStr,
		CODRemittedAmount:  nextRemStr,
		CODStatus:          nextCODStatus,
		OccurredAt:         s.now(),
		SyncOrder:          false,
	})
}

func (s *Service) buildClientForIntegration(ctx context.Context, sc middleware.StoreContext, integrationID string, requireEnabled bool) (DeliveryIntegration, Provider, Client, error) {
	di, err := s.repo.GetIntegration(ctx, sc, integrationID)
	if err != nil {
		return DeliveryIntegration{}, nil, nil, err
	}
	if requireEnabled && !di.Enabled {
		return DeliveryIntegration{}, nil, nil, fmt.Errorf("%w: delivery integration is disabled", ErrConflict)
	}
	if !di.CredentialsPresent {
		return DeliveryIntegration{}, nil, nil, fmt.Errorf("%w: delivery integration has no credentials configured", ErrConflict)
	}
	provider, err := s.registry.Get(di.ProviderID)
	if err != nil {
		return DeliveryIntegration{}, nil, nil, err
	}
	if !provider.Info().Implemented {
		return DeliveryIntegration{}, nil, nil, ErrProviderUnavailable
	}
	plain, err := s.sealer.Open(di.CredentialsCipher, integrationAAD(sc.TenantID, sc.StoreID, di.ID))
	if err != nil {
		if errors.Is(err, crypto.ErrEncryptionUnavailable) {
			return DeliveryIntegration{}, nil, nil, ErrEncryptionMissing
		}
		return DeliveryIntegration{}, nil, nil, err
	}
	var creds map[string]string
	if err := json.Unmarshal(plain, &creds); err != nil {
		return DeliveryIntegration{}, nil, nil, fmt.Errorf("delivery: invalid decrypted credential format: %w", err)
	}
	client, err := provider.NewClient(ProviderClientConfig{
		IntegrationID: di.ID,
		TenantID:      sc.TenantID,
		StoreID:       sc.StoreID,
		Credentials:   creds,
		Config:        di.Config,
	})
	if err != nil {
		return DeliveryIntegration{}, nil, nil, err
	}
	return di, provider, client, nil
}

func validateOrderForShipment(snap OrderDeliverySnapshot) error {
	if snap.OrderStatus == "cancelled" || snap.OrderStatus == "delivered" {
		return fmt.Errorf("%w: order in status %s cannot be shipped", ErrOrderIneligible, snap.OrderStatus)
	}
	if strings.TrimSpace(snap.CustomerName) == "" ||
		strings.TrimSpace(snap.CustomerPhone) == "" ||
		strings.TrimSpace(snap.AddressLine1) == "" ||
		strings.TrimSpace(snap.City) == "" ||
		strings.TrimSpace(snap.CountryCode) == "" {
		return fmt.Errorf("%w: order is missing required recipient name, phone, or shipping address", ErrOrderIneligible)
	}
	return nil
}

func classifyProviderErr(err error) error {
	if errors.Is(err, ErrProviderTransient) {
		return ErrProviderTransient
	}
	return ErrProviderPermanent
}
