# Multi-Tenant Discount & Promotion Engine

Arbah supports store-scoped discount codes (coupons) and automatic promotions integrated into cart calculation, checkout validation, atomic redemption tracking, and order cancellation.

## Discount Types

- `percentage`: Reduces eligible merchandise by a percentage (`> 0` and `<= 100`), optionally bounded by `max_discount_amount`.
- `fixed_amount`: Reduces eligible merchandise by a fixed store-currency amount (capped at the eligible subtotal so line amounts and totals never become negative).
- `free_shipping`: Zeroes shipping charges when combined with a resolved shipping method (`code` discount).

## Targeting, Eligibility & Constraints

Each `discounts` record supports:
- **Normalized Code**: Customer-facing coupon codes (`is_automatic = false`) are normalized uppercase (`3-40` `[A-Z0-9_-]`) and enforced unique per store.
- **Schedule Window**: Optional `starts_at` and `expires_at` (`TIMESTAMPTZ`, checked against UTC time).
- **Minimum Order**: Optional `min_order_amount` verified against merchandise subtotal.
- **Product/Category Targeting**: Optional `eligible_product_ids`, `eligible_category_ids`, and `excluded_product_ids` (all validated to belong to the same `(tenant_id, store_id)` via composite foreign keys and RLS).
- **Usage Limits**: Optional global `usage_limit` and per-customer `per_customer_limit` (matched by normalized customer email across `consumed` rows in `discount_redemptions`).

## Anti-Stacking Rules

- Non-stackable coupon codes (`stackable = false`) exclude automatic discounts.
- When multiple non-stackable automatic discounts qualify, only the single discount yielding the largest monetary reduction is applied.
- When `stackable = true`, compatible stackable automatic discounts (or a `free_shipping` coupon paired with eligible discounts) combine cleanly without ever driving totals below zero.

## Cart Preview vs. Order Redemption Consumption

1. **Cart Application (`POST /api/v1/public/cart/discounts`)**:
   - Validates code eligibility against live cart contents, calculates discount savings via the centralized pricing engine, and persists `carts.applied_discount_code`.
   - **Never increments `usage_count`** or writes to `discount_redemptions`.
   - If later cart edits cause a previously applied code to fail eligibility, cart retrieval returns `discount_feedback` instead of failing the cart view.
2. **Checkout Submission (`POST /api/v1/public/orders`)**:
   - Revalidates eligibility inside the checkout transaction while locking matching `discounts` rows **`SELECT ... FOR UPDATE`**.
   - Concurrent checkout attempts serialize at the locked discount row; once `usage_count` reaches `usage_limit` (guarded by both application lock checks and SQL `CHECK (usage_count <= usage_limit)`), excess concurrent orders are rejected with `409 discount_usage_exceeded`.
   - Writes immutable `discount_snapshot` on `orders` and `consumed` rows in `discount_redemptions`.
3. **Order Cancellation (`POST /api/v1/orders/:id/cancel`)**:
   - Transitions `consumed` redemption rows for the order to `released` (`released_at = NOW()`) and decrements `discounts.usage_count` inside the cancellation transaction so cancelled orders do not count as completed redemptions.

## API Endpoints

### Store Management (`store:read` / `store:manage`)
- `GET /api/v1/discounts`
- `POST /api/v1/discounts`
- `PATCH /api/v1/discounts/:id`
- `DELETE /api/v1/discounts/:id`

### Public Storefront Cart
- `POST /api/v1/public/cart/discounts`
- `DELETE /api/v1/public/cart/discounts`
