package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

const integrationSelectCols = `
	id::text, tenant_id::text, store_id::text, provider_id, name,
	COALESCE(credentials_ciphertext, ''), COALESCE(credentials_key_id, ''),
	COALESCE(webhook_secret_hash, ''), config, enabled, connection_status,
	last_tested_at, last_test_succeeded_at, last_error, created_by::text,
	created_at, updated_at`

const shipmentSelectCols = `
	s.id::text, s.tenant_id::text, s.store_id::text, s.order_id::text,
	COALESCE(o.order_number, ''), s.integration_id::text, COALESCE(i.name, ''),
	s.provider_id, s.idempotency_key_hash, s.external_shipment_id, s.tracking_number,
	s.provider_status, s.status, s.currency_code::text, s.shipping_fee::text,
	s.cod_expected_amount::text, s.cod_collected_amount::text, s.cod_remitted_amount::text,
	s.cod_status, s.label_url, s.label_storage_key, s.label_content_type,
	s.locality_id, s.is_fragile, s.allow_open_package, s.exchange_count,
	s.package_notes, s.provider_state_code, s.pickup_batch_id::text,
	s.attempt_count, s.last_error, s.last_synced_at, s.shipped_at, s.delivered_at,
	s.cancelled_at, s.created_by::text, s.created_at, s.updated_at`

// CreateIntegrationParams holds encrypted persistence fields for a new store carrier integration.
type CreateIntegrationParams struct {
	ID                string
	ProviderID        string
	Name              string
	CredentialsCipher string
	CredentialsKeyID  string
	WebhookSecretHash string
	Config            map[string]any
	Enabled           bool
	ConnectionStatus  string
	LastTestedAt      *time.Time
	LastTestOKAt      *time.Time
	LastError         string
}

// UpdateIntegrationParams holds mutable integration fields.
type UpdateIntegrationParams struct {
	Name              *string
	CredentialsCipher *string
	CredentialsKeyID  *string
	WebhookSecretHash *string
	Config            map[string]any
	Enabled           *bool
	ConnectionStatus  *string
}

// CreateShipmentParams holds initial shipment persistence fields before calling carrier.
type CreateShipmentParams struct {
	ID                 string
	OrderID            string
	IntegrationID      string
	ProviderID         string
	IdempotencyKeyHash string
	CurrencyCode       string
	CODExpectedAmount  string
	CODStatus          string
	LocalityID         *int
	IsFragile          bool
	AllowOpenPackage   bool
	ExchangeCount      int
	PackageNotes       string
}

// WebhookIntegrationTarget identifies the owning tenant/store of a signature-verified webhook target.
type WebhookIntegrationTarget struct {
	IntegrationID string
	TenantID      string
	StoreID       string
	ProviderID    string
}

// FinalizeShipmentCreationParams stores the verified carrier creation response.
type FinalizeShipmentCreationParams struct {
	ShipmentID         string
	OrderID            string
	ExternalShipmentID string
	TrackingNumber     string
	ProviderStatus     string
	NormalizedStatus   string
	ShippingFee        string
	LabelURL           string
	LabelContentType   string
	CarrierDisplayName string
	OccurredAt         time.Time
}

// ApplyShipmentEventParams records a status/COD event and optionally updates order fulfillment.
type ApplyShipmentEventParams struct {
	ShipmentID         string
	EventType          string
	ProviderEventID    string
	ProviderStatus     string
	ProviderStateCode  *int
	NormalizedStatus   string
	Source             string
	Message            string
	Metadata           map[string]any
	ShippingFee        string
	CODCollectedAmount string
	CODRemittedAmount  string
	CODStatus          string
	OccurredAt         time.Time
	SyncOrder          bool
	CarrierDisplayName string
}

// Repository defines persistence operations for delivery integrations, shipments, and events.
type Repository interface {
	ListIntegrations(ctx context.Context, sc middleware.StoreContext) ([]DeliveryIntegration, error)
	GetIntegration(ctx context.Context, sc middleware.StoreContext, id string) (DeliveryIntegration, error)
	CreateIntegration(ctx context.Context, sc middleware.StoreContext, p CreateIntegrationParams) (DeliveryIntegration, error)
	UpdateIntegration(ctx context.Context, sc middleware.StoreContext, id string, p UpdateIntegrationParams) (DeliveryIntegration, error)
	RecordConnectionTest(ctx context.Context, sc middleware.StoreContext, id, status, sanitizedErr string, testedAt time.Time, ok bool) (DeliveryIntegration, error)
	DisconnectIntegration(ctx context.Context, sc middleware.StoreContext, id string) (DeliveryIntegration, error)
	DeleteIntegration(ctx context.Context, sc middleware.StoreContext, id string) error
	ResolveIntegrationForWebhook(ctx context.Context, providerID, integrationID string) (WebhookIntegrationTarget, error)

	GetOrderDeliverySnapshot(ctx context.Context, sc middleware.StoreContext, orderID string) (OrderDeliverySnapshot, error)
	GetLatestShipmentAttempt(ctx context.Context, sc middleware.StoreContext, orderID, integrationID string) (*Shipment, int, error)
	CreateOrGetPendingShipment(ctx context.Context, sc middleware.StoreContext, p CreateShipmentParams) (Shipment, bool, error)
	MarkShipmentCreationFailed(ctx context.Context, sc middleware.StoreContext, shipmentID, sanitizedErr string) (Shipment, error)
	FinalizeShipmentCreation(ctx context.Context, sc middleware.StoreContext, p FinalizeShipmentCreationParams) (Shipment, error)
	ApplyShipmentEvent(ctx context.Context, sc middleware.StoreContext, p ApplyShipmentEventParams) (Shipment, bool, error)
	GetShipment(ctx context.Context, sc middleware.StoreContext, id string) (Shipment, error)
	GetShipmentsByIDs(ctx context.Context, sc middleware.StoreContext, ids []string) ([]Shipment, error)
	GetShipmentByExternalOrTracking(ctx context.Context, sc middleware.StoreContext, integrationID, externalID, tracking string) (Shipment, error)
	ListShipments(ctx context.Context, sc middleware.StoreContext, f ListShipmentsFilter) ([]Shipment, PaginationMeta, error)
	UpdateShipmentLabel(ctx context.Context, sc middleware.StoreContext, shipmentID, labelURL, contentType string) (Shipment, error)

	UpsertLocalities(ctx context.Context, providerID string, items []ProviderLocality) (int, error)
	ListLocalities(ctx context.Context, providerID string, f ListLocalitiesFilter) ([]ProviderLocality, *time.Time, error)
	GetLocality(ctx context.Context, providerID string, localityID int) (ProviderLocality, error)

	TryAcquireRateLimit(ctx context.Context, integrationID, bucket string, minInterval time.Duration) (bool, int, error)

	CreatePickupBatch(ctx context.Context, sc middleware.StoreContext, b PickupBatch, shipmentIDs []string) (PickupBatch, error)
	ListPickupBatches(ctx context.Context, sc middleware.StoreContext) ([]PickupBatch, error)
	GetPickupBatch(ctx context.Context, sc middleware.StoreContext, id string) (PickupBatch, error)
	UpdatePickupBatchReceipt(ctx context.Context, sc middleware.StoreContext, id, receiptURL string) (PickupBatch, error)

	ListShipmentsDueForTracking(ctx context.Context, staleAfter time.Duration, limit int) ([]TrackingDueShipment, error)
}

