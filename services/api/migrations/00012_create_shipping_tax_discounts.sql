-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.products
    ADD COLUMN IF NOT EXISTS weight_grams INTEGER NULL,
    ADD CONSTRAINT products_weight_non_negative CHECK (weight_grams IS NULL OR weight_grams >= 0);

CREATE TABLE public.store_pricing_settings (
    store_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    tax_inclusive BOOLEAN NOT NULL DEFAULT FALSE,
    missing_weight_policy TEXT NOT NULL DEFAULT 'zero',
    default_weight_grams INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_pricing_settings_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_pricing_settings_weight_policy_valid CHECK (missing_weight_policy IN ('zero', 'default', 'reject')),
    CONSTRAINT store_pricing_settings_default_weight_non_negative CHECK (default_weight_grams >= 0)
);

CREATE TABLE public.shipping_zones (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    name TEXT NOT NULL,
    countries TEXT[] NOT NULL,
    regions TEXT[] NOT NULL DEFAULT '{}',
    postal_patterns TEXT[] NOT NULL DEFAULT '{}',
    priority INTEGER NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT shipping_zones_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT shipping_zones_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT shipping_zones_name_not_blank CHECK (char_length(btrim(name)) > 0),
    CONSTRAINT shipping_zones_countries_non_empty CHECK (cardinality(countries) >= 1)
);

CREATE INDEX shipping_zones_store_enabled_idx
    ON public.shipping_zones (store_id, enabled, priority DESC, id ASC);

CREATE TABLE public.shipping_methods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    zone_id UUID NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    method_type TEXT NOT NULL,
    price NUMERIC(12, 2) NOT NULL DEFAULT 0,
    currency_code CHAR(3) NOT NULL,
    conditions JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_order INTEGER NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT shipping_methods_zone_fk FOREIGN KEY (tenant_id, store_id, zone_id)
        REFERENCES public.shipping_zones (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT shipping_methods_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT shipping_methods_name_not_blank CHECK (char_length(btrim(name)) > 0),
    CONSTRAINT shipping_methods_type_valid CHECK (method_type IN ('flat_rate', 'free', 'weight_based', 'min_order_free')),
    CONSTRAINT shipping_methods_price_non_negative CHECK (price >= 0),
    CONSTRAINT shipping_methods_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT shipping_methods_conditions_object CHECK (jsonb_typeof(conditions) = 'object')
);

CREATE INDEX shipping_methods_zone_enabled_idx
    ON public.shipping_methods (zone_id, enabled, sort_order ASC, id ASC);

CREATE TABLE public.tax_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    name TEXT NOT NULL,
    rate_percent NUMERIC(7, 4) NOT NULL,
    country_code CHAR(2) NOT NULL,
    region_code TEXT NOT NULL DEFAULT '',
    postal_pattern TEXT NOT NULL DEFAULT '',
    applies_to TEXT NOT NULL DEFAULT 'all',
    apply_to_shipping BOOLEAN NOT NULL DEFAULT FALSE,
    priority INTEGER NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tax_rules_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT tax_rules_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT tax_rules_name_not_blank CHECK (char_length(btrim(name)) > 0),
    CONSTRAINT tax_rules_rate_bounds CHECK (rate_percent >= 0 AND rate_percent <= 100),
    CONSTRAINT tax_rules_country_iso CHECK (country_code ~ '^[A-Z]{2}$'),
    CONSTRAINT tax_rules_applies_to_valid CHECK (applies_to IN ('all', 'products', 'categories'))
);

CREATE INDEX tax_rules_store_country_idx
    ON public.tax_rules (store_id, enabled, country_code, priority DESC, id ASC);

