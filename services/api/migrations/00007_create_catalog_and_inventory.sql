-- +goose Up
-- +goose StatementBegin
CREATE TABLE public.categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    parent_id UUID NULL,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    image_url TEXT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT categories_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT categories_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT categories_parent_fk FOREIGN KEY (tenant_id, store_id, parent_id)
        REFERENCES public.categories (tenant_id, store_id, id) ON DELETE RESTRICT,
    CONSTRAINT categories_no_self_parent CHECK (parent_id IS NULL OR parent_id <> id),
    CONSTRAINT categories_name_not_blank CHECK (char_length(btrim(name)) > 0),
    CONSTRAINT categories_slug_format CHECK (slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
    CONSTRAINT categories_store_slug_unique UNIQUE (store_id, slug)
);

CREATE INDEX categories_store_active_sort_idx
    ON public.categories (store_id, is_active, sort_order, name);
CREATE INDEX categories_store_parent_idx
    ON public.categories (store_id, parent_id);

CREATE TABLE public.products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    short_description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'draft',
    product_type TEXT NOT NULL,
    brand TEXT NULL,
    sku TEXT NULL,
    price NUMERIC(12, 2) NULL,
    compare_at_price NUMERIC(12, 2) NULL,
    currency_code CHAR(3) NOT NULL,
    seo_title TEXT NOT NULL DEFAULT '',
    seo_description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT products_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT products_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT products_name_not_blank CHECK (char_length(btrim(name)) > 0),
    CONSTRAINT products_slug_format CHECK (slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
    CONSTRAINT products_store_slug_unique UNIQUE (store_id, slug),
    CONSTRAINT products_status_valid CHECK (status IN ('draft', 'active', 'archived')),
    CONSTRAINT products_type_valid CHECK (product_type IN ('simple', 'variable')),
    CONSTRAINT products_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT products_type_fields_check CHECK (
        (product_type = 'simple' AND price IS NOT NULL AND sku IS NOT NULL AND char_length(btrim(sku)) > 0)
        OR (product_type = 'variable' AND price IS NULL AND compare_at_price IS NULL AND sku IS NULL)
    ),
    CONSTRAINT products_price_non_negative CHECK (price IS NULL OR price >= 0),
    CONSTRAINT products_compare_at_price_valid CHECK (
        compare_at_price IS NULL OR (price IS NOT NULL AND compare_at_price >= price)
    )
);

CREATE UNIQUE INDEX products_store_sku_unique
    ON public.products (store_id, lower(sku))
    WHERE sku IS NOT NULL;
CREATE INDEX products_store_status_created_idx
    ON public.products (store_id, status, created_at DESC, id DESC);
CREATE INDEX products_store_active_price_idx
    ON public.products (store_id, price)
    WHERE status = 'active';

CREATE TABLE public.product_categories (
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    product_id UUID NOT NULL,
    category_id UUID NOT NULL,
    PRIMARY KEY (product_id, category_id),
    CONSTRAINT product_categories_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT product_categories_category_fk FOREIGN KEY (tenant_id, store_id, category_id)
        REFERENCES public.categories (tenant_id, store_id, id) ON DELETE CASCADE
);

CREATE INDEX product_categories_store_category_idx
    ON public.product_categories (store_id, category_id, product_id);

CREATE TABLE public.product_variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    product_id UUID NOT NULL,
    sku TEXT NOT NULL,
    price NUMERIC(12, 2) NOT NULL,
    compare_at_price NUMERIC(12, 2) NULL,
    currency_code CHAR(3) NOT NULL,
    weight_grams INTEGER NULL,
    status TEXT NOT NULL DEFAULT 'active',
    options JSONB NOT NULL,
    option_signature TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT product_variants_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT product_variants_tenant_store_prod_id_unique UNIQUE (tenant_id, store_id, product_id, id),
    CONSTRAINT product_variants_sku_not_blank CHECK (char_length(btrim(sku)) > 0),
    CONSTRAINT product_variants_price_non_negative CHECK (price >= 0),
    CONSTRAINT product_variants_compare_at_price_valid CHECK (compare_at_price IS NULL OR compare_at_price >= price),
    CONSTRAINT product_variants_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT product_variants_weight_non_negative CHECK (weight_grams IS NULL OR weight_grams >= 0),
    CONSTRAINT product_variants_status_valid CHECK (status IN ('active', 'archived')),
    CONSTRAINT product_variants_options_object CHECK (jsonb_typeof(options) = 'object' AND options <> '{}'::jsonb),
    CONSTRAINT product_variants_option_sig_not_blank CHECK (char_length(btrim(option_signature)) > 0),
    CONSTRAINT product_variants_product_option_unique UNIQUE (product_id, option_signature)
);

CREATE UNIQUE INDEX product_variants_store_sku_unique
    ON public.product_variants (store_id, lower(sku));
CREATE INDEX product_variants_store_product_status_idx
    ON public.product_variants (store_id, product_id, status);

