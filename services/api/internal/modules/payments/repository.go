package payments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/cart"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository defines RLS-scoped persistence for payment methods, payments, immutable ledger
// transactions, COD confirmation, refunds, reversals, fees, adjustments, reconciliation,
// and verified webhook idempotency.
type Repository interface {
	ListPublicPaymentMethods(ctx context.Context, tc database.TenantContext) ([]PublicPaymentMethod, error)

	ListPaymentMethods(ctx context.Context, sc middleware.StoreContext) ([]PaymentMethod, error)
	CreatePaymentMethod(ctx context.Context, sc middleware.StoreContext, provider, methodType, displayName string, enabled bool, configJSON []byte, sortOrder int) (PaymentMethod, error)
	UpdatePaymentMethod(ctx context.Context, sc middleware.StoreContext, methodID string, displayName *string, enabled *bool, configJSON []byte, sortOrder *int) (PaymentMethod, error)

	ListPayments(ctx context.Context, sc middleware.StoreContext, filter PaymentFilter) ([]Payment, PageMeta, error)
	GetPaymentByID(ctx context.Context, sc middleware.StoreContext, paymentID string) (Payment, error)
	ConfirmCODCollection(ctx context.Context, sc middleware.StoreContext, paymentID, note, idempotencyKey string) (Payment, error)
	ApplyRefund(ctx context.Context, sc middleware.StoreContext, paymentID string, provider Provider, req RefundRequest, idempotencyKey string) (Payment, error)

	ListTransactions(ctx context.Context, sc middleware.StoreContext, filter TransactionFilter) ([]PaymentTransaction, PageMeta, error)
	GetTransactionByID(ctx context.Context, sc middleware.StoreContext, txID string) (PaymentTransaction, error)
	RecordReversal(ctx context.Context, sc middleware.StoreContext, paymentID string, input RecordReversalInput) (PaymentTransaction, bool, error)
	RecordFee(ctx context.Context, sc middleware.StoreContext, paymentID string, input RecordFeeInput) (PaymentTransaction, bool, error)
	RecordAdjustment(ctx context.Context, sc middleware.StoreContext, paymentID string, input RecordAdjustmentInput) (PaymentTransaction, bool, error)
	ReconcileStore(ctx context.Context, sc middleware.StoreContext) (ReconciliationReport, error)

	GetEnabledPaymentMethodInTx(ctx context.Context, tx pgx.Tx, storeID, methodType string) (PaymentMethod, error)
	CreatePaymentInTx(
		ctx context.Context,
		tx pgx.Tx,
		tenantID, storeID, orderID string,
		paymentMethodID *string,
		initRes InitiationResult,
		amount, currencyCode string,
		metadataJSON []byte,
		now time.Time,
	) (Payment, error)
	HandleOrderCancelledInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, userID string) error

	ProcessWebhookInTx(ctx context.Context, tc database.TenantContext, providerName string, evt NormalizedWebhookEvent, metadataJSON []byte) (Payment, bool, error)
}

// PostgresRepository implements Repository using transaction-local PostgreSQL RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a payments PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("payments: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// ListPublicPaymentMethods returns enabled payment methods for a verified storefront store.
func (r *PostgresRepository) ListPublicPaymentMethods(ctx context.Context, tc database.TenantContext) ([]PublicPaymentMethod, error) {
	var out []PublicPaymentMethod
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, store_id::text, provider, method_type, display_name, configuration, sort_order
			FROM public.payment_methods
			WHERE enabled = TRUE
			ORDER BY sort_order ASC, display_name ASC, id ASC`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var pm PublicPaymentMethod
			var rawCfg []byte
			if err := rows.Scan(&pm.ID, &pm.StoreID, &pm.Provider, &pm.MethodType, &pm.DisplayName, &rawCfg, &pm.SortOrder); err != nil {
				return err
			}
			if err := json.Unmarshal(rawCfg, &pm.Configuration); err != nil {
				return err
			}
			out = append(out, pm)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("payments: list public methods: %w", err)
	}
	if out == nil {
		out = []PublicPaymentMethod{}
	}
	return out, nil
}

// ListPaymentMethods returns all configured payment methods for the authorized store.
func (r *PostgresRepository) ListPaymentMethods(ctx context.Context, sc middleware.StoreContext) ([]PaymentMethod, error) {
	var out []PaymentMethod
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, provider, method_type,
			       display_name, enabled, configuration, sort_order, created_at, updated_at
			FROM public.payment_methods
			ORDER BY sort_order ASC, created_at ASC, id ASC`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			pm, err := scanPaymentMethod(rows)
			if err != nil {
				return err
			}
			out = append(out, pm)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("payments: list methods: %w", err)
	}
	if out == nil {
		out = []PaymentMethod{}
	}
	return out, nil
}

// CreatePaymentMethod creates a store-scoped payment method configuration.
func (r *PostgresRepository) CreatePaymentMethod(
	ctx context.Context,
	sc middleware.StoreContext,
	provider, methodType, displayName string,
	enabled bool,
	configJSON []byte,
	sortOrder int,
) (PaymentMethod, error) {
	var created PaymentMethod
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		pm, err := scanPaymentMethod(tx.QueryRow(ctx, `
			INSERT INTO public.payment_methods (
				tenant_id, store_id, provider, method_type, display_name, enabled, configuration, sort_order
			)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::jsonb, $8)
			RETURNING id::text, tenant_id::text, store_id::text, provider, method_type,
			          display_name, enabled, configuration, sort_order, created_at, updated_at`,
			sc.TenantID, sc.StoreID, provider, methodType, displayName, enabled, configJSON, sortOrder,
		))
		if err != nil {
			return mapPaymentPGError(err)
		}
		created = pm
		return nil
	})
	if err != nil {
		return PaymentMethod{}, err
	}
	return created, nil
}

