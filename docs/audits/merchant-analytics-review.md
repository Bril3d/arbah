# Independent Audit Report — Merchant Analytics & Store-Wide Dashboard

- **Branch reviewed:** `feat/merchant-analytics-dashboard`
- **Baseline HEAD reviewed:** `992686f09ed13c6b82e64ddd828ea6045299ad4d`
- **Base branch:** `main` (`4f103f0`)
- **Review date:** 2026-12-27
- **Database:** PostgreSQL 18 (`arbah-postgres-1` dev @ `127.0.0.1:5434`, `arbah-postgres-test-1` isolated test @ `127.0.0.1:5433`)

---

## 1. Repository & Git Audit

- `git status --short` clean except pre-existing untracked `docs/audits/`.
- Single feature commit `992686f` on `feat/merchant-analytics-dashboard` ahead of `main` (`4f103f0`).
- No secrets, `.env`, local credential files, or build artifacts tracked.
- No existing migrations modified. Migration `00021_add_analytics_indexes.sql` adds only non-destructive composite indexes with full `-- +goose Down`.
- Only `recharts@^3.11.3` added to `apps/admin/package.json` (`0` npm audit vulnerabilities).

---

## 2. Findings Summary

| ID | Severity | Status | Area | Summary |
| --- | --- | --- | --- | --- |
| `ANL-002` | **High** | **Resolved** | Financial Accounting | `collected_revenue` filtered out `order_status = 'cancelled'`, erasing cash already captured on paid orders cancelled without a refund and hiding refund obligations. Fixed by separating `amount_paid`, `amount_refunded`, `net_cash_retained`, `outstanding_refund_amount`, and setting `collected_revenue = net_cash_retained` (order-creation cohort). |
| `ANL-003` | **High** | **Resolved (Documented)** | Cash-Flow vs Cohort Semantics | `payments.refunded_amount` is cumulative with no `payment_transactions` ledger table. Renamed KPI card to **Net cash retained (cohort)**, added `Paid` / `Refunded` / `Refund owed` sub-labels, and explicitly documented the limitation and recommended future `payment_transactions` schema. |
| `ANL-004` | **Medium** | **Resolved** | Payment Retries | `by_payment_method` summed all `public.payments` rows including `failed` and `cancelled` attempts, double-counting retried payments. Fixed by adding `AND p.status NOT IN ('failed', 'cancelled')` plus regression test. |
| `ANL-007` | **Low** | **Resolved** | Frontend Bundle Size | Static import of `recharts` raised the initial admin bundle to `1,357.16 kB` (`385.41 kB` gzip). Extracted `StatusBreakdownCard.tsx` and lazy-loaded `AnalyticsCharts.tsx` via `React.lazy`/`Suspense`. Initial bundle dropped to `911.22 kB` (`260.25 kB` gzip, −33%), async `AnalyticsCharts` chunk `447.17 kB` (`125.18 kB` gzip). |
| `ANL-009` | **Low** | **Resolved** | Chart Visual Accuracy | `AreaChart` `type="monotone"` slightly undershot `y=0` between zero days and tall spikes. Changed to `type="linear"` with `domain={[0, 'auto']}` so revenue never plots below zero. |
| `ANL-001` | **Low** | **Open (Cosmetic)** | Line Endings | `apps/admin/package.json` and `package-lock.json` show CRLF/LF diff noise from Windows `npm install`. Functional diff is strictly adding `recharts@^3.11.3`. |
| `ANL-005` | **Low** | **Open (Future)** | Product Performance | Deleted products (`product_id IS NULL`) group by `sku`; if two unrelated deleted products reused the same SKU historically they would merge. Acceptable until product soft-delete replaces hard delete. |
| `ANL-008` | **Low** | **Open (Observation)** | Index Tuning at Scale | On 50,000 synthetic orders, `payments` used a Seq Scan (65ms of 121ms total) inside `GetOverviewMetrics`. Still well below the 250ms warning threshold; consider `payments (store_id, order_id)` lookup tuning only when single-store volume exceeds ~100k+ orders. |

**Unresolved Critical / High findings:** **0**.

---

## 3. Financial Truth Table (Verified in Integration Tests)

All metrics are exact PostgreSQL `NUMERIC(18,2)` / Go `math/big.Rat` (zero `float64`), cohort-aligned to orders placed in `[from, to)`:

| Scenario | `gross_sales` | `amount_paid` | `amount_refunded` | `net_cash_retained` | `pending_cod_amount` | `outstanding_refund_amount` | `cancelled_value` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Unpaid pending/confirmed COD (`88.00`) | `88.00` | `0.00` | `0.00` | `0.00` | `88.00` | `0.00` | `0.00` |
| Paid order delivered (`188.00`) | `188.00` | `188.00` | `0.00` | `188.00` | `0.00` | `0.00` | `0.00` |
| Paid order partially refunded (`40.00`, refunded `10.00`) | `40.00` | `40.00` | `10.00` | `30.00` | `0.00` | `0.00` | `0.00` |
| Paid order **cancelled without refund** (`120.00`) | `0.00` | `120.00` | `0.00` | `120.00` | `0.00` | `120.00` | `120.00` |
| Paid order **cancelled and fully refunded** (`60.00`) | `0.00` | `60.00` | `60.00` | `0.00` | `0.00` | `0.00` | `60.00` |
| Failed payment (`70.00`) + retried paid (`70.00`) | `70.00` | `70.00` | `0.00` | `70.00` | `0.00` | `0.00` | `0.00` |
| Unpaid cancelled order (`50.00`) | `0.00` | `0.00` | `0.00` | `0.00` | `0.00` | `0.00` | `50.00` |

