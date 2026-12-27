# Merchant Analytics & Store-Wide Dashboard

Tenant-isolated, store-wide merchant analytics backed directly by indexed PostgreSQL aggregations running as the restricted `arbah_app` role under `FORCE ROW LEVEL SECURITY`.

## 1. Endpoints

All routes are mounted under `/api/v1/admin/analytics`, require a valid opaque session (`RequireAuth`), require the `store:manage` permission (`owner` or `admin` — `staff` receives `403 Forbidden`), require a valid `X-Store-ID` verified server-side, and return `Cache-Control: no-store`.

| Endpoint | Query Parameters | Purpose |
| --- | --- | --- |
| `GET /api/v1/admin/analytics/overview` | `from`, `to`, `compare` (`true`/`false`), `low_stock_threshold` (`1..1000`, default `5`) | Store-wide KPIs, optional previous-period comparisons, and tracked inventory summary |
| `GET /api/v1/admin/analytics/revenue` | `from`, `to`, `granularity` (`hour`/`day`/`week`/`month`) | Zero-filled revenue time series matching overview definitions |
| `GET /api/v1/admin/analytics/orders` | `from`, `to`, `granularity` | Order status breakdown, payment status breakdown, COD vs prepaid breakdown, cancellation rate, and zero-filled trends |
| `GET /api/v1/admin/analytics/products` | `from`, `to`, `sort` (`revenue`/`units`), `page`, `limit` (`1..100`) | Historical order-item product rankings preserving renamed/archived/deleted snapshots |
| `GET /api/v1/admin/analytics/inventory` | `low_stock_threshold`, `filter` (`all`/`low_stock`/`out_of_stock`), `page`, `limit` (`1..100`) | Store-wide variant-aware low-stock and out-of-stock alerts |
| `GET /api/v1/admin/analytics/recent-activity` | `low_stock_threshold`, `limit` (`1..50`) | Persisted `order_status_history`, `payment_events`, and active low-stock alerts (no PII) |

## 2. Date Range & Timezone Semantics

- **Half-open intervals `[from, to)`**:
  - `YYYY-MM-DD` for `from` maps to `00:00:00` local time on that date (inclusive).
  - `YYYY-MM-DD` for `to` maps to `00:00:00` local time on the **following** date (so the `to` date is fully included).
  - `RFC3339` timestamps are used directly as exact instants.
- **Store timezone**: Uses `stores.time_zone` (IANA name, e.g. `Africa/Tunis`), falling back cleanly to `UTC` if blank or unrecognized.
- **Default range**: Last 30 local calendar days ending at the end of today.
- **Limits**: Maximum `366` days per query; `granularity=hour` is capped at `7` days (`168` UTC buckets) to avoid DST ambiguity and excessive payloads.
- **Zero-filled buckets**: Generated server-side via PostgreSQL `generate_series` with `AT TIME ZONE` for `day`, `week` (ISO Monday start), and `month`.

## 3. Financial Metric Definitions

All monetary calculations use exact PostgreSQL `NUMERIC(12,2)` / `NUMERIC(18,2)` and Go `math/big.Rat` (zero `float64`). Values are serialized as exact 2-decimal strings (e.g. `"289.00"`) alongside `currency_code`.

- **Qualifying orders**: `order_status <> 'cancelled'`.
- **Gross merchandise value (`gross_merchandise_value`)**: `SUM(subtotal)` of qualifying orders.
- **Discounts (`discounts`)**: `SUM(discount_total)` of qualifying orders.
- **Net sales (`net_sales`)**: `SUM(subtotal - discount_total)` of qualifying orders (merchandise after discounts, excluding shipping/tax).
- **Shipping charges (`shipping_charges`)**: `SUM(shipping_total)` of qualifying orders.
- **Tax total (`tax_total`)**: `SUM(tax_total)` of qualifying orders.
- **Gross sales (`gross_sales`)**: `SUM(grand_total)` of qualifying orders (`pending`, `confirmed`, `processing`, `shipped`, `delivered`).
- **Confirmed sales (`confirmed_sales`)**: `SUM(grand_total)` where `order_status IN ('confirmed','processing','shipped','delivered')`.
- **Collected revenue (`collected_revenue`)**: `SUM(payments.amount - payments.refunded_amount)` for `payments.status IN ('paid','partially_refunded')` on qualifying orders. **Unpaid COD orders are never counted as collected revenue.**
- **Pending COD amount (`pending_cod_amount`)**: `SUM(payments.amount)` where `payment_method = 'cod' AND status = 'pending'` on qualifying orders.
- **Pending payment value (`pending_payment_value`)**: `SUM(payments.amount)` where `status IN ('pending','authorized')` on qualifying orders.
- **Refunded amount (`refunded_amount`)**: `SUM(payments.refunded_amount)` across payments linked to orders placed in `[from, to)`.
- **Cancelled value (`cancelled_value`)**: `SUM(grand_total)` where `order_status = 'cancelled'`.
- **Average order value (`average_order_value`)**: `ROUND(gross_sales / NULLIF(qualifying_orders, 0), 2)` (`"0.00"` when zero).
- **Units sold (`units_sold`)**: `SUM(order_items.quantity)` on qualifying orders.
- **Previous-period comparisons**: Identical-duration window immediately before `from`. When the previous period value is zero, `change_percent` is `null` (never `NaN` or `Infinity`).

> **Cohort note**: Payment collection, pending COD, and refund figures are cohort-aligned to orders placed within `[from, to)` so Overview and Revenue Time Series reconcile cleanly.

## 4. Database Indexes (Migration `00021`)

Added non-redundant composite indexes while preserving existing `orders_store_created_idx` and `orders_store_status_created_idx`:

- `orders_store_payment_status_created_idx (store_id, payment_status, created_at DESC)`
- `order_items_store_created_product_idx (store_id, created_at DESC, order_id) INCLUDE (product_id, variant_id, quantity, line_subtotal, discount_amount)`
- `payments_store_method_status_created_idx (store_id, payment_method, status, created_at DESC)`
- `payments_store_order_status_idx (store_id, order_id, status) INCLUDE (amount, refunded_amount, payment_method)`
- `inventory_items_store_tracked_avail_idx (store_id, available_quantity ASC, product_id) WHERE track_inventory = TRUE`
- `order_status_history_store_created_idx (store_id, created_at DESC, id DESC)`
- `payment_events_store_created_idx (store_id, created_at DESC, id DESC)`

## 5. Tenant Isolation & Security

- Every repository call executes inside `database.DB.WithTenantTx` applying transaction-local `app.current_tenant_id`, `app.current_user_id`, and `app.current_store_id`.
- Runtime database role `arbah_app` has `NOSUPERUSER` and `NOBYPASSRLS`.
- `FORCE ROW LEVEL SECURITY` remains enforced on all source tables.
- Arbitrary tenant/store IDs from query parameters are never trusted for authorization.
- Analytics endpoints omit customer email, phone, addresses, and guest access tokens.
- Slow-query warnings (`>= 250ms`) log only `operation` and `duration_ms` (zero high-cardinality tenant/store/product labels).

## 6. Unsupported Metrics & Future Milestones

The repository does not currently persist storefront visitor or session analytics. Accordingly:
- `visitors`, `sessions`, and `conversion_rate` are **not fabricated** and are omitted from KPI cards.
- Future pre-aggregation (e.g. daily rollup tables via the existing durable background worker) can be introduced if real query latency measurements exceed target budgets for high-volume stores.
