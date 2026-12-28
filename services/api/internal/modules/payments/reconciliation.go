package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/jackc/pgx/v5"
)

const ledgerTxSelectCols = `
	t.id::text, t.tenant_id::text, t.store_id::text, t.payment_id::text, t.order_id::text, o.order_number,
	t.transaction_type, t.status, t.direction, t.amount::text, t.currency_code, t.provider,
	t.provider_reference, t.idempotency_key, t.related_transaction_id::text, t.actor_user_id::text,
	t.reason, t.occurred_at, t.created_at, t.metadata`

// ListTransactions returns paginated store-scoped immutable ledger transactions.
func (r *PostgresRepository) ListTransactions(
	ctx context.Context,
	sc middleware.StoreContext,
	filter TransactionFilter,
) ([]PaymentTransaction, PageMeta, error) {
	var items []PaymentTransaction
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var payPtr, ordPtr, typePtr, statusPtr, provPtr *string
		if filter.PaymentID != "" {
			payPtr = &filter.PaymentID
		}
		if filter.OrderID != "" {
			ordPtr = &filter.OrderID
		}
		if filter.TransactionType != "" {
			typePtr = &filter.TransactionType
		}
		if filter.Status != "" {
			statusPtr = &filter.Status
		}
		if filter.Provider != "" {
			provPtr = &filter.Provider
		}

		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.payment_transactions t
			WHERE t.store_id = $1::uuid
			  AND ($2::uuid IS NULL OR t.payment_id = $2::uuid)
			  AND ($3::uuid IS NULL OR t.order_id = $3::uuid)
			  AND ($4::text IS NULL OR t.transaction_type = $4)
			  AND ($5::text IS NULL OR t.status = $5)
			  AND ($6::text IS NULL OR t.provider = $6)
			  AND ($7::timestamptz IS NULL OR t.occurred_at >= $7::timestamptz)
			  AND ($8::timestamptz IS NULL OR t.occurred_at < $8::timestamptz)`,
			sc.StoreID, payPtr, ordPtr, typePtr, statusPtr, provPtr, filter.From, filter.To,
		).Scan(&total); err != nil {
			return err
		}

		offset := (filter.Page - 1) * filter.Limit
		rows, err := tx.Query(ctx, `
			SELECT `+ledgerTxSelectCols+`
			FROM public.payment_transactions t
			INNER JOIN public.orders o ON o.id = t.order_id AND o.store_id = t.store_id
			WHERE t.store_id = $1::uuid
			  AND ($2::uuid IS NULL OR t.payment_id = $2::uuid)
			  AND ($3::uuid IS NULL OR t.order_id = $3::uuid)
			  AND ($4::text IS NULL OR t.transaction_type = $4)
			  AND ($5::text IS NULL OR t.status = $5)
			  AND ($6::text IS NULL OR t.provider = $6)
			  AND ($7::timestamptz IS NULL OR t.occurred_at >= $7::timestamptz)
			  AND ($8::timestamptz IS NULL OR t.occurred_at < $8::timestamptz)
			ORDER BY t.occurred_at DESC, t.id DESC
			LIMIT $9 OFFSET $10`,
			sc.StoreID, payPtr, ordPtr, typePtr, statusPtr, provPtr, filter.From, filter.To, filter.Limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			rec, err := scanTransaction(rows)
			if err != nil {
				return err
			}
			items = append(items, rec)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, PageMeta{}, fmt.Errorf("payments: list transactions: %w", err)
	}
	if items == nil {
		items = []PaymentTransaction{}
	}
	return items, PageMeta{Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

// GetTransactionByID returns one store-scoped immutable ledger transaction.
func (r *PostgresRepository) GetTransactionByID(
	ctx context.Context,
	sc middleware.StoreContext,
	txID string,
) (PaymentTransaction, error) {
	var out PaymentTransaction
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rec, err := scanTransaction(tx.QueryRow(ctx, `
			SELECT `+ledgerTxSelectCols+`
			FROM public.payment_transactions t
			INNER JOIN public.orders o ON o.id = t.order_id
			WHERE t.id = $1::uuid`, txID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = rec
		return nil
	})
	if err != nil {
		return PaymentTransaction{}, err
	}
	return out, nil
}

// RecordReversal appends an immutable reversal transaction against a prior succeeded collection
// without mutating or deleting the original collection row.
// Canonical lock order: orders FOR UPDATE -> payments FOR UPDATE.
func (r *PostgresRepository) RecordReversal(
	ctx context.Context,
	sc middleware.StoreContext,
	paymentID string,
	input RecordReversalInput,
) (PaymentTransaction, bool, error) {
	var out PaymentTransaction
	var replayed bool

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if existing, ok, err := findTxByIdempotencyKey(ctx, tx, sc.StoreID, input.IdempotencyKey); err != nil {
			return err
		} else if ok {
			if existing.PaymentID != paymentID || existing.TransactionType != TxTypeReversal {
				return fmt.Errorf("%w: idempotency_key already used for another transaction", ErrConflict)
			}
			out = existing
			replayed = true
			return nil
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

		// Verify related transaction belongs to this exact payment and is a succeeded collection.
		var relAmount, relCur, relType, relStatus string
		if err := tx.QueryRow(ctx, `
			SELECT amount::text, currency_code, transaction_type, status
			FROM public.payment_transactions
			WHERE id = $1::uuid AND payment_id = $2::uuid`,
			input.RelatedTransactionID, pay.ID,
		).Scan(&relAmount, &relCur, &relType, &relStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if TransactionType(relType) != TxTypeCollection || TransactionStatus(relStatus) != TxStatusSucceeded {
			return fmt.Errorf("%w: reversals may only reference a succeeded collection transaction", ErrInvalidTransition)
		}

		_, revMinor, err := catalog.ParseDecimalPrice(input.Amount, "amount")
		if err != nil {
			return err
		}
		if revMinor <= 0 {
			return fmt.Errorf("%w: reversal amount must be positive", ErrInvalidInput)
		}
		_, relMinor, err := catalog.ParseDecimalPrice(relAmount, "related_amount")
		if err != nil {
			return err
		}
		if revMinor > relMinor {
			return fmt.Errorf("%w: reversal amount cannot exceed original collection amount", ErrConflict)
		}

		// Canonical combined outflow bound (LEDGER-001):
		// refunds_succeeded + refunds_pending + reversals_succeeded + reversals_pending + revMinor <= collected.
		totals, err := loadPaymentLedgerTotals(ctx, tx, pay.ID)
		if err != nil {
			return err
		}
		elig := ComputePaymentEligibility(parseMinorOrZero(pay.Amount), parseMinorOrZero(pay.RefundedAmount), pay.Status, totals)
		if err := ValidateOutflowEligibility(elig, OutflowReversal, revMinor); err != nil {
			return err
		}

		occurredAt := time.Now().UTC()
		if input.OccurredAt != nil {
			occurredAt = input.OccurredAt.UTC()
		}
		provRef, err := NormalizeProviderReference(input.ProviderReference)
		if err != nil {
			return err
		}
		metaBytes, err := json.Marshal(map[string]any{
			"related_collection_amount": relAmount,
			"reason":                    input.Reason,
		})
		if err != nil {
			return err
		}

		rec, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
			TenantID:             sc.TenantID,
			StoreID:              sc.StoreID,
			PaymentID:            pay.ID,
			OrderID:              pay.OrderID,
			TransactionType:      TxTypeReversal,
			Status:               TxStatusSucceeded,
			Direction:            TxDirectionOutflow,
			Amount:               input.Amount,
			CurrencyCode:         strings.TrimSpace(relCur),
			Provider:             pay.Provider,
			ProviderReference:    provRef,
			IdempotencyKey:       input.IdempotencyKey,
			RelatedTransactionID: &input.RelatedTransactionID,
			ActorUserID:          &sc.UserID,
			Reason:               input.Reason,
			OccurredAt:           occurredAt,
			MetadataJSON:         metaBytes,
		})
		if err != nil {
			return mapPaymentPGError(err)
		}

		// Clear refund_required only when succeeded refunds + reversals cover collected cash.
		postTotals, err := loadPaymentLedgerTotals(ctx, tx, pay.ID)
		if err != nil {
			return err
		}
		if postTotals.CollectedMinor > 0 && (postTotals.RefundsSucceededMinor+postTotals.ReversalsSucceededMinor) >= postTotals.CollectedMinor {
			if _, err := tx.Exec(ctx, `
				UPDATE public.payments SET refund_required = FALSE, updated_at = NOW() WHERE id = $1::uuid`, pay.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE public.orders SET refund_required = FALSE, updated_at = NOW() WHERE id = $1::uuid`, pay.OrderID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, actor_user_id, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::uuid, $6::jsonb)`,
			sc.TenantID, sc.StoreID, pay.ID, pay.Provider+".reversed", sc.UserID, metaBytes,
		); err != nil {
			return err
		}

		rec.OrderNumber = pay.OrderNumber
		out = rec
		return nil
	})
	if err != nil {
		return PaymentTransaction{}, false, err
	}
	return out, replayed, nil
}

// RecordFee appends an immutable provider fee transaction when verified fee data is available.
func (r *PostgresRepository) RecordFee(
	ctx context.Context,
	sc middleware.StoreContext,
	paymentID string,
	input RecordFeeInput,
) (PaymentTransaction, bool, error) {
	var out PaymentTransaction
	var replayed bool

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if existing, ok, err := findTxByIdempotencyKey(ctx, tx, sc.StoreID, input.IdempotencyKey); err != nil {
			return err
		} else if ok {
			if existing.PaymentID != paymentID || existing.TransactionType != TxTypeFee {
				return fmt.Errorf("%w: idempotency_key already used for another transaction", ErrConflict)
			}
			out = existing
			replayed = true
			return nil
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

		occurredAt := time.Now().UTC()
		if input.OccurredAt != nil {
			occurredAt = input.OccurredAt.UTC()
		}
		provRef, err := NormalizeProviderReference(input.ProviderReference)
		if err != nil {
			return err
		}
		metaBytes, err := json.Marshal(map[string]any{"note": input.Note})
		if err != nil {
			return err
		}

		rec, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
			TenantID:          sc.TenantID,
			StoreID:           sc.StoreID,
			PaymentID:         pay.ID,
			OrderID:           pay.OrderID,
			TransactionType:   TxTypeFee,
			Status:            TxStatusSucceeded,
			Direction:         TxDirectionOutflow,
			Amount:            input.Amount,
			CurrencyCode:      pay.CurrencyCode,
			Provider:          pay.Provider,
			ProviderReference: provRef,
			IdempotencyKey:    input.IdempotencyKey,
			ActorUserID:       &sc.UserID,
			Reason:            input.Note,
			OccurredAt:        occurredAt,
			MetadataJSON:      metaBytes,
		})
		if err != nil {
			return mapPaymentPGError(err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, actor_user_id, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::uuid, $6::jsonb)`,
			sc.TenantID, sc.StoreID, pay.ID, pay.Provider+".fee_recorded", sc.UserID, metaBytes,
		); err != nil {
			return err
		}

		rec.OrderNumber = pay.OrderNumber
		out = rec
		return nil
	})
	if err != nil {
		return PaymentTransaction{}, false, err
	}
	return out, replayed, nil
}