// UpdatePaymentMethod updates display name, enabled toggle, safe config, or sort order on methodID.
func (r *PostgresRepository) UpdatePaymentMethod(
	ctx context.Context,
	sc middleware.StoreContext,
	methodID string,
	displayName *string,
	enabled *bool,
	configJSON []byte,
	sortOrder *int,
) (PaymentMethod, error) {
	var updated PaymentMethod
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := scanPaymentMethod(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, provider, method_type,
			       display_name, enabled, configuration, sort_order, created_at, updated_at
			FROM public.payment_methods
			WHERE id = $1::uuid
			FOR UPDATE`, methodID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		nextName := current.DisplayName
		if displayName != nil {
			nextName = *displayName
		}
		nextEnabled := current.Enabled
		if enabled != nil {
			nextEnabled = *enabled
		}
		nextSort := current.SortOrder
		if sortOrder != nil {
			nextSort = *sortOrder
		}
		nextCfg := configJSON
		if len(nextCfg) == 0 {
			raw, err := json.Marshal(current.Configuration)
			if err != nil {
				return err
			}
			nextCfg = raw
		}

		pm, err := scanPaymentMethod(tx.QueryRow(ctx, `
			UPDATE public.payment_methods
			SET display_name = $2, enabled = $3, configuration = $4::jsonb, sort_order = $5, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, provider, method_type,
			          display_name, enabled, configuration, sort_order, created_at, updated_at`,
			methodID, nextName, nextEnabled, nextCfg, nextSort,
		))
		if err != nil {
			return mapPaymentPGError(err)
		}
		updated = pm
		return nil
	})
	if err != nil {
		return PaymentMethod{}, err
	}
	return updated, nil
}

// ListPayments returns paginated store-scoped payments filtered by status, provider, or order ID.
func (r *PostgresRepository) ListPayments(ctx context.Context, sc middleware.StoreContext, filter PaymentFilter) ([]Payment, PageMeta, error) {
	var items []Payment
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var statusPtr, provPtr, orderPtr *string
		if filter.Status != "" {
			statusPtr = &filter.Status
		}
		if filter.Provider != "" {
			provPtr = &filter.Provider
		}
		if filter.OrderID != "" {
			orderPtr = &filter.OrderID
		}

		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.payments p
			WHERE p.store_id = $1::uuid
			  AND ($2::text IS NULL OR p.status = $2)
			  AND ($3::text IS NULL OR p.provider = $3)
			  AND ($4::uuid IS NULL OR p.order_id = $4::uuid)`,
			sc.StoreID, statusPtr, provPtr, orderPtr,
		).Scan(&total); err != nil {
			return err
		}

		offset := (filter.Page - 1) * filter.Limit
		rows, err := tx.Query(ctx, `
			SELECT p.id::text, p.tenant_id::text, p.store_id::text, p.order_id::text, o.order_number,
			       p.payment_method_id::text, p.provider, p.payment_method,
			       p.amount::text, p.refunded_amount::text, p.currency_code, p.status,
			       p.provider_transaction_ref, p.collected_by::text, p.collected_at, p.collection_note,
			       p.refund_required, p.created_at, p.updated_at
			FROM public.payments p
			INNER JOIN public.orders o ON o.id = p.order_id AND o.store_id = p.store_id
			WHERE p.store_id = $1::uuid
			  AND ($2::text IS NULL OR p.status = $2)
			  AND ($3::text IS NULL OR p.provider = $3)
			  AND ($4::uuid IS NULL OR p.order_id = $4::uuid)
			ORDER BY p.created_at DESC, p.id DESC
			LIMIT $5 OFFSET $6`,
			sc.StoreID, statusPtr, provPtr, orderPtr, filter.Limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		var ids []string
		for rows.Next() {
			p, err := scanPayment(rows)
			if err != nil {
				return err
			}
			items = append(items, p)
			ids = append(ids, p.ID)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		totalsMap, err := loadPaymentLedgerTotalsBatch(ctx, tx, ids)
		if err != nil {
			return err
		}
		for i := range items {
			applyEligibilityToPayment(&items[i], totalsMap[items[i].ID])
		}
		return nil
	})
	if err != nil {
		return nil, PageMeta{}, fmt.Errorf("payments: list payments: %w", err)
	}
	if items == nil {
		items = []Payment{}
	}
	return items, PageMeta{Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

// GetPaymentByID returns one store-scoped payment together with its immutable payment_events log.
func (r *PostgresRepository) GetPaymentByID(ctx context.Context, sc middleware.StoreContext, paymentID string) (Payment, error) {
	var out Payment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := loadPaymentFull(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		out = loaded
		return nil
	})
	if err != nil {
		return Payment{}, err
	}
	return out, nil
}

// ConfirmCODCollection atomically confirms COD cash collection once, updates payment & order statuses
// to paid, inserts an immutable collection ledger transaction, records collector & timestamp,
// and appends a cod.collected event.
// Follows canonical lock order (AUD-013): orders FOR UPDATE -> payments FOR UPDATE.
func (r *PostgresRepository) ConfirmCODCollection(ctx context.Context, sc middleware.StoreContext, paymentID, note, idempotencyKey string) (Payment, error) {
	var out Payment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if idempotencyKey != "" {
			if existing, ok, err := findTxByIdempotencyKey(ctx, tx, sc.StoreID, idempotencyKey); err != nil {
				return err
			} else if ok {
				if existing.PaymentID != paymentID || existing.TransactionType != TxTypeCollection {
					return fmt.Errorf("%w: idempotency_key already used for another transaction", ErrConflict)
				}
				loaded, err := loadPaymentFull(ctx, tx, paymentID)
				if err != nil {
					return err
				}
				out = loaded
				return nil
			}
		}

		// Step 1: Lookup order_id WITHOUT row lock.
		orderID, err := lookupPaymentOrderID(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		// Step 2: Lock orders FIRST (canonical lock order).
		var ordStatus, ordTotal, ordCur string
		if err := tx.QueryRow(ctx, `
			SELECT order_status, grand_total::text, currency_code
			FROM public.orders
			WHERE id = $1::uuid
			FOR UPDATE`,
			orderID,
		).Scan(&ordStatus, &ordTotal, &ordCur); err != nil {
			return err
		}
		// Step 3: Lock payments SECOND.
		pay, err := lockPayment(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		if pay.Provider != ProviderCOD || pay.PaymentMethod != MethodTypeCOD {
			return fmt.Errorf("%w: confirm-cod is only valid for COD payments", ErrInvalidTransition)
		}
		if pay.Status != PaymentStatusPending {
			return fmt.Errorf("%w: COD payment in status %s cannot be confirmed", ErrInvalidTransition, pay.Status)
		}
		if ordStatus == string(orders.OrderStatusCancelled) {
			return fmt.Errorf("%w: cannot confirm COD collection for a cancelled order", ErrInvalidTransition)
		}
		if err := VerifyExpectedAmountAndCurrency(ordTotal, ordCur, pay.Amount, pay.CurrencyCode); err != nil {
			return err
		}

		collectedAt := time.Now().UTC()
		if _, err := tx.Exec(ctx, `
			UPDATE public.payments
			SET status = 'paid',
			    collected_by = $2::uuid,
			    collected_at = $4,
			    collection_note = $3,
			    updated_at = $4
			WHERE id = $1::uuid`,
			pay.ID, sc.UserID, note, collectedAt,
		); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.orders
			SET payment_status = 'paid', updated_at = $2
			WHERE id = $1::uuid`,
			pay.OrderID, collectedAt,
		); err != nil {
			return err
		}

		metaJSON, err := json.Marshal(map[string]any{
			"amount":        pay.Amount,
			"currency_code": pay.CurrencyCode,
			"note":          note,
		})
		if err != nil {
			return err
		}

		txIdempKey := idempotencyKey
		if txIdempKey == "" {
			txIdempKey = "cod-collection:" + pay.ID
		}
		if _, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
			TenantID:        sc.TenantID,
			StoreID:         sc.StoreID,
			PaymentID:       pay.ID,
			OrderID:         pay.OrderID,
			TransactionType: TxTypeCollection,
			Status:          TxStatusSucceeded,
			Direction:       TxDirectionInflow,
			Amount:          pay.Amount,
			CurrencyCode:    pay.CurrencyCode,
			Provider:        pay.Provider,
			IdempotencyKey:  txIdempKey,
			ActorUserID:     &sc.UserID,
			Reason:          note,
			OccurredAt:      collectedAt,
			MetadataJSON:    metaJSON,
		}); err != nil {
			return mapPaymentPGError(err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, actor_user_id, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'cod.collected', $4::uuid, $5::jsonb)`,
			sc.TenantID, sc.StoreID, pay.ID, sc.UserID, metaJSON,
		); err != nil {
			return err
		}

		loaded, err := loadPaymentFull(ctx, tx, pay.ID)
		if err != nil {
			return err
		}
		out = loaded
		return nil
	})
	if err != nil {
		return Payment{}, err
	}
	return out, nil
}

