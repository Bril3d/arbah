package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

const analyticsQueryTimeout = 5 * time.Second

// PostgresRepository executes tenant-isolated analytics queries via pgxpool and RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("analytics: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

func (r *PostgresRepository) withTx(
	ctx context.Context,
	tenantID, userID, storeID string,
	fn func(ctx context.Context, tx pgx.Tx) error,
) error {
	qCtx, cancel := context.WithTimeout(ctx, analyticsQueryTimeout)
	defer cancel()
	return r.db.WithTenantTx(qCtx, database.TenantContext{
		TenantID: tenantID,
		UserID:   userID,
		StoreID:  storeID,
	}, fn)
}

func (r *PostgresRepository) GetStoreMeta(ctx context.Context, tenantID, userID, storeID string) (StoreMeta, error) {
	var meta StoreMeta
	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT currency_code, time_zone
			FROM public.stores
			WHERE id = $1::uuid AND tenant_id = $2::uuid
		`, storeID, tenantID).Scan(&meta.CurrencyCode, &meta.TimeZone)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StoreMeta{}, ErrNotFound
		}
		return StoreMeta{}, fmt.Errorf("analytics: get store meta: %w", err)
	}
	return meta, nil
}

func (r *PostgresRepository) GetOverviewMetrics(
	ctx context.Context,
	tenantID, userID, storeID string,
	dr DateRange,
) (OverviewMetrics, error) {
	var m OverviewMetrics
	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		// Pre-aggregate payments and order_items per order_id to avoid fan-out multiplication.
		// ANL-002 fix: cash captured on cancelled orders is NOT erased; it remains in
		// amount_paid / net_cash_retained / collected_revenue and surfaces in outstanding_refund_amount
		// until refunded. Failed/cancelled payment attempts never count toward cash or pending totals.
		return tx.QueryRow(ctx, `
			WITH scoped_orders AS (
				SELECT
					o.id,
					o.subtotal,
					o.discount_total,
					o.shipping_total,
					o.tax_total,
					o.grand_total,
					o.order_status,
					o.payment_status,
					o.refund_required
				FROM public.orders o
				WHERE o.store_id = $1::uuid
				  AND o.created_at >= $2::timestamptz
				  AND o.created_at < $3::timestamptz
			),
			order_payments AS (
				SELECT
					p.order_id,
					COALESCE(SUM(CASE WHEN p.status IN ('paid', 'partially_refunded', 'refunded') THEN p.amount ELSE 0 END), 0) AS amount_paid,
					COALESCE(SUM(CASE WHEN p.status IN ('paid', 'partially_refunded', 'refunded', 'refund_pending') THEN p.refunded_amount ELSE 0 END), 0) AS amount_refunded,
					COALESCE(SUM(CASE WHEN p.status IN ('paid', 'partially_refunded', 'refunded') THEN (p.amount - p.refunded_amount) ELSE 0 END), 0) AS net_cash_retained,
					COALESCE(SUM(CASE WHEN p.status IN ('paid', 'partially_refunded') AND (so.order_status = 'cancelled' OR so.refund_required = TRUE OR p.refund_required = TRUE) THEN (p.amount - p.refunded_amount) ELSE 0 END), 0) AS outstanding_refund_amount,
					COALESCE(SUM(CASE WHEN p.status IN ('pending', 'authorized') THEN p.amount ELSE 0 END), 0) AS pending_payment_amount,
					COALESCE(SUM(CASE WHEN p.payment_method = 'cod' AND p.status = 'pending' THEN p.amount ELSE 0 END), 0) AS pending_cod_amount
				FROM public.payments p
				INNER JOIN scoped_orders so ON so.id = p.order_id
				WHERE p.store_id = $1::uuid
				GROUP BY p.order_id
			),
			order_units AS (
				SELECT
					oi.order_id,
					COALESCE(SUM(oi.quantity), 0)::bigint AS units
				FROM public.order_items oi
				INNER JOIN scoped_orders so ON so.id = oi.order_id
				WHERE oi.store_id = $1::uuid
				GROUP BY oi.order_id
			)
			SELECT
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN so.subtotal ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN so.discount_total ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN (so.subtotal - so.discount_total) ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN so.shipping_total ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN so.tax_total ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN so.grand_total ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status IN ('confirmed', 'processing', 'shipped', 'delivered') THEN so.grand_total ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(COALESCE(op.amount_paid, 0)), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(COALESCE(op.amount_refunded, 0)), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(COALESCE(op.net_cash_retained, 0)), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(COALESCE(op.net_cash_retained, 0)), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(COALESCE(op.outstanding_refund_amount, 0)), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN COALESCE(op.pending_payment_amount, 0) ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN COALESCE(op.pending_cod_amount, 0) ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(COALESCE(op.amount_refunded, 0)), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN so.order_status = 'cancelled' THEN so.grand_total ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(
					SUM(CASE WHEN so.order_status <> 'cancelled' THEN so.grand_total ELSE 0 END)
					/ NULLIF(COUNT(*) FILTER (WHERE so.order_status <> 'cancelled'), 0),
					0
				), 2) AS NUMERIC(18,2))::text,
				COUNT(*)::bigint,
				COUNT(*) FILTER (WHERE so.order_status <> 'cancelled')::bigint,
				COUNT(*) FILTER (WHERE so.order_status IN ('confirmed', 'processing', 'shipped', 'delivered'))::bigint,
				COUNT(*) FILTER (WHERE so.payment_status IN ('paid', 'partially_refunded'))::bigint,
				COUNT(*) FILTER (WHERE so.order_status = 'pending')::bigint,
				COUNT(*) FILTER (WHERE so.order_status = 'cancelled')::bigint,
				COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN COALESCE(ou.units, 0) ELSE 0 END), 0)::bigint
			FROM scoped_orders so
			LEFT JOIN order_payments op ON op.order_id = so.id
			LEFT JOIN order_units ou ON ou.order_id = so.id
		`, storeID, dr.From, dr.To).Scan(
			&m.GrossMerchandiseValue,
			&m.Discounts,
			&m.NetSales,
			&m.ShippingCharges,
			&m.TaxTotal,
			&m.GrossSales,
			&m.ConfirmedSales,
			&m.AmountPaid,
			&m.AmountRefunded,
			&m.NetCashRetained,
			&m.CollectedRevenue,
			&m.OutstandingRefundAmount,
			&m.PendingPaymentValue,
			&m.PendingCODAmount,
			&m.RefundedAmount,
			&m.CancelledValue,
			&m.AverageOrderValue,
			&m.TotalOrders,
			&m.QualifyingOrders,
			&m.ConfirmedOrders,
			&m.PaidOrders,
			&m.PendingOrders,
			&m.CancelledOrders,
			&m.UnitsSold,
		)
	})
	if err != nil {
		return OverviewMetrics{}, fmt.Errorf("analytics: overview metrics: %w", err)
	}
	return m, nil
}

func (r *PostgresRepository) GetInventorySummary(
	ctx context.Context,
	tenantID, userID, storeID string,
	threshold int,
) (InventorySummary, error) {
	s := InventorySummary{LowStockThreshold: threshold}
	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT
				COUNT(*)::bigint,
				COUNT(*) FILTER (WHERE ii.available_quantity > 0 AND ii.available_quantity <= $2)::bigint,
				COUNT(*) FILTER (WHERE ii.available_quantity <= 0)::bigint,
				COALESCE(SUM(GREATEST(ii.available_quantity, 0)), 0)::bigint,
				COALESCE(SUM(ii.reserved_quantity), 0)::bigint
			FROM public.inventory_items ii
			INNER JOIN public.products p ON p.id = ii.product_id AND p.store_id = ii.store_id
			LEFT JOIN public.product_variants pv ON pv.id = ii.variant_id AND pv.store_id = ii.store_id
			WHERE ii.store_id = $1::uuid
			  AND ii.track_inventory = TRUE
			  AND p.status <> 'archived'
			  AND (ii.variant_id IS NULL OR pv.status <> 'archived')
		`, storeID, threshold).Scan(
			&s.TrackedItems,
			&s.LowStockCount,
			&s.OutOfStockCount,
			&s.TotalAvailable,
			&s.TotalReserved,
		)
	})
	if err != nil {
		return InventorySummary{}, fmt.Errorf("analytics: inventory summary: %w", err)
	}
	return s, nil
}

