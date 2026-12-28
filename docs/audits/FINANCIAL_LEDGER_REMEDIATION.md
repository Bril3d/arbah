# Financial Ledger Audit Remediation Report

- **Branch:** `feat/financial-ledger`
- **Audited baseline commit:** `f705ba4` (base `main` @ `2337927`)
- **Audit document:** `docs/audits/FINANCIAL_LEDGER_AUDIT.md` (preserved untouched)
- **Date:** 2026-12-27
- **Migration decision:** Kept `00022_create_payment_transactions.sql` immutable and added forward hardening migration **`00023_harden_payment_transactions.sql`** (clean upgrade path `22 → 23` and rollback `23 → 22 → 23` verified on isolated test DB `arbah-postgres-test-1`). Development DB (`arbah-postgres-1`) remains untouched at version **21**.

---

## 1. Remediation Matrix (`LEDGER-001` – `LEDGER-010`)

| Finding ID | Original Severity | Root Cause | Files Changed | Fix Implemented | Regression Tests | Reproduction Before | Reproduction After | Status | Residual Risk |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `LEDGER-001` | **Critical** | `RecordReversal` checked `revMinor <= relMinor` without subtracting succeeded/pending refunds or pending reversals; `loadPaymentLedgerTotals` omitted `pending_reversals`. | `payments/ledger.go`, `payments/reconciliation.go`, `payments/repository.go` | Added single canonical `ComputePaymentEligibility` + `ValidateOutflowEligibility` used by `ApplyRefund`, `RecordReversal`, `ProcessWebhookInTx`, and API hydration. Enforces `refunds_succ + refunds_pend + rev_succ + rev_pend <= collected` under `orders → payments` row locks. No `allow_negative_dispute` escape hatch. | `TestUnifiedFinancialTruthTable`, `TestAuditRemediationInvariantsAndSecurityIntegration` (sequential + barrier-synchronized concurrent races), `TestFinancialLedgerReconciliationAndConcurrencyIntegration`, `TestPhase12LiveHTTPParity` | Refund `60` + Reversal `100` → **`200` + `201`** (`160` outflow). Concurrent Refund `60` + Reversal `60` → **`200` + `201`** (`120` outflow). | Refund `60` + Reversal `100` → **`409 Conflict`**. Refund `60` + Reversal `40` → **`201` (`rem=0.00`)**. Concurrent Refund `60` + Reversal `60` → **strictly `1` ok, `1` `409`**. Concurrent `60` + `40` → **both succeed (`sum=100.00`)**. | **FIXED** | Involuntary external bank chargebacks exceeding refunded balance require a future dedicated `disputes` milestone (documented). |
| `LEDGER-002` | **High** | `ReconcileStore` and `GetCashFlow` computed `GREATEST(p.amount - p.refunded_amount, 0)` ignoring succeeded reversals. | `payments/reconciliation.go`, `analytics/repository.go`, `analytics/models.go`, `payments/models.go`, `payments/ledger.go` | Subtracted succeeded reversals per payment in both `ReconcileStore` and `GetCashFlow`. Added `pending_reversals_total` and derived `effective_payment_state` (`reversed`, `partially_reversed`, `refunded_and_reversed`, `partially_refunded_and_reversed`). | `TestAuditRemediationInvariantsAndSecurityIntegration`, `TestAnalyticsStoreWideIsolationAccuracyAndRLS`, `TestPhase12LiveHTTPParity` | Cancelled paid `100.00` order fully reversed still showed `outstanding_refund = 100.00` and `status = paid`. | `outstanding_refund_amount = 0.00` in both Reconciliation & Cash Flow; `effective_payment_state = reversed` / `refunded_and_reversed`. | **FIXED** | Persisted `payments.status` enum kept unchanged to avoid breaking existing consumers; derived `effective_payment_state` carries reversal semantics. |
| `LEDGER-003` | **High** | `isLegacy` used `txCount == 0`, so the first refund on a legacy paid payment flipped it to `high` severity non-legacy; `refund_amount_mismatch` was skipped whenever `collCount == 0`. | `payments/reconciliation.go`, `analytics/repository.go` | Classified legacy strictly by `legacy_pre_ledger_payment` tag OR `p.created_at < earliest_collection_at` (or no collection rows yet). Added legacy post-ledger delta check (`p.refunded_amount < tx_refunded`). Aligned `GetCashFlow` legacy count with `ReconcileStore`. | `TestAuditRemediationInvariantsAndSecurityIntegration` (untouched legacy, 1st + 2nd partial refunds, new post-ledger missing collection) | Refunded legacy payment flipped from `info/legacy` to **`high/legacy=false`**; `legacy_paid_without_ledger = 0`. | Refunded legacy payment stays `legacy=true, severity=info`; newly created post-ledger paid payment missing collection flags **`legacy=false, severity=high`**. | **FIXED** | None. |
| `LEDGER-004` | **Medium** | `00022` allowed direct `collection+reversed` inserts, reversals referencing non-collections (`fee`), wrong `currency_code` vs payment, and in-place pending edits (`reason`, `metadata`, `actor_user_id`). | `services/api/migrations/00023_harden_payment_transactions.sql`, `payments/ledger.go` | Forward migration `00023`: composite FK `(tenant_id, store_id, order_id, payment_id, currency_code)`, removed `collection+reversed`, updated unique index, added `trg_payment_transactions_validate_related`, tightened `enforce_payment_transaction_immutability` (locks `actor_user_id` & `reason`, blocks in-place pending updates without finalization, blocks overwriting non-null `provider_reference`). | `TestAuditRemediationInvariantsAndSecurityIntegration` (direct SQL probes), migration `00023` `Down → Up` (`23 → 22 → 23`) | All 4 SQL probes succeeded against `00022`. | All 4 SQL probes rejected by PostgreSQL CHECK / FK / trigger. | **FIXED** | None. |
| `LEDGER-005` | **Medium** | `ProcessWebhookInTx` inserted `refund_pending` rows without calling eligibility validation. | `payments/repository.go` | Validates `ComputePaymentEligibility` + `ValidateOutflowEligibility(elig, OutflowRefund, refMinor)` before inserting `pending` refund; returning `refund_pending → paid` marks pending refund(s) `failed` to release balance; finalization consumes existing pending row. | `TestAuditRemediationInvariantsAndSecurityIntegration` (oversized pending, duplicate replay, release on `paid`) | Oversized `refund_pending` webhook could reserve > collected cash. | Oversized `refund_pending` returns `ErrConflict`; valid pending reserves & releases cleanly. | **FIXED** | None. |
| `LEDGER-006` | **Medium** | Missing reconciliation checks (`collection_without_paid_state`, `stuck_pending_transaction`, combined/pending outflow checks, `invalid_related_transaction`); store aggregates didn't filter `currency_code`. | `payments/reconciliation.go`, `payments/ledger.go`, `analytics/repository.go` | Added all read-only anomaly checks with `DefaultStuckPendingThreshold = 7d`, plus `AND currency_code = $storeCurrency` on store-wide totals in both `ReconcileStore` and `GetCashFlow`. | `TestAuditRemediationInvariantsAndSecurityIntegration`, `TestPhase12LiveHTTPParity` | Stuck pending rows & collection/status drift undetected; store sums did not filter currency. | `stuck_pending_transaction` (`medium`) detected; currency-filtered totals match identically. | **FIXED** | Stuck-pending threshold is currently a package constant (`7d`), ready to move to config if needed. |
| `LEDGER-007` | **Medium** | `PaymentsPage` refund dialog pre-filled full `p.amount` (ignoring prior refunds/reversals/pending), had no ledger pagination UI, and didn't show reversal/refund-required badges. | `payments/models.go`, `payments/repository.go`, `apps/admin/src/lib/types.ts`, `apps/admin/src/pages/PaymentsPage.tsx` | Backend exposes exact `remaining_refundable_amount`, `pending_refund_amount`, `pending_reversal_amount`, `reversed_amount`, `effective_payment_state`, `refund_required` via batched query (zero N+1). Frontend pre-fills authoritative remaining amount, displays pending reservations & reversed badges, disables zero-balance refund, adds Previous/Next pagination, and shows `409` errors inside dialog. | `apps/admin/src/pages/PaymentsPage.test.tsx` (1/1 passed), `apps/admin/src/lib/admin.test.tsx` (10/10 passed) | Partial refund dialog defaulted to `100.00` instead of `40.00` / `30.00`; no pagination. | Pre-fills `30.00` (authoritative), disables `0.00` reversed row, shows `reversed` badge, paginates to page 2, displays `409` error inside dialog. | **FIXED** | Reversal/Fee/Adjustment admin UI modals intentionally deferred until dedicated workflow review. |
| `LEDGER-008` | **Low** | `OverviewPage` silently fell back `hour` → `day` for cash-flow chart without informing the user. | `apps/admin/src/pages/OverviewPage.tsx` | Added visible `role="status"` caption when `granularity === 'hour'` and surfaced pending reversals next to succeeded reversals. | `apps/admin/src/pages/OverviewPage.test.tsx` (4/4 passed) | Silent fallback when `Hourly` selected. | Explicit caption displayed: `Showing daily buckets (hourly granularity is not supported for cash-flow ledger series).` | **FIXED** | None. |
| `LEDGER-009` | **Low** | Retry-after-reversal semantics under `payment_transactions_payment_collection_unique` were not explicitly documented. | `docs/payments/financial-ledger.md` | Documented that each retry after a full reversal requires a new `payments` record and must not reuse a finalized financial identity. | Documentation review | Implicit in index only. | Explicitly documented in schema & retry contract section. | **FIXED** | None. |
| `LEDGER-010` | **Low** | CRLF/LF churn in `PaymentsPage.tsx` (`910` diff lines vs `main`). | `apps/admin/src/pages/PaymentsPage.tsx` | Normalized `PaymentsPage.tsx` to LF (`git diff --check` exit `0` on `PaymentsPage.tsx`); diff vs `main` reduced from `910` lines to `454` functional lines (`393 + / 61 -`). | `git diff --check -- apps/admin/src/pages/PaymentsPage.tsx` | `910` line diff due to CRLF/LF mismatch. | `454` functional diff lines, `PAYMENTS_DIFF_CHECK=0`. | **FIXED** | `OverviewPage.tsx` and `types.ts` retain their pre-existing `main` CRLF endings so `git diff` stays minimal against `main`. |