// ApplyRefund validates refundable state against both ledger transactions (including pending refunds)
// and payment totals, delegates refund computation to the provider adapter, appends an immutable refund
// ledger row, and persists payment/order/event updates atomically.
// Follows canonical lock order (AUD-013): orders FOR UPDATE -> payments FOR UPDATE.
func (r *PostgresRepository) ApplyRefund(
	ctx context.Context,
	sc middleware.StoreContext,
	paymentID string,
	provider Provider,
	req RefundRequest,
	idempotencyKey string,
) (Payment, error) {
	var out Payment
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if idempotencyKey != "" {
			if existing, ok, err := findTxByIdempotencyKey(ctx, tx, sc.StoreID, idempotencyKey); err != nil {
				return err
			} else if ok {
				if existing.PaymentID != paymentID || existing.TransactionType != TxTypeRefund {
					return fmt.Errorf("%w: idempotency_key already used for another transaction", ErrConflict)
				}
				loaded, err := loadPaymentFull(ctx, tx, paymentID)
				if err != nil {
					return err
				}
				out = loaded
				return nil
			}
		}

		orderID, err := lookupPaymentOrderID(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM public.orders WHERE id = $1::uuid FOR UPDATE`, orderID); err != nil {
			return err
		}
		pay, err := lockPayment(ctx, tx, paymentID)
		if err != nil {
			return err
		}
		if pay.Status != PaymentStatusPaid && pay.Status != PaymentStatusPartiallyRefunded {
			return fmt.Errorf("%w: payment in status %s cannot be refunded", ErrInvalidTransition, pay.Status)
		}

		refundProv, ok := provider.(RefundProvider)
		if !ok {
			return fmt.Errorf("%w: provider %s does not support refunds yet", ErrUnsupportedProvider, pay.Provider)
		}

		_, reqMinor, err := catalog.ParseDecimalPrice(req.Amount, "amount")
		if err != nil {
			return err
		}

		totals, err := loadPaymentLedgerTotals(ctx, tx, pay.ID)
		if err != nil {
			return err
		}
		elig := ComputePaymentEligibility(parseMinorOrZero(pay.Amount), parseMinorOrZero(pay.RefundedAmount), pay.Status, totals)
		if err := ValidateOutflowEligibility(elig, OutflowRefund, reqMinor); err != nil {
			return err
		}
		isLegacyFallback := elig.LegacyFallback
		prevRefundedMinor := elig.RefundsSucceededMinor
		// Pass collected minus succeeded reversals as provider ceiling so full remaining refund transitions to 'refunded'.
		eligibleMinor := elig.CollectedMinor - elig.ReversalsSucceededMinor
		if eligibleMinor < 0 {
			eligibleMinor = 0
		}

		prevRefundedStr, err := cart.FormatMinorUnits(prevRefundedMinor)
		if err != nil {
			return err
		}
		eligibleStr, err := cart.FormatMinorUnits(eligibleMinor)
		if err != nil {
			return err
		}

		req.StoreID = pay.StoreID
		req.PaymentID = pay.ID
		req.OrderID = pay.OrderID
		req.ProviderTransactionRef = pay.ProviderTransactionRef
		req.CurrencyCode = pay.CurrencyCode
		req.PreviouslyRefunded = prevRefundedStr
		req.TotalCapturedAmount = eligibleStr

		res, err := refundProv.RefundPayment(ctx, req)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `
			UPDATE public.payments
			SET status = $2,
			    refunded_amount = $3::numeric(12,2),
			    refund_required = CASE WHEN $4 THEN FALSE ELSE refund_required END,
			    updated_at = $5
			WHERE id = $1::uuid`,
			pay.ID, string(res.Status), res.NewRefundedTotal, res.Status == PaymentStatusRefunded, now,
		); err != nil {
			return err
		}

		clearRefundReq := res.Status == PaymentStatusRefunded
		if _, err := tx.Exec(ctx, `
			UPDATE public.orders
			SET payment_status = $2,
			    refund_required = CASE WHEN $3 THEN FALSE ELSE refund_required END,
			    updated_at = $4
			WHERE id = $1::uuid`,
			pay.OrderID, string(res.OrderPaymentStatus), clearRefundReq, now,
		); err != nil {
			return err
		}

		if res.SafeMetadata == nil {
			res.SafeMetadata = map[string]any{}
		}
		if isLegacyFallback {
			res.SafeMetadata["legacy_pre_ledger_payment"] = true
		}
		metaBytes, _, err := NormalizeSafeMetadataJSON(res.SafeMetadata, "metadata")
		if err != nil {
			return err
		}

		txIdempKey := idempotencyKey
		if txIdempKey == "" {
			txIdempKey = "refund:" + randomHexID()
		}
		if _, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
			TenantID:          sc.TenantID,
			StoreID:           sc.StoreID,
			PaymentID:         pay.ID,
			OrderID:           pay.OrderID,
			TransactionType:   TxTypeRefund,
			Status:            TxStatusSucceeded,
			Direction:         TxDirectionOutflow,
			Amount:            req.Amount,
			CurrencyCode:      pay.CurrencyCode,
			Provider:          pay.Provider,
			ProviderReference: res.ProviderRefundRef,
			IdempotencyKey:    txIdempKey,
			ActorUserID:       &sc.UserID,
			Reason:            req.Reason,
			OccurredAt:        now,
			MetadataJSON:      metaBytes,
		}); err != nil {
			return mapPaymentPGError(err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, actor_user_id, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::uuid, $6::jsonb)`,
			sc.TenantID, sc.StoreID, pay.ID, res.EventType, sc.UserID, metaBytes,
		); err != nil {
			return err
		}

		loaded, err := loadPaymentFull(ctx, tx, pay.ID)
		if err != nil {
			return err
		}
		out = loaded
		return nil
	})
	if err != nil {
		return Payment{}, err
	}
	return out, nil
}

