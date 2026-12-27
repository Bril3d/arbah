# Arbah Financial Ledger & Payment Reconciliation

This document describes Arbah's immutable, tenant-isolated financial transaction ledger (`public.payment_transactions`), reconciliation service, cash-flow analytics, and future online payment provider contract (Flouci / Konnect readiness).

> **Note:** Real online payment gateways (Flouci, Konnect) are **not** integrated in this milestone. Cash on Delivery (COD) is the active built-in provider, and all ledger/webhook boundaries are ready for future verified gateway adapters.

---

## 1. Financial Architecture & Table Responsibilities

Arbah separates commercial obligations, payment state, actual money movements, and audit events:

| Table | Responsibility | Mutability |
| --- | --- | --- |
| `public.orders` | Commercial obligation: what the customer purchased, totals, shipping/tax snapshots | Lifecycle status updates |
| `public.payments` | Payment attempt/instrument & current status (`pending`, `paid`, `partially_refunded`, `refunded`, `cancelled`, `failed`, `refund_pending`) | Current state + cumulative `refunded_amount` |
| `public.payment_transactions` | **Immutable financial ledger**: exact money movements with their own `occurred_at` timestamps | **Append-only** (terminal rows strictly immutable via trigger) |
| `public.payment_events` | Lifecycle, webhook delivery, and audit trail (also holds webhook `event_reference` idempotency guard) | Append-only |

---

## 2. Database Schema (Migration `00022_create_payment_transactions.sql`)

All monetary values use exact PostgreSQL `NUMERIC(12,2)` (never `FLOAT` or `DOUBLE PRECISION`) with strictly positive `amount > 0` and an explicit `direction` (`inflow` | `outflow`).

### Allowed `(transaction_type, direction, status)` Matrix

| `transaction_type` | `direction` | Allowed `status` values |
| --- | --- | --- |
| `collection` | `inflow` | `pending`, `succeeded`, `failed` *(reversals are separate rows — direct `collection+reversed` is disallowed by Migration `00023`)* |
| `refund` | `outflow` | `pending`, `succeeded`, `failed` |
| `reversal` | `outflow` | `pending`, `succeeded`, `failed` |
| `fee` | `outflow` | `succeeded`, `failed` |
| `adjustment` | `inflow` or `outflow` | `succeeded` (requires non-blank `reason`) |

### Database Safeguards (Migrations `00022` + `00023`)
- **Cross-order & currency FK integrity:** `payments` carries `UNIQUE (tenant_id, store_id, order_id, id, currency_code)` and `payment_transactions` references `(tenant_id, store_id, order_id, payment_id, currency_code)` with `ON DELETE RESTRICT`. A transaction can never attach Payment A to Order B, cross tenant/store boundaries, or mismatch the payment's currency.
- **Related transaction trigger (`trg_payment_transactions_validate_related`):** Enforces at the database layer that `reversal` rows may **only** reference a `succeeded` `collection` belonging to the exact same `(tenant_id, store_id, order_id, payment_id, currency_code)`.
- **Idempotency:** `UNIQUE (store_id, idempotency_key)`.
- **Provider reference uniqueness:** `UNIQUE (store_id, provider, provider_reference) WHERE provider_reference IS NOT NULL`.
- **Single succeeded collection per payment:** `UNIQUE (payment_id) WHERE transaction_type = 'collection' AND status = 'succeeded'`.
  - **Payment retry contract (`LEDGER-009`):** Because a `payments` row permits at most one succeeded `collection`, retrying payment after a completed full reversal **must create a new `payments` record** (matching standard payment-intent semantics). Provider payment intents/attempts must never reuse a finalized financial identity.