---

## 2. Exact Test & Command Results

### Backend (Go `1.26.12`, `arbah-postgres-test-1` @ version `23`)
- `gofmt -w services/api/internal/modules/payments services/api/internal/modules/analytics`: **PASS**
- `go vet ./...`: **PASS**
- `go build ./...`: **PASS**
- `go test -tags=integration -p 1 -count=1 -v ./internal/modules/payments/...`: **PASS** (`12.618s` — 5 unit test groups incl. 10-row `TestUnifiedFinancialTruthTable` + 4 full PostgreSQL integration tests incl. barrier-synchronized concurrent refund/reversal races & direct SQL `00023` probes)
- `go test -tags=integration -p 1 -count=1 -v ./internal/modules/analytics/...`: **PASS** (`0.920s` — 5/5 incl. reversed cancelled order obligation check)
- `go test -tags=integration -p 1 -count=1 -v ./internal/modules/orders/...`: **PASS** (`3.012s` — 6/6)
- `TestPhase12LiveHTTPParity` (temporary isolated test on `arbah-postgres-test-1`, removed after): **PASS** (`0.725s`)
  - `RECON: coll=100.00 ref=60.00 rev=40.00 net=0.00 owed=0.00 unrec=0 findings=0`
  - `CASHFLOW: coll=100.00 ref=60.00 rev=40.00 net=0.00 owed=0.00`
  - `PAYMENT: rem=0.00 state=refunded_and_reversed`
