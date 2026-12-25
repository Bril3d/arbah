# Vehicle Compatibility & Fitment Architecture Proposal (`VEHICLE_COMPATIBILITY.md`)

**Status:** Milestone 1 Architectural Proposal (Design Only — Not Implemented in M1)  
**Target Domain:** Motorcycles, Scooters, Powersports Spare Parts & Accessories (`moto` theme vertical)  
**Grounded In:**
- `services/api/migrations/00007_create_catalog_and_inventory.sql`
- `services/api/migrations/00012_create_shipping_tax_discounts.sql`
- `services/api/internal/modules/catalog/models.go`
- `services/api/internal/modules/catalog/repository.go`

> **Strict Integrity Statement:** Zero vehicle fitment or compatibility data is fabricated in Milestone 1. Until this proposal is implemented and populated with merchant-verified fitments, Arbah storefronts and PDPs never display guessed or hardcoded motorcycle compatibility claims.

---

## 1. Inspected Current Catalog Schema & Gaps

Inspection of `00007_create_catalog_and_inventory.sql`, `00012_create_shipping_tax_discounts.sql`, and `internal/modules/catalog/` establishes the exact baseline:

| Table / Struct | Existing Columns & Constraints | Current Relevance & Gap |
| --- | --- | --- |
| `public.categories` (`00007`) | `id`, `(tenant_id, store_id)`, `parent_id`, `name`, `slug`, `image_url`, `sort_order`, `is_active`; `UNIQUE (tenant_id, store_id, id)` | Supports flat or nested part categories (e.g., *Brake Pads*, *Drive Chains*, *Scooters*), but categories alone cannot express cross-model Year/Make/Model (YMM) fitment without exponential category explosion. |
| `public.products` (`00007` + `00012`) | `id`, `(tenant_id, store_id)`, `name`, `slug`, `description`, `short_description`, `status`, `product_type` (`simple` \| `variable`), `brand`, `sku`, `price`, `compare_at_price`, `currency_code`, `weight_grams` (added in `00012`), `seo_title`, `seo_description`; `UNIQUE (tenant_id, store_id, id)` | Stores core spare-part metadata and simple-product SKU. Note: `PublicProduct` (`models.go` lines 125–146) currently omits `WeightGrams` and `ListPublicProducts` (`repository.go` lines 939 & 963) omits `p.sku` and `product_variants.sku` from search—both targeted for M2 repair. No fitment or custom spec attributes exist yet. |
| `public.product_variants` (`00007`) | `id`, `(tenant_id, store_id, product_id)`, `sku`, `price`, `compare_at_price`, `weight_grams`, `status`, `options` (`JSONB`), `option_signature`; `UNIQUE (tenant_id, store_id, product_id, id)` | Variants can represent fitment-sensitive sizes (e.g., `Tooth Count: 42T` vs `45T`, `Bore: 52mm`), meaning fitment must support **both** product-level (`variant_id IS NULL`) and variant-level (`variant_id IS NOT NULL`) compatibility rows. |
| `public.inventory_items` (`00007`) | `stock_quantity`, `reserved_quantity`, `available_quantity` (generated), `track_inventory`, `allow_negative` | Ready to pair with fitment-filtered catalog results without schema changes. |

---

## 2. Proposed PostgreSQL Data Model

To support parts-only and hybrid dealers cleanly under Arbah's multi-tenant isolation model (`GEMINI.md` §4), vehicle taxonomy and fitment mappings should be **store-scoped** (allowing each merchant to curate only the makes/models they actually service and avoiding cross-tenant coupling), while keeping slugs/codes normalized for optional future global seed imports.

### 2.1 Proposed Tables (Future Migration `00016_create_vehicle_compatibility.sql`)