// RecordAdjustment appends an authorized, reasoned compensating transaction without modifying prior history.
func (r *PostgresRepository) RecordAdjustment(
	ctx context.Context,
	sc middleware.StoreContext,
	paymentID string,
	input RecordAdjustmentInput,
) (PaymentTransaction, bool, error) {
	var out PaymentTransaction
	var replayed bool

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if existing, ok, err := findTxByIdempotencyKey(ctx, tx, sc.StoreID, input.IdempotencyKey); err != nil {
			return err
		} else if ok {
			if existing.PaymentID != paymentID || existing.TransactionType != TxTypeAdjustment {
				return fmt.Errorf("%w: idempotency_key already used for another transaction", ErrConflict)
			}
			out = existing
			replayed = true
			return nil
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

		dir, err := NormalizeTransactionDirection(input.Direction)
		if err != nil {
			return err
		}
		occurredAt := time.Now().UTC()
		if input.OccurredAt != nil {
			occurredAt = input.OccurredAt.UTC()
		}
		metaBytes, err := json.Marshal(map[string]any{
			"direction": string(dir),
			"reason":    input.Reason,
		})
		if err != nil {
			return err
		}

		rec, err := insertLedgerTx(ctx, tx, ledgerInsertParams{
			TenantID:        sc.TenantID,
			StoreID:         sc.StoreID,
			PaymentID:       pay.ID,
			OrderID:         pay.OrderID,
			TransactionType: TxTypeAdjustment,
			Status:          TxStatusSucceeded,
			Direction:       dir,
			Amount:          input.Amount,
			CurrencyCode:    pay.CurrencyCode,
			Provider:        pay.Provider,
			IdempotencyKey:  input.IdempotencyKey,
			ActorUserID:     &sc.UserID,
			Reason:          input.Reason,
			OccurredAt:      occurredAt,
			MetadataJSON:    metaBytes,
		})
		if err != nil {
			return mapPaymentPGError(err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, actor_user_id, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'payment.adjustment', $4::uuid, $5::jsonb)`,
			sc.TenantID, sc.StoreID, pay.ID, sc.UserID, metaBytes,
		); err != nil {
			return err
		}

		rec.OrderNumber = pay.OrderNumber
		out = rec
		return nil
	})
	if err != nil {
		return PaymentTransaction{}, false, err
	}
	return out, replayed, nil
}

// ReconcileStore compares current payment records against immutable payment_transactions
// without silently modifying any financial data, returning auditable findings.
// Store-wide totals strictly filter to stores.currency_code (never summing mixed currencies).
func (r *PostgresRepository) ReconcileStore(
	ctx context.Context,
	sc middleware.StoreContext,
) (ReconciliationReport, error) {
	stuckThreshold := DefaultStuckPendingThreshold
	stuckCutoff := time.Now().UTC().Add(-stuckThreshold)
	report := ReconciliationReport{
		GeneratedAt: time.Now().UTC(),
		Findings:    []ReconciliationFinding{},
	}
	report.Summary.StuckPendingThresholdDays = int(stuckThreshold / (24 * time.Hour))

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var currency string
		if err := tx.QueryRow(ctx, `
			SELECT currency_code FROM public.stores WHERE id = $1::uuid AND tenant_id = $2::uuid`,
			sc.StoreID, sc.TenantID,
		).Scan(&currency); err != nil {
			return err
		}
		currency = strings.TrimSpace(currency)
		report.Summary.CurrencyCode = currency

		// 1. Store-currency ledger totals (strictly succeeded movements for cash-flow; pending separate).
		var earliestCollectionAt *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'collection' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'fee' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'inflow' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'outflow' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'pending' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'pending' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				MIN(occurred_at),
				MIN(occurred_at) FILTER (WHERE transaction_type = 'collection' AND status = 'succeeded')
			FROM public.payment_transactions
			WHERE store_id = $1::uuid
			  AND currency_code = $2`,
			sc.StoreID, currency,
		).Scan(
			&report.Summary.TotalCollections,
			&report.Summary.TotalRefunds,
			&report.Summary.TotalReversals,
			&report.Summary.TotalFees,
			&report.Summary.TotalAdjustmentsInflow,
			&report.Summary.TotalAdjustmentsOutflow,
			&report.Summary.PendingRefunds,
			&report.Summary.PendingReversals,
			&report.Summary.LedgerCoverageStartedAt,
			&earliestCollectionAt,
		); err != nil {
			return err
		}

		// Compute NetCashRetained exact in SQL to avoid float64.
		if err := tx.QueryRow(ctx, `
			SELECT CAST(ROUND(
				$1::numeric(18,2) - $2::numeric(18,2) - $3::numeric(18,2) - $4::numeric(18,2) + $5::numeric(18,2) - $6::numeric(18,2),
				2
			) AS NUMERIC(18,2))::text`,
			report.Summary.TotalCollections,
			report.Summary.TotalRefunds,
			report.Summary.TotalReversals,
			report.Summary.TotalFees,
			report.Summary.TotalAdjustmentsInflow,
			report.Summary.TotalAdjustmentsOutflow,
		).Scan(&report.Summary.NetCashRetained); err != nil {
			return err
		}

		// 2. Point-in-time pending collections & outstanding refund obligations (LEDGER-002: subtracts succeeded reversals!).
		if err := tx.QueryRow(ctx, `
			WITH rev_agg AS (
				SELECT
					t.payment_id,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'reversal' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS reversed_total
				FROM public.payment_transactions t
				WHERE t.store_id = $1::uuid
				  AND t.currency_code = $2
				GROUP BY t.payment_id
			)
			SELECT
				CAST(ROUND(COALESCE(SUM(CASE WHEN p.status IN ('pending', 'authorized') AND o.order_status <> 'cancelled' THEN p.amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN p.payment_method = 'cod' AND p.status = 'pending' AND o.order_status <> 'cancelled' THEN p.amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE
					WHEN p.status IN ('paid', 'partially_refunded')
					 AND (o.order_status = 'cancelled' OR o.refund_required = TRUE OR p.refund_required = TRUE)
					THEN GREATEST(p.amount - p.refunded_amount - COALESCE(ra.reversed_total, 0), 0)
					ELSE 0
				END), 0), 2) AS NUMERIC(18,2))::text
			FROM public.payments p
			INNER JOIN public.orders o ON o.id = p.order_id AND o.store_id = p.store_id
			LEFT JOIN rev_agg ra ON ra.payment_id = p.id
			WHERE p.store_id = $1::uuid
			  AND p.currency_code = $2`,
			sc.StoreID, currency,
		).Scan(
			&report.Summary.PendingCollections,
			&report.Summary.PendingCODCollections,
			&report.Summary.OutstandingRefundAmount,
		); err != nil {
			return err
		}

		// 3. Per-payment anomaly detection (LEDGER-001/002/003/006).
		rows, err := tx.Query(ctx, `
			WITH tx_agg AS (
				SELECT
					t.payment_id,
					COUNT(*)::bigint AS tx_count,
					COUNT(*) FILTER (WHERE t.transaction_type = 'collection' AND t.status = 'succeeded')::bigint AS collection_count,
					COUNT(*) FILTER (WHERE t.transaction_type = 'refund' AND t.status = 'succeeded' AND COALESCE(t.metadata->>'legacy_pre_ledger_payment', 'false') = 'true')::bigint AS legacy_refund_count,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'collection' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS tx_collected,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'refund' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS tx_refunded,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'refund' AND t.status = 'succeeded' AND COALESCE(t.metadata->>'legacy_pre_ledger_payment', 'false') = 'true' THEN t.amount ELSE 0 END), 0) AS tx_legacy_refunded,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'refund' AND t.status = 'pending' THEN t.amount ELSE 0 END), 0) AS tx_refund_pending,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'reversal' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS tx_reversed,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'reversal' AND t.status = 'pending' THEN t.amount ELSE 0 END), 0) AS tx_rev_pending,
					BOOL_OR(t.currency_code <> p_cur.currency_code OR t.currency_code <> $2) AS has_currency_mismatch
				FROM public.payment_transactions t
				INNER JOIN public.payments p_cur ON p_cur.id = t.payment_id
				WHERE t.store_id = $1::uuid
				GROUP BY t.payment_id
			)
			SELECT
				p.id::text, p.order_id::text, o.order_number, p.payment_method, p.status,
				p.amount::text, p.refunded_amount::text, p.currency_code, o.currency_code,
				p.created_at,
				COALESCE(a.tx_count, 0)::bigint,
				COALESCE(a.collection_count, 0)::bigint,
				COALESCE(a.legacy_refund_count, 0)::bigint,
				COALESCE(a.tx_collected, 0)::text,
				COALESCE(a.tx_refunded, 0)::text,
				COALESCE(a.tx_legacy_refunded, 0)::text,
				COALESCE(a.tx_refund_pending, 0)::text,
				COALESCE(a.tx_reversed, 0)::text,
				COALESCE(a.tx_rev_pending, 0)::text,
				COALESCE(a.has_currency_mismatch, FALSE)
			FROM public.payments p
			INNER JOIN public.orders o ON o.id = p.order_id AND o.store_id = p.store_id
			LEFT JOIN tx_agg a ON a.payment_id = p.id
			WHERE p.store_id = $1::uuid
			ORDER BY p.created_at DESC, p.id DESC`,
			sc.StoreID, currency,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		unreconciledSet := make(map[string]struct{})
		for rows.Next() {
			var (
				pid, oid, ordNum, method, status, amountStr, refundedStr, pCur, oCur string
				payCreatedAt                                                         time.Time
				txCount, collCount, legacyRefCount                                   int64
				txColl, txRef, txLegacyRef, txRefPend, txRev, txRevPend              string
				curMismatch                                                          bool
			)
			if err := rows.Scan(
				&pid, &oid, &ordNum, &method, &status,
				&amountStr, &refundedStr, &pCur, &oCur,
				&payCreatedAt,
				&txCount, &collCount, &legacyRefCount,
				&txColl, &txRef, &txLegacyRef, &txRefPend, &txRev, &txRevPend, &curMismatch,
			); err != nil {
				return err
			}
			pCur = strings.TrimSpace(pCur)
			oCur = strings.TrimSpace(oCur)
			pidCopy, oidCopy := pid, oid

			addFinding := func(f ReconciliationFinding) {
				f.PaymentID = &pidCopy
				f.OrderID = &oidCopy
				f.OrderNumber = ordNum
				report.Findings = append(report.Findings, f)
				unreconciledSet[pid] = struct{}{}
			}

			if pCur != oCur || pCur != currency || curMismatch {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyCurrencyMismatch,
					Severity:    "high",
					Message:     "Currency mismatch detected across store, order, payment, or ledger transactions.",
					Expected:    currency,
					Actual:      pCur,
				})
			}

			if method == MethodTypeCOD && collCount > 1 {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyDuplicateCODCollection,
					Severity:    "high",
					Message:     "Multiple succeeded COD collection transactions exist for this payment.",
					Expected:    "1",
					Actual:      fmt.Sprintf("%d", collCount),
				})
			}

			st := PaymentStatus(status)
			isPaidState := st == PaymentStatusPaid || st == PaymentStatusPartiallyRefunded || st == PaymentStatusRefunded
			isLegacy := false
			if isPaidState && collCount == 0 {
				// LEDGER-003: Do NOT rely on txCount == 0 (breaks after a legacy payment is refunded!).
				// A payment is legacy pre-ledger only if explicitly tagged with legacy_pre_ledger_payment
				// OR created strictly before the earliest succeeded collection transaction in this store.
				if legacyRefCount > 0 || earliestCollectionAt == nil || payCreatedAt.Before(*earliestCollectionAt) {
					isLegacy = true
					report.Summary.LegacyPaidWithoutLedger++
				}
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyPaidWithoutCollectionTx,
					Severity:    ternarySeverity(isLegacy, "info", "high"),
					Legacy:      isLegacy,
					Message:     "Payment is marked paid/refunded without a succeeded collection ledger transaction.",
					Expected:    amountStr,
					Actual:      "0.00",
				})
			}

			// LEDGER-006: Succeeded collection attached to a non-paid payment state.
			if collCount > 0 && (st == PaymentStatusPending || st == PaymentStatusAuthorized || st == PaymentStatusFailed || st == PaymentStatusCancelled) {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyCollectionWithoutPaidState,
					Severity:    "high",
					Message:     fmt.Sprintf("Payment has a succeeded collection ledger row but payment.status is %q.", status),
					Expected:    "paid",
					Actual:      status,
				})
			}

			if st == PaymentStatusRefundPending && parseMinorOrZero(txRefPend) == 0 {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyMissingTransactionRecords,
					Severity:    "medium",
					Message:     "Payment is in refund_pending status with no pending refund transaction in the ledger.",
				})
			}

			refMinor := parseMinorOrZero(refundedStr)
			txRefMinor := parseMinorOrZero(txRef)
			txLegacyRefMinor := parseMinorOrZero(txLegacyRef)
			txRefPendMinor := parseMinorOrZero(txRefPend)
			txRevMinor := parseMinorOrZero(txRev)
			txRevPendMinor := parseMinorOrZero(txRevPend)
			txCollMinor := parseMinorOrZero(txColl)
			amtMinor := parseMinorOrZero(amountStr)

			if collCount > 0 && refMinor != txRefMinor {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyRefundAmountMismatch,
					Severity:    "high",
					Message:     "payments.refunded_amount does not match the sum of succeeded refund ledger transactions.",
					Expected:    txRef,
					Actual:      refundedStr,
				})
			} else if isLegacy && (legacyRefCount > 0 || txRefMinor > 0) && refMinor < txRefMinor {
				// LEDGER-003: Legacy payments must never have fewer cumulative refunds than ledger refund rows.
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyRefundAmountMismatch,
					Severity:    "high",
					Legacy:      true,
					Message:     "Legacy payment refunded_amount is less than recorded post-ledger refund transactions.",
					Expected:    txRef,
					Actual:      refundedStr,
				})
			} else if isLegacy && txRefMinor > 0 && txLegacyRefMinor == 0 && refMinor != txRefMinor {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyRefundAmountMismatch,
					Severity:    "high",
					Legacy:      true,
					Message:     "Legacy payment has untagged refund ledger rows inconsistent with payments.refunded_amount.",
					Expected:    txRef,
					Actual:      refundedStr,
				})
			}

			if refMinor > amtMinor || (collCount > 0 && (txRefMinor+txRefPendMinor) > txCollMinor) {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyOverRefunded,
					Severity:    "high",
					Message:     "Refunded amount (including pending refunds) exceeds collected cash.",
					Expected:    txColl,
					Actual:      formatSignedMinor(txRefMinor + txRefPendMinor),
				})
			}

			// LEDGER-001 / LEDGER-006: Check combined committed outflows (succeeded + pending refunds & reversals).
			combinedCommitted := txRefMinor + txRefPendMinor + txRevMinor + txRevPendMinor
			if collCount > 0 && combinedCommitted > txCollMinor {
				anomType := AnomalyCombinedOutflowExceeded
				if (txRefMinor + txRevMinor) <= txCollMinor {
					anomType = AnomalyPendingOutflowExceeded
				}
				addFinding(ReconciliationFinding{
					AnomalyType: anomType,
					Severity:    "high",
					Message:     "Combined succeeded and pending refunds/reversals exceed collected cash.",
					Expected:    txColl,
					Actual:      formatSignedMinor(combinedCommitted),
				})
			}

			if collCount > 0 && (txCollMinor-txRefMinor-txRevMinor) < 0 {
				addFinding(ReconciliationFinding{
					AnomalyType: AnomalyNegativeRetainedAmount,
					Severity:    "high",
					Message:     "Retained cash (collections - refunds - reversals) is negative for this payment.",
					Expected:    ">= 0.00",
					Actual:      formatSignedMinor(txCollMinor - txRefMinor - txRevMinor),
				})
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}

		// 4. LEDGER-006: Stuck pending transactions older than stuckPendingThreshold.
		stuckRows, err := tx.Query(ctx, `
			SELECT t.id::text, t.payment_id::text, t.order_id::text, o.order_number,
			       t.transaction_type, t.amount::text, t.currency_code, t.created_at
			FROM public.payment_transactions t
			INNER JOIN public.orders o ON o.id = t.order_id
			WHERE t.store_id = $1::uuid
			  AND t.status = 'pending'
			  AND t.created_at < $2
			ORDER BY t.created_at ASC
			LIMIT 100`, sc.StoreID, stuckCutoff)
		if err != nil {
			return err
		}
		defer stuckRows.Close()
		for stuckRows.Next() {
			var txID, pid, oid, ordNum, txType, amt, cur string
			var createdAt time.Time
			if err := stuckRows.Scan(&txID, &pid, &oid, &ordNum, &txType, &amt, &cur, &createdAt); err != nil {
				return err
			}
			pidCopy, oidCopy := pid, oid
			report.Summary.StuckPendingCount++
			report.Findings = append(report.Findings, ReconciliationFinding{
				AnomalyType: AnomalyStuckPendingTransaction,
				Severity:    "medium",
				PaymentID:   &pidCopy,
				OrderID:     &oidCopy,
				OrderNumber: ordNum,
				Message:     fmt.Sprintf("Pending %s transaction (%s %s) has remained unresolved since %s.", txType, amt, strings.TrimSpace(cur), createdAt.UTC().Format(time.RFC3339)),
				Actual:      "pending",
			})
			unreconciledSet[pid] = struct{}{}
		}
		if err := stuckRows.Err(); err != nil {
			return err
		}

		// 5. Defensive invalid related_transaction_id scan.
		invRelRows, err := tx.Query(ctx, `
			SELECT t.id::text, t.payment_id::text, t.order_id::text
			FROM public.payment_transactions t
			LEFT JOIN public.payment_transactions r ON r.id = t.related_transaction_id
			WHERE t.store_id = $1::uuid
			  AND t.transaction_type = 'reversal'
			  AND (
				r.id IS NULL
				OR r.payment_id <> t.payment_id
				OR r.order_id <> t.order_id
				OR r.currency_code <> t.currency_code
				OR r.transaction_type <> 'collection'
				OR r.status <> 'succeeded'
			  )`, sc.StoreID)
		if err != nil {
			return err
		}
		defer invRelRows.Close()
		for invRelRows.Next() {
			var txID, pid, oid string
			if err := invRelRows.Scan(&txID, &pid, &oid); err != nil {
				return err
			}
			pidCopy, oidCopy := pid, oid
			report.Findings = append(report.Findings, ReconciliationFinding{
				AnomalyType: AnomalyInvalidRelatedTransaction,
				Severity:    "high",
				PaymentID:   &pidCopy,
				OrderID:     &oidCopy,
				Message:     fmt.Sprintf("Reversal transaction %s references an invalid related transaction.", txID),
			})
			unreconciledSet[pid] = struct{}{}
		}
		if err := invRelRows.Err(); err != nil {
			return err
		}

		// 6. Defensive duplicate provider_reference check (even though DB unique index enforces it).
		dupRows, err := tx.Query(ctx, `
			SELECT provider, provider_reference, COUNT(*)::bigint
			FROM public.payment_transactions
			WHERE store_id = $1::uuid AND provider_reference IS NOT NULL
			GROUP BY provider, provider_reference
			HAVING COUNT(*) > 1`, sc.StoreID)
		if err != nil {
			return err
		}
		defer dupRows.Close()
		for dupRows.Next() {
			var prov, ref string
			var cnt int64
			if err := dupRows.Scan(&prov, &ref, &cnt); err != nil {
				return err
			}
			report.Findings = append(report.Findings, ReconciliationFinding{
				AnomalyType: AnomalyDuplicateProviderReference,
				Severity:    "high",
				Message:     fmt.Sprintf("Duplicate provider_reference %q for provider %q.", ref, prov),
				Expected:    "1",
				Actual:      fmt.Sprintf("%d", cnt),
			})
		}
		if err := dupRows.Err(); err != nil {
			return err
		}

		report.Summary.UnreconciledPaymentsCount = int64(len(unreconciledSet))
		if report.Summary.LegacyPaidWithoutLedger > 0 {
			report.Summary.HistoricalDataNote = fmt.Sprintf(
				"%d paid/refunded payment(s) predate the financial ledger and have no fabricated collection timestamps.",
				report.Summary.LegacyPaidWithoutLedger,
			)
		}
		return nil
	})
	if err != nil {
		return ReconciliationReport{}, fmt.Errorf("payments: reconcile store: %w", err)
	}
	return report, nil
}