// PostgresRepository implements Repository using pgxpool and transaction-local FORCE RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil || db.Pool() == nil {
		return nil, errors.New("delivery: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
	}
}

func nullIfEmpty(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func scanIntegration(row pgx.Row) (DeliveryIntegration, error) {
	var di DeliveryIntegration
	var cfgBytes []byte
	var cipher, keyID, whHash string
	if err := row.Scan(
		&di.ID, &di.TenantID, &di.StoreID, &di.ProviderID, &di.Name,
		&cipher, &keyID, &whHash, &cfgBytes, &di.Enabled, &di.ConnectionStatus,
		&di.LastTestedAt, &di.LastTestSucceededAt, &di.LastError, &di.CreatedBy,
		&di.CreatedAt, &di.UpdatedAt,
	); err != nil {
		return DeliveryIntegration{}, err
	}
	di.CredentialsCipher = cipher
	di.CredentialsKeyID = keyID
	di.WebhookSecretHash = whHash
	di.CredentialsPresent = cipher != ""
	if di.CredentialsPresent {
		di.CredentialsSummary = "API credentials configured"
	} else {
		di.CredentialsSummary = "Not configured"
	}
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &di.Config)
	}
	if di.Config == nil {
		di.Config = map[string]any{}
	}
	return di, nil
}

func scanShipment(row pgx.Row) (Shipment, error) {
	var s Shipment
	if err := row.Scan(
		&s.ID, &s.TenantID, &s.StoreID, &s.OrderID,
		&s.OrderNumber, &s.IntegrationID, &s.IntegrationName,
		&s.ProviderID, &s.IdempotencyKeyHash, &s.ExternalShipmentID, &s.TrackingNumber,
		&s.ProviderStatus, &s.Status, &s.CurrencyCode, &s.ShippingFee,
		&s.CODExpectedAmount, &s.CODCollectedAmount, &s.CODRemittedAmount,
		&s.CODStatus, &s.LabelURL, &s.LabelStorageKey, &s.LabelContentType,
		&s.LocalityID, &s.IsFragile, &s.AllowOpenPackage, &s.ExchangeCount,
		&s.PackageNotes, &s.ProviderStateCode, &s.PickupBatchID,
		&s.AttemptCount, &s.LastError, &s.LastSyncedAt, &s.ShippedAt, &s.DeliveredAt,
		&s.CancelledAt, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
	); err != nil {
		return Shipment{}, err
	}
	if s.Status == StatusPendingCreation && time.Since(s.UpdatedAt) >= StalePendingReconciliationAge {
		s.NeedsReconciliation = true
	}
	return s, nil
}

func scanShipmentEvent(row pgx.Row) (ShipmentEvent, error) {
	var ev ShipmentEvent
	var metaBytes []byte
	if err := row.Scan(
		&ev.ID, &ev.TenantID, &ev.StoreID, &ev.ShipmentID,
		&ev.EventType, &ev.NormalizedStatus, &ev.ProviderStatus, &ev.ProviderEventID,
		&ev.Source, &ev.Message, &metaBytes, &ev.OccurredAt, &ev.CreatedAt,
	); err != nil {
		return ShipmentEvent{}, err
	}
	if len(metaBytes) > 0 {
		_ = json.Unmarshal(metaBytes, &ev.Metadata)
	}
	if ev.Metadata == nil {
		ev.Metadata = map[string]any{}
	}
	return ev, nil
}