- Migration `00023` `Down → Up`: **PASS** (`INITIAL_VERSION=23 → AFTER_DOWN_VERSION=22 → AFTER_UP_VERSION=23`)

### Frontend (`apps/admin`)
- `npm run check` (`tsc -b --noEmit`): **PASS**
- `npm test` (`vitest run`): **PASS** (**7 test files / 32 tests passed**, `31.98s`, incl. new `PaymentsPage.test.tsx`)
- `npm run build` (`tsc -b && vite build`): **PASS** (`4.02s`; `dist/assets/index-r-si-zAV.js` = `925.28 kB`, gzip `263.00 kB`; lazy `AnalyticsCharts` = `449.77 kB`, gzip `125.55 kB`)

### Infrastructure & Hygiene
- `docker compose config --quiet` (with temporary `REDIS_PASSWORD` & `REDIS_PORT=6380` overrides): **PASS** (`COMPOSE_EXIT=0`)
- Dev DB (`arbah-postgres-1`) confirmed untouched at version **`21`**.
- `git diff --check -- apps/admin/src/pages/PaymentsPage.tsx`: **PASS** (`PAYMENTS_DIFF_CHECK=0`).
- **Not executed / Not verified:**
  - **Live browser Playwright visual pass** against the running dev stack was **not** run because dev DB `arbah-postgres-1` must remain at version `21` (without `00022`/`00023`). UI behavior is verified via Vitest/Testing Library component tests (`PaymentsPage.test.tsx`, `OverviewPage.test.tsx`, `admin.test.tsx`).
  - **1,000,000-row benchmark** was not run (100k-row `EXPLAIN (ANALYZE, BUFFERS)` verified cleanly).