func loadPaymentLedgerTotals(ctx context.Context, tx pgx.Tx, paymentID string) (PaymentLedgerTotals, error) {
	var t PaymentLedgerTotals
	var collStr, refSuccStr, refPendStr, revSuccStr, revPendStr string
	err := tx.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE transaction_type = 'collection' AND status = 'succeeded')::bigint,
			COALESCE(SUM(CASE WHEN transaction_type = 'collection' AND status = 'succeeded' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'succeeded' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'pending' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'succeeded' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'pending' THEN amount ELSE 0 END), 0)::text,
			COUNT(*) FILTER (WHERE transaction_type = 'refund' AND status = 'succeeded' AND COALESCE(metadata->>'legacy_pre_ledger_payment', 'false') = 'true')::bigint
		FROM public.payment_transactions
		WHERE payment_id = $1::uuid`,
		paymentID,
	).Scan(&t.CollectionRows, &collStr, &refSuccStr, &refPendStr, &revSuccStr, &revPendStr, &t.LegacyRefundsTagged)
	if err != nil {
		return PaymentLedgerTotals{}, err
	}
	t.CollectedMinor = parseMinorOrZero(collStr)
	t.RefundsSucceededMinor = parseMinorOrZero(refSuccStr)
	t.RefundsPendingMinor = parseMinorOrZero(refPendStr)
	t.ReversalsSucceededMinor = parseMinorOrZero(revSuccStr)
	t.ReversalsPendingMinor = parseMinorOrZero(revPendStr)
	return t, nil
}

func loadPaymentLedgerTotalsBatch(ctx context.Context, tx pgx.Tx, paymentIDs []string) (map[string]PaymentLedgerTotals, error) {
	out := make(map[string]PaymentLedgerTotals, len(paymentIDs))
	if len(paymentIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT
			payment_id::text,
			COUNT(*) FILTER (WHERE transaction_type = 'collection' AND status = 'succeeded')::bigint,
			COALESCE(SUM(CASE WHEN transaction_type = 'collection' AND status = 'succeeded' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'succeeded' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'pending' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'succeeded' THEN amount ELSE 0 END), 0)::text,
			COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'pending' THEN amount ELSE 0 END), 0)::text,
			COUNT(*) FILTER (WHERE transaction_type = 'refund' AND status = 'succeeded' AND COALESCE(metadata->>'legacy_pre_ledger_payment', 'false') = 'true')::bigint
		FROM public.payment_transactions
		WHERE payment_id = ANY($1::uuid[])
		GROUP BY payment_id`,
		paymentIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, collStr, refSuccStr, refPendStr, revSuccStr, revPendStr string
		var t PaymentLedgerTotals
		if err := rows.Scan(&pid, &t.CollectionRows, &collStr, &refSuccStr, &refPendStr, &revSuccStr, &revPendStr, &t.LegacyRefundsTagged); err != nil {
			return nil, err
		}
		t.CollectedMinor = parseMinorOrZero(collStr)
		t.RefundsSucceededMinor = parseMinorOrZero(refSuccStr)
		t.RefundsPendingMinor = parseMinorOrZero(refPendStr)
		t.ReversalsSucceededMinor = parseMinorOrZero(revSuccStr)
		t.ReversalsPendingMinor = parseMinorOrZero(revPendStr)
		out[pid] = t
	}
	return out, rows.Err()
}