- **Single reversal per original collection:** `UNIQUE (related_transaction_id) WHERE transaction_type = 'reversal' AND status IN ('pending', 'succeeded') AND related_transaction_id IS NOT NULL`.
- **Immutability trigger (`trg_payment_transactions_immutability`):**
  - Blocks all `DELETE` statements unconditionally.
  - Blocks all `UPDATE` statements once `status <> 'pending'`.
  - On `pending` rows, locks core accounting fields (`id`, `tenant_id`, `store_id`, `payment_id`, `order_id`, `transaction_type`, `direction`, `amount`, `currency_code`, `provider`, `idempotency_key`, `related_transaction_id`, `actor_user_id`, `reason`, `created_at`), prohibits overwriting an already-assigned `provider_reference`, and **prohibits in-place edits that leave `status = 'pending'`** (updates may only finalize to `succeeded` or `failed`).
- **Runtime role:** `arbah_app` (`NOSUPERUSER`, `NOBYPASSRLS`) has `SELECT, INSERT, UPDATE` only — **no `DELETE` or `TRUNCATE`**.
- **Tenant isolation:** `ENABLE ROW LEVEL SECURITY` + `FORCE ROW LEVEL SECURITY` matching all other tenant-owned tables (`app.current_tenant_id`, `app.current_store_id`).

---

## 3. Financial Event Rules

### Collections
- **Online payments (via verified webhook):** Marks `paid` and appends a `collection` (`inflow`, `succeeded`) **only** after signature verification, dual amount/currency validation against both `orders` and `payments`, and transition validation. Browser redirects are never trusted.
- **Failed attempts:** Record `collection` (`inflow`, `failed`). Never count as collected cash.
- **COD payments:** Placing a COD order does **not** record a `collection` transaction. Delivering an order does **not** automatically record cash collection. Only authorized staff/admin/owner confirmation (`POST /api/v1/payments/:id/confirm-cod` or `POST /api/v1/admin/payments/:id/confirm-cod-collection`) appends a `collection` (`inflow`, `succeeded`) atomically with updating `payments` and `orders`. Cancelling an uncollected COD order cancels the pending payment with zero collection transaction.

### Canonical Combined Outflow Invariant & Truth Table
All refund, reversal, webhook (`refund_pending`, `refunded`, `partially_refunded`), and payment response eligibility fields use one shared minor-unit calculation (`ComputePaymentEligibility` / `ValidateOutflowEligibility`):

```text
successful_refunds + pending_refunds + successful_reversals + pending_reversals <= successful_collections
```

| Collection | Succeeded Refunds | Succeeded Reversals | Pending Refunds | Pending Reversals | Remaining Eligible | Derived `effective_payment_state` |
|---:|---:|---:|---:|---:|---:|---|
| `100.00` | `0.00` | `0.00` | `0.00` | `0.00` | `100.00` | `paid` |
| `100.00` | `60.00` | `0.00` | `0.00` | `0.00` | `40.00` | `partially_refunded` |
| `100.00` | `60.00` | `40.00` | `0.00` | `0.00` | `0.00` | `refunded_and_reversed` |
| `100.00` | `20.00` | `30.00` | `10.00` | `10.00` | `30.00` | `partially_refunded_and_reversed` |
| `100.00` | `0.00` | `100.00` | `0.00` | `0.00` | `0.00` | `reversed` |
| `100.00` | `100.00` | `0.00` | `0.00` | `0.00` | `0.00` | `refunded` |
| `100.00` | `0.00` | `0.00` | `60.00` | `0.00` | `40.00` | `paid` |
| `100.00` | `0.00` | `0.00` | `0.00` | `60.00` | `40.00` | `paid` |
| `100.00` | `60.00` | `60.00` | `0.00` | `0.00` | *Invalid (`409`)* | — |

### Refunds
- Supports full refunds, partial refunds, and multiple partial refunds.
- Enforces `ValidateOutflowEligibility` in exact integer minor units inside `orders FOR UPDATE` → `payments FOR UPDATE`.
- Webhook `refund_pending` validates eligibility **before** reserving balance; returning to `paid` marks matching pending refunds `failed` to release the reservation; finalizing consumes the pending row rather than creating a duplicate.
- Pending refunds never count as executed cash outflows.
- API responses expose backend-authoritative `remaining_refundable_amount`, `pending_refund_amount`, `pending_reversal_amount`, `reversed_amount`, `effective_payment_state`, `refund_required`, and `legacy_pre_ledger` on every payment (batched in `ListPayments`, zero N+1).

