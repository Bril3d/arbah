# Multi-Tenant Guest Shopping Cart System

Arbah implements a store-scoped, guest-first shopping cart system backed by PostgreSQL 18 (`public.carts` and `public.cart_items`), transaction-local Row-Level Security (`FORCE ROW LEVEL SECURITY`), server-side numeric pricing recalculation, and non-reserving inventory checks.

---

## 1. Cart Architecture

Every cart is bound to a single tenant (`tenant_id`) and store (`store_id`) resolved server-side from the incoming `Host` / trusted `X-Forwarded-Host` header via `public.resolve_verified_store_by_domain`.

```text
Browser / Storefront Visitor
  │  Host: shop.example.com
  │  Cookie: arbah_cart=<opaque 256-bit token>
  ▼
Cart Handler (/api/v1/public/cart*)
  │  1. Extract & normalize Host
  │  2. Resolve verified active store + tenant (public.resolve_verified_store_by_domain)
  │  3. Validate & SHA-256 hash cookie token (never trust client cart/store/tenant/price)
  ▼
Cart Service + PostgresRepository
  │  4. Open WithTenantTx (app.current_tenant_id + app.current_store_id)
  │  5. Lock cart row FOR UPDATE & verify not expired
  │  6. Validate active product/variant & inventory_items availability (read-only)
  │  7. Recompute unit_price, price_changed, line_subtotal, cart subtotal in minor units
  ▼
PostgreSQL 18 (arbah_app runtime role + FORCE RLS)
```

---

## 2. Database Schema & Constraints (`00009_create_carts.sql`)

### `public.carts`

- `id`: server-generated UUID primary key.
- `tenant_id`, `store_id`: composite foreign key to `public.stores (tenant_id, id) ON DELETE CASCADE`.
- `token_hash`: unique SHA-256 hex digest of the guest cookie token (plaintext tokens are never stored).
- `status`: `active`, `expired`, or `converted` (reserved for future checkout integration).
- `currency_code`: 3-letter ISO currency code (`^[A-Z]{3}$`).
- `created_at`, `updated_at`, `expires_at`: UTC `TIMESTAMPTZ`.

### `public.cart_items`

- `id`: server-generated UUID primary key.
- `tenant_id`, `store_id`, `cart_id`: composite foreign key to `public.carts (tenant_id, store_id, id) ON DELETE CASCADE`.
- `product_id`: composite foreign key to `public.products (tenant_id, store_id, id) ON DELETE CASCADE`.
- `variant_id`: nullable UUID with composite foreign key to `public.product_variants (tenant_id, store_id, product_id, id) ON DELETE CASCADE`.
- `quantity`: `INTEGER CHECK (quantity > 0)` (bounded up to `1000` per line in application logic).
- `added_unit_price`, `added_currency_code`: authoritative `NUMERIC(12, 2)` unit price and currency recorded when the item was first added to detect subsequent price changes.
- Partial unique indexes preventing duplicates:
  - `cart_items_simple_product_unique (cart_id, product_id) WHERE variant_id IS NULL`
  - `cart_items_variant_unique (cart_id, product_id, variant_id) WHERE variant_id IS NOT NULL`

---

## 3. Guest Cart Identification & Cookie Security

- **Opaque random tokens:** 32 bytes (`crypto/rand`) encoded as unpadded `base64url` (43 chars).
- **Hashed storage:** Only the SHA-256 hex digest is stored in `carts.token_hash`. Malformed or non-matching cookie tokens are rejected cleanly (`401 invalid_cart_token`) and the invalid cookie is cleared.
- **No token leakage:** Raw cart tokens never appear in API JSON responses, structured logs, or database columns; tokens are never stored in `localStorage`.
- **Cookie attributes:**
  - `Name`: configurable via `CART_COOKIE_NAME` (default `arbah_cart`).
  - `HttpOnly: true`
  - `SameSite: Lax`
  - `Secure`: `true` in `production`/`staging` (configurable via `CART_COOKIE_SECURE` in development/test).
  - `Path: /`
- **Token rotation:**
  - Clearing a cart (`DELETE /api/v1/public/cart`) deletes all lines and rotates `token_hash` in PostgreSQL, invalidating the prior cookie immediately.
  - Reading an idle cart whose age meets or exceeds `TokenRotateAfter` (`CART_TTL / 2`) transparently rotates `token_hash` and reissues the cookie.
  - Rapid concurrent mutations do not rotate the token mid-flight, preventing false invalidation races across parallel browser requests.

---

## 4. Public API Endpoints