func bucketCTE(g Granularity) (seriesSQL, truncExpr string) {
	switch g {
	case GranularityHour:
		// UTC instant hourly buckets avoid DST skip/duplication ambiguities.
		return `
			SELECT gs AS bucket_start
			FROM generate_series(
				date_trunc('hour', $2::timestamptz),
				date_trunc('hour', $3::timestamptz - interval '1 microsecond'),
				interval '1 hour'
			) AS gs
		`, `date_trunc('hour', o.created_at)`
	case GranularityWeek:
		return `
			SELECT (gs AT TIME ZONE $4) AS bucket_start
			FROM generate_series(
				date_trunc('week', $2::timestamptz AT TIME ZONE $4),
				date_trunc('week', ($3::timestamptz - interval '1 microsecond') AT TIME ZONE $4),
				interval '1 week'
			) AS gs
		`, `date_trunc('week', o.created_at AT TIME ZONE $4) AT TIME ZONE $4`
	case GranularityMonth:
		return `
			SELECT (gs AT TIME ZONE $4) AS bucket_start
			FROM generate_series(
				date_trunc('month', $2::timestamptz AT TIME ZONE $4),
				date_trunc('month', ($3::timestamptz - interval '1 microsecond') AT TIME ZONE $4),
				interval '1 month'
			) AS gs
		`, `date_trunc('month', o.created_at AT TIME ZONE $4) AT TIME ZONE $4`
	default: // day
		return `
			SELECT (gs AT TIME ZONE $4) AS bucket_start
			FROM generate_series(
				date_trunc('day', $2::timestamptz AT TIME ZONE $4),
				date_trunc('day', ($3::timestamptz - interval '1 microsecond') AT TIME ZONE $4),
				interval '1 day'
			) AS gs
		`, `date_trunc('day', o.created_at AT TIME ZONE $4) AT TIME ZONE $4`
	}
}