func (r *PostgresRepository) ListIntegrations(ctx context.Context, sc middleware.StoreContext) ([]DeliveryIntegration, error) {
	out := []DeliveryIntegration{}
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT `+integrationSelectCols+`
			FROM public.store_delivery_integrations
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid
			ORDER BY created_at DESC, id DESC`,
			sc.TenantID, sc.StoreID,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			di, sErr := scanIntegration(rows)
			if sErr != nil {
				return sErr
			}
			out = append(out, di)
		}
		return rows.Err()
	})
	return out, err
}

func (r *PostgresRepository) GetIntegration(ctx context.Context, sc middleware.StoreContext, id string) (DeliveryIntegration, error) {
	var out DeliveryIntegration
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		di, qErr := scanIntegration(tx.QueryRow(ctx, `
			SELECT `+integrationSelectCols+`
			FROM public.store_delivery_integrations
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			id, sc.TenantID, sc.StoreID,
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		out = di
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreateIntegration(ctx context.Context, sc middleware.StoreContext, p CreateIntegrationParams) (DeliveryIntegration, error) {
	cfgBytes, err := json.Marshal(p.Config)
	if err != nil {
		return DeliveryIntegration{}, err
	}
	var out DeliveryIntegration
	err = r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		di, qErr := scanIntegration(tx.QueryRow(ctx, `
			INSERT INTO public.store_delivery_integrations (
				id, tenant_id, store_id, provider_id, name,
				credentials_ciphertext, credentials_key_id, webhook_secret_hash,
				config, enabled, connection_status,
				last_tested_at, last_test_succeeded_at, last_error, created_by
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5,
				$6, $7, $8,
				$9::jsonb, $10, $11,
				$12, $13, $14, $15::uuid
			)
			RETURNING `+integrationSelectCols,
			p.ID, sc.TenantID, sc.StoreID, p.ProviderID, p.Name,
			nullIfEmpty(p.CredentialsCipher), nullIfEmpty(p.CredentialsKeyID), nullIfEmpty(p.WebhookSecretHash),
			cfgBytes, p.Enabled, p.ConnectionStatus,
			p.LastTestedAt, p.LastTestOKAt, SanitizeError(p.LastError), nullIfEmpty(sc.UserID),
		))
		if qErr != nil {
			return qErr
		}
		out = di
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdateIntegration(ctx context.Context, sc middleware.StoreContext, id string, p UpdateIntegrationParams) (DeliveryIntegration, error) {
	var out DeliveryIntegration
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, qErr := scanIntegration(tx.QueryRow(ctx, `
			SELECT `+integrationSelectCols+`
			FROM public.store_delivery_integrations
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			FOR UPDATE`,
			id, sc.TenantID, sc.StoreID,
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		nextName := current.Name
		if p.Name != nil {
			nextName = *p.Name
		}
		nextCipher := current.CredentialsCipher
		nextKeyID := current.CredentialsKeyID
		nextStatus := current.ConnectionStatus
		if p.CredentialsCipher != nil && p.CredentialsKeyID != nil {
			nextCipher = *p.CredentialsCipher
			nextKeyID = *p.CredentialsKeyID
			nextStatus = ConnectionUntested
		}
		nextWH := current.WebhookSecretHash
		if p.WebhookSecretHash != nil {
			nextWH = *p.WebhookSecretHash
		}
		nextCfg := current.Config
		if p.Config != nil {
			nextCfg = p.Config
		}
		cfgBytes, mErr := json.Marshal(nextCfg)
		if mErr != nil {
			return mErr
		}
		nextEnabled := current.Enabled
		if p.Enabled != nil {
			nextEnabled = *p.Enabled
		}
		if p.ConnectionStatus != nil {
			nextStatus = *p.ConnectionStatus
		}

		updated, uErr := scanIntegration(tx.QueryRow(ctx, `
			UPDATE public.store_delivery_integrations
			SET name = $4,
			    credentials_ciphertext = $5,
			    credentials_key_id = $6,
			    webhook_secret_hash = $7,
			    config = $8::jsonb,
			    enabled = $9,
			    connection_status = $10,
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			RETURNING `+integrationSelectCols,
			id, sc.TenantID, sc.StoreID,
			nextName, nullIfEmpty(nextCipher), nullIfEmpty(nextKeyID),
			nullIfEmpty(nextWH), cfgBytes, nextEnabled, nextStatus,
		))
		if uErr != nil {
			return uErr
		}
		out = updated
		return nil
	})
	return out, err
}

func (r *PostgresRepository) RecordConnectionTest(ctx context.Context, sc middleware.StoreContext, id, status, sanitizedErr string, testedAt time.Time, ok bool) (DeliveryIntegration, error) {
	var out DeliveryIntegration
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var okAt any
		if ok {
			okAt = testedAt
		}
		di, qErr := scanIntegration(tx.QueryRow(ctx, `
			UPDATE public.store_delivery_integrations
			SET connection_status = $4,
			    last_tested_at = $5,
			    last_test_succeeded_at = COALESCE($6, last_test_succeeded_at),
			    last_error = $7,
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			RETURNING `+integrationSelectCols,
			id, sc.TenantID, sc.StoreID, status, testedAt, okAt, SanitizeError(sanitizedErr),
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		out = di
		return nil
	})
	return out, err
}

func (r *PostgresRepository) DisconnectIntegration(ctx context.Context, sc middleware.StoreContext, id string) (DeliveryIntegration, error) {
	var out DeliveryIntegration
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		di, qErr := scanIntegration(tx.QueryRow(ctx, `
			UPDATE public.store_delivery_integrations
			SET credentials_ciphertext = NULL,
			    credentials_key_id = NULL,
			    webhook_secret_hash = NULL,
			    enabled = FALSE,
			    connection_status = 'disconnected',
			    last_error = '',
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			RETURNING `+integrationSelectCols,
			id, sc.TenantID, sc.StoreID,
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		out = di
		return nil
	})
	return out, err
}

func (r *PostgresRepository) DeleteIntegration(ctx context.Context, sc middleware.StoreContext, id string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var hasShipments bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM public.shipments
				WHERE tenant_id = $1::uuid AND store_id = $2::uuid AND integration_id = $3::uuid
			)`, sc.TenantID, sc.StoreID, id).Scan(&hasShipments); err != nil {
			return err
		}
		if hasShipments {
			return fmt.Errorf("%w: integration has shipment history; disconnect it instead of deleting", ErrConflict)
		}
		tag, err := tx.Exec(ctx, `
			DELETE FROM public.store_delivery_integrations
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			id, sc.TenantID, sc.StoreID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *PostgresRepository) ResolveIntegrationForWebhook(ctx context.Context, providerID, integrationID string) (WebhookIntegrationTarget, error) {
	var t WebhookIntegrationTarget
	err := r.db.Pool().QueryRow(ctx, `
		SELECT integration_id::text, tenant_id::text, store_id::text, provider_id
		FROM public.resolve_delivery_integration_for_webhook($1, $2::uuid)`,
		providerID, integrationID,
	).Scan(&t.IntegrationID, &t.TenantID, &t.StoreID, &t.ProviderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return WebhookIntegrationTarget{}, ErrNotFound
		}
		return WebhookIntegrationTarget{}, err
	}
	return t, nil
}

func (r *PostgresRepository) GetOrderDeliverySnapshot(ctx context.Context, sc middleware.StoreContext, orderID string) (OrderDeliverySnapshot, error) {
	var snap OrderDeliverySnapshot
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var grandTotalStr string
		err := tx.QueryRow(ctx, `
			SELECT o.id::text, o.order_number, o.order_status, o.fulfillment_status, o.payment_status,
			       o.customer_name, o.customer_phone, o.currency_code::text,
			       o.shipping_total::text, o.grand_total::text,
			       COALESCE(a.line1, ''), COALESCE(a.line2, ''), COALESCE(a.city, ''),
			       COALESCE(a.state_region, ''), COALESCE(a.postal_code, ''),
			       COALESCE(a.country_code::text, ''), COALESCE(a.instructions, '')
			FROM public.orders o
			LEFT JOIN public.order_addresses a
			  ON a.tenant_id = o.tenant_id AND a.store_id = o.store_id
			 AND a.order_id = o.id AND a.address_type = 'shipping'
			WHERE o.id = $1::uuid AND o.tenant_id = $2::uuid AND o.store_id = $3::uuid`,
			orderID, sc.TenantID, sc.StoreID,
		).Scan(
			&snap.OrderID, &snap.OrderNumber, &snap.OrderStatus, &snap.FulfillmentStatus, &snap.PaymentStatus,
			&snap.CustomerName, &snap.CustomerPhone, &snap.CurrencyCode,
			&snap.ShippingTotal, &grandTotalStr,
			&snap.AddressLine1, &snap.AddressLine2, &snap.City,
			&snap.StateRegion, &snap.PostalCode, &snap.CountryCode, &snap.Instructions,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		snap.GrandTotal = grandTotalStr

		// Item summary (no customer PII).
		var itemCount int
		var summary string
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(SUM(quantity), 0)::int,
			       COALESCE(string_agg(product_name || ' x' || quantity::text, ', ' ORDER BY created_at ASC), '')
			FROM public.order_items
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid AND order_id = $3::uuid`,
			sc.TenantID, sc.StoreID, orderID,
		).Scan(&itemCount, &summary); err != nil {
			return err
		}
		snap.ItemCount = itemCount
		if len(summary) > 240 {
			summary = summary[:240]
		}
		snap.ItemsSummary = summary

		// Derive authoritative COD expectation strictly from server payment rows (never client input).
		var hasActiveCOD bool
		var paidTotalMinor int64
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM public.payments
				WHERE tenant_id = $1::uuid AND store_id = $2::uuid AND order_id = $3::uuid
				  AND payment_method = 'cod' AND status NOT IN ('failed', 'cancelled')
			)`, sc.TenantID, sc.StoreID, orderID,
		).Scan(&hasActiveCOD); err != nil {
			return err
		}
		var paidStr string
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(SUM(GREATEST(amount - refunded_amount, 0)), 0)::numeric(12,2)::text
			FROM public.payments
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid AND order_id = $3::uuid
			  AND status IN ('paid', 'partially_refunded')`,
			sc.TenantID, sc.StoreID, orderID,
		).Scan(&paidStr); err != nil {
			return err
		}
		paidTotalMinor, err = parseMoneyMinor(paidStr)
		if err != nil {
			return err
		}
		grandMinor, err := parseMoneyMinor(grandTotalStr)
		if err != nil {
			return err
		}
		dueMinor := grandMinor - paidTotalMinor
		if dueMinor < 0 {
			dueMinor = 0
		}
		if hasActiveCOD && dueMinor > 0 && snap.PaymentStatus != "paid" {
			snap.IsCOD = true
			snap.CODAmountDue = formatMoneyMinor(dueMinor)
		} else {
			snap.IsCOD = false
			snap.CODAmountDue = "0.00"
		}
		return nil
	})
	return snap, err
}

func (r *PostgresRepository) GetLatestShipmentAttempt(ctx context.Context, sc middleware.StoreContext, orderID, integrationID string) (*Shipment, int, error) {
	var latest *Shipment
	var total int
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.shipments
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid
			  AND order_id = $3::uuid AND integration_id = $4::uuid`,
			sc.TenantID, sc.StoreID, orderID, integrationID,
		).Scan(&total); err != nil {
			return err
		}
		if total == 0 {
			return nil
		}
		s, qErr := scanShipment(tx.QueryRow(ctx, `
			SELECT `+shipmentSelectCols+`
			FROM public.shipments s
			LEFT JOIN public.orders o ON o.id = s.order_id AND o.tenant_id = s.tenant_id AND o.store_id = s.store_id
			LEFT JOIN public.store_delivery_integrations i ON i.id = s.integration_id AND i.tenant_id = s.tenant_id AND i.store_id = s.store_id
			WHERE s.tenant_id = $1::uuid AND s.store_id = $2::uuid
			  AND s.order_id = $3::uuid AND s.integration_id = $4::uuid
			ORDER BY s.created_at DESC, s.id DESC
			LIMIT 1`,
			sc.TenantID, sc.StoreID, orderID, integrationID,
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return nil
			}
			return qErr
		}
		latest = &s
		return nil
	})
	return latest, total, err
}