// GetEnabledPaymentMethodInTx loads an enabled payment method for storeID inside an active RLS transaction.
func (r *PostgresRepository) GetEnabledPaymentMethodInTx(ctx context.Context, tx pgx.Tx, storeID, methodType string) (PaymentMethod, error) {
	pm, err := scanPaymentMethod(tx.QueryRow(ctx, `
		SELECT id::text, tenant_id::text, store_id::text, provider, method_type,
		       display_name, enabled, configuration, sort_order, created_at, updated_at
		FROM public.payment_methods
		WHERE store_id = $1::uuid AND method_type = $2 AND enabled = TRUE
		FOR SHARE`,
		storeID, methodType,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentMethod{}, ErrMethodUnavailable
		}
		return PaymentMethod{}, err
	}
	return pm, nil
}

// CreatePaymentInTx persists a new payment record and initial payment event inside an active RLS transaction.
func (r *PostgresRepository) CreatePaymentInTx(
	ctx context.Context,
	tx pgx.Tx,
	tenantID, storeID, orderID string,
	paymentMethodID *string,
	initRes InitiationResult,
	amount, currencyCode string,
	metadataJSON []byte,
	now time.Time,
) (Payment, error) {
	p, err := scanPayment(tx.QueryRow(ctx, `
		INSERT INTO public.payments (
			tenant_id, store_id, order_id, payment_method_id, provider, payment_method,
			amount, refunded_amount, currency_code, status, provider_transaction_ref,
			created_at, updated_at
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7::numeric(12,2), 0.00, $8, $9, $10, $11, $11)
		RETURNING id::text, tenant_id::text, store_id::text, order_id::text, ''::text,
		          payment_method_id::text, provider, payment_method,
		          amount::text, refunded_amount::text, currency_code, status,
		          provider_transaction_ref, collected_by::text, collected_at, collection_note,
		          refund_required, created_at, updated_at`,
		tenantID, storeID, orderID, paymentMethodID, initRes.Provider, initRes.MethodType,
		amount, currencyCode, string(initRes.Status), initRes.ProviderTransactionRef, now,
	))
	if err != nil {
		return Payment{}, mapPaymentPGError(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, metadata, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::jsonb, $6)`,
		tenantID, storeID, p.ID, initRes.Provider+".initiated", metadataJSON, now,
	); err != nil {
		return Payment{}, err
	}
	return p, nil
}

// HandleOrderCancelledInTx cleanly cancels uncollected pending payments on order cancellation while
// leaving already-paid payments intact (never falsely marking a paid payment as refunded).
func (r *PostgresRepository) HandleOrderCancelledInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, userID string) error {
	rows, err := tx.Query(ctx, `
		SELECT id::text, provider, status
		FROM public.payments
		WHERE order_id = $1::uuid AND status IN ('pending', 'authorized')
		ORDER BY id ASC
		FOR UPDATE`,
		orderID,
	)
	if err != nil {
		return err
	}
	type pendingPay struct {
		ID       string
		Provider string
	}
	var toCancel []pendingPay
	for rows.Next() {
		var p pendingPay
		var st string
		if err := rows.Scan(&p.ID, &p.Provider, &st); err != nil {
			rows.Close()
			return err
		}
		toCancel = append(toCancel, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, p := range toCancel {
		if _, err := tx.Exec(ctx, `
			UPDATE public.payments
			SET status = 'cancelled', updated_at = NOW()
			WHERE id = $1::uuid`,
			p.ID,
		); err != nil {
			return err
		}

		var actor any
		if strings.TrimSpace(userID) != "" {
			actor = userID
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, actor_user_id, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::uuid, '{"reason":"order_cancelled"}'::jsonb)`,
			tenantID, storeID, p.ID, p.Provider+".cancelled", actor,
		); err != nil {
			return err
		}
	}
	return nil
}