CREATE TABLE public.inventory_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    product_id UUID NOT NULL,
    variant_id UUID NULL,
    stock_quantity INTEGER NOT NULL DEFAULT 0,
    reserved_quantity INTEGER NOT NULL DEFAULT 0,
    available_quantity INTEGER GENERATED ALWAYS AS (stock_quantity - reserved_quantity) STORED,
    track_inventory BOOLEAN NOT NULL DEFAULT TRUE,
    allow_negative BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT inventory_items_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT inventory_items_variant_fk FOREIGN KEY (tenant_id, store_id, product_id, variant_id)
        REFERENCES public.product_variants (tenant_id, store_id, product_id, id) ON DELETE CASCADE,
    CONSTRAINT inventory_items_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT inventory_items_reserved_non_negative CHECK (reserved_quantity >= 0),
    CONSTRAINT inventory_items_stock_bounds CHECK (
        allow_negative OR (stock_quantity >= 0 AND stock_quantity >= reserved_quantity)
    )
);

CREATE UNIQUE INDEX inventory_items_simple_product_unique
    ON public.inventory_items (product_id)
    WHERE variant_id IS NULL;
CREATE UNIQUE INDEX inventory_items_variant_unique
    ON public.inventory_items (variant_id)
    WHERE variant_id IS NOT NULL;
CREATE INDEX inventory_items_store_product_idx
    ON public.inventory_items (store_id, product_id);

CREATE TABLE public.inventory_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    inventory_item_id UUID NOT NULL,
    product_id UUID NOT NULL,
    variant_id UUID NULL,
    delta INTEGER NOT NULL,
    quantity_before INTEGER NOT NULL,
    quantity_after INTEGER NOT NULL,
    reason TEXT NOT NULL,
    performed_by UUID NOT NULL REFERENCES public.users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT inventory_movements_item_fk FOREIGN KEY (tenant_id, store_id, inventory_item_id)
        REFERENCES public.inventory_items (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT inventory_movements_delta_nonzero CHECK (delta <> 0),
    CONSTRAINT inventory_movements_reason_not_blank CHECK (char_length(btrim(reason)) > 0)
);

CREATE INDEX inventory_movements_store_product_created_idx
    ON public.inventory_movements (store_id, product_id, created_at DESC, id DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON
    public.categories,
    public.products,
    public.product_categories,
    public.product_variants,
    public.inventory_items
TO arbah_app;

-- Inventory movement log is strictly append-only for the runtime role.
GRANT SELECT, INSERT ON public.inventory_movements TO arbah_app;

ALTER TABLE public.categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.categories FORCE ROW LEVEL SECURITY;
CREATE POLICY categories_tenant_isolation ON public.categories
    FOR ALL
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    );

ALTER TABLE public.products ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.products FORCE ROW LEVEL SECURITY;
CREATE POLICY products_tenant_isolation ON public.products
    FOR ALL
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    );

ALTER TABLE public.product_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.product_categories FORCE ROW LEVEL SECURITY;
CREATE POLICY product_categories_tenant_isolation ON public.product_categories
    FOR ALL
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    );

ALTER TABLE public.product_variants ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.product_variants FORCE ROW LEVEL SECURITY;
CREATE POLICY product_variants_tenant_isolation ON public.product_variants
    FOR ALL
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    );

ALTER TABLE public.inventory_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.inventory_items FORCE ROW LEVEL SECURITY;
CREATE POLICY inventory_items_tenant_isolation ON public.inventory_items
    FOR ALL
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    );

ALTER TABLE public.inventory_movements ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.inventory_movements FORCE ROW LEVEL SECURITY;
CREATE POLICY inventory_movements_tenant_select ON public.inventory_movements
    FOR SELECT
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    );
CREATE POLICY inventory_movements_tenant_insert ON public.inventory_movements
    FOR INSERT
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
        AND (
            NULLIF(current_setting('app.current_store_id', true), '') IS NULL
            OR store_id = NULLIF(current_setting('app.current_store_id', true), '')::uuid
        )
    );
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP POLICY IF EXISTS inventory_movements_tenant_insert ON public.inventory_movements;
DROP POLICY IF EXISTS inventory_movements_tenant_select ON public.inventory_movements;
ALTER TABLE IF EXISTS public.inventory_movements NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.inventory_movements DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS inventory_items_tenant_isolation ON public.inventory_items;
ALTER TABLE IF EXISTS public.inventory_items NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.inventory_items DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS product_variants_tenant_isolation ON public.product_variants;
ALTER TABLE IF EXISTS public.product_variants NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.product_variants DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS product_categories_tenant_isolation ON public.product_categories;
ALTER TABLE IF EXISTS public.product_categories NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.product_categories DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS products_tenant_isolation ON public.products;
ALTER TABLE IF EXISTS public.products NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.products DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS categories_tenant_isolation ON public.categories;
ALTER TABLE IF EXISTS public.categories NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.categories DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON
    public.inventory_movements,
    public.inventory_items,
    public.product_variants,
    public.product_categories,
    public.products,
    public.categories
FROM arbah_app;

DROP TABLE IF EXISTS public.inventory_movements;
DROP TABLE IF EXISTS public.inventory_items;
DROP TABLE IF EXISTS public.product_variants;
DROP TABLE IF EXISTS public.product_categories;
DROP TABLE IF EXISTS public.products;
DROP TABLE IF EXISTS public.categories;
-- +goose StatementEnd