func applyEligibilityToPayment(p *Payment, totals PaymentLedgerTotals) {
	elig := ComputePaymentEligibility(parseMinorOrZero(p.Amount), parseMinorOrZero(p.RefundedAmount), p.Status, totals)
	p.RemainingRefundableAmount = formatSignedMinor(elig.RemainingOutflowMinor)
	p.PendingRefundAmount = formatSignedMinor(elig.RefundsPendingMinor)
	p.PendingReversalAmount = formatSignedMinor(elig.ReversalsPendingMinor)
	p.ReversedAmount = formatSignedMinor(elig.ReversalsSucceededMinor)
	p.EffectivePaymentState = elig.EffectiveState
	p.LegacyPreLedger = elig.LegacyFallback
}

type ledgerInsertParams struct {
	TenantID             string
	StoreID              string
	PaymentID            string
	OrderID              string
	TransactionType      TransactionType
	Status               TransactionStatus
	Direction            TransactionDirection
	Amount               string
	CurrencyCode         string
	Provider             string
	ProviderReference    *string
	IdempotencyKey       string
	RelatedTransactionID *string
	ActorUserID          *string
	Reason               string
	OccurredAt           time.Time
	MetadataJSON         []byte
}

func insertLedgerTx(ctx context.Context, tx pgx.Tx, p ledgerInsertParams) (PaymentTransaction, error) {
	meta := p.MetadataJSON
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	var rec PaymentTransaction
	var txType, status, dir string
	var rawMeta []byte
	err := tx.QueryRow(ctx, `
		INSERT INTO public.payment_transactions (
			tenant_id, store_id, payment_id, order_id,
			transaction_type, status, direction, amount, currency_code,
			provider, provider_reference, idempotency_key, related_transaction_id,
			actor_user_id, reason, occurred_at, metadata
		)
		VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4::uuid,
			$5, $6, $7, $8::numeric(12,2), $9,
			$10, $11, $12, $13::uuid,
			$14::uuid, $15, $16, $17::jsonb
		)
		RETURNING id::text, tenant_id::text, store_id::text, payment_id::text, order_id::text, ''::text,
		          transaction_type, status, direction, amount::text, currency_code, provider,
		          provider_reference, idempotency_key, related_transaction_id::text, actor_user_id::text,
		          reason, occurred_at, created_at, metadata`,
		p.TenantID, p.StoreID, p.PaymentID, p.OrderID,
		string(p.TransactionType), string(p.Status), string(p.Direction), p.Amount, strings.ToUpper(strings.TrimSpace(p.CurrencyCode)),
		p.Provider, p.ProviderReference, p.IdempotencyKey, p.RelatedTransactionID,
		p.ActorUserID, strings.TrimSpace(p.Reason), p.OccurredAt.UTC(), meta,
	).Scan(
		&rec.ID, &rec.TenantID, &rec.StoreID, &rec.PaymentID, &rec.OrderID, &rec.OrderNumber,
		&txType, &status, &dir, &rec.Amount, &rec.CurrencyCode, &rec.Provider,
		&rec.ProviderReference, &rec.IdempotencyKey, &rec.RelatedTransactionID, &rec.ActorUserID,
		&rec.Reason, &rec.OccurredAt, &rec.CreatedAt, &rawMeta,
	)
	if err != nil {
		return PaymentTransaction{}, err
	}
	rec.TransactionType = TransactionType(txType)
	rec.Status = TransactionStatus(status)
	rec.Direction = TransactionDirection(dir)
	rec.CurrencyCode = strings.TrimSpace(rec.CurrencyCode)
	rec.OccurredAt = rec.OccurredAt.UTC()
	rec.CreatedAt = rec.CreatedAt.UTC()
	if err := json.Unmarshal(rawMeta, &rec.Metadata); err != nil {
		return PaymentTransaction{}, err
	}
	return rec, nil
}