```sql
-- 1. Store-scoped Vehicle Makes (e.g., Honda, Yamaha, Vespa, Zero)
CREATE TABLE public.vehicle_makes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT vehicle_makes_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT vehicle_makes_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT vehicle_makes_name_not_blank CHECK (char_length(btrim(name)) > 0),
    CONSTRAINT vehicle_makes_slug_format CHECK (slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
    CONSTRAINT vehicle_makes_store_slug_unique UNIQUE (store_id, slug)
);

-- 2. Store-scoped Vehicle Models (Year / Model / Displacement / Chassis Code)
CREATE TABLE public.vehicle_models (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    make_id UUID NOT NULL,
    name TEXT NOT NULL,                  -- e.g., "MT-07", "Vespa GTS 300"
    slug TEXT NOT NULL,
    vehicle_type TEXT NOT NULL,          -- 'motorcycle' | 'scooter' | 'atv' | 'electric'
    year_from SMALLINT NOT NULL,
    year_to SMALLINT NOT NULL,
    displacement_cc INTEGER NULL,
    engine_or_chassis_code TEXT NULL,    -- e.g., "RM17", "ZAPM45"
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT vehicle_models_make_fk FOREIGN KEY (tenant_id, store_id, make_id)
        REFERENCES public.vehicle_makes (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT vehicle_models_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT vehicle_models_type_valid CHECK (vehicle_type IN ('motorcycle', 'scooter', 'atv', 'electric')),
    CONSTRAINT vehicle_models_years_valid CHECK (year_from >= 1950 AND year_to >= year_from AND year_to <= 2100),
    CONSTRAINT vehicle_models_cc_positive CHECK (displacement_cc IS NULL OR displacement_cc > 0),
    CONSTRAINT vehicle_models_store_slug_unique UNIQUE (store_id, slug)
);

CREATE INDEX vehicle_models_store_make_active_idx
    ON public.vehicle_models (store_id, make_id, is_active, year_from DESC);

-- 3. Product & Variant Fitments (Verified Compatibility Mapping)
CREATE TABLE public.product_fitments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    product_id UUID NOT NULL,
    variant_id UUID NULL,
    vehicle_model_id UUID NOT NULL,
    year_start SMALLINT NULL,            -- optional narrower sub-range within model
    year_end SMALLINT NULL,
    fitment_position TEXT NULL,          -- e.g., "Front", "Rear", "Left", "Engine"
    fitment_notes TEXT NOT NULL DEFAULT '',
    verification_status TEXT NOT NULL DEFAULT 'verified',
    verified_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT product_fitments_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT product_fitments_variant_fk FOREIGN KEY (tenant_id, store_id, product_id, variant_id)
        REFERENCES public.product_variants (tenant_id, store_id, product_id, id) ON DELETE CASCADE,
    CONSTRAINT product_fitments_vehicle_fk FOREIGN KEY (tenant_id, store_id, vehicle_model_id)
        REFERENCES public.vehicle_models (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT product_fitments_years_valid CHECK (
        (year_start IS NULL AND year_end IS NULL)
        OR (year_start IS NOT NULL AND year_end IS NOT NULL AND year_end >= year_start)
    ),
    CONSTRAINT product_fitments_status_valid CHECK (verification_status IN ('verified', 'unverified'))
);

CREATE UNIQUE INDEX product_fitments_simple_unique
    ON public.product_fitments (store_id, product_id, vehicle_model_id)
    WHERE variant_id IS NULL;

CREATE UNIQUE INDEX product_fitments_variant_unique
    ON public.product_fitments (store_id, variant_id, vehicle_model_id)
    WHERE variant_id IS NOT NULL;

CREATE INDEX product_fitments_lookup_idx
    ON public.product_fitments (store_id, vehicle_model_id, verification_status, product_id);
```

### 2.2 Multi-Tenancy & RLS Invariants
- All three tables carry `(tenant_id, store_id)` composite foreign keys matching `00007_create_catalog_and_inventory.sql` (`products_tenant_store_id_unique` and `product_variants_tenant_store_prod_id_unique`), making cross-tenant or cross-store product-to-vehicle linking structurally impossible at the PostgreSQL level.
- Every table must have `ENABLE ROW LEVEL SECURITY` and `FORCE ROW LEVEL SECURITY` with the exact `arbah_app` transaction-local `app.current_tenant_id` / `app.current_store_id` policy, plus minimal `SELECT, INSERT, UPDATE, DELETE` grants to `arbah_app`.
- **Optional Future Global Seed Dataset:** Rather than making `vehicle_models` globally shared with nullable `store_id` (which complicates RLS), platform onboarding can optionally offer an explicit "Import Starter Makes/Models" action that copies curated records into the store's own `vehicle_makes` / `vehicle_models` rows so each store owns and edits its catalog independently.

