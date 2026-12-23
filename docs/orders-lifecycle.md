# Multi-Tenant Orders, Reservations & Order Lifecycle

Arbah implements a store-scoped, atomic checkout-to-order creation boundary, immutable order item/address snapshots, row-locked transactional inventory reservations, explicit lifecycle state transitions, and hashed-token guest order lookup under PostgreSQL Row-Level Security (`FORCE ROW LEVEL SECURITY`).

---

## 1. Database Schema (`00010_create_orders.sql`)

All order tables carry `tenant_id` and `store_id`, composite foreign keys preventing cross-store references, and `ENABLE` / `FORCE ROW LEVEL SECURITY` scoped to `app.current_tenant_id` and `app.current_store_id`:

- **`public.store_order_sequences`**: Per-store sequential generator producing store-scoped `ORD-000001`, `ORD-000002`, ... identifiers without leaking platform-wide volume.
- **`public.orders`**:
  - Composite store FK, `UNIQUE (cart_id)` preventing duplicate orders from one cart, and partial `UNIQUE (store_id, idempotency_key_hash)` for retry idempotency.
  - Exact `NUMERIC(12, 2)` totals: `subtotal`, `discount_total` (`0.00`), `tax_total` (`0.00`), `shipping_total` (`0.00`), `grand_total`.
  - Independent statuses: `order_status`, `payment_status`, `fulfillment_status`, plus `refund_required` flag.
  - `guest_access_token_hash`: unique SHA-256 hex digest of the guest access token (plaintext tokens are never persisted).
- **`public.order_items`**: Immutable purchase snapshots (`product_name`, `sku`, `variant_description`, `variant_options`, `image_url`, `unit_price`, `currency_code`, `quantity`, `line_subtotal`) with column-specific `ON DELETE SET NULL (product_id)` and `ON DELETE SET NULL (variant_id)` so historical orders survive subsequent catalog edits or deletions.
- **`public.order_addresses`**: Immutable `shipping` and `billing` address snapshots per order.
- **`public.order_status_history`**: Append-only (`SELECT, INSERT` only for `arbah_app`) audit trail recording `actor_type`, `actor_user_id`, `event_type`, `previous_order_status`, `new_order_status`, fulfillment status changes, `reason`, and UTC `created_at`.
- **`public.inventory_reservations`**: Associates each `order_item_id` (`UNIQUE (order_item_id)`) and `order_id` with its `inventory_item_id`, `quantity`, and status (`reserved`, `released`, `fulfilled`).
- **`public.inventory_movements` extension**: Allows `performed_by NULL` for guest reservations and adds `order_id` + `movement_type` (`adjustment`, `reserve`, `release`, `fulfill`).

---

## 2. Atomic Order Creation & Idempotency (`POST /api/v1/public/orders`)

1. Resolve active store & tenant solely from verified `Host` / trusted `X-Forwarded-Host` (`public.resolve_verified_store_by_domain`).
2. Authenticate guest cart via `HttpOnly` `arbah_cart` cookie (`HashCartToken`).
3. If `Idempotency-Key` is supplied, inspect `orders (store_id, idempotency_key_hash) FOR UPDATE` inside `WithTenantTx`:
   - Matching request fingerprint returns the existing order (`200 OK`, `idempotency_replayed: true`, without reissuing raw `guest_access_token` or double-reserving stock).
   - Mismatched payload fingerprint fails with `409 idempotency_conflict`.
4. Lock the cart row `FOR UPDATE`, verify `status = 'active'` and `expires_at > NOW()`, load lines in deterministic `(product_id, variant_id)` order, and lock `inventory_items` rows `FOR UPDATE` to prevent deadlocks and overselling.
5. Revalidate live product/variant active status, currency, and live `NUMERIC(12, 2)` prices in `int64` minor units (browser totals are never accepted; strict JSON rejects unknown fields).
6. If any tracked item lacks `available_quantity >= quantity`, roll back the transaction (`409 insufficient_stock`) leaving zero partial orders, zero reservations, and the cart active.
7. Reserve inventory (`reserved_quantity = reserved_quantity + qty`), write `inventory_reservations` and `inventory_movements`, create immutable snapshots + `order_status_history`, mark the cart `converted`, and return `201 Created` with one-time `guest_access_token` while clearing `arbah_cart`.