// ProcessWebhookInTx applies an idempotent, signature-verified provider webhook event inside RLS.
// Follows canonical lock order (AUD-013): orders FOR UPDATE -> payments FOR UPDATE.
// Enforces explicit payment state transitions, dual amount/currency verification against both
// orders and payments, refund_required flagging on late captures of cancelled orders, and
// conflict-safe idempotency on payment_events (AUD-014).
func (r *PostgresRepository) ProcessWebhookInTx(
	ctx context.Context,
	tc database.TenantContext,
	providerName string,
	evt NormalizedWebhookEvent,
	metadataJSON []byte,
) (Payment, bool, error) {
	var out Payment
	var replayed bool

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		var existingPaymentID string
		err := tx.QueryRow(ctx, `
			SELECT payment_id::text
			FROM public.payment_events
			WHERE store_id = $1::uuid AND event_reference = $2`,
			tc.StoreID, evt.EventReference,
		).Scan(&existingPaymentID)
		if err == nil {
			loaded, loadErr := loadPaymentFull(ctx, tx, existingPaymentID)
			if loadErr != nil {
				return loadErr
			}
			out = loaded
			replayed = true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		// Canonical lock order: lookup order_id unlocked -> lock orders -> lock payments.
		orderID, err := lookupPaymentOrderID(ctx, tx, evt.PaymentID)
		if err != nil {
			return err
		}
		var ordStatus, ordTotal, ordCur string
		if err := tx.QueryRow(ctx, `
			SELECT order_status, grand_total::text, currency_code
			FROM public.orders
			WHERE id = $1::uuid
			FOR UPDATE`,
			orderID,
		).Scan(&ordStatus, &ordTotal, &ordCur); err != nil {
			return err
		}

		pay, err := lockPayment(ctx, tx, evt.PaymentID)
		if err != nil {
			return err
		}
		if !strings.EqualFold(pay.Provider, providerName) {
			return ErrConflict
		}

		// Dual validation against both order and payment totals/currencies (AUD-014).
		if err := VerifyExpectedAmountAndCurrency(ordTotal, ordCur, evt.Amount, evt.CurrencyCode); err != nil {
			return err
		}
		if err := VerifyExpectedAmountAndCurrency(pay.Amount, pay.CurrencyCode, evt.Amount, evt.CurrencyCode); err != nil {
			return err
		}

		// Validate explicit webhook state transition.
		lateCaptureOnCancelled := ordStatus == string(orders.OrderStatusCancelled) && evt.Status == PaymentStatusPaid
		if !isValidWebhookTransition(pay.Status, evt.Status, lateCaptureOnCancelled) {
			return fmt.Errorf("%w: invalid payment webhook transition %s -> %s", ErrInvalidTransition, pay.Status, evt.Status)
		}

		// Idempotent insert of event_reference first (handles concurrent duplicate deliveries safely).
		tag, err := tx.Exec(ctx, `
			INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, event_reference, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6::jsonb)
			ON CONFLICT (store_id, event_reference) WHERE event_reference IS NOT NULL DO NOTHING`,
			tc.TenantID, tc.StoreID, pay.ID, evt.EventType, evt.EventReference, metadataJSON,
		)
		if err != nil {
			return mapPaymentPGError(err)
		}
		if tag.RowsAffected() == 0 {
			loaded, loadErr := loadPaymentFull(ctx, tx, pay.ID)
			if loadErr != nil {
				return loadErr
			}
			out = loaded
			replayed = true
			return nil
		}

		var txRef *string
		if strings.TrimSpace(evt.ProviderTransactionRef) != "" {
			v := strings.TrimSpace(evt.ProviderTransactionRef)
			txRef = &v
		} else {
			txRef = pay.ProviderTransactionRef
		}

		txOccurredAt := time.Now().UTC()
		if evt.OccurredAt != nil {
			txOccurredAt = evt.OccurredAt.UTC()
		}

		nextRefunded := pay.RefundedAmount
		switch evt.Status {
		case PaymentStatusPaid:
			// If returning from refund_pending to paid, fail the pending refund reservation(s) to release balance.
			if pay.Status == PaymentStatusRefundPending {
				if _, err := tx.Exec(ctx, `
					UPDATE public.payment_transactions
					SET status = 'failed', occurred_at = $2, metadata = $3::jsonb
					WHERE payment_id = $1::uuid AND transaction_type = 'refund' AND status = 'pending'`,
					pay.ID, txOccurredAt, metadataJSON,
				); err != nil {
					return err
				}
			} else if pay.Status != PaymentStatusPaid && pay.Status != PaymentStatusPartiallyRefunded && pay.Status != PaymentStatusRefunded {
				if _, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
					TenantID:          tc.TenantID,
					StoreID:           tc.StoreID,
					PaymentID:         pay.ID,
					OrderID:           pay.OrderID,
					TransactionType:   TxTypeCollection,
					Status:            TxStatusSucceeded,
					Direction:         TxDirectionInflow,
					Amount:            pay.Amount,
					CurrencyCode:      pay.CurrencyCode,
					Provider:          pay.Provider,
					ProviderReference: txRef,
					IdempotencyKey:    "webhook:" + evt.EventReference + ":collection",
					OccurredAt:        txOccurredAt,
					MetadataJSON:      metadataJSON,
				}); err != nil {
					return mapPaymentPGError(err)
				}
			}
		case PaymentStatusFailed:
			if _, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
				TenantID:          tc.TenantID,
				StoreID:           tc.StoreID,
				PaymentID:         pay.ID,
				OrderID:           pay.OrderID,
				TransactionType:   TxTypeCollection,
				Status:            TxStatusFailed,
				Direction:         TxDirectionInflow,
				Amount:            pay.Amount,
				CurrencyCode:      pay.CurrencyCode,
				Provider:          pay.Provider,
				ProviderReference: txRef,
				IdempotencyKey:    "webhook:" + evt.EventReference + ":failed",
				OccurredAt:        txOccurredAt,
				MetadataJSON:      metadataJSON,
			}); err != nil {
				return mapPaymentPGError(err)
			}
		case PaymentStatusRefundPending:
			totals, err := loadPaymentLedgerTotals(ctx, tx, pay.ID)
			if err != nil {
				return err
			}
			elig := ComputePaymentEligibility(parseMinorOrZero(pay.Amount), parseMinorOrZero(pay.RefundedAmount), pay.Status, totals)
			var refMinor int64
			if strings.TrimSpace(evt.RefundAmount) != "" {
				refMinor = parseMinorOrZero(evt.RefundAmount)
			} else {
				refMinor = elig.RemainingOutflowMinor
			}
			if err := ValidateOutflowEligibility(elig, OutflowRefund, refMinor); err != nil {
				return err
			}
			refAmt, _ := cart.FormatMinorUnits(refMinor)
			if _, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
				TenantID:        tc.TenantID,
				StoreID:         tc.StoreID,
				PaymentID:       pay.ID,
				OrderID:         pay.OrderID,
				TransactionType: TxTypeRefund,
				Status:          TxStatusPending,
				Direction:       TxDirectionOutflow,
				Amount:          refAmt,
				CurrencyCode:    pay.CurrencyCode,
				Provider:        pay.Provider,
				IdempotencyKey:  "webhook:" + evt.EventReference + ":refund",
				OccurredAt:      txOccurredAt,
				MetadataJSON:    metadataJSON,
			}); err != nil {
				return mapPaymentPGError(err)
			}
		case PaymentStatusRefunded, PaymentStatusPartiallyRefunded:
			payMinor := parseMinorOrZero(pay.Amount)
			prevRefMinor := parseMinorOrZero(pay.RefundedAmount)
			totals, err := loadPaymentLedgerTotals(ctx, tx, pay.ID)
			if err != nil {
				return err
			}
			elig := ComputePaymentEligibility(payMinor, prevRefMinor, pay.Status, totals)
			var deltaMinor int64
			if strings.TrimSpace(evt.RefundAmount) != "" {
				deltaMinor = parseMinorOrZero(evt.RefundAmount)
			} else if evt.Status == PaymentStatusRefunded {
				deltaMinor = elig.CollectedMinor - elig.ReversalsSucceededMinor - elig.RefundsSucceededMinor
				if deltaMinor < 0 {
					deltaMinor = 0
				}
			}
			if deltaMinor > 0 {
				// Finalize matching pending refund row if one exists; otherwise validate canonical eligibility and insert.
				var pendingTxID string
				pErr := tx.QueryRow(ctx, `
					SELECT id::text
					FROM public.payment_transactions
					WHERE payment_id = $1::uuid
					  AND transaction_type = 'refund'
					  AND status = 'pending'
					  AND amount = $2::numeric(12,2)
					ORDER BY created_at ASC
					LIMIT 1
					FOR UPDATE`,
					pay.ID, formatSignedMinor(deltaMinor),
				).Scan(&pendingTxID)
				if pErr == nil {
					if _, err := tx.Exec(ctx, `
						UPDATE public.payment_transactions
						SET status = 'succeeded', occurred_at = $2, metadata = $3::jsonb
						WHERE id = $1::uuid`,
						pendingTxID, txOccurredAt, metadataJSON,
					); err != nil {
						return err
					}
				} else if errors.Is(pErr, pgx.ErrNoRows) {
					if err := ValidateOutflowEligibility(elig, OutflowRefund, deltaMinor); err != nil {
						return err
					}
					if _, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
						TenantID:        tc.TenantID,
						StoreID:         tc.StoreID,
						PaymentID:       pay.ID,
						OrderID:         pay.OrderID,
						TransactionType: TxTypeRefund,
						Status:          TxStatusSucceeded,
						Direction:       TxDirectionOutflow,
						Amount:          formatSignedMinor(deltaMinor),
						CurrencyCode:    pay.CurrencyCode,
						Provider:        pay.Provider,
						IdempotencyKey:  "webhook:" + evt.EventReference + ":refund",
						OccurredAt:      txOccurredAt,
						MetadataJSON:    metadataJSON,
					}); err != nil {
						return mapPaymentPGError(err)
					}
				} else {
					return pErr
				}
				nextRefMinor := prevRefMinor + deltaMinor
				if nextRefMinor > payMinor {
					return ErrConflict
				}
				nextRefunded, _ = cart.FormatMinorUnits(nextRefMinor)
			}
		}

		// Record actual provider fee only when authoritative fee data is supplied.
		if feeRaw := strings.TrimSpace(evt.FeeAmount); feeRaw != "" {
			feeStr, feeMinor, feeErr := catalog.ParseDecimalPrice(feeRaw, "fee_amount")
			if feeErr != nil || feeMinor < 0 {
				return fmt.Errorf("%w: invalid webhook fee_amount", ErrInvalidInput)
			}
			if feeMinor > 0 {
				if _, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
					TenantID:        tc.TenantID,
					StoreID:         tc.StoreID,
					PaymentID:       pay.ID,
					OrderID:         pay.OrderID,
					TransactionType: TxTypeFee,
					Status:          TxStatusSucceeded,
					Direction:       TxDirectionOutflow,
					Amount:          feeStr,
					CurrencyCode:    pay.CurrencyCode,
					Provider:        pay.Provider,
					IdempotencyKey:  "webhook:" + evt.EventReference + ":fee",
					OccurredAt:      txOccurredAt,
					MetadataJSON:    metadataJSON,
				}); err != nil {
					return mapPaymentPGError(err)
				}
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.payments
			SET status = $2,
			    provider_transaction_ref = COALESCE($3, provider_transaction_ref),
			    refunded_amount = $4::numeric(12,2),
			    refund_required = CASE WHEN $5 THEN TRUE ELSE refund_required END,
			    collected_at = CASE WHEN $2 = 'paid' AND collected_at IS NULL THEN $6 ELSE collected_at END,
			    updated_at = NOW()
			WHERE id = $1::uuid`,
			pay.ID, string(evt.Status), txRef, nextRefunded, lateCaptureOnCancelled, txOccurredAt,
		); err != nil {
			return mapPaymentPGError(err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.orders
			SET payment_status = $2,
			    refund_required = CASE WHEN $3 THEN TRUE ELSE refund_required END,
			    updated_at = NOW()
			WHERE id = $1::uuid`,
			pay.OrderID, string(ToOrderPaymentStatus(evt.Status)), lateCaptureOnCancelled,
		); err != nil {
			return err
		}

		loaded, err := loadPaymentFull(ctx, tx, pay.ID)
		if err != nil {
			return err
		}
		out = loaded
		return nil
	})
	if err != nil {
		return Payment{}, false, err
	}
	return out, replayed, nil
}