CREATE TABLE public.tax_rule_products (
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    tax_rule_id UUID NOT NULL,
    product_id UUID NOT NULL,
    PRIMARY KEY (tax_rule_id, product_id),
    CONSTRAINT tax_rule_products_rule_fk FOREIGN KEY (tenant_id, store_id, tax_rule_id)
        REFERENCES public.tax_rules (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT tax_rule_products_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE
);

CREATE TABLE public.tax_rule_categories (
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    tax_rule_id UUID NOT NULL,
    category_id UUID NOT NULL,
    PRIMARY KEY (tax_rule_id, category_id),
    CONSTRAINT tax_rule_categories_rule_fk FOREIGN KEY (tenant_id, store_id, tax_rule_id)
        REFERENCES public.tax_rules (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT tax_rule_categories_cat_fk FOREIGN KEY (tenant_id, store_id, category_id)
        REFERENCES public.categories (tenant_id, store_id, id) ON DELETE CASCADE
);

CREATE TABLE public.discounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    code TEXT NULL,
    is_automatic BOOLEAN NOT NULL DEFAULT FALSE,
    description TEXT NOT NULL DEFAULT '',
    discount_type TEXT NOT NULL,
    value NUMERIC(12, 2) NOT NULL DEFAULT 0,
    currency_code CHAR(3) NULL,
    min_order_amount NUMERIC(12, 2) NULL,
    max_discount_amount NUMERIC(12, 2) NULL,
    usage_limit INTEGER NULL,
    per_customer_limit INTEGER NULL,
    usage_count INTEGER NOT NULL DEFAULT 0,
    stackable BOOLEAN NOT NULL DEFAULT FALSE,
    starts_at TIMESTAMPTZ NULL,
    expires_at TIMESTAMPTZ NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT discounts_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT discounts_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT discounts_code_or_auto_check CHECK (
        (is_automatic = TRUE AND code IS NULL)
        OR (is_automatic = FALSE AND code IS NOT NULL AND char_length(btrim(code)) >= 3)
    ),
    CONSTRAINT discounts_code_format CHECK (code IS NULL OR code ~ '^[A-Z0-9_-]{3,40}$'),
    CONSTRAINT discounts_type_valid CHECK (discount_type IN ('percentage', 'fixed_amount', 'free_shipping')),
    CONSTRAINT discounts_value_check CHECK (
        (discount_type = 'percentage' AND value > 0 AND value <= 100)
        OR (discount_type = 'fixed_amount' AND value > 0)
        OR (discount_type = 'free_shipping' AND value = 0)
    ),
    CONSTRAINT discounts_currency_iso CHECK (currency_code IS NULL OR currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT discounts_min_order_non_negative CHECK (min_order_amount IS NULL OR min_order_amount >= 0),
    CONSTRAINT discounts_max_discount_positive CHECK (max_discount_amount IS NULL OR max_discount_amount > 0),
    CONSTRAINT discounts_usage_limit_positive CHECK (usage_limit IS NULL OR usage_limit > 0),
    CONSTRAINT discounts_per_cust_limit_positive CHECK (per_customer_limit IS NULL OR per_customer_limit > 0),
    CONSTRAINT discounts_usage_count_bounds CHECK (usage_count >= 0 AND (usage_limit IS NULL OR usage_count <= usage_limit)),
    CONSTRAINT discounts_window_valid CHECK (expires_at IS NULL OR starts_at IS NULL OR expires_at > starts_at)
);

CREATE UNIQUE INDEX discounts_store_code_unique
    ON public.discounts (store_id, code)
    WHERE code IS NOT NULL;
CREATE INDEX discounts_store_active_idx
    ON public.discounts (store_id, is_active, is_automatic, id ASC);

CREATE TABLE public.discount_eligible_products (
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    discount_id UUID NOT NULL,
    product_id UUID NOT NULL,
    PRIMARY KEY (discount_id, product_id),
    CONSTRAINT discount_elig_products_disc_fk FOREIGN KEY (tenant_id, store_id, discount_id)
        REFERENCES public.discounts (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT discount_elig_products_prod_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE
);

CREATE TABLE public.discount_eligible_categories (
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    discount_id UUID NOT NULL,
    category_id UUID NOT NULL,
    PRIMARY KEY (discount_id, category_id),
    CONSTRAINT discount_elig_cats_disc_fk FOREIGN KEY (tenant_id, store_id, discount_id)
        REFERENCES public.discounts (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT discount_elig_cats_cat_fk FOREIGN KEY (tenant_id, store_id, category_id)
        REFERENCES public.categories (tenant_id, store_id, id) ON DELETE CASCADE
);

CREATE TABLE public.discount_excluded_products (
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    discount_id UUID NOT NULL,
    product_id UUID NOT NULL,
    PRIMARY KEY (discount_id, product_id),
    CONSTRAINT discount_excl_products_disc_fk FOREIGN KEY (tenant_id, store_id, discount_id)
        REFERENCES public.discounts (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT discount_excl_products_prod_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE
);

CREATE TABLE public.discount_redemptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    discount_id UUID NOT NULL,
    order_id UUID NOT NULL,
    customer_email TEXT NOT NULL,
    discount_amount NUMERIC(12, 2) NOT NULL,
    status TEXT NOT NULL DEFAULT 'consumed',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    released_at TIMESTAMPTZ NULL,
    CONSTRAINT discount_redemptions_disc_fk FOREIGN KEY (tenant_id, store_id, discount_id)
        REFERENCES public.discounts (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT discount_redemptions_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT discount_redemptions_discount_order_unique UNIQUE (discount_id, order_id),
    CONSTRAINT discount_redemptions_amount_non_negative CHECK (discount_amount >= 0),
    CONSTRAINT discount_redemptions_status_valid CHECK (status IN ('consumed', 'released'))
);

CREATE INDEX discount_redemptions_disc_email_idx
    ON public.discount_redemptions (discount_id, customer_email, status);

-- Cart discount & shipping estimate columns (never reserves discount usage).
ALTER TABLE public.carts
    ADD COLUMN IF NOT EXISTS applied_discount_code TEXT NULL,
    ADD COLUMN IF NOT EXISTS estimated_shipping_method_id UUID NULL,
    ADD COLUMN IF NOT EXISTS estimated_country_code CHAR(2) NULL,
    ADD COLUMN IF NOT EXISTS estimated_region_code TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS estimated_postal_code TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT carts_est_shipping_method_fk FOREIGN KEY (tenant_id, store_id, estimated_shipping_method_id)
        REFERENCES public.shipping_methods (tenant_id, store_id, id) ON DELETE SET NULL (estimated_shipping_method_id),
    ADD CONSTRAINT carts_est_country_iso CHECK (estimated_country_code IS NULL OR estimated_country_code ~ '^[A-Z]{2}$');

-- Order immutable pricing breakdown snapshots.
ALTER TABLE public.orders
    ADD COLUMN IF NOT EXISTS tax_inclusive BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS shipping_method_id UUID NULL,
    ADD COLUMN IF NOT EXISTS shipping_method_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discount_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS tax_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE public.order_items
    ADD COLUMN IF NOT EXISTS discount_amount NUMERIC(12, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tax_rate_percent NUMERIC(7, 4) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tax_amount NUMERIC(12, 2) NOT NULL DEFAULT 0;

GRANT SELECT, INSERT, UPDATE, DELETE ON
    public.store_pricing_settings,
    public.shipping_zones,
    public.shipping_methods,
    public.tax_rules,
    public.tax_rule_products,
    public.tax_rule_categories,
    public.discounts,
    public.discount_eligible_products,
    public.discount_eligible_categories,
    public.discount_excluded_products,
    public.discount_redemptions
TO arbah_app;

-- Enable & FORCE RLS on every new table using shared pattern.
DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'store_pricing_settings',
        'shipping_zones',
        'shipping_methods',
        'tax_rules',
        'tax_rule_products',
        'tax_rule_categories',
        'discounts',
        'discount_eligible_products',
        'discount_eligible_categories',
        'discount_excluded_products',
        'discount_redemptions'
    ]
    LOOP
        EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE public.%I FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format(
            'CREATE POLICY %I ON public.%I FOR ALL
             USING (
                 tenant_id = NULLIF(current_setting(''app.current_tenant_id'', true), '''')::uuid
                 AND (
                     NULLIF(current_setting(''app.current_store_id'', true), '''') IS NULL
                     OR store_id = NULLIF(current_setting(''app.current_store_id'', true), '''')::uuid
                 )
             )
             WITH CHECK (
                 tenant_id = NULLIF(current_setting(''app.current_tenant_id'', true), '''')::uuid
                 AND (
                     NULLIF(current_setting(''app.current_store_id'', true), '''') IS NULL
                     OR store_id = NULLIF(current_setting(''app.current_store_id'', true), '''')::uuid
                 )
             )',
            tbl || '_tenant_isolation',
            tbl
        );
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'discount_redemptions',
        'discount_excluded_products',
        'discount_eligible_categories',
        'discount_eligible_products',
        'discounts',
        'tax_rule_categories',
        'tax_rule_products',
        'tax_rules',
        'shipping_methods',
        'shipping_zones',
        'store_pricing_settings'
    ]
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON public.%I', tbl || '_tenant_isolation', tbl);
        EXECUTE format('ALTER TABLE IF EXISTS public.%I NO FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE IF EXISTS public.%I DISABLE ROW LEVEL SECURITY', tbl);
    END LOOP;
END $$;

ALTER TABLE public.order_items
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS tax_rate_percent,
    DROP COLUMN IF EXISTS discount_amount;

ALTER TABLE public.orders
    DROP COLUMN IF EXISTS tax_snapshot,
    DROP COLUMN IF EXISTS discount_snapshot,
    DROP COLUMN IF EXISTS shipping_method_name,
    DROP COLUMN IF EXISTS shipping_method_id,
    DROP COLUMN IF EXISTS tax_inclusive;

ALTER TABLE public.carts
    DROP CONSTRAINT IF EXISTS carts_est_country_iso,
    DROP CONSTRAINT IF EXISTS carts_est_shipping_method_fk,
    DROP COLUMN IF EXISTS estimated_postal_code,
    DROP COLUMN IF EXISTS estimated_region_code,
    DROP COLUMN IF EXISTS estimated_country_code,
    DROP COLUMN IF EXISTS estimated_shipping_method_id,
    DROP COLUMN IF EXISTS applied_discount_code;

REVOKE ALL PRIVILEGES ON
    public.discount_redemptions,
    public.discount_excluded_products,
    public.discount_eligible_categories,
    public.discount_eligible_products,
    public.discounts,
    public.tax_rule_categories,
    public.tax_rule_products,
    public.tax_rules,
    public.shipping_methods,
    public.shipping_zones,
    public.store_pricing_settings
FROM arbah_app;

DROP TABLE IF EXISTS public.discount_redemptions;
DROP TABLE IF EXISTS public.discount_excluded_products;
DROP TABLE IF EXISTS public.discount_eligible_categories;
DROP TABLE IF EXISTS public.discount_eligible_products;
DROP TABLE IF EXISTS public.discounts;
DROP TABLE IF EXISTS public.tax_rule_categories;
DROP TABLE IF EXISTS public.tax_rule_products;
DROP TABLE IF EXISTS public.tax_rules;
DROP TABLE IF EXISTS public.shipping_methods;
DROP TABLE IF EXISTS public.shipping_zones;
DROP TABLE IF EXISTS public.store_pricing_settings;

ALTER TABLE public.products
    DROP CONSTRAINT IF EXISTS products_weight_non_negative,
    DROP COLUMN IF EXISTS weight_grams;
-- +goose StatementEnd