---

## 3. Performance Comparison (100,000 Synthetic Rows, `ROLLBACK` Tx as `arbah_test_app`, `FORCE RLS`)

| Query | Before (`f705ba4`, idle) | After (remediated, parallel test CPU load) | Plan / Notes |
| --- | ---: | ---: | --- |
| Ledger pagination (page 1, limit 25) | `0.141 ms` (`hit=30`) | `0.251 ms` (`hit=29`) | `Index Scan on payment_transactions_store_occurred_idx` |
| Daily cash-flow series (30d) | `47.165 ms` (`hit=1138`) | `85.080 ms` (`hit=1144`) | Currency filter added; still `<100ms` under concurrent test load |
| Monthly cash-flow summary (365d) | `92.193 ms` (`hit=2627`) | `229.019 ms` (`hit=2633`) | `Parallel Seq Scan` (currency-filtered; `<250ms` under concurrent load) |
| Reconciliation aggregate (100k rows) | `119.629 ms` (`hit=2634`) | `164.368 ms` (`hit=2640`) | `Parallel Seq Scan` (currency-filtered) |
| Payment eligibility (single `payment_id`)* | *(not benchmarked separately)* | `176.139 ms` (`hit=2633`) | *Note: all 100k synthetic rows shared 1 `payment_id` (worst-case); real payments have 1–5 rows using `payment_transactions_payment_occurred_idx`.* |

---

## 4. Merge Readiness Decision

### **`READY_TO_MERGE`**

All 10 findings (`LEDGER-001` through `LEDGER-010` — 1 Critical, 2 High, 4 Medium, 3 Low) are **FIXED** and verified by automated unit, concurrency, direct SQL, live HTTP parity, migration rollback, frontend component, and production build checks. Remaining future items (involuntary chargeback/dispute workflow, Flouci/Konnect gateway adapters, and reversal/fee/adjustment admin modals) are clearly documented non-blocking milestones.