All routes live under `/api/v1/public/cart`, return `Cache-Control: no-store` and `Vary: Host, X-Forwarded-Host, Cookie`, and resolve store/tenant context exclusively from the verified domain.

| Method | Path | Behavior |
| --- | --- | --- |
| `GET` | `/api/v1/public/cart` | Loads existing guest cart (recalculating live prices) or auto-creates a new active cart when no cookie is sent. |
| `POST` | `/api/v1/public/cart/items` | Auto-creates a cart if needed, validates active product/variant and stock, adds or increments quantity, returns updated cart. |
| `PATCH` | `/api/v1/public/cart/items/:id` | Replaces quantity (`1..1000`) on an item in the caller's cart after active and stock validation. |
| `DELETE` | `/api/v1/public/cart/items/:id` | Removes a line item owned by the caller's cart and recalculates totals. |
| `DELETE` | `/api/v1/public/cart` | Empties all items from the cart and rotates the guest cart token. |

Strict JSON decoding (`DisallowUnknownFields`) rejects client-supplied fields such as `price`, `tenant_id`, or `store_id` with `400 invalid_json`.

---

## 5. Server-Side Pricing & Price Change Detection

- Clients cannot submit unit prices or totals.
- Every `GET`, `POST`, and `PATCH` recalculates prices from live `public.products` / `public.product_variants` `NUMERIC(12, 2)` columns inside `WithTenantTx`.
- Exact arithmetic runs in integer minor units (`int64` cents) with overflow guards; floating-point arithmetic is never used.
- Each `CartItem` returns:
  - `name`, `product_slug`, `sku`
  - `image_url` (`null` until catalog product-to-media linking is added)
  - `variant_id`, `variant_options`
  - `unit_price`, `added_unit_price`, `price_changed` (`true` when current authoritative price or currency differs from `added_unit_price` / `added_currency_code`)
  - `quantity`, `line_subtotal`, `currency_code`
  - `available`, `unavailable_reason`, `in_stock`, `available_quantity` (when inventory tracking is enabled)

---

## 6. Inventory Validation Without Reservation

- When `inventory_items.track_inventory = true`, `POST /items` (using `existingQty + requestedQty`) and `PATCH /items/:id` enforce `quantity <= available_quantity`, returning `409 insufficient_stock` if exceeded.
- Adding or updating cart items **never decrements `stock_quantity` and never increments `reserved_quantity`**.
- Concurrent requests to the same cart acquire `SELECT ... FOR UPDATE` on the parent `carts` row, serializing quantity merges and stock checks so parallel requests cannot create duplicate lines or lost updates.
- When a merchant updates stock or archives a product/variant after it is already in a cart, `GET /api/v1/public/cart` flags the affected line with `available: false` and `unavailable_reason` (`product_unavailable`, `variant_unavailable`, or `insufficient_stock`). Checkout will revalidate stock and acquire reservations inside a future order transaction.

---

## 7. Expiration & Cleanup

- Expiration period is configured via `CART_TTL` (default `168h` / 7 days). Each active cart mutation refreshes `expires_at = now + CART_TTL`.
- Expired carts (`status = 'expired'` or `expires_at <= now`) cannot be viewed or modified (`410 cart_expired`), and the server clears the expired cookie (`Max-Age=-1`) so subsequent requests cleanly start a new active cart.
- Expired carts are removed safely and idempotently without touching active unexpired or converted carts via:
  - Store-scoped cleanup (`CleanupExpiredCartsForStore` inside `WithTenantTx`), or
  - Global bounded cleanup function `public.cleanup_expired_carts(p_retention, p_batch_limit)` (`SECURITY DEFINER`, `SET search_path = pg_catalog, pg_temp`, owned by migration owner, `EXECUTE` granted only to `arbah_app`, returning only the integer deleted count).
- Operators can run cleanup as a one-shot CLI job without background goroutines or extra infrastructure:
  ```powershell
  docker compose exec api /usr/local/bin/api -cleanup-carts -cleanup-batch 1000
  ```

---

## 8. Security & Tenant Isolation

- Both `public.carts` and `public.cart_items` enforce `ENABLE ROW LEVEL SECURITY` and `FORCE ROW LEVEL SECURITY` scoped to `app.current_tenant_id` and `app.current_store_id`.
- Unscoped `arbah_app` queries without transaction-local context return zero rows.
- Composite foreign keys physically block associating products or variants from another store/tenant or mismatched product with a cart.
- Public cart payloads omit `tenant_id` and internal tokens/hashes, and rejected domain hosts return a generic `404` / `400` without tenant enumeration.