func (r *PostgresRepository) CreateOrGetPendingShipment(ctx context.Context, sc middleware.StoreContext, p CreateShipmentParams) (Shipment, bool, error) {
	var out Shipment
	var inserted bool
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var rowID string
		err := tx.QueryRow(ctx, `
			INSERT INTO public.shipments (
				id, tenant_id, store_id, order_id, integration_id, provider_id,
				idempotency_key_hash, status, currency_code,
				cod_expected_amount, cod_status,
				locality_id, is_fragile, allow_open_package, exchange_count, package_notes,
				attempt_count, created_by
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6,
				$7, 'pending_creation', $8,
				$9::numeric(12,2), $10,
				$11, $12, $13, $14, $15,
				1, $16::uuid
			)
			ON CONFLICT (store_id, idempotency_key_hash) DO NOTHING
			RETURNING id::text`,
			p.ID, sc.TenantID, sc.StoreID, p.OrderID, p.IntegrationID, p.ProviderID,
			p.IdempotencyKeyHash, p.CurrencyCode, p.CODExpectedAmount, p.CODStatus,
			p.LocalityID, p.IsFragile, p.AllowOpenPackage, p.ExchangeCount, SanitizeError(p.PackageNotes),
			nullIfEmpty(sc.UserID),
		).Scan(&rowID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				existing, qErr := scanShipment(tx.QueryRow(ctx, `
					SELECT `+shipmentSelectCols+`
					FROM public.shipments s
					LEFT JOIN public.orders o ON o.id = s.order_id AND o.tenant_id = s.tenant_id AND o.store_id = s.store_id
					LEFT JOIN public.store_delivery_integrations i ON i.id = s.integration_id AND i.tenant_id = s.tenant_id AND i.store_id = s.store_id
					WHERE s.tenant_id = $1::uuid AND s.store_id = $2::uuid AND s.idempotency_key_hash = $3`,
					sc.TenantID, sc.StoreID, p.IdempotencyKeyHash,
				))
				if qErr != nil {
					return qErr
				}
				out = existing
				inserted = false
				return nil
			}
			return err
		}
		created, qErr := loadShipmentWithEventsTx(ctx, tx, sc, rowID)
		if qErr != nil {
			return qErr
		}
		out = created
		inserted = true
		return nil
	})
	return out, inserted, err
}