func findTxByIdempotencyKey(ctx context.Context, tx pgx.Tx, storeID, key string) (PaymentTransaction, bool, error) {
	if strings.TrimSpace(key) == "" {
		return PaymentTransaction{}, false, nil
	}
	rec, err := scanTransaction(tx.QueryRow(ctx, `
		SELECT `+ledgerTxSelectCols+`
		FROM public.payment_transactions t
		INNER JOIN public.orders o ON o.id = t.order_id
		WHERE t.store_id = $1::uuid AND t.idempotency_key = $2`,
		storeID, key,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentTransaction{}, false, nil
		}
		return PaymentTransaction{}, false, err
	}
	return rec, true, nil
}

func scanTransaction(row pgx.Row) (PaymentTransaction, error) {
	var rec PaymentTransaction
	var txType, status, dir string
	var rawMeta []byte
	if err := row.Scan(
		&rec.ID, &rec.TenantID, &rec.StoreID, &rec.PaymentID, &rec.OrderID, &rec.OrderNumber,
		&txType, &status, &dir, &rec.Amount, &rec.CurrencyCode, &rec.Provider,
		&rec.ProviderReference, &rec.IdempotencyKey, &rec.RelatedTransactionID, &rec.ActorUserID,
		&rec.Reason, &rec.OccurredAt, &rec.CreatedAt, &rawMeta,
	); err != nil {
		return PaymentTransaction{}, err
	}
	rec.TransactionType = TransactionType(txType)
	rec.Status = TransactionStatus(status)
	rec.Direction = TransactionDirection(dir)
	rec.CurrencyCode = strings.TrimSpace(rec.CurrencyCode)
	rec.OccurredAt = rec.OccurredAt.UTC()
	rec.CreatedAt = rec.CreatedAt.UTC()
	if err := json.Unmarshal(rawMeta, &rec.Metadata); err != nil {
		return PaymentTransaction{}, err
	}
	return rec, nil
}

func parseMinorOrZero(s string) int64 {
	_, minor, err := catalog.ParseDecimalPrice(strings.TrimSpace(s), "amount")
	if err != nil {
		return 0
	}
	return minor
}

func formatSignedMinor(minor int64) string {
	neg := minor < 0
	if neg {
		minor = -minor
	}
	body := fmt.Sprintf("%d.%02d", minor/100, minor%100)
	if neg {
		return "-" + body
	}
	return body
}

func ternarySeverity(isLegacy bool, legacySev, activeSev string) string {
	if isLegacy {
		return legacySev
	}
	return activeSev
}