func (r *PostgresRepository) GetRevenueSeries(
	ctx context.Context,
	tenantID, userID, storeID string,
	dr DateRange,
	g Granularity,
) ([]RevenuePoint, error) {
	seriesSQL, truncExpr := bucketCTE(g)
	query := fmt.Sprintf(`
		WITH buckets AS (%s),
		scoped_orders AS (
			SELECT
				o.id,
				%s AS bucket_start,
				o.grand_total,
				o.order_status
			FROM public.orders o
			WHERE o.store_id = $1::uuid
			  AND o.created_at >= $2::timestamptz
			  AND o.created_at < $3::timestamptz
		),
		order_payments AS (
			SELECT
				p.order_id,
				COALESCE(SUM(CASE WHEN p.status IN ('paid', 'partially_refunded', 'refunded') THEN p.amount ELSE 0 END), 0) AS amount_paid,
				COALESCE(SUM(CASE WHEN p.status IN ('paid', 'partially_refunded', 'refunded', 'refund_pending') THEN p.refunded_amount ELSE 0 END), 0) AS amount_refunded,
				COALESCE(SUM(CASE WHEN p.status IN ('paid', 'partially_refunded', 'refunded') THEN (p.amount - p.refunded_amount) ELSE 0 END), 0) AS net_cash_retained,
				COALESCE(SUM(CASE WHEN p.payment_method = 'cod' AND p.status = 'pending' THEN p.amount ELSE 0 END), 0) AS pending_cod_amount
			FROM public.payments p
			INNER JOIN scoped_orders so ON so.id = p.order_id
			WHERE p.store_id = $1::uuid
			GROUP BY p.order_id
		),
		agg AS (
			SELECT
				so.bucket_start,
				COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN so.grand_total ELSE 0 END), 0) AS gross_sales,
				COALESCE(SUM(COALESCE(op.amount_paid, 0)), 0) AS amount_paid,
				COALESCE(SUM(COALESCE(op.amount_refunded, 0)), 0) AS amount_refunded,
				COALESCE(SUM(COALESCE(op.net_cash_retained, 0)), 0) AS net_cash_retained,
				COALESCE(SUM(CASE WHEN so.order_status <> 'cancelled' THEN COALESCE(op.pending_cod_amount, 0) ELSE 0 END), 0) AS pending_cod_amount,
				COALESCE(SUM(CASE WHEN so.order_status = 'cancelled' THEN so.grand_total ELSE 0 END), 0) AS cancelled_value,
				COUNT(*) FILTER (WHERE so.order_status <> 'cancelled')::bigint AS order_count
			FROM scoped_orders so
			LEFT JOIN order_payments op ON op.order_id = so.id
			GROUP BY so.bucket_start
		)
		SELECT
			b.bucket_start,
			CAST(ROUND(COALESCE(a.gross_sales, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.amount_paid, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.amount_refunded, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.net_cash_retained, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.net_cash_retained, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.pending_cod_amount, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.cancelled_value, 0), 2) AS NUMERIC(18,2))::text,
			COALESCE(a.order_count, 0)::bigint
		FROM buckets b
		LEFT JOIN agg a ON a.bucket_start = b.bucket_start
		ORDER BY b.bucket_start ASC
	`, seriesSQL, truncExpr)

	points := make([]RevenuePoint, 0)
	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		args := []any{storeID, dr.From, dr.To}
		if g != GranularityHour {
			args = append(args, dr.TimeZone)
		}
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var pt RevenuePoint
			if err := rows.Scan(
				&pt.BucketStart,
				&pt.GrossSales,
				&pt.AmountPaid,
				&pt.AmountRefunded,
				&pt.NetCashRetained,
				&pt.CollectedRevenue,
				&pt.PendingCODAmount,
				&pt.CancelledValue,
				&pt.OrderCount,
			); err != nil {
				return err
			}
			pt.BucketStart = pt.BucketStart.UTC()
			points = append(points, pt)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("analytics: revenue series: %w", err)
	}
	return points, nil
}

var canonicalOrderStatuses = []string{"pending", "confirmed", "processing", "shipped", "delivered", "cancelled"}
var canonicalPaymentStatuses = []string{"unpaid", "pending", "paid", "failed", "partially_refunded", "refunded"}

