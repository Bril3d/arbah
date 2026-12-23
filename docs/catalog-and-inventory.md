# Multi-Tenant Product Catalog & Inventory

This document describes the schema, domain invariants, pricing rules, concurrency-safe inventory model, RBAC authorization, and public storefront API introduced in Milestone 8 (`feat/product-catalog-inventory`).

---

## 1. Data Model & Database Migrations

Schema changes are defined in [00007_create_catalog_and_inventory.sql](file:///d:/Dev/Arbah/services/api/migrations/00007_create_catalog_and_inventory.sql) and enforce `FORCE ROW LEVEL SECURITY` across all six catalog and inventory tables:

| Table | Purpose | Key Constraints & Indexes |
| --- | --- | --- |
| `public.categories` | Hierarchical store categories | Composite FK `(tenant_id, store_id)`, composite self-FK `(tenant_id, store_id, parent_id)` preventing cross-store parents, `CHECK (parent_id <> id)`, `UNIQUE (store_id, slug)` |
| `public.products` | Store-scoped `simple` and `variable` products | `UNIQUE (store_id, slug)`, partial unique `products_store_sku_unique` on `(store_id, lower(sku))`, `CHECK` separating simple pricing/SKU from variable products, `status IN ('draft','active','archived')` |
| `public.product_categories` | Product-to-category links | Composite FKs to both `products` and `categories` requiring matching `(tenant_id, store_id)` |
| `public.product_variants` | Option combinations for `variable` products | `UNIQUE (product_id, option_signature)`, `UNIQUE (store_id, lower(sku))`, `NUMERIC(12,2)` price & compare-at constraints, `status IN ('active','archived')` |
| `public.inventory_items` | Stock tracking per simple product or variant | `available_quantity` PostgreSQL `GENERATED ALWAYS AS (stock_quantity - reserved_quantity) STORED`, partial unique indexes per simple product / variant, non-negative bounds check unless `allow_negative = TRUE` |
| `public.inventory_movements` | Immutable stock adjustment audit ledger | Runtime role `arbah_app` holds `SELECT, INSERT` **only** (no `UPDATE` or `DELETE` grants/policies), records `delta`, `quantity_before`, `quantity_after`, `reason`, `performed_by` |

### Simple vs. Variable Products

- **`simple` product:** Requires top-level `sku` and `price`, initializes a single `inventory_items` row (`variant_id IS NULL`), and rejects any `/variants` operations (`409 Conflict`).
- **`variable` product:** Rejects top-level `sku`, `price`, and `compare_at_price`; all SKUs, prices, weights, and `inventory_items` (`variant_id IS NOT NULL`) live on `product_variants`. `product_type` cannot be altered after creation.
- **Variant option uniqueness:** Option maps (e.g. `{"Size": "M", "Color": "Black"}`) are normalized case-insensitively and sorted into a canonical `option_signature` stored alongside the JSONB `options` object so reordered or re-cased duplicates are rejected atomically (`409 Conflict`).
- **Store-wide SKU uniqueness:** Checked across both `products` and `product_variants` under a store row lock (`FOR UPDATE`) and backed by case-insensitive unique indexes `(store_id, lower(sku))`. Same SKUs are permitted in different stores or tenants.

---

## 2. Category Hierarchy & Cycle Prevention

- `categories` supports arbitrary parent/child nesting within a single store via composite FK `(tenant_id, store_id, parent_id) -> categories(tenant_id, store_id, id)`.
- Direct self-references are blocked by `CHECK (parent_id IS NULL OR parent_id <> id)`.
- Indirect cycles (`A -> B -> A` or deeper) are blocked on `PATCH /api/v1/categories/:id` by locking the store row and running a `WITH RECURSIVE` ancestor walk before applying any `parent_id` update.
- `DELETE /api/v1/categories/:id` safely marks `is_active = FALSE` instead of breaking historical references.

---

## 3. Inventory Behavior & Concurrency

- `inventory_items` separates `stock_quantity`, `reserved_quantity` (for future checkout reservation milestones), and `available_quantity` (`stock_quantity - reserved_quantity`).
- Each item tracks `track_inventory` (`true` by default) and `allow_negative` (`false` by default).
- `POST /api/v1/products/:id/inventory/adjustments`:
  1. Verifies product type (`variant_id` forbidden for `simple`, required for `variable`).
  2. Locks the exact `inventory_items` row with `SELECT ... FOR UPDATE OF ii` inside `WithTenantTx`.
  3. Rejects negative resulting `stock_quantity` or `stock_quantity < reserved_quantity` (`409 Conflict`) unless `allow_negative = TRUE`.
  4. Updates `stock_quantity` and appends an immutable row to `inventory_movements` recording `performed_by = principal.UserID`.
- Because `arbah_app` only receives `SELECT` and `INSERT` privileges on `inventory_movements`, runtime queries cannot modify or delete historical inventory movements.

---

## 4. Pricing Rules

- Database columns use exact `NUMERIC(12, 2)` paired with `currency_code CHAR(3)` inherited server-side from `stores.currency_code` (clients cannot override currency per product/variant).
- Go validation (`ParseDecimalPrice` / `ValidateCompareAtPrice`) parses decimal strings into integer minor units without floating-point arithmetic, enforcing `price >= 0` and `compare_at_price >= price` (when set).
- API payloads serialize monetary values consistently as two-decimal strings (for example, `"19.99"`).
- Public variable product listings compute `min_price` and `max_price` strictly across `status = 'active'` variants (ignoring `archived` variants).

---

## 5. API Endpoints & Authorization

### Authenticated Management Endpoints

All authenticated catalog and inventory endpoints require a valid session cookie (`RequireAuth`), store authorization via `X-Store-ID` (`RequireStorePermission`), and `X-CSRF-Token` (`RequireValidCSRF`) on mutations:

| Endpoint | Method | Required Permission | Allowed Roles |
| --- | --- | --- | --- |
| `/api/v1/products`, `/api/v1/products/:id` | `GET` | `store:read` | `owner`, `admin`, `staff` |
| `/api/v1/products`, `/api/v1/products/:id` | `POST`, `PATCH`, `DELETE` | `store:manage` | `owner`, `admin` |
| `/api/v1/products/:id/variants`, `/variants/:variantID` | `GET` | `store:read` | `owner`, `admin`, `staff` |
| `/api/v1/products/:id/variants`, `/variants/:variantID` | `POST`, `PATCH`, `DELETE` | `store:manage` | `owner`, `admin` |
| `/api/v1/categories`, `/api/v1/categories/:id` | `GET` | `store:read` | `owner`, `admin`, `staff` |
| `/api/v1/categories`, `/api/v1/categories/:id` | `POST`, `PATCH`, `DELETE` | `store:manage` | `owner`, `admin` |
| `/api/v1/products/:id/inventory`, `/inventory/movements` | `GET` | `store:read` | `owner`, `admin`, `staff` |
| `/api/v1/products/:id/inventory` | `PATCH` | `store:manage` | `owner`, `admin` |
| `/api/v1/products/:id/inventory/adjustments` | `POST` | `store:operations` | `owner`, `admin`, `staff` |

`DELETE /api/v1/products/:id` and `DELETE /api/v1/products/:id/variants/:variantID` perform safe archival (`status = 'archived'`).

### Public Storefront Endpoints

Public endpoints resolve the target store strictly from the incoming `Host` / trusted `X-Forwarded-Host` using the verified-domain lookup (`stores.Service.ResolvePublicStore`) and execute inside `WithTenantTx`:

- `GET /api/v1/public/products` — supports `page`, `limit`, `q` (search), `category` (active slug), `sort` (`newest`, `name_asc`, `price_asc`, `price_desc`), `min_price`, `max_price`.
- `GET /api/v1/public/products/:slug` — active product detail with active categories, active variants, and stock availability.
- `GET /api/v1/public/categories` — active categories sorted by `sort_order ASC, name ASC`.
- `GET /api/v1/public/categories/:slug/products` — active products belonging to an active category.

Draft/archived products, inactive categories, archived variants, `tenant_id`, internal `stock_quantity`/`reserved_quantity`, `inventory_movements`, and `performed_by` user IDs are never exposed publicly.

---

## 6. Testing

Run unit tests (no database required) and PostgreSQL integration tests (against isolated `postgres-test` on port `5433` under restricted role `arbah_test_app`) from `services/api/`:

```powershell
# Apply pending migrations on test DB (if not auto-applied by test helper)
go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir migrations postgres $env:TEST_MIGRATION_DATABASE_URL up

# Unit tests, integration tests, vet, and build
go test -count=1 ./...
go test -tags=integration -count=1 ./...
go vet -tags=integration ./...
go build ./...
```