func (r *PostgresRepository) MarkShipmentCreationFailed(ctx context.Context, sc middleware.StoreContext, shipmentID, sanitizedErr string) (Shipment, error) {
	var out Shipment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		safeErr := SanitizeError(sanitizedErr)
		if _, err := tx.Exec(ctx, `
			UPDATE public.shipments
			SET status = 'creation_failed',
			    last_error = $4,
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			  AND status = 'pending_creation'`,
			shipmentID, sc.TenantID, sc.StoreID, safeErr,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.shipment_events (
				tenant_id, store_id, shipment_id, event_type, normalized_status,
				source, message, occurred_at
			) VALUES ($1::uuid, $2::uuid, $3::uuid, 'shipment_creation_failed', 'creation_failed', 'api', $4, NOW())`,
			sc.TenantID, sc.StoreID, shipmentID, safeErr,
		); err != nil {
			return err
		}
		s, qErr := loadShipmentWithEventsTx(ctx, tx, sc, shipmentID)
		if qErr != nil {
			return qErr
		}
		out = s
		return nil
	})
	return out, err
}

func (r *PostgresRepository) FinalizeShipmentCreation(ctx context.Context, sc middleware.StoreContext, p FinalizeShipmentCreationParams) (Shipment, error) {
	var out Shipment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		occurred := p.OccurredAt
		if occurred.IsZero() {
			occurred = time.Now().UTC()
		}
		status := p.NormalizedStatus
		if status == "" {
			status = StatusCreated
		}
		var feePtr *string
		if strings.TrimSpace(p.ShippingFee) != "" {
			feePtr = &p.ShippingFee
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.shipments
			SET external_shipment_id = $4,
			    tracking_number = $5,
			    provider_status = $6,
			    status = $7::text,
			    shipping_fee = COALESCE($8::numeric(12,2), shipping_fee),
			    label_url = $9,
			    label_content_type = $10,
			    last_error = '',
			    last_synced_at = $11,
			    shipped_at = CASE WHEN $7::text IN ('picked_up','in_transit','out_for_delivery','delivered') THEN COALESCE(shipped_at, $11) ELSE shipped_at END,
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			p.ShipmentID, sc.TenantID, sc.StoreID,
			nullIfEmpty(p.ExternalShipmentID), nullIfEmpty(p.TrackingNumber),
			p.ProviderStatus, status, feePtr,
			nullIfEmpty(p.LabelURL), nullIfEmpty(p.LabelContentType), occurred,
		); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.shipment_events (
				tenant_id, store_id, shipment_id, event_type, normalized_status,
				provider_status, source, message, occurred_at
			) VALUES ($1::uuid, $2::uuid, $3::uuid, 'shipment_created', $4, $5, 'api', 'Shipment created with carrier', $6)`,
			sc.TenantID, sc.StoreID, p.ShipmentID, status, p.ProviderStatus, occurred,
		); err != nil {
			return err
		}

		if p.LabelURL != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.shipment_events (
					tenant_id, store_id, shipment_id, event_type, normalized_status,
					provider_status, source, message, occurred_at
				) VALUES ($1::uuid, $2::uuid, $3::uuid, 'label_generated', 'label_generated', $4, 'api', 'Shipping label available', $5)`,
				sc.TenantID, sc.StoreID, p.ShipmentID, p.ProviderStatus, occurred,
			); err != nil {
				return err
			}
		}

		// Sync tracking reference onto order ONLY after verified carrier response.
		// Do NOT mark order 'shipped' until picked_up/in_transit/delivered unless carrier explicitly reports it.
		if err := syncOrderFromShipmentTx(ctx, tx, sc, p.OrderID, status, p.TrackingNumber, p.CarrierDisplayName, sc.UserID); err != nil {
			return err
		}

		s, qErr := loadShipmentWithEventsTx(ctx, tx, sc, p.ShipmentID)
		if qErr != nil {
			return qErr
		}
		out = s
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ApplyShipmentEvent(ctx context.Context, sc middleware.StoreContext, p ApplyShipmentEventParams) (Shipment, bool, error) {
	var out Shipment
	var inserted bool
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		cur, qErr := scanShipment(tx.QueryRow(ctx, `
			SELECT `+shipmentSelectCols+`
			FROM public.shipments s
			LEFT JOIN public.orders o ON o.id = s.order_id AND o.tenant_id = s.tenant_id AND o.store_id = s.store_id
			LEFT JOIN public.store_delivery_integrations i ON i.id = s.integration_id AND i.tenant_id = s.tenant_id AND i.store_id = s.store_id
			WHERE s.id = $1::uuid AND s.tenant_id = $2::uuid AND s.store_id = $3::uuid
			FOR UPDATE OF s`,
			p.ShipmentID, sc.TenantID, sc.StoreID,
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}

		occurred := p.OccurredAt
		if occurred.IsZero() {
			occurred = time.Now().UTC()
		}
		metaBytes, _ := json.Marshal(sanitizeMetadataMap(p.Metadata))
		var normStatusPtr *string
		if p.NormalizedStatus != "" {
			ns := p.NormalizedStatus
			normStatusPtr = &ns
		}

		var evID string
		insErr := tx.QueryRow(ctx, `
			INSERT INTO public.shipment_events (
				tenant_id, store_id, shipment_id, event_type, normalized_status,
				provider_status, provider_event_id, source, message, metadata, occurred_at
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5,
				$6, $7, $8, $9, $10::jsonb, $11
			)
			ON CONFLICT (shipment_id, provider_event_id) WHERE provider_event_id IS NOT NULL
			DO NOTHING
			RETURNING id::text`,
			sc.TenantID, sc.StoreID, cur.ID, p.EventType, normStatusPtr,
			p.ProviderStatus, nullIfEmpty(p.ProviderEventID), p.Source, SanitizeError(p.Message),
			metaBytes, occurred,
		).Scan(&evID)
		if insErr != nil {
			if errors.Is(insErr, pgx.ErrNoRows) {
				// Duplicate webhook/event ID — safe idempotent no-op.
				s, lErr := loadShipmentWithEventsTx(ctx, tx, sc, cur.ID)
				if lErr != nil {
					return lErr
				}
				out = s
				inserted = false
				return nil
			}
			return insErr
		}
		inserted = true

		// Advance status strictly forward (out-of-order events never regress state).
		nextStatus := cur.Status
		nextProviderStatus := cur.ProviderStatus
		if p.NormalizedStatus != "" && CanAdvanceStatus(cur.Status, p.NormalizedStatus) {
			nextStatus = p.NormalizedStatus
			if p.ProviderStatus != "" {
				nextProviderStatus = p.ProviderStatus
			}
		} else if (p.NormalizedStatus == "" || p.NormalizedStatus == StatusUnknown) && p.ProviderStatus != "" && !IsTerminalShipmentStatus(cur.Status) {
			nextProviderStatus = p.ProviderStatus
		}

		nextCODStatus := cur.CODStatus
		if p.CODStatus != "" && cur.CODStatus != CODStatusRemitted {
			nextCODStatus = p.CODStatus
		}

		var feePtr, colPtr, remPtr *string
		if strings.TrimSpace(p.ShippingFee) != "" {
			feePtr = &p.ShippingFee
		}
		if strings.TrimSpace(p.CODCollectedAmount) != "" {
			colPtr = &p.CODCollectedAmount
		}
		if strings.TrimSpace(p.CODRemittedAmount) != "" {
			remPtr = &p.CODRemittedAmount
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.shipments
			SET status = $4::text,
			    provider_status = $5,
			    provider_state_code = COALESCE($11::integer, provider_state_code),
			    shipping_fee = COALESCE($6::numeric(12,2), shipping_fee),
			    cod_collected_amount = COALESCE($7::numeric(12,2), cod_collected_amount),
			    cod_remitted_amount = COALESCE($8::numeric(12,2), cod_remitted_amount),
			    cod_status = $9,
			    last_synced_at = $10,
			    shipped_at = CASE WHEN $4::text IN ('picked_up','in_transit','out_for_delivery','delivered') THEN COALESCE(shipped_at, $10) ELSE shipped_at END,
			    delivered_at = CASE WHEN $4::text = 'delivered' THEN COALESCE(delivered_at, $10) ELSE delivered_at END,
			    cancelled_at = CASE WHEN $4::text = 'cancelled' THEN COALESCE(cancelled_at, $10) ELSE cancelled_at END,
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			cur.ID, sc.TenantID, sc.StoreID,
			nextStatus, nextProviderStatus, feePtr, colPtr, remPtr, nextCODStatus, occurred, p.ProviderStateCode,
		); err != nil {
			return err
		}

		if p.SyncOrder && nextStatus != cur.Status {
			trk := ""
			if cur.TrackingNumber != nil {
				trk = *cur.TrackingNumber
			}
			if err := syncOrderFromShipmentTx(ctx, tx, sc, cur.OrderID, nextStatus, trk, p.CarrierDisplayName, sc.UserID); err != nil {
				return err
			}
		}

		s, lErr := loadShipmentWithEventsTx(ctx, tx, sc, cur.ID)
		if lErr != nil {
			return lErr
		}
		out = s
		return nil
	})
	return out, inserted, err
}

func syncOrderFromShipmentTx(
	ctx context.Context,
	tx pgx.Tx,
	sc middleware.StoreContext,
	orderID, shipmentStatus, tracking, carrierName, actorUserID string,
) error {
	var curOrderStatus, curFulfillment string
	if err := tx.QueryRow(ctx, `
		SELECT order_status, fulfillment_status
		FROM public.orders
		WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
		FOR UPDATE`, orderID, sc.TenantID, sc.StoreID,
	).Scan(&curOrderStatus, &curFulfillment); err != nil {
		return err
	}

	// Never mutate terminal orders.
	if curOrderStatus == "cancelled" || curOrderStatus == "delivered" {
		return nil
	}

	nextOrderStatus := curOrderStatus
	nextFulfillment := curFulfillment
	switch shipmentStatus {
	case StatusCreated, StatusLabelGenerated:
		if curOrderStatus == "pending" || curOrderStatus == "confirmed" {
			nextOrderStatus = "processing"
		}
	case StatusPickedUp, StatusInTransit, StatusOutForDelivery:
		if curOrderStatus == "pending" || curOrderStatus == "confirmed" || curOrderStatus == "processing" {
			nextOrderStatus = "shipped"
			nextFulfillment = "fulfilled"
		}
	case StatusDelivered:
		nextOrderStatus = "delivered"
		nextFulfillment = "fulfilled"
	}

	if _, err := tx.Exec(ctx, `
		UPDATE public.orders
		SET order_status = $4,
		    fulfillment_status = $5,
		    tracking_number = COALESCE($6, tracking_number),
		    shipping_carrier = COALESCE($7, shipping_carrier),
		    updated_at = NOW()
		WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
		orderID, sc.TenantID, sc.StoreID,
		nextOrderStatus, nextFulfillment, nullIfEmpty(tracking), nullIfEmpty(carrierName),
	); err != nil {
		return err
	}

	if nextOrderStatus != curOrderStatus || nextFulfillment != curFulfillment {
		actorType := "system"
		if strings.TrimSpace(actorUserID) != "" {
			actorType = "staff"
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO public.order_status_history (
				tenant_id, store_id, order_id,
				actor_type, actor_user_id, event_type,
				previous_order_status, new_order_status,
				previous_fulfillment_status, new_fulfillment_status,
				reason
			) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::uuid, 'carrier_shipment_sync', $6, $7, $8, $9, $10)`,
			sc.TenantID, sc.StoreID, orderID,
			actorType, nullIfEmpty(actorUserID),
			curOrderStatus, nextOrderStatus, curFulfillment, nextFulfillment,
			"Carrier shipment status update: "+shipmentStatus,
		)
		return err
	}
	return nil
}

func (r *PostgresRepository) GetShipment(ctx context.Context, sc middleware.StoreContext, id string) (Shipment, error) {
	var out Shipment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		s, qErr := loadShipmentWithEventsTx(ctx, tx, sc, id)
		if qErr != nil {
			return qErr
		}
		out = s
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetShipmentByExternalOrTracking(ctx context.Context, sc middleware.StoreContext, integrationID, externalID, tracking string) (Shipment, error) {
	var out Shipment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var sID string
		qErr := tx.QueryRow(ctx, `
			SELECT id::text
			FROM public.shipments
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid AND integration_id = $3::uuid
			  AND (
			      ($4 <> '' AND external_shipment_id = $4)
			      OR ($5 <> '' AND tracking_number = $5)
			  )
			ORDER BY created_at DESC
			LIMIT 1`,
			sc.TenantID, sc.StoreID, integrationID, strings.TrimSpace(externalID), strings.TrimSpace(tracking),
		).Scan(&sID)
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		s, lErr := loadShipmentWithEventsTx(ctx, tx, sc, sID)
		if lErr != nil {
			return lErr
		}
		out = s
		return nil
	})
	return out, err
}

func loadShipmentWithEventsTx(ctx context.Context, tx pgx.Tx, sc middleware.StoreContext, shipmentID string) (Shipment, error) {
	s, qErr := scanShipment(tx.QueryRow(ctx, `
		SELECT `+shipmentSelectCols+`
		FROM public.shipments s
		LEFT JOIN public.orders o ON o.id = s.order_id AND o.tenant_id = s.tenant_id AND o.store_id = s.store_id
		LEFT JOIN public.store_delivery_integrations i ON i.id = s.integration_id AND i.tenant_id = s.tenant_id AND i.store_id = s.store_id
		WHERE s.id = $1::uuid AND s.tenant_id = $2::uuid AND s.store_id = $3::uuid`,
		shipmentID, sc.TenantID, sc.StoreID,
	))
	if qErr != nil {
		if errors.Is(qErr, pgx.ErrNoRows) {
			return Shipment{}, ErrNotFound
		}
		return Shipment{}, qErr
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, tenant_id::text, store_id::text, shipment_id::text,
		       event_type, normalized_status, provider_status, provider_event_id,
		       source, message, metadata, occurred_at, created_at
		FROM public.shipment_events
		WHERE tenant_id = $1::uuid AND store_id = $2::uuid AND shipment_id = $3::uuid
		ORDER BY occurred_at DESC, created_at DESC`,
		sc.TenantID, sc.StoreID, shipmentID,
	)
	if err != nil {
		return Shipment{}, err
	}
	defer rows.Close()
	s.Events = []ShipmentEvent{}
	for rows.Next() {
		ev, sErr := scanShipmentEvent(rows)
		if sErr != nil {
			return Shipment{}, sErr
		}
		s.Events = append(s.Events, ev)
	}
	return s, rows.Err()
}