func (r *PostgresRepository) GetCashFlow(
	ctx context.Context,
	tenantID, userID, storeID string,
	dr DateRange,
	g Granularity,
) (*CashFlowResponse, error) {
	out := &CashFlowResponse{
		Granularity: g,
		Range:       dr,
		Points:      make([]CashFlowPoint, 0),
	}

	var truncUnit string
	switch g {
	case GranularityWeek:
		truncUnit = "week"
	case GranularityMonth:
		truncUnit = "month"
	default:
		truncUnit = "day"
	}

	seriesQuery := fmt.Sprintf(`
		WITH buckets AS (
			SELECT (gs AT TIME ZONE $4) AS bucket_start
			FROM generate_series(
				date_trunc('%s', $2::timestamptz AT TIME ZONE $4),
				date_trunc('%s', ($3::timestamptz - interval '1 microsecond') AT TIME ZONE $4),
				interval '1 %s'
			) AS gs
		),
		agg AS (
			SELECT
				date_trunc('%s', t.occurred_at AT TIME ZONE $4) AT TIME ZONE $4 AS bucket_start,
				COALESCE(SUM(CASE WHEN t.transaction_type = 'collection' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS collections,
				COALESCE(SUM(CASE WHEN t.transaction_type = 'refund' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS refunds,
				COALESCE(SUM(CASE WHEN t.transaction_type = 'reversal' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS reversals,
				COALESCE(SUM(CASE WHEN t.transaction_type = 'fee' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS fees,
				COALESCE(SUM(CASE
					WHEN t.transaction_type = 'adjustment' AND t.status = 'succeeded' AND t.direction = 'inflow' THEN t.amount
					WHEN t.transaction_type = 'adjustment' AND t.status = 'succeeded' AND t.direction = 'outflow' THEN -t.amount
					ELSE 0
				END), 0) AS adjustments_net,
				COUNT(*) FILTER (WHERE t.status = 'succeeded')::bigint AS tx_count
			FROM public.payment_transactions t
			WHERE t.store_id = $1::uuid
			  AND t.currency_code = $5
			  AND t.occurred_at >= $2::timestamptz
			  AND t.occurred_at < $3::timestamptz
			GROUP BY 1
		)
		SELECT
			b.bucket_start,
			CAST(ROUND(COALESCE(a.collections, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.refunds, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.reversals, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.fees, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(COALESCE(a.adjustments_net, 0), 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(
				COALESCE(a.collections, 0) - COALESCE(a.refunds, 0) - COALESCE(a.reversals, 0) - COALESCE(a.fees, 0) + COALESCE(a.adjustments_net, 0),
				2
			) AS NUMERIC(18,2))::text,
			COALESCE(a.tx_count, 0)::bigint
		FROM buckets b
		LEFT JOIN agg a ON a.bucket_start = b.bucket_start
		ORDER BY b.bucket_start ASC
	`, truncUnit, truncUnit, truncUnit, truncUnit)

	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		var currency string
		if err := tx.QueryRow(ctx, `
			SELECT currency_code
			FROM public.stores
			WHERE id = $1::uuid AND tenant_id = $2::uuid`,
			storeID, tenantID,
		).Scan(&currency); err != nil {
			return err
		}
		currency = strings.TrimSpace(currency)

		// 1. Period ledger totals anchored strictly to occurred_at in [from, to) & store currency.
		if err := tx.QueryRow(ctx, `
			SELECT
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'collection' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'fee' AND status = 'succeeded' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'inflow' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'outflow' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE
					WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'inflow' THEN amount
					WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'outflow' THEN -amount
					ELSE 0
				END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(
					COALESCE(SUM(CASE WHEN transaction_type = 'collection' AND status = 'succeeded' THEN amount ELSE 0 END), 0)
					- COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'succeeded' THEN amount ELSE 0 END), 0)
					- COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'succeeded' THEN amount ELSE 0 END), 0)
					- COALESCE(SUM(CASE WHEN transaction_type = 'fee' AND status = 'succeeded' THEN amount ELSE 0 END), 0)
					+ COALESCE(SUM(CASE
						WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'inflow' THEN amount
						WHEN transaction_type = 'adjustment' AND status = 'succeeded' AND direction = 'outflow' THEN -amount
						ELSE 0
					END), 0),
					2
				) AS NUMERIC(18,2))::text,
				COUNT(*) FILTER (WHERE transaction_type = 'collection' AND status = 'succeeded')::bigint,
				COUNT(*) FILTER (WHERE transaction_type = 'refund' AND status = 'succeeded')::bigint,
				COUNT(*) FILTER (WHERE transaction_type = 'reversal' AND status = 'succeeded')::bigint,
				COUNT(*) FILTER (WHERE transaction_type = 'fee' AND status = 'succeeded')::bigint,
				COUNT(*) FILTER (WHERE transaction_type = 'adjustment' AND status = 'succeeded')::bigint,
				COUNT(*) FILTER (WHERE transaction_type = 'collection' AND status = 'failed')::bigint
			FROM public.payment_transactions
			WHERE store_id = $1::uuid
			  AND currency_code = $4
			  AND occurred_at >= $2::timestamptz
			  AND occurred_at < $3::timestamptz
		`, storeID, dr.From, dr.To, currency).Scan(
			&out.Summary.CollectionsTotal,
			&out.Summary.RefundsTotal,
			&out.Summary.ReversalsTotal,
			&out.Summary.FeesTotal,
			&out.Summary.AdjustmentsInflow,
			&out.Summary.AdjustmentsOutflow,
			&out.Summary.AdjustmentsNet,
			&out.Summary.NetCashRetained,
			&out.Summary.CollectionCount,
			&out.Summary.RefundCount,
			&out.Summary.ReversalCount,
			&out.Summary.FeeCount,
			&out.Summary.AdjustmentCount,
			&out.Summary.FailedCollectionCount,
		); err != nil {
			return err
		}

		// 2. Point-in-time pending balances & historical ledger coverage boundary.
		//    LEDGER-002: subtract succeeded reversals from outstanding_refund_obligations!
		//    LEDGER-003: align legacy_paid_payments_without_ledger strictly with ReconcileStore!
		//    Single-pass index-friendly lookups (avoids redundant full-table scan for cov).
		var earliestCollectionAt *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'refund' AND status = 'pending' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				CAST(ROUND(COALESCE(SUM(CASE WHEN transaction_type = 'reversal' AND status = 'pending' THEN amount ELSE 0 END), 0), 2) AS NUMERIC(18,2))::text,
				MIN(occurred_at),
				MIN(occurred_at) FILTER (WHERE transaction_type = 'collection' AND status = 'succeeded')
			FROM public.payment_transactions
			WHERE store_id = $1::uuid
			  AND currency_code = $2
		`, storeID, currency).Scan(
			&out.Summary.PendingRefundsTotal,
			&out.Summary.PendingReversalsTotal,
			&out.Summary.LedgerCoverageStartedAt,
			&earliestCollectionAt,
		); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			WITH rev_agg AS (
				SELECT
					t.payment_id,
					COALESCE(SUM(CASE WHEN t.transaction_type = 'reversal' AND t.status = 'succeeded' THEN t.amount ELSE 0 END), 0) AS reversed_total,
					COUNT(*) FILTER (WHERE t.transaction_type = 'collection' AND t.status = 'succeeded')::bigint AS coll_rows,
					COUNT(*) FILTER (WHERE t.transaction_type = 'refund' AND t.status = 'succeeded' AND COALESCE(t.metadata->>'legacy_pre_ledger_payment', 'false') = 'true')::bigint AS legacy_ref_rows
				FROM public.payment_transactions t
				WHERE t.store_id = $1::uuid
				  AND t.currency_code = $2
				  AND t.transaction_type IN ('collection', 'refund', 'reversal')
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
				END), 0), 2) AS NUMERIC(18,2))::text,
				COUNT(*) FILTER (
					WHERE p.status IN ('paid', 'partially_refunded', 'refunded')
					  AND COALESCE(ra.coll_rows, 0) = 0
					  AND (
						COALESCE(ra.legacy_ref_rows, 0) > 0
						OR $3::timestamptz IS NULL
						OR p.created_at < $3::timestamptz
					  )
				)::bigint
			FROM public.payments p
			INNER JOIN public.orders o ON o.id = p.order_id AND o.store_id = p.store_id
			LEFT JOIN rev_agg ra ON ra.payment_id = p.id
			WHERE p.store_id = $1::uuid
			  AND p.currency_code = $2
		`, storeID, currency, earliestCollectionAt).Scan(
			&out.Summary.PendingCollectionsTotal,
			&out.Summary.PendingCODTotal,
			&out.Summary.OutstandingRefundObligations,
			&out.Summary.LegacyPaidPaymentsNoLedger,
		); err != nil {
			return err
		}
		out.Summary.HasPreLedgerPayments = out.Summary.LegacyPaidPaymentsNoLedger > 0

		// 3. Zero-filled cash-flow time series by occurred_at.
		rows, err := tx.Query(ctx, seriesQuery, storeID, dr.From, dr.To, dr.TimeZone, currency)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var pt CashFlowPoint
			if err := rows.Scan(
				&pt.BucketStart,
				&pt.Collections,
				&pt.Refunds,
				&pt.Reversals,
				&pt.Fees,
				&pt.AdjustmentsNet,
				&pt.NetCashRetained,
				&pt.TransactionCount,
			); err != nil {
				return err
			}
			pt.BucketStart = pt.BucketStart.UTC()
			out.Points = append(out.Points, pt)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("analytics: cash flow: %w", err)
	}
	return out, nil
}

