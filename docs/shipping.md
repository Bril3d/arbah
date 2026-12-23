# Multi-Tenant Shipping Configuration

Arbah provides store-scoped shipping zone resolution, shipping rate calculation, and configurable missing-weight policies enforced inside PostgreSQL transactions under Row-Level Security (`FORCE ROW LEVEL SECURITY`).

## Architecture & Security Boundary

- Every shipping zone, shipping method, and store pricing setting is scoped to `(tenant_id, store_id)`.
- Clients never supply authoritative shipping costs at checkout (`POST /api/v1/public/orders`) or cart estimation (`POST /api/v1/public/cart/shipping-estimate`).
- Public storefront requests (`GET /api/v1/public/shipping-methods`) resolve the store strictly from the verified `Host` / trusted proxy header.
- Stores with at least one enabled shipping zone reject checkout delivery destinations that do not match an active zone or selected zone method (`422 shipping_unavailable`).

## Shipping Zones

A `shipping_zones` record matches destinations by:
1. `countries` (required non-empty array of 2-letter ISO uppercase codes)
2. `regions` (optional region/state codes)
3. `postal_patterns` (optional exact codes, prefix wildcards like `100*`, or ranges like `10000-10099`)

### Specificity & Overlap Prevention
- Enabled zones within the same store are validated with `ZonesOverlap` on creation and update (`409 conflict`) to avoid ambiguous overlapping geographic coverage.
- Runtime zone resolution ranks matching enabled zones by specificity score (postal +1000, region +500, country +100), then descending `priority`, then deterministic `id` order.

## Shipping Methods

Each zone contains enabled `shipping_methods` evaluated against post-merchandise-discount subtotal and total cart weight:

| Method Type | Price & Condition Behavior |
|---|---|
| `flat_rate` | Charges fixed `price` when optional order/weight bounds (`min_order_amount`, `max_order_amount`, `min_weight_grams`, `max_weight_grams`) are met. |
| `free` | Charges `0.00` when optional order/weight bounds are met. |
| `weight_based` | Supports tiered brackets (`conditions.tiers` sorted by `max_weight_grams`) or `price + round_half_up((total_grams - base_weight_grams) * per_kg_price / 1000)`. |
| `min_order_free` | Charges `0.00` when post-discount merchandise subtotal `>= conditions.min_order_amount`; otherwise charges fallback `price` (or returns `ErrShippingUnavailable` if `conditions.require_minimum = true`). |

## Missing Product Weight Policies

Configured per store in `store_pricing_settings` (`PATCH /api/v1/shipping/settings`):

- `zero` (default): treats items with `weight_grams IS NULL` as `0g`.
- `default`: substitutes `default_weight_grams` for each missing-weight line unit when computing weight-based shipping.
- `reject`: fails weight-based or weight-bounded shipping calculations with `422 missing_product_weight`.

Variant `weight_grams` overrides simple/parent `products.weight_grams` when set.

## API Endpoints

### Store Management (`store:read` / `store:manage`)
- `GET /api/v1/shipping/settings`
- `PATCH /api/v1/shipping/settings`
- `GET /api/v1/shipping/zones`
- `POST /api/v1/shipping/zones`
- `PATCH /api/v1/shipping/zones/:id`
- `DELETE /api/v1/shipping/zones/:id`
- `GET /api/v1/shipping/methods`
- `POST /api/v1/shipping/methods`
- `PATCH /api/v1/shipping/methods/:id`
- `DELETE /api/v1/shipping/methods/:id`

### Public Storefront
- `GET /api/v1/public/shipping-methods?country_code=US&region_code=...&postal_code=...` (automatically uses live guest cart subtotal & weights when a valid cart cookie is present)
- `POST /api/v1/public/cart/shipping-estimate`