### Reversals & Dispute Limitation
- Recorded as separate `reversal` (`outflow`, `succeeded`) rows linked via `related_transaction_id` to the original `collection`.
- The original `collection` row stays permanently `status = 'succeeded'` (never mutated or deleted).
- Normal merchant-initiated reversals are **capped** by `remaining_eligible_balance` (`collected - refunds_succeeded - refunds_pending - reversals_succeeded - reversals_pending`). There is **no** unrestricted `allow_negative_dispute` override.
- **Future dispute/chargeback limitation:** Involuntary external bank chargebacks that arrive *after* a merchant has already refunded the customer require a dedicated `disputes` / external-loss workflow in a future gateway milestone so losses are explicitly accounted for without weakening normal reversal bounds.
- Database unique index prevents reversing the same collection twice.

### Provider Fees
- Recorded only when authoritative fee data is supplied (e.g., `evt.FeeAmount` from a webhook or explicit `POST /api/v1/payments/:id/fees`). No fees are ever invented or assumed.

### Manual Adjustments
- Require `store:manage` permission (`owner`/`admin`), non-blank `reason`, explicit `direction` (`inflow`/`outflow`), `amount > 0`, and `idempotency_key`.
- Always record `actor_user_id` and `occurred_at`. Never mutate existing successful transactions.

---

## 4. Atomicity, Locking & Concurrency

Every financial write executes inside `database.DB.WithTenantTx` with canonical lock ordering to prevent deadlocks:
1. Optional idempotency lookup (`store_id, idempotency_key`).
2. Lookup `order_id` without a row lock.
3. `SELECT ... FROM public.orders WHERE id = ... FOR UPDATE`.
4. `SELECT ... FROM public.payments WHERE id = ... FOR UPDATE OF p`.
5. Insert/update ledger + payment + order + `payment_events` atomically.

Unique indexes act as the final concurrency backstop against duplicate webhooks, duplicate COD confirmations, duplicate reversals, and duplicate idempotency keys.

---

## 5. Reconciliation Service

