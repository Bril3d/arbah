-- +goose Up
-- +goose StatementBegin
-- Links store-scoped products to verified store media assets.
-- Composite foreign keys prevent cross-store and cross-tenant references.
CREATE TABLE public.product_media (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    product_id UUID NOT NULL,
    media_id UUID NOT NULL,
    position INTEGER NOT NULL DEFAULT 0,
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT product_media_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT product_media_media_fk FOREIGN KEY (tenant_id, store_id, media_id)
        REFERENCES public.media (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT product_media_product_media_unique UNIQUE (product_id, media_id),
    CONSTRAINT product_media_position_non_negative CHECK (position >= 0)
);

CREATE UNIQUE INDEX product_media_one_primary_idx
    ON public.product_media (product_id)
    WHERE is_primary = TRUE;

CREATE INDEX product_media_store_product_pos_idx
    ON public.product_media (store_id, product_id, is_primary DESC, position ASC, created_at ASC);

CREATE INDEX product_media_store_media_idx
    ON public.product_media (store_id, media_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.product_media TO arbah_app;

ALTER TABLE public.product_media ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.product_media FORCE ROW LEVEL SECURITY;

CREATE POLICY product_media_tenant_isolation ON public.product_media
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

-- Narrowly scoped read-only lookup for public delivery of verified, immutable media assets
-- (and their generated WebP variants) from private S3/MinIO/R2 storage.
-- Strictly excludes pending/failed uploads, staging keys, and suspended stores/tenants.
-- Exposes only object_key, mime_type, verified_sha256, and file_size_bytes.
CREATE OR REPLACE FUNCTION public.resolve_ready_media(p_media_id UUID, p_variant_name TEXT DEFAULT NULL)
RETURNS TABLE (
    object_key TEXT,
    mime_type TEXT,
    verified_sha256 TEXT,
    file_size_bytes BIGINT
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT
        COALESCE(mv.object_key, m.object_key) AS object_key,
        COALESCE(mv.mime_type, m.mime_type) AS mime_type,
        COALESCE(mv.verified_sha256, m.verified_sha256) AS verified_sha256,
        COALESCE(mv.file_size_bytes, m.file_size_bytes) AS file_size_bytes
    FROM public.media m
    INNER JOIN public.stores s
        ON s.tenant_id = m.tenant_id AND s.id = m.store_id
    INNER JOIN public.tenants t
        ON t.id = m.tenant_id
    LEFT JOIN public.media_variants mv
        ON NULLIF(btrim(p_variant_name), '') IS NOT NULL
       AND mv.tenant_id = m.tenant_id
       AND mv.store_id = m.store_id
       AND mv.media_id = m.id
       AND mv.variant_name = lower(btrim(p_variant_name))
       AND mv.object_key NOT LIKE 'staging/%'
    WHERE p_media_id IS NOT NULL
      AND m.id = p_media_id
      AND m.upload_status = 'ready'
      AND m.object_key NOT LIKE 'staging/%'
      AND s.status = 'active'
      AND t.status = 'active'
      AND (NULLIF(btrim(p_variant_name), '') IS NULL OR mv.id IS NOT NULL)
    LIMIT 1;
$$;

REVOKE ALL ON FUNCTION public.resolve_ready_media(UUID, TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.resolve_ready_media(UUID, TEXT) TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE EXECUTE ON FUNCTION public.resolve_ready_media(UUID, TEXT) FROM arbah_app;
DROP FUNCTION IF EXISTS public.resolve_ready_media(UUID, TEXT);

DROP POLICY IF EXISTS product_media_tenant_isolation ON public.product_media;
ALTER TABLE IF EXISTS public.product_media NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.product_media DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON public.product_media FROM arbah_app;
DROP TABLE IF EXISTS public.product_media;
-- +goose StatementEnd