### Recommended Future Schema for True Cash-Flow Accounting
Add an append-only `public.payment_transactions` table (`id`, `tenant_id`, `store_id`, `payment_id`, `order_id`, `tx_type CHECK IN ('capture','refund','chargeback')`, `amount NUMERIC(12,2)`, `currency_code`, `occurred_at TIMESTAMPTZ`, `actor_user_id`) under `FORCE RLS` to separate order-cohort analytics from payment-date cash-flow reporting.

---

## 4. Tenant Isolation, RLS & Security Verification

- Runtime role `arbah_app` verified `rolsuper = false`, `rolbypassrls = false`.
- `FORCE ROW LEVEL SECURITY` verified active on all 7 source tables (`orders`, `order_items`, `payments`, `inventory_items`, `products`, `order_status_history`, `payment_events`).
- Cross-store `X-Store-ID` attempts return `403`. Staff role receives `403` (`store:manage` required). Unauthenticated receives `401`.
- Zero PII (`customer_email`, `customer_phone`, addresses, access tokens) returned on any analytics endpoint or slow-query log.
- `Cache-Control: no-store` verified on all 6 endpoints.

---

## 5. Timezone, DST & Inventory Verification

- Verified half-open `[from, to)` boundaries in `Africa/Tunis`, `UTC`, `America/New_York` (spring-forward `23h` day `2026-03-08`), `Europe/Berlin` (fall-back `25h` day `2026-10-25`), leap-year (`2024-02-28..2024-03-01` = `72h`), and year boundary (`2025-12-30..2026-01-02` = `96h`).
- Verified `24` unique hourly UTC buckets on ordinary day (`2026-12-27`) and `8` zero-filled daily buckets on `2026-12-20..2026-12-27`.
- Inventory summary, paginated alerts, and recent activity share identical predicate: `track_inventory = TRUE AND p.status <> 'archived' AND (ii.variant_id IS NULL OR pv.status <> 'archived')`. Reconciled identically on live `PULSE` store (`1` out of stock + `6` low stock = `7` alerts matching `7` rows in UI table).

---

## 6. Migration `00021` & 50,000-Order Performance Benchmark

- **Migration Up/Down/Up** on isolated `arbah-postgres-test-1`: `21 → 20 → 21` succeeded cleanly.
- **Synthetic 50,000-order dataset** (`40,000` Store 1 + `10,000` Store 2 across 180 days, `200` tracked products), executed as restricted `arbah_app` with `FORCE RLS` (`EXPLAIN (ANALYZE, BUFFERS)`):
  - **Overview (30d, 6,689 orders matched):** Planning `3.064 ms`, Execution **`121.234 ms`**, `Buffers: shared hit=1465` (`0` disk reads, `0` temp spill). Uses `Bitmap Index Scan on orders_store_payment_status_created_idx`.
  - **Products Ranking (30d):** Planning `1.053 ms`, Execution **`59.744 ms`**, `Buffers: shared hit=1576` (top-N heapsort `26kB`).
  - **Inventory Alerts (200 tracked, 21 alerts):** Planning `1.109 ms`, Execution **`0.960 ms`**, `Buffers: shared hit=30`. Uses `Index Scan on inventory_items_store_tracked_avail_idx`.
  - Synthetic dataset completely deleted after benchmark.

---

## 7. Live API & Browser Verification

- Rebuilt and started `arbah-api-1` cleanly (`http://127.0.0.1:8088`, healthy; `arbah-redis-1` started on host port `6380` due to existing host listener on `6379`).
- All 6 endpoints returned `200 OK`, `Cache-Control: no-store`, zero PII (`PII_EMAIL=False`, `PII_PHONE=False`):
  - `gross_sales = 3330.00` = `amount_paid (2030.00) + pending_cod (1300.00)` (exact reconciliation!)
  - `amount_refunded = 30.00`, `net_cash_retained = 2000.00`, `outstanding_refund_amount = 0.00`, `low_stock = 6`, `out_of_stock = 1`.
- Playwright live browser verification (`http://localhost:5173/stores/71e86865-884b-49fe-932e-48147d297f26`):
  - Desktop `1440×900` (`admin-analytics-desktop-1440.png`): `2` Recharts SVGs rendered, live `7 days` refetch (`TND 643.00`), `Units` sort toggle, `docOverflow: false`, `0` console errors/warnings.
  - Mobile `390×844` (`admin-analytics-mobile-390.png`): `docOverflow: false`, clean responsive wrapping.

---

## 8. Merge Recommendation

**APPROVED TO MERGE into `main`.** All Critical and High findings (`ANL-002`, `ANL-003`, `ANL-004`) plus UX/bundle findings (`ANL-007`, `ANL-009`) are fixed and verified with automated tests, a 50,000-order benchmark, live rebuilt API checks, and live browser inspection.
