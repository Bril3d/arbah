-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.media
    ADD CONSTRAINT media_tenant_store_id_unique UNIQUE (tenant_id, store_id, id);

CREATE TABLE public.media_variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    media_id UUID NOT NULL,
    variant_name TEXT NOT NULL,
    object_key TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    width INTEGER NOT NULL,
    height INTEGER NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    verified_sha256 TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT media_variants_media_fk FOREIGN KEY (tenant_id, store_id, media_id)
        REFERENCES public.media (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT media_variants_name_valid CHECK (variant_name IN ('thumbnail', 'small', 'medium', 'large', 'xlarge')),
    CONSTRAINT media_variants_media_name_unique UNIQUE (media_id, variant_name),
    CONSTRAINT media_variants_object_key_not_blank CHECK (char_length(btrim(object_key)) > 0),
    CONSTRAINT media_variants_object_key_not_staging CHECK (object_key NOT LIKE 'staging/%'),
    CONSTRAINT media_variants_object_key_unique UNIQUE (object_key),
    CONSTRAINT media_variants_mime_type_valid CHECK (mime_type IN ('image/webp')),
    CONSTRAINT media_variants_width_positive CHECK (width > 0),
    CONSTRAINT media_variants_height_positive CHECK (height > 0),
    CONSTRAINT media_variants_file_size_positive CHECK (file_size_bytes > 0),
    CONSTRAINT media_variants_sha256_format CHECK (verified_sha256 ~ '^[0-9a-f]{64}$')
);

CREATE INDEX media_variants_store_media_idx
    ON public.media_variants (store_id, media_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.media_variants TO arbah_app;

ALTER TABLE public.media_variants ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.media_variants FORCE ROW LEVEL SECURITY;

CREATE POLICY media_variants_tenant_isolation ON public.media_variants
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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP POLICY IF EXISTS media_variants_tenant_isolation ON public.media_variants;
ALTER TABLE IF EXISTS public.media_variants NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.media_variants DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON public.media_variants FROM arbah_app;
DROP TABLE IF EXISTS public.media_variants;

ALTER TABLE public.media
    DROP CONSTRAINT IF EXISTS media_tenant_store_id_unique;
-- +goose StatementEnd