---

## 3. Inventory Reservation Strategy

- Ordering **reserves** stock (`reserved_quantity += qty`, reducing `available_quantity = stock_quantity - reserved_quantity`) without decrementing physical `stock_quantity`.
- Eligible cancellations (`pending`, `confirmed`, `processing`) lock `inventory_reservations WHERE status = 'reserved' FOR UPDATE` and atomically flip `status = 'reserved' -> 'released'`, decrementing `reserved_quantity` and logging a `release` movement **exactly once**.
- *Future behavior note*: Unpaid reservation expiration sweeps (releasing expired abandoned unpaid reservations after a checkout payment timeout) belong in the upcoming Payments milestone once checkout sessions/payment intents exist.

---

## 4. Order Lifecycle & Transitions

```text
pending ──► confirmed ──► processing ──► shipped ──► delivered (terminal)
   │             │             │
   └─────────────┴─────────────┴──► cancelled (terminal)
```

- Centralized validation in [lifecycle.go](../services/api/internal/modules/orders/lifecycle.go) rejects skipped steps, backward transitions, cancellations after `shipped`, and mutations on terminal (`delivered`, `cancelled`) orders (`409 invalid_transition`).
- `payment_status` (`unpaid`, `pending`, `paid`, `failed`, `refunded`, `partially_refunded`) stays strictly separate from `order_status`; orders cannot be marked `paid` without a verified payment event (deferred to Payments milestone).

---

## 5. Guest Order Lookup Security

- Guest tokens are 256-bit `crypto/rand` tokens; PostgreSQL stores only the SHA-256 hex digest (`guest_access_token_hash`).
- Tokens are passed via JSON body (`POST /api/v1/public/orders/lookup`) or `X-Order-Access-Token` header (`GET /api/v1/public/orders/:orderNumber`, `GET /api/v1/public/orders/:orderNumber/status`), keeping tokens out of URL query strings and access logs.
- All public order lookups are rate-limited (`ORDERS_LOOKUP_RATE_LIMIT_PER_MINUTE`, `ORDERS_LOOKUP_RATE_LIMIT_BURST`) and return identical generic `404 not_found` responses for unknown order numbers and invalid tokens to prevent enumeration.

---

## 6. Store Management Endpoints & RBAC

| Method | Path | Permission | Role Access | Description |
| --- | --- | --- | --- | --- |
| `GET` | `/api/v1/orders` | `store:read` | Owner, Admin, Staff | List/search store orders |
| `GET` | `/api/v1/orders/:id` | `store:read` | Owner, Admin, Staff | View order, snapshots & history |
| `GET` | `/api/v1/orders/:id/history` | `store:read` | Owner, Admin, Staff | View chronological status history |
| `PATCH` | `/api/v1/orders/:id/status` | `store:operations` | Owner, Admin, Staff | Update operational/fulfillment state & tracking |
| `POST` | `/api/v1/orders/:id/cancel` | `store:manage` | Owner, Admin only | Cancel eligible order & release reservations |

When cancelling a `paid` or `partially_refunded` order, Arbah sets `refund_required = true` and leaves `payment_status` unchanged rather than falsely marking the order `refunded`.

---

## 7. Notifications Boundary

[events.go](../services/api/internal/modules/orders/events.go) defines an internal `EventPublisher` abstraction (`LoggingEventPublisher` / `NoopEventPublisher`) logging non-PII identifiers (`order_id`, `store_id`, `order_number`, status) so email/webhook workers can subscribe later without coupling external providers now.