`GET /api/v1/admin/payments/reconciliation` (`store:manage`) compares `public.payments` against `public.payment_transactions` **read-only** (never silently mutating financial records), filters store-wide sums strictly by `stores.currency_code`, subtracts succeeded reversals from `outstanding_refund_amount`, and reports:
- `paid_without_collection_tx` (classified `legacy_pre_ledger: true`, severity `info` when tagged `legacy_pre_ledger_payment` or created strictly before the store's earliest succeeded collection; `high` otherwise)
- `collection_without_paid_state` (succeeded collection attached to a `pending`/`authorized`/`failed`/`cancelled` payment)
- `refund_amount_mismatch` (including legacy post-ledger delta check: `payments.refunded_amount < SUM(ledger refunds)`)
- `over_refunded`
- `combined_outflow_exceeds_collected` / `pending_outflow_exceeds_collected`
- `stuck_pending_transaction` (default threshold: `7 days`)
- `invalid_related_transaction`
- `duplicate_provider_reference`
- `duplicate_cod_collection`
- `negative_retained_amount`
- `currency_mismatch` (store vs order vs payment vs transaction)
- `missing_transaction_records`

### Deployment & Migration Note
- Migration `00022_create_payment_transactions.sql` creates the ledger table and initial trigger.
- Migration `00023_harden_payment_transactions.sql` adds forward hardening (currency FK, removal of `collection+reversed`, related-transaction validation trigger, stricter pending-row immutability).
- Both migrations are reversible via Goose `-- +goose Down`. No historical data is backfilled with fabricated timestamps.

---

## 6. Cash-Flow Analytics vs Order-Cohort Sales

- **Order-cohort overview (`GET /api/v1/admin/analytics/overview`):** Attributes metrics to `orders.created_at`.
- **Cash-flow ledger (`GET /api/v1/admin/analytics/cash-flow`):** Supports `from`, `to`, and `granularity=day|week|month` over half-open `[from, to)` anchored strictly to `payment_transactions.occurred_at` in `stores.time_zone`, zero-filled via PostgreSQL `generate_series`.

Formula (succeeded ledger rows only):
```text
net_cash_retained = collections - refunds - reversals - fees + adjustments_inflow - adjustments_outflow
```
Point-in-time operational obligations (`pending_collections_total`, `pending_cod_total`, `pending_refunds_total`, `outstanding_refund_obligations`) are reported separately from period cash movements.

### Historical Data Strategy
No historical `payment_transactions` were backfilled with fabricated timestamps. Legacy paid/refunded payments created before Migration `00022` remain untouched in `public.payments`, are surfaced via `legacy_paid_payments_without_ledger` and `has_pre_ledger_payments`, and are excluded from dated cash-flow buckets.

---

## 7. Endpoints & Permissions

| Endpoint | Permission | Purpose |
| --- | --- | --- |
| `GET /api/v1/admin/payments/transactions` | `store:manage` | Paginated immutable ledger list (`payment_id`, `order_id`, `transaction_type`, `status`, `provider`, `from`, `to`) |
| `GET /api/v1/admin/payments/transactions/:id` | `store:manage` | Single ledger transaction |
| `GET /api/v1/admin/payments/reconciliation` | `store:manage` | Read-only reconciliation summary & anomaly findings |
| `POST /api/v1/payments/:id/confirm-cod` *(and `/admin/payments/:id/confirm-cod-collection`)* | `store:operations` + CSRF | Confirm COD cash collection atomically (supports `Idempotency-Key`) |
| `POST /api/v1/payments/:id/refund` *(and `/admin/payments/:id/refunds`)* | `store:manage` + CSRF | Record refund atomically (supports `Idempotency-Key`) |
| `POST /api/v1/payments/:id/reversals` *(and `/admin/payments/:id/reversals`)* | `store:manage` + CSRF | Record reversal linked to a succeeded collection |
| `POST /api/v1/payments/:id/fees` *(and `/admin/payments/:id/fees`)* | `store:manage` + CSRF | Record verified provider fee |
| `POST /api/v1/payments/:id/adjustments` *(and `/admin/payments/:id/adjustments`)* | `store:manage` + CSRF | Record reasoned manual adjustment |
| `GET /api/v1/admin/analytics/cash-flow` | `store:manage` | Ledger-backed cash-flow KPIs & zero-filled time series |

---

## 8. Future Provider Contract (Flouci / Konnect Readiness)

Future adapters implement existing `Provider`, `RefundProvider`, and `WebhookVerifier`, plus optional capability interfaces in `services/api/internal/modules/payments/provider.go`:
- `CapabilityProvider`: Declares `SupportsPartialRefunds`, `SupportsWebhooks`, `SupportsStatusPolling`, `SupportsReversals`, `ReportsProviderFees`, `RequiresRedirect`.
- `StatusVerifier`: Server-side verification after browser redirect.
- `RefundStatusChecker`: Asynchronous refund settlement polling.
- `FeeReporter`: Authoritative fee extraction from verified provider payloads.

### Concrete Example
1. Order placed on **Dec 10** (`100.00 TND`, COD) → `payments.status = 'pending'`, **0** ledger rows.
2. Courier confirms cash collected on **Dec 25** → `collection` (`inflow`, `succeeded`, `100.00 TND`, `occurred_at = Dec 25`). Appears in **Dec 25** cash-flow bucket (not Dec 10!).
3. Partial refund issued on **Dec 27** (`30.00 TND`) → `refund` (`outflow`, `succeeded`, `30.00 TND`, `occurred_at = Dec 27`). Appears in **Dec 27** cash-flow bucket.
4. Dec 10–31 cash-flow summary: `collections = 100.00`, `refunds = 30.00`, `net_cash_retained = 70.00`.