func (r *PostgresRepository) ListShipments(ctx context.Context, sc middleware.StoreContext, f ListShipmentsFilter) ([]Shipment, PaginationMeta, error) {
	page := f.Page
	if page < 1 {
		page = 1
	}
	limit := f.Limit
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	clauses := []string{"s.tenant_id = $1::uuid", "s.store_id = $2::uuid"}
	args := []any{sc.TenantID, sc.StoreID}
	idx := 3

	if q := strings.TrimSpace(f.Query); q != "" {
		clauses = append(clauses, fmt.Sprintf("(COALESCE(s.tracking_number,'') ILIKE $%d OR COALESCE(o.order_number,'') ILIKE $%d OR COALESCE(s.external_shipment_id,'') ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+q+"%")
		idx++
	}
	if p := strings.TrimSpace(f.ProviderID); p != "" {
		clauses = append(clauses, fmt.Sprintf("s.provider_id = $%d", idx))
		args = append(args, strings.ToLower(p))
		idx++
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		clauses = append(clauses, fmt.Sprintf("s.status = $%d", idx))
		args = append(args, strings.ToLower(st))
		idx++
	}
	if cs := strings.TrimSpace(f.CODStatus); cs != "" {
		clauses = append(clauses, fmt.Sprintf("s.cod_status = $%d", idx))
		args = append(args, strings.ToLower(cs))
		idx++
	}
	if oid := strings.TrimSpace(f.OrderID); oid != "" {
		clauses = append(clauses, fmt.Sprintf("s.order_id = $%d::uuid", idx))
		args = append(args, oid)
		idx++
	}
	if f.From != nil {
		clauses = append(clauses, fmt.Sprintf("s.created_at >= $%d", idx))
		args = append(args, f.From.UTC())
		idx++
	}
	if f.To != nil {
		clauses = append(clauses, fmt.Sprintf("s.created_at < $%d", idx))
		args = append(args, f.To.UTC())
		idx++
	}

	where := strings.Join(clauses, " AND ")
	items := []Shipment{}
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.shipments s
			LEFT JOIN public.orders o ON o.id = s.order_id AND o.tenant_id = s.tenant_id AND o.store_id = s.store_id
			WHERE `+where, args...).Scan(&total); err != nil {
			return err
		}

		listArgs := append(append([]any{}, args...), limit, offset)
		rows, err := tx.Query(ctx, `
			SELECT `+shipmentSelectCols+`
			FROM public.shipments s
			LEFT JOIN public.orders o ON o.id = s.order_id AND o.tenant_id = s.tenant_id AND o.store_id = s.store_id
			LEFT JOIN public.store_delivery_integrations i ON i.id = s.integration_id AND i.tenant_id = s.tenant_id AND i.store_id = s.store_id
			WHERE `+where+`
			ORDER BY s.created_at DESC, s.id DESC
			LIMIT $`+fmt.Sprintf("%d", idx)+` OFFSET $`+fmt.Sprintf("%d", idx+1), listArgs...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			s, sErr := scanShipment(rows)
			if sErr != nil {
				return sErr
			}
			items = append(items, s)
		}
		return rows.Err()
	})
	return items, PaginationMeta{Page: page, Limit: limit, Total: total}, err
}

func (r *PostgresRepository) UpdateShipmentLabel(ctx context.Context, sc middleware.StoreContext, shipmentID, labelURL, contentType string) (Shipment, error) {
	var out Shipment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE public.shipments
			SET label_url = $4,
			    label_content_type = $5,
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			shipmentID, sc.TenantID, sc.StoreID, nullIfEmpty(labelURL), nullIfEmpty(contentType),
		); err != nil {
			return err
		}
		s, lErr := loadShipmentWithEventsTx(ctx, tx, sc, shipmentID)
		if lErr != nil {
			return lErr
		}
		out = s
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetShipmentsByIDs(ctx context.Context, sc middleware.StoreContext, ids []string) ([]Shipment, error) {
	if len(ids) == 0 {
		return []Shipment{}, nil
	}
	out := make([]Shipment, 0, len(ids))
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT `+shipmentSelectCols+`
			FROM public.shipments s
			LEFT JOIN public.orders o ON o.id = s.order_id AND o.tenant_id = s.tenant_id AND o.store_id = s.store_id
			LEFT JOIN public.store_delivery_integrations i ON i.id = s.integration_id AND i.tenant_id = s.tenant_id AND i.store_id = s.store_id
			WHERE s.tenant_id = $1::uuid AND s.store_id = $2::uuid AND s.id = ANY($3::uuid[])
			ORDER BY s.created_at ASC, s.id ASC`,
			sc.TenantID, sc.StoreID, ids,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			s, sErr := scanShipment(rows)
			if sErr != nil {
				return sErr
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

func (r *PostgresRepository) UpsertLocalities(ctx context.Context, providerID string, items []ProviderLocality) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	pid := strings.ToLower(strings.TrimSpace(providerID))
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	count := 0
	for _, it := range items {
		if it.LocalityID <= 0 || strings.TrimSpace(it.LocalityName) == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.delivery_provider_localities (
				provider_id, locality_id, locality_name, delegation_name, governorate_name, synced_at
			) VALUES ($1, $2, $3, $4, $5, NOW())
			ON CONFLICT (provider_id, locality_id) DO UPDATE
			SET locality_name = EXCLUDED.locality_name,
			    delegation_name = EXCLUDED.delegation_name,
			    governorate_name = EXCLUDED.governorate_name,
			    synced_at = NOW()`,
			pid, it.LocalityID, strings.TrimSpace(it.LocalityName),
			strings.TrimSpace(it.DelegationName), strings.TrimSpace(it.GovernorateName),
		); err != nil {
			return 0, err
		}
		count++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return count, nil
}

func (r *PostgresRepository) ListLocalities(ctx context.Context, providerID string, f ListLocalitiesFilter) ([]ProviderLocality, *time.Time, error) {
	pid := strings.ToLower(strings.TrimSpace(providerID))
	limit := f.Limit
	if limit <= 0 || limit > 5000 {
		limit = 500
	}
	clauses := []string{"provider_id = $1"}
	args := []any{pid}
	idx := 2
	if gov := strings.TrimSpace(f.Governorate); gov != "" {
		clauses = append(clauses, fmt.Sprintf("LOWER(governorate_name) = LOWER($%d)", idx))
		args = append(args, gov)
		idx++
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		clauses = append(clauses, fmt.Sprintf("(locality_name ILIKE $%d OR delegation_name ILIKE $%d OR governorate_name ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+q+"%")
		idx++
	}
	where := strings.Join(clauses, " AND ")

	var lastSynced *time.Time
	_ = r.db.Pool().QueryRow(ctx, `
		SELECT MAX(synced_at) FROM public.delivery_provider_localities WHERE provider_id = $1`, pid,
	).Scan(&lastSynced)

	args = append(args, limit)
	rows, err := r.db.Pool().Query(ctx, `
		SELECT provider_id, locality_id, locality_name, delegation_name, governorate_name, synced_at
		FROM public.delivery_provider_localities
		WHERE `+where+`
		ORDER BY governorate_name ASC, delegation_name ASC, locality_name ASC, locality_id ASC
		LIMIT $`+fmt.Sprintf("%d", idx), args...)
	if err != nil {
		return nil, lastSynced, err
	}
	defer rows.Close()
	out := []ProviderLocality{}
	for rows.Next() {
		var loc ProviderLocality
		if err := rows.Scan(&loc.ProviderID, &loc.LocalityID, &loc.LocalityName, &loc.DelegationName, &loc.GovernorateName, &loc.SyncedAt); err != nil {
			return nil, lastSynced, err
		}
		out = append(out, loc)
	}
	return out, lastSynced, rows.Err()
}

func (r *PostgresRepository) GetLocality(ctx context.Context, providerID string, localityID int) (ProviderLocality, error) {
	var loc ProviderLocality
	err := r.db.Pool().QueryRow(ctx, `
		SELECT provider_id, locality_id, locality_name, delegation_name, governorate_name, synced_at
		FROM public.delivery_provider_localities
		WHERE provider_id = $1 AND locality_id = $2`,
		strings.ToLower(strings.TrimSpace(providerID)), localityID,
	).Scan(&loc.ProviderID, &loc.LocalityID, &loc.LocalityName, &loc.DelegationName, &loc.GovernorateName, &loc.SyncedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProviderLocality{}, ErrNotFound
		}
		return ProviderLocality{}, err
	}
	return loc, nil
}

func (r *PostgresRepository) TryAcquireRateLimit(ctx context.Context, integrationID, bucket string, minInterval time.Duration) (bool, int, error) {
	ms := minInterval.Milliseconds()
	if ms < 100 {
		ms = 100
	}
	var allowed bool
	var retryAfterMs int
	err := r.db.Pool().QueryRow(ctx, `
		SELECT allowed, retry_after_ms
		FROM public.try_acquire_delivery_rate_limit($1::uuid, $2, ($3::bigint * interval '1 millisecond'))`,
		integrationID, strings.TrimSpace(bucket), ms,
	).Scan(&allowed, &retryAfterMs)
	if err != nil {
		return false, 0, err
	}
	return allowed, retryAfterMs, nil
}

const pickupBatchSelectCols = `
	id::text, tenant_id::text, store_id::text, integration_id::text, provider_id,
	provider_pickup_id, status, receipt_url, shipment_count, metadata, last_error,
	created_by::text, created_at, updated_at`

func scanPickupBatch(row pgx.Row) (PickupBatch, error) {
	var b PickupBatch
	var metaBytes []byte
	if err := row.Scan(
		&b.ID, &b.TenantID, &b.StoreID, &b.IntegrationID, &b.ProviderID,
		&b.ProviderPickupID, &b.Status, &b.ReceiptURL, &b.ShipmentCount,
		&metaBytes, &b.LastError, &b.CreatedBy, &b.CreatedAt, &b.UpdatedAt,
	); err != nil {
		return PickupBatch{}, err
	}
	if len(metaBytes) > 0 {
		_ = json.Unmarshal(metaBytes, &b.Metadata)
	}
	if b.Metadata == nil {
		b.Metadata = map[string]any{}
	}
	return b, nil
}

func (r *PostgresRepository) CreatePickupBatch(ctx context.Context, sc middleware.StoreContext, b PickupBatch, shipmentIDs []string) (PickupBatch, error) {
	metaBytes, err := json.Marshal(sanitizeMetadataMap(b.Metadata))
	if err != nil {
		return PickupBatch{}, err
	}
	var out PickupBatch
	err = r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		created, qErr := scanPickupBatch(tx.QueryRow(ctx, `
			INSERT INTO public.delivery_pickup_batches (
				id, tenant_id, store_id, integration_id, provider_id,
				provider_pickup_id, status, receipt_url, shipment_count,
				metadata, last_error, created_by
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5,
				$6, $7, $8, $9,
				$10::jsonb, $11, $12::uuid
			)
			RETURNING `+pickupBatchSelectCols,
			b.ID, sc.TenantID, sc.StoreID, b.IntegrationID, b.ProviderID,
			b.ProviderPickupID, b.Status, b.ReceiptURL, b.ShipmentCount,
			metaBytes, SanitizeError(b.LastError), nullIfEmpty(sc.UserID),
		))
		if qErr != nil {
			return qErr
		}
		if len(shipmentIDs) > 0 && b.Status == "created" {
			if _, err := tx.Exec(ctx, `
				UPDATE public.shipments
				SET pickup_batch_id = $4::uuid,
				    status = CASE WHEN status IN ('pending', 'created', 'label_generated') THEN 'pending_pickup' ELSE status END,
				    updated_at = NOW()
				WHERE tenant_id = $1::uuid AND store_id = $2::uuid
				  AND id = ANY($3::uuid[]) AND pickup_batch_id IS NULL`,
				sc.TenantID, sc.StoreID, shipmentIDs, created.ID,
			); err != nil {
				return err
			}
			for _, sid := range shipmentIDs {
				_, _ = tx.Exec(ctx, `
					INSERT INTO public.shipment_events (
						tenant_id, store_id, shipment_id, event_type, normalized_status,
						source, message, metadata, occurred_at
					) VALUES (
						$1::uuid, $2::uuid, $3::uuid, 'provider_status_changed', 'pending_pickup',
						'merchant', 'Added to carrier pickup batch', $4::jsonb, NOW()
					)`, sc.TenantID, sc.StoreID, sid, []byte(fmt.Sprintf(`{"pickup_batch_id":%q}`, created.ID)),
				)
			}
		}
		out = created
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListPickupBatches(ctx context.Context, sc middleware.StoreContext) ([]PickupBatch, error) {
	out := []PickupBatch{}
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT `+pickupBatchSelectCols+`
			FROM public.delivery_pickup_batches
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid
			ORDER BY created_at DESC, id DESC
			LIMIT 100`,
			sc.TenantID, sc.StoreID,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			b, sErr := scanPickupBatch(rows)
			if sErr != nil {
				return sErr
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

func (r *PostgresRepository) GetPickupBatch(ctx context.Context, sc middleware.StoreContext, id string) (PickupBatch, error) {
	var out PickupBatch
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		b, qErr := scanPickupBatch(tx.QueryRow(ctx, `
			SELECT `+pickupBatchSelectCols+`
			FROM public.delivery_pickup_batches
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			id, sc.TenantID, sc.StoreID,
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		out = b
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdatePickupBatchReceipt(ctx context.Context, sc middleware.StoreContext, id, receiptURL string) (PickupBatch, error) {
	var out PickupBatch
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		b, qErr := scanPickupBatch(tx.QueryRow(ctx, `
			UPDATE public.delivery_pickup_batches
			SET receipt_url = $4,
			    updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			RETURNING `+pickupBatchSelectCols,
			id, sc.TenantID, sc.StoreID, nullIfEmpty(receiptURL),
		))
		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		out = b
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListShipmentsDueForTracking(ctx context.Context, staleAfter time.Duration, limit int) ([]TrackingDueShipment, error) {
	secs := int64(staleAfter.Seconds())
	if secs < 60 {
		secs = 60
	}
	rows, err := r.db.Pool().Query(ctx, `
		SELECT shipment_id::text, tenant_id::text, store_id::text, integration_id::text, provider_id
		FROM public.list_shipments_due_for_tracking(($1::bigint * interval '1 second'), $2)`,
		secs, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrackingDueShipment{}
	for rows.Next() {
		var d TrackingDueShipment
		if err := rows.Scan(&d.ShipmentID, &d.TenantID, &d.StoreID, &d.IntegrationID, &d.ProviderID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