func (r *PostgresRepository) GetOrderAnalytics(
	ctx context.Context,
	tenantID, userID, storeID string,
	dr DateRange,
	g Granularity,
) (*OrderAnalyticsResponse, error) {
	out := &OrderAnalyticsResponse{
		Granularity:     g,
		Range:           dr,
		ByOrderStatus:   make([]StatusBucket, 0, len(canonicalOrderStatuses)),
		ByPaymentStatus: make([]StatusBucket, 0, len(canonicalPaymentStatuses)),
		ByPaymentMethod: make([]PaymentMethodBucket, 0),
		Trends:          make([]OrderTrendPoint, 0),
	}

	seriesSQL, truncExpr := bucketCTE(g)
	trendsQuery := fmt.Sprintf(`
		WITH buckets AS (%s),
		agg AS (
			SELECT
				%s AS bucket_start,
				COUNT(*)::bigint AS total_orders,
				COUNT(*) FILTER (WHERE o.order_status = 'pending')::bigint AS pending_orders,
				COUNT(*) FILTER (WHERE o.order_status IN ('confirmed', 'processing', 'shipped', 'delivered'))::bigint AS confirmed_orders,
				COUNT(*) FILTER (WHERE o.order_status = 'cancelled')::bigint AS cancelled_orders
			FROM public.orders o
			WHERE o.store_id = $1::uuid
			  AND o.created_at >= $2::timestamptz
			  AND o.created_at < $3::timestamptz
			GROUP BY 1
		)
		SELECT
			b.bucket_start,
			COALESCE(a.total_orders, 0)::bigint,
			COALESCE(a.pending_orders, 0)::bigint,
			COALESCE(a.confirmed_orders, 0)::bigint,
			COALESCE(a.cancelled_orders, 0)::bigint
		FROM buckets b
		LEFT JOIN agg a ON a.bucket_start = b.bucket_start
		ORDER BY b.bucket_start ASC
	`, seriesSQL, truncExpr)

	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		// 1. Order status breakdown
		ordMap := make(map[string]StatusBucket, len(canonicalOrderStatuses))
		for _, s := range canonicalOrderStatuses {
			ordMap[s] = StatusBucket{Status: s, Count: 0, Value: "0.00"}
		}
		rows, err := tx.Query(ctx, `
			SELECT
				order_status,
				COUNT(*)::bigint,
				CAST(ROUND(COALESCE(SUM(grand_total), 0), 2) AS NUMERIC(18,2))::text
			FROM public.orders
			WHERE store_id = $1::uuid
			  AND created_at >= $2::timestamptz
			  AND created_at < $3::timestamptz
			GROUP BY order_status
		`, storeID, dr.From, dr.To)
		if err != nil {
			return err
		}
		for rows.Next() {
			var b StatusBucket
			if err := rows.Scan(&b.Status, &b.Count, &b.Value); err != nil {
				rows.Close()
				return err
			}
			ordMap[b.Status] = b
			out.TotalOrders += b.Count
			if b.Status == "cancelled" {
				out.CancelledOrders += b.Count
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, s := range canonicalOrderStatuses {
			out.ByOrderStatus = append(out.ByOrderStatus, ordMap[s])
		}

		// 2. Payment status breakdown
		payMap := make(map[string]StatusBucket, len(canonicalPaymentStatuses))
		for _, s := range canonicalPaymentStatuses {
			payMap[s] = StatusBucket{Status: s, Count: 0, Value: "0.00"}
		}
		pRows, err := tx.Query(ctx, `
			SELECT
				payment_status,
				COUNT(*)::bigint,
				CAST(ROUND(COALESCE(SUM(grand_total), 0), 2) AS NUMERIC(18,2))::text
			FROM public.orders
			WHERE store_id = $1::uuid
			  AND created_at >= $2::timestamptz
			  AND created_at < $3::timestamptz
			GROUP BY payment_status
		`, storeID, dr.From, dr.To)
		if err != nil {
			return err
		}
		for pRows.Next() {
			var b StatusBucket
			if err := pRows.Scan(&b.Status, &b.Count, &b.Value); err != nil {
				pRows.Close()
				return err
			}
			payMap[b.Status] = b
		}
		pRows.Close()
		if err := pRows.Err(); err != nil {
			return err
		}
		for _, s := range canonicalPaymentStatuses {
			out.ByPaymentStatus = append(out.ByPaymentStatus, payMap[s])
		}

		// 3. Payment method breakdown (exclude failed/cancelled attempts so retries never double-count)
		mRows, err := tx.Query(ctx, `
			SELECT
				p.payment_method,
				COUNT(DISTINCT p.order_id)::bigint,
				CAST(ROUND(COALESCE(SUM(p.amount), 0), 2) AS NUMERIC(18,2))::text
			FROM public.payments p
			INNER JOIN public.orders o ON o.id = p.order_id AND o.store_id = p.store_id
			WHERE p.store_id = $1::uuid
			  AND o.created_at >= $2::timestamptz
			  AND o.created_at < $3::timestamptz
			  AND o.order_status <> 'cancelled'
			  AND p.status NOT IN ('failed', 'cancelled')
			GROUP BY p.payment_method
			ORDER BY SUM(p.amount) DESC, p.payment_method ASC
		`, storeID, dr.From, dr.To)
		if err != nil {
			return err
		}
		for mRows.Next() {
			var b PaymentMethodBucket
			if err := mRows.Scan(&b.PaymentMethod, &b.Count, &b.Amount); err != nil {
				mRows.Close()
				return err
			}
			out.ByPaymentMethod = append(out.ByPaymentMethod, b)
		}
		mRows.Close()
		if err := mRows.Err(); err != nil {
			return err
		}

		// 4. Order trends
		args := []any{storeID, dr.From, dr.To}
		if g != GranularityHour {
			args = append(args, dr.TimeZone)
		}
		tRows, err := tx.Query(ctx, trendsQuery, args...)
		if err != nil {
			return err
		}
		defer tRows.Close()
		for tRows.Next() {
			var pt OrderTrendPoint
			if err := tRows.Scan(&pt.BucketStart, &pt.TotalOrders, &pt.PendingOrders, &pt.ConfirmedOrders, &pt.CancelledOrders); err != nil {
				return err
			}
			pt.BucketStart = pt.BucketStart.UTC()
			out.Trends = append(out.Trends, pt)
		}
		return tRows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("analytics: order analytics: %w", err)
	}
	out.CancellationRate = FormatRatePercent(out.CancelledOrders, out.TotalOrders)
	return out, nil
}

func (r *PostgresRepository) GetProductPerformance(
	ctx context.Context,
	tenantID, userID, storeID string,
	f ProductsFilter,
) ([]ProductPerformanceItem, int64, error) {
	orderBy := "net_sales_num DESC, units_sold DESC, product_name ASC"
	if f.Sort == "units" {
		orderBy = "units_sold DESC, net_sales_num DESC, product_name ASC"
	}
	offset := (f.Page - 1) * f.Limit

	query := fmt.Sprintf(`
		WITH grouped AS (
			SELECT
				oi.product_id,
				MAX(oi.product_name) AS product_name,
				MAX(oi.sku) AS sku,
				MAX(oi.image_url) AS image_url,
				SUM(oi.quantity)::bigint AS units_sold,
				COUNT(DISTINCT oi.order_id)::bigint AS order_count,
				COALESCE(SUM(oi.line_subtotal), 0) AS gross_sales_num,
				COALESCE(SUM(oi.discount_amount), 0) AS discount_num,
				COALESCE(SUM(oi.line_subtotal - oi.discount_amount), 0) AS net_sales_num,
				BOOL_OR(p.id IS NULL) AS product_deleted,
				BOOL_OR(COALESCE(p.status, '') = 'archived') AS product_archived
			FROM public.order_items oi
			INNER JOIN public.orders o ON o.id = oi.order_id AND o.store_id = oi.store_id
			LEFT JOIN public.products p ON p.id = oi.product_id AND p.store_id = oi.store_id
			WHERE oi.store_id = $1::uuid
			  AND o.created_at >= $2::timestamptz
			  AND o.created_at < $3::timestamptz
			  AND o.order_status <> 'cancelled'
			GROUP BY oi.product_id, CASE WHEN oi.product_id IS NULL THEN oi.sku ELSE '' END
		)
		SELECT
			product_id::text,
			product_name,
			sku,
			image_url,
			units_sold,
			order_count,
			CAST(ROUND(gross_sales_num, 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(discount_num, 2) AS NUMERIC(18,2))::text,
			CAST(ROUND(net_sales_num, 2) AS NUMERIC(18,2))::text,
			product_archived,
			product_deleted,
			COUNT(*) OVER()::bigint AS total_count
		FROM grouped
		ORDER BY %s
		LIMIT $4 OFFSET $5
	`, orderBy)

	items := make([]ProductPerformanceItem, 0)
	var total int64
	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, storeID, f.Range.From, f.Range.To, f.Limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it ProductPerformanceItem
			var imgURL *string
			if err := rows.Scan(
				&it.ProductID,
				&it.ProductName,
				&it.SKU,
				&imgURL,
				&it.UnitsSold,
				&it.OrderCount,
				&it.GrossItemSales,
				&it.DiscountAmount,
				&it.NetItemSales,
				&it.ProductArchived,
				&it.ProductDeleted,
				&total,
			); err != nil {
				return err
			}
			it.ImageURL = sanitizeSafeImageURL(imgURL)
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("analytics: product performance: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) GetInventoryAlerts(
	ctx context.Context,
	tenantID, userID, storeID string,
	f InventoryFilter,
) ([]InventoryAlertItem, int64, error) {
	whereExtra := ""
	switch f.State {
	case "out_of_stock":
		whereExtra = "AND ii.available_quantity <= 0"
	case "low_stock":
		whereExtra = "AND ii.available_quantity > 0 AND ii.available_quantity <= $2"
	default: // "all" (alerts: low_stock + out_of_stock)
		whereExtra = "AND ii.available_quantity <= $2"
	}

	offset := (f.Page - 1) * f.Limit
	query := fmt.Sprintf(`
		SELECT
			ii.id::text,
			ii.product_id::text,
			ii.variant_id::text,
			p.name,
			p.status,
			COALESCE(pv.sku, p.sku, ''),
			pv.options,
			ii.stock_quantity,
			ii.reserved_quantity,
			ii.available_quantity,
			ii.track_inventory,
			ii.allow_negative,
			CASE WHEN ii.available_quantity <= 0 THEN 'out_of_stock' ELSE 'low_stock' END,
			ii.updated_at,
			COUNT(*) OVER()::bigint AS total_count
		FROM public.inventory_items ii
		INNER JOIN public.products p ON p.id = ii.product_id AND p.store_id = ii.store_id
		LEFT JOIN public.product_variants pv ON pv.id = ii.variant_id AND pv.store_id = ii.store_id
		WHERE ii.store_id = $1::uuid
		  AND ii.track_inventory = TRUE
		  AND p.status <> 'archived'
		  AND (ii.variant_id IS NULL OR pv.status <> 'archived')
		  %s
		ORDER BY ii.available_quantity ASC, p.name ASC, COALESCE(pv.sku, p.sku, '') ASC
		LIMIT $3 OFFSET $4
	`, whereExtra)

	items := make([]InventoryAlertItem, 0)
	var total int64
	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		var rows pgx.Rows
		var err error
		if f.State == "out_of_stock" {
			// Still pass threshold? Keep consistent parameter positions by rewriting safely without unused param.
			oosQuery := `
				SELECT
					ii.id::text,
					ii.product_id::text,
					ii.variant_id::text,
					p.name,
					p.status,
					COALESCE(pv.sku, p.sku, ''),
					pv.options,
					ii.stock_quantity,
					ii.reserved_quantity,
					ii.available_quantity,
					ii.track_inventory,
					ii.allow_negative,
					'out_of_stock',
					ii.updated_at,
					COUNT(*) OVER()::bigint AS total_count
				FROM public.inventory_items ii
				INNER JOIN public.products p ON p.id = ii.product_id AND p.store_id = ii.store_id
				LEFT JOIN public.product_variants pv ON pv.id = ii.variant_id AND pv.store_id = ii.store_id
				WHERE ii.store_id = $1::uuid
				  AND ii.track_inventory = TRUE
				  AND p.status <> 'archived'
				  AND (ii.variant_id IS NULL OR pv.status <> 'archived')
				  AND ii.available_quantity <= 0
				ORDER BY ii.available_quantity ASC, p.name ASC, COALESCE(pv.sku, p.sku, '') ASC
				LIMIT $2 OFFSET $3
			`
			rows, err = tx.Query(ctx, oosQuery, storeID, f.Limit, offset)
		} else {
			rows, err = tx.Query(ctx, query, storeID, f.Threshold, f.Limit, offset)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it InventoryAlertItem
			var rawOpts []byte
			if err := rows.Scan(
				&it.InventoryItemID,
				&it.ProductID,
				&it.VariantID,
				&it.ProductName,
				&it.ProductStatus,
				&it.SKU,
				&rawOpts,
				&it.StockQuantity,
				&it.ReservedQuantity,
				&it.AvailableQuantity,
				&it.TrackInventory,
				&it.AllowNegative,
				&it.StockState,
				&it.UpdatedAt,
				&total,
			); err != nil {
				return err
			}
			it.VariantOptions = formatJSONOptions(rawOpts)
			it.UpdatedAt = it.UpdatedAt.UTC()
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("analytics: inventory alerts: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) GetRecentActivity(
	ctx context.Context,
	tenantID, userID, storeID string,
	threshold, limit int,
) ([]ActivityEntry, error) {
	items := make([]ActivityEntry, 0)
	err := r.withTx(ctx, tenantID, userID, storeID, func(ctx context.Context, tx pgx.Tx) error {
		// Pull strictly persisted records: order status history, payment events, and active low-stock inventory.
		// Excludes customer emails, phones, and access tokens.
		rows, err := tx.Query(ctx, `
			(
				SELECT
					h.id::text AS id,
					CASE WHEN h.event_type = 'created' THEN 'order_created' ELSE 'order_status' END AS kind,
					CASE WHEN h.event_type = 'created'
						THEN 'New order ' || o.order_number
						ELSE 'Order ' || o.order_number || ' → ' || h.new_order_status
					END AS title,
					CASE WHEN h.event_type = 'created'
						THEN CAST(ROUND(o.grand_total, 2) AS NUMERIC(18,2))::text || ' ' || o.currency_code
						ELSE COALESCE(NULLIF(h.reason, ''), 'Status updated by ' || h.actor_type)
					END AS detail,
					'order' AS entity_type,
					o.id::text AS entity_id,
					h.created_at
				FROM public.order_status_history h
				INNER JOIN public.orders o ON o.id = h.order_id AND o.store_id = h.store_id
				WHERE h.store_id = $1::uuid
				ORDER BY h.created_at DESC, h.id DESC
				LIMIT $3
			)
			UNION ALL
			(
				SELECT
					pe.id::text AS id,
					'payment_event' AS kind,
					'Payment ' || pe.event_type || ' (' || UPPER(p.payment_method) || ')' AS title,
					o.order_number || ' · ' || CAST(ROUND(p.amount, 2) AS NUMERIC(18,2))::text || ' ' || p.currency_code AS detail,
					'order' AS entity_type,
					o.id::text AS entity_id,
					pe.created_at
				FROM public.payment_events pe
				INNER JOIN public.payments p ON p.id = pe.payment_id AND p.store_id = pe.store_id
				INNER JOIN public.orders o ON o.id = p.order_id AND o.store_id = p.store_id
				WHERE pe.store_id = $1::uuid
				ORDER BY pe.created_at DESC, pe.id DESC
				LIMIT $3
			)
			UNION ALL
			(
				SELECT
					ii.id::text AS id,
					CASE WHEN ii.available_quantity <= 0 THEN 'out_of_stock' ELSE 'low_stock' END AS kind,
					CASE WHEN ii.available_quantity <= 0
						THEN 'Out of stock: ' || p.name
						ELSE 'Low stock: ' || p.name
					END AS title,
					COALESCE(pv.sku, p.sku, '') || ' · ' || ii.available_quantity::text || ' available' AS detail,
					'product' AS entity_type,
					p.id::text AS entity_id,
					ii.updated_at AS created_at
				FROM public.inventory_items ii
				INNER JOIN public.products p ON p.id = ii.product_id AND p.store_id = ii.store_id
				LEFT JOIN public.product_variants pv ON pv.id = ii.variant_id AND pv.store_id = ii.store_id
				WHERE ii.store_id = $1::uuid
				  AND ii.track_inventory = TRUE
				  AND p.status <> 'archived'
				  AND (ii.variant_id IS NULL OR pv.status <> 'archived')
				  AND ii.available_quantity <= $2
				ORDER BY ii.updated_at DESC, ii.id DESC
				LIMIT $3
			)
			ORDER BY created_at DESC
			LIMIT $3
		`, storeID, threshold, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e ActivityEntry
			if err := rows.Scan(&e.ID, &e.Kind, &e.Title, &e.Detail, &e.EntityType, &e.EntityID, &e.CreatedAt); err != nil {
				return err
			}
			e.CreatedAt = e.CreatedAt.UTC()
			items = append(items, e)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("analytics: recent activity: %w", err)
	}
	return items, nil
}

func sanitizeSafeImageURL(raw *string) *string {
	if raw == nil {
		return nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil
	}
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return &s
	}
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return &s
	}
	return nil
}

func formatJSONOptions(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil || len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %s", k, m[k]))
	}
	return strings.Join(parts, " / ")
}