func lookupPaymentOrderID(ctx context.Context, tx pgx.Tx, paymentID string) (string, error) {
	var orderID string
	err := tx.QueryRow(ctx, `
		SELECT order_id::text
		FROM public.payments
		WHERE id = $1::uuid`,
		paymentID,
	).Scan(&orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return orderID, nil
}

func isValidWebhookTransition(from, to PaymentStatus, lateCaptureOnCancelled bool) bool {
	if from == to {
		return true
	}
	if lateCaptureOnCancelled && (from == PaymentStatusPending || from == PaymentStatusAuthorized || from == PaymentStatusCancelled || from == PaymentStatusFailed) {
		return true
	}
	switch from {
	case PaymentStatusPending:
		return to == PaymentStatusAuthorized || to == PaymentStatusPaid || to == PaymentStatusFailed || to == PaymentStatusCancelled
	case PaymentStatusAuthorized:
		return to == PaymentStatusPaid || to == PaymentStatusFailed || to == PaymentStatusCancelled
	case PaymentStatusPaid:
		return to == PaymentStatusRefundPending || to == PaymentStatusPartiallyRefunded || to == PaymentStatusRefunded
	case PaymentStatusRefundPending:
		return to == PaymentStatusPartiallyRefunded || to == PaymentStatusRefunded || to == PaymentStatusPaid
	case PaymentStatusPartiallyRefunded:
		return to == PaymentStatusRefunded || to == PaymentStatusRefundPending
	case PaymentStatusFailed:
		return to == PaymentStatusPending || to == PaymentStatusAuthorized || to == PaymentStatusPaid || to == PaymentStatusCancelled
	case PaymentStatusCancelled, PaymentStatusRefunded:
		return false
	default:
		return false
	}
}

func lockPayment(ctx context.Context, tx pgx.Tx, paymentID string) (Payment, error) {
	p, err := scanPayment(tx.QueryRow(ctx, `
		SELECT p.id::text, p.tenant_id::text, p.store_id::text, p.order_id::text, o.order_number,
		       p.payment_method_id::text, p.provider, p.payment_method,
		       p.amount::text, p.refunded_amount::text, p.currency_code, p.status,
		       p.provider_transaction_ref, p.collected_by::text, p.collected_at, p.collection_note,
		       p.refund_required, p.created_at, p.updated_at
		FROM public.payments p
		INNER JOIN public.orders o ON o.id = p.order_id
		WHERE p.id = $1::uuid
		FOR UPDATE OF p`,
		paymentID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}
		return Payment{}, err
	}
	return p, nil
}

func loadPaymentFull(ctx context.Context, tx pgx.Tx, paymentID string) (Payment, error) {
	p, err := scanPayment(tx.QueryRow(ctx, `
		SELECT p.id::text, p.tenant_id::text, p.store_id::text, p.order_id::text, o.order_number,
		       p.payment_method_id::text, p.provider, p.payment_method,
		       p.amount::text, p.refunded_amount::text, p.currency_code, p.status,
		       p.provider_transaction_ref, p.collected_by::text, p.collected_at, p.collection_note,
		       p.refund_required, p.created_at, p.updated_at
		FROM public.payments p
		INNER JOIN public.orders o ON o.id = p.order_id
		WHERE p.id = $1::uuid`,
		paymentID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}
		return Payment{}, err
	}

	totals, err := loadPaymentLedgerTotals(ctx, tx, p.ID)
	if err != nil {
		return Payment{}, err
	}
	applyEligibilityToPayment(&p, totals)

	events, err := fetchPaymentEvents(ctx, tx, p.ID)
	if err != nil {
		return Payment{}, err
	}
	p.Events = events
	return p, nil
}

func fetchPaymentEvents(ctx context.Context, tx pgx.Tx, paymentID string) ([]PaymentEvent, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, payment_id::text, event_type, event_reference, actor_user_id::text, metadata, created_at
		FROM public.payment_events
		WHERE payment_id = $1::uuid
		ORDER BY created_at ASC, id ASC`,
		paymentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PaymentEvent
	for rows.Next() {
		var ev PaymentEvent
		var rawMeta []byte
		if err := rows.Scan(&ev.ID, &ev.PaymentID, &ev.EventType, &ev.EventReference, &ev.ActorUserID, &rawMeta, &ev.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rawMeta, &ev.Metadata); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []PaymentEvent{}
	}
	return out, nil
}

func scanPaymentMethod(row pgx.Row) (PaymentMethod, error) {
	var pm PaymentMethod
	var rawCfg []byte
	if err := row.Scan(
		&pm.ID, &pm.TenantID, &pm.StoreID, &pm.Provider, &pm.MethodType,
		&pm.DisplayName, &pm.Enabled, &rawCfg, &pm.SortOrder, &pm.CreatedAt, &pm.UpdatedAt,
	); err != nil {
		return PaymentMethod{}, err
	}
	if err := json.Unmarshal(rawCfg, &pm.Configuration); err != nil {
		return PaymentMethod{}, err
	}
	return pm, nil
}

func scanPayment(row pgx.Row) (Payment, error) {
	var p Payment
	var status string
	if err := row.Scan(
		&p.ID, &p.TenantID, &p.StoreID, &p.OrderID, &p.OrderNumber,
		&p.PaymentMethodID, &p.Provider, &p.PaymentMethod,
		&p.Amount, &p.RefundedAmount, &p.CurrencyCode, &status,
		&p.ProviderTransactionRef, &p.CollectedBy, &p.CollectedAt, &p.CollectionNote,
		&p.RefundRequired, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return Payment{}, err
	}
	p.Status = PaymentStatus(status)
	p.CurrencyCode = strings.TrimSpace(p.CurrencyCode)
	return p, nil
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}

func mapPaymentPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "payment_methods_store_method_type_unique":
			return fmt.Errorf("%w: payment method already configured for store", ErrConflict)
		case "payments_provider_tx_ref_unique":
			return fmt.Errorf("%w: duplicate provider transaction reference", ErrConflict)
		case "payments_order_cod_active_unique":
			return fmt.Errorf("%w: active COD payment already exists for order", ErrConflict)
		case "payment_events_store_ref_unique":
			return fmt.Errorf("%w: duplicate payment event reference", ErrConflict)
		case "payment_transactions_store_idempotency_unique":
			return fmt.Errorf("%w: duplicate transaction idempotency key", ErrConflict)
		case "payment_transactions_store_provider_ref_unique":
			return fmt.Errorf("%w: duplicate transaction provider reference", ErrConflict)
		case "payment_transactions_payment_collection_unique":
			return fmt.Errorf("%w: payment already has a succeeded collection transaction", ErrInvalidTransition)
		case "payment_transactions_related_reversal_unique":
			return fmt.Errorf("%w: collection transaction has already been reversed", ErrConflict)
		}
		return fmt.Errorf("%w: duplicate payment conflict", ErrConflict)
	}
	return err
}

func randomHexID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
