# Multi-Tenant Payment Architecture & Cash on Delivery (COD)

Arbah provides a provider-independent payment management foundation (`services/api/internal/modules/payments`) backed by PostgreSQL 18 (`payment_methods`, `payments`, `payment_events`) with `FORCE ROW LEVEL SECURITY` and Cash on Delivery (COD) as the first working payment method.

---

## 1. Provider-Independent Architecture

- **`Provider`** ([provider.go](../services/api/internal/modules/payments/provider.go)): Defines `Name()`, `SupportsMethod(methodType)`, `InitiatePayment`, and `VerifyPayment`.
- **`RefundProvider`**: Optional capability interface implemented by providers supporting refunds or authorized manual refund recording.
- **`WebhookVerifier`**: Defines `VerifySignature`, `ParseEvent`, and status normalization for future online providers (`Stripe`, `PayPal`, regional gateways).
- **`ProviderRegistry`**: Resolves registered adapters dynamically without coupling `orders` to specific payment gateways.

---

## 2. Database Schema & RLS (`00011_create_payments.sql`)

All three payment tables carry `tenant_id` and `store_id`, enforce composite store/order foreign keys, and apply `ENABLE` + `FORCE ROW LEVEL SECURITY` for `arbah_app`:

- **`public.payment_methods`**: Store-scoped method configurations (`UNIQUE (store_id, method_type)`). `configuration` (`JSONB`) rejects credential/secret/cardholder keys recursively via `NormalizeSafeMetadataJSON`.
- **`public.payments`**: Server-calculated `NUMERIC(12, 2)` `amount`, `refunded_amount`, `currency_code`, normalized `status`, optional `provider_transaction_ref` (`UNIQUE (store_id, provider, provider_transaction_ref)`), and COD collection audit columns (`collected_by`, `collected_at`, `collection_note`). Card numbers and CVVs are never stored.
- **`public.payment_events`**: Append-only (`SELECT, INSERT` only for `arbah_app`) lifecycle and webhook audit log with `UNIQUE (store_id, event_reference)` for idempotent webhook ingestion.

---

## 3. Cash on Delivery (COD) Workflow

1. Owner/admin configures and enables `cod` via `POST /api/v1/payment-methods` / `PATCH /api/v1/payment-methods/:id`.
2. Storefront visitors query `GET /api/v1/public/payment-methods` (verified host only, returns enabled methods without `tenant_id`).
3. Customer selects `"payment_method": "cod"` during `POST /api/v1/public/orders`. Inside the atomic checkout transaction, `orders` invokes `paymentsSvc.InitiateCheckoutPaymentInTx`, verifying `cod` is enabled for the store, creating `payments` (`status = 'pending'`), logging `cod.initiated`, and setting `orders.payment_status = 'pending'`.
4. Authorized store staff/admin/owner confirms collection via `POST /api/v1/payments/:id/confirm-cod`:
   - Locks `payments` and `orders` `FOR UPDATE`, verifies uncancelled order and `pending` payment status, prevents duplicate confirmations (`409 invalid_payment_transition`), records `collected_by`, `collected_at`, and updates both `payments.status` and `orders.payment_status` to `'paid'`.
5. **Cancellation & Refunds**:
   - Cancelling an uncollected (`pending`) COD order cancels the `payments` row (`status = 'cancelled'`) without falsely setting `refunded`.
   - Cancelling a `paid` COD order sets `orders.refund_required = true` and leaves payment status `'paid'` until an authorized owner/admin records a manual COD refund via `POST /api/v1/payments/:id/refund`.

---

## 4. API Endpoints & RBAC

| Method | Path | Access | Description |
| --- | --- | --- | --- |
| `GET` | `/api/v1/public/payment-methods` | Public (verified host) | List enabled store payment methods |
| `GET` | `/api/v1/payment-methods` | `store:read` | List all store payment method configurations |
| `POST` | `/api/v1/payment-methods` | `store:manage` (Owner/Admin) | Create store payment method (`cod`) |
| `PATCH` | `/api/v1/payment-methods/:id` | `store:manage` (Owner/Admin) | Update display name, toggle enabled, safe config |
| `GET` | `/api/v1/payments` | `store:read` | List/filter store payments |
| `GET` | `/api/v1/payments/:id` | `store:read` | View payment + `payment_events` audit log |
| `POST` | `/api/v1/payments/:id/confirm-cod` | `store:operations` (Staff/Admin/Owner) | Confirm COD cash collection once |
| `POST` | `/api/v1/payments/:id/refund` | `store:manage` (Owner/Admin) | Record partial/full manual COD refund |

---

## 5. Future Provider & Webhook Readiness

`Service.ProcessVerifiedWebhook` enforces signature verification (`WebhookVerifier.VerifySignature`), `payment_events.event_reference` idempotency, strict `amount` & `currency_code` verification against `orders.grand_total`, atomic `payments`/`orders` updates under `FOR UPDATE`, and never stores or returns provider credentials via APIs.