---

## 3. Proposed API Contracts (`/api/v1`)

### 3.1 Public Storefront Endpoints (Host-Resolved, Published/Verified Only)
- **`GET /api/v1/public/vehicles`**
  - Resolves `host` via `storesSvc.ResolvePublicStore(host)` (`WithTenantTx`).
  - Optional query filters: `?make_slug=`, `?vehicle_type=`, `?year=`.
  - Returns `{ makes: [...], models: [...] }` containing only `is_active = TRUE` models that have at least one active product fitment (avoiding empty dead-end filter selections).
- **`GET /api/v1/public/products?vehicle_model_id=<uuid>&vehicle_year=<int>`**
  - Extends existing `catalog.ProductFilter` in `repository.go`.
  - Filters active products via `EXISTS (SELECT 1 FROM public.product_fitments pf WHERE pf.product_id = p.id AND pf.vehicle_model_id = $N AND pf.verification_status = 'verified' AND ($M::smallint IS NULL OR (COALESCE(pf.year_start, vm.year_from) <= $M AND COALESCE(pf.year_end, vm.year_to) >= $M)))`.
  - Optional `?include_universal=true` toggle when a store flags universal consumables (only if backed by an explicit merchant boolean, never assumed implicitly).
- **PDP Response (`GET /api/v1/public/products/:slug`)**
  - Adds optional `fitments: PublicProductFitment[]` projecting **only** `verification_status = 'verified'` rows (`make_name`, `model_name`, `year_from`, `year_to`, `displacement_cc`, `fitment_position`, `fitment_notes`, `variant_id`).

### 3.2 Authenticated Admin Endpoints (`store:read` / `store:manage` + CSRF)
- `GET /api/v1/stores/:storeID/vehicles/makes`, `POST .../makes`, `DELETE .../makes/:makeID`
- `GET /api/v1/stores/:storeID/vehicles/models`, `POST .../models`, `PATCH .../models/:modelID`, `DELETE .../models/:modelID`
- `GET /api/v1/stores/:storeID/products/:productID/fitments`
- `PUT /api/v1/stores/:storeID/products/:productID/fitments` (transactional replacement or batch upsert with `variant_id` validation)

---

## 4. Storefront & Admin UX Design

### 4.1 Admin Fitment Authoring (`apps/admin`)
- **Vehicle Garage Manager (`/stores/$storeId/vehicles`):** Allows merchants (`store:manage`) to maintain store-specific Makes and Models (year range, displacement cc, chassis/engine code).
- **Product Editor Fitment Tab (`ProductDetailPage`):** Searchable multi-select attaching verified vehicle models (and optional specific `product_variants` + `fitment_position` / `fitment_notes`) to a product. Defaults new entries to `verified` only upon explicit merchant save; never auto-generates fitments from product titles.

### 4.2 Storefront YMM Filter & Verified-Only PDP Behavior (`apps/storefront` Moto Theme)
- **Catalog YMM Selector:** When `GET /api/v1/public/vehicles` returns non-empty models for the store, the Moto catalog filter bar exposes progressive Year -> Make -> Model dropdowns (SSR/progressive GET parameters `?vehicle_model_id=...&vehicle_year=...`) alongside existing search, category, price, and sort controls. When a store has 0 vehicle models (e.g., general riding apparel store or pre-migration), the YMM selector stays cleanly hidden.
- **PDP Verified-Only Fitment Table:**
  - **When `product.fitments` is present and non-empty:** Renders a compact, scannable *"Verified Vehicle Compatibility"* table (`Make`, `Model`, `Years`, `Position / Notes`, and applicable `Variant` SKU).
  - **Current M1–M3 Behavior (Before Backend Fitment Implementation):** Because `catalog` does not yet expose `fitments[]`, the Moto PDP **never** renders fabricated bike models or guessed compatibility claims. It renders verified technical specifications (`Brand`, `SKU`, `Product Type`, `Weight` from `weight_grams`, `Categories`, `Variant Options`), and—only if the merchant enables `pages.product.settings.show_compatibility_notice` in the Theme Editor—displays a neutral workshop notice: *"Contact store support with your VIN or model code to confirm fitment before ordering."*
