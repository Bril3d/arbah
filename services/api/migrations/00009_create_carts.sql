-- +goose Up
-- +goose StatementBegin
CREATE TABLE public.carts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    token_hash TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    currency_code CHAR(3) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT carts_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT carts_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT carts_token_hash_not_blank CHECK (char_length(btrim(token_hash)) > 0),
    CONSTRAINT carts_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT carts_status_valid CHECK (status IN ('active', 'expired', 'converted')),
    CONSTRAINT carts_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$')
);

CREATE INDEX carts_store_status_expires_idx
    ON public.carts (store_id, status, expires_at);
CREATE INDEX carts_expires_cleanup_idx
    ON public.carts (expires_at)
    WHERE status IN ('active', 'expired');

CREATE TABLE public.cart_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    cart_id UUID NOT NULL,
    product_id UUID NOT NULL,
    variant_id UUID NULL,
    quantity INTEGER NOT NULL,
    added_unit_price NUMERIC(12, 2) NOT NULL,
    added_currency_code CHAR(3) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT cart_items_cart_fk FOREIGN KEY (tenant_id, store_id, cart_id)
        REFERENCES public.carts (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT cart_items_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT cart_items_variant_fk FOREIGN KEY (tenant_id, store_id, product_id, variant_id)
        REFERENCES public.product_variants (tenant_id, store_id, product_id, id) ON DELETE CASCADE,
    CONSTRAINT cart_items_quantity_positive CHECK (quantity > 0),
    CONSTRAINT cart_items_added_unit_price_non_negative CHECK (added_unit_price >= 0),
    CONSTRAINT cart_items_added_currency_iso CHECK (added_currency_code ~ '^[A-Z]{3}$')
);

CREATE UNIQUE INDEX cart_items_simple_product_unique
    ON public.cart_items (cart_id, product_id)
    WHERE variant_id IS NULL;
CREATE UNIQUE INDEX cart_items_variant_unique
    ON public.cart_items (cart_id, product_id, variant_id)
    WHERE variant_id IS NOT NULL;
CREATE INDEX cart_items_cart_created_idx
    ON public.cart_items (cart_id, created_at ASC, id ASC);

GRANT SELECT, INSERT, UPDATE, DELETE ON
    public.carts,
    public.cart_items
TO arbah_app;

ALTER TABLE public.carts ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.carts FORCE ROW LEVEL SECURITY;
CREATE POLICY carts_tenant_isolation ON public.carts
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

ALTER TABLE public.cart_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.cart_items FORCE ROW LEVEL SECURITY;
CREATE POLICY cart_items_tenant_isolation ON public.cart_items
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

-- Narrow, bounded expired-cart cleanup function returning only the deleted row count.
-- Active unexpired carts (expires_at > now()) and converted carts are never deleted.
CREATE OR REPLACE FUNCTION public.cleanup_expired_carts(
    p_retention INTERVAL DEFAULT INTERVAL '0 seconds',
    p_batch_limit INTEGER DEFAULT 1000
)
RETURNS INTEGER
LANGUAGE SQL
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH doomed AS (
        SELECT c.id
        FROM public.carts c
        WHERE c.status IN ('active', 'expired')
          AND c.expires_at <= pg_catalog.now() - GREATEST(COALESCE(p_retention, INTERVAL '0 seconds'), INTERVAL '0 seconds')
        ORDER BY c.expires_at ASC
        LIMIT LEAST(GREATEST(COALESCE(p_batch_limit, 1000), 1), 10000)
    ),
    deleted AS (
        DELETE FROM public.carts c
        USING doomed d
        WHERE c.id = d.id
        RETURNING 1
    )
    SELECT COUNT(*)::INTEGER FROM deleted;
$$;

REVOKE ALL ON FUNCTION public.cleanup_expired_carts(INTERVAL, INTEGER) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.cleanup_expired_carts(INTERVAL, INTEGER) TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE ALL ON FUNCTION public.cleanup_expired_carts(INTERVAL, INTEGER) FROM arbah_app;
DROP FUNCTION IF EXISTS public.cleanup_expired_carts(INTERVAL, INTEGER);

DROP POLICY IF EXISTS cart_items_tenant_isolation ON public.cart_items;
ALTER TABLE IF EXISTS public.cart_items NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.cart_items DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS carts_tenant_isolation ON public.carts;
ALTER TABLE IF EXISTS public.carts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.carts DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON
    public.cart_items,
    public.carts
FROM arbah_app;

DROP TABLE IF EXISTS public.cart_items;
DROP TABLE IF EXISTS public.carts;
-- +goose StatementEnd
