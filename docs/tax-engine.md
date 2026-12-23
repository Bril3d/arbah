# Multi-Tenant Tax Engine & Decimal Calculation Order

Arbah calculates all merchandise, discount, shipping, and tax amounts server-side using exact integer minor units (`int64` cents) and arbitrary-precision `math/big.Int` half-up rounding (`rateScale = 1,000,000`, supporting up to 4 fractional rate decimal places such as `8.8750%`). Zero floating-point arithmetic is used in pricing or PostgreSQL persistence.

> [!IMPORTANT]
> Arbah does not invent statutory tax rates or query external tax-determination providers. Store owners and merchant administrators are solely responsible for configuring legally compliant tax rules, rates, and inclusive/exclusive tax settings for every jurisdiction in which their storefronts sell.

## Tax Rule Model (`tax_rules`)

Each store configures tax rules scoped by:
- Destination: `country_code` (required 2-letter ISO), optional `region_code`, optional `postal_pattern` (exact, wildcard `prefix*`, or range).
- Applicability (`applies_to`):
  - `all`: store default rule for matching destination.
  - `categories`: applies when a line item's product belongs to `tax_rule_categories`.
  - `products`: applies when a line item's product is listed in `tax_rule_products`.
- `apply_to_shipping`: when `true`, applies the rule's rate to net post-discount shipping charges.

### Specificity Order
For each cart/order line item, matching enabled rules are ranked deterministically by specificity:
1. Target specificity (`products` > `categories` > `all`)
2. Geographic specificity (`postal_pattern` > `region_code` > country-only)
3. Configured `priority` descending, then `id` ascending.

## Calculation Pipeline Order

`pricing.Calculate` evaluates carts and orders through the identical 7-step deterministic sequence:

1. **Product Subtotal**: $\sum \text{unit\_price} \times \text{quantity}$ using authoritative live catalog/variant minor-unit prices.
2. **Merchandise Discounts**: Evaluates eligible coupon & automatic discounts against eligible/excluded lines, allocates discount across eligible lines proportionally with deterministic 1-cent reconciliation.
3. **Shipping Cost**: Resolves destination zone and calculates net shipping charge before shipping discounts.
4. **Shipping Discounts**: Applies `free_shipping` coupon discounts where eligible against shipping cost.
5. **Taxable Amount & Line Tax**: Computes per-line tax on `line_subtotal - line_discount_amount`, plus shipping tax when a matching rule sets `apply_to_shipping = true`.
6. **Tax Totals**: Aggregates `taxable_amount` and `tax_total` across lines and shipping into `AppliedTaxSnapshot` entries.
7. **Grand Total**:
   - **Tax-exclusive** (`tax_inclusive = false`): `GrandTotal = PostDiscountMerchandiseSubtotal + ShippingTotal + TaxTotal`.
   - **Tax-inclusive** (`tax_inclusive = true`): Tax is extracted from tax-inclusive gross line/shipping amounts without adding tax on top:
     `TaxAmount = round_half_up(GrossAmount * RatePPM / (1_000_000 + RatePPM))`, `TaxableAmount = GrossAmount - TaxAmount`, and `GrandTotal = PostDiscountMerchandiseSubtotal + ShippingTotal`.

### Rounding Rule
All multiplication/division tax and percentage calculations use `RoundHalfUpMulDiv` (ties $\ge 0.5$ round away from zero toward $+\infty$).

## Immutable Order Snapshots

At order submission (`POST /api/v1/public/orders`):
- `orders` stores `tax_inclusive`, `shipping_method_id`, `shipping_method_name`, `discount_snapshot`, `tax_snapshot`, `subtotal`, `discount_total`, `tax_total`, `shipping_total`, and `grand_total`.
- `order_items` stores per-line `discount_amount`, `tax_rate_percent`, and `tax_amount`.
- Editing or deleting tax rules, shipping rates, or discounts later never alters historical orders.

## API Endpoints

- `GET /api/v1/tax/settings` (`store:read`)
- `PATCH /api/v1/tax/settings` (`store:manage`)
- `GET /api/v1/tax/rules` (`store:read`)
- `POST /api/v1/tax/rules` (`store:manage`)
- `PATCH /api/v1/tax/rules/:id` (`store:manage`)
- `DELETE /api/v1/tax/rules/:id` (`store:manage`)
