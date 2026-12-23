-- +goose Up
-- +goose StatementBegin
CREATE TABLE public.media (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    object_key TEXT NOT NULL,
    original_filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    width INTEGER NULL,
    height INTEGER NULL,
    alt_text TEXT NOT NULL DEFAULT '',
    upload_status TEXT NOT NULL DEFAULT 'pending',
    expires_at TIMESTAMPTZ NOT NULL,
    created_by UUID NOT NULL REFERENCES public.users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT media_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT media_object_key_not_blank CHECK (char_length(btrim(object_key)) > 0),
    CONSTRAINT media_object_key_unique UNIQUE (object_key),
    CONSTRAINT media_store_object_key_unique UNIQUE (store_id, object_key),
    CONSTRAINT media_filename_not_blank CHECK (char_length(btrim(original_filename)) > 0),
    CONSTRAINT media_mime_type_valid CHECK (mime_type IN ('image/jpeg', 'image/png', 'image/webp', 'image/gif')),
    CONSTRAINT media_file_size_positive CHECK (file_size_bytes > 0),
    CONSTRAINT media_width_positive CHECK (width IS NULL OR width > 0),
    CONSTRAINT media_height_positive CHECK (height IS NULL OR height > 0),
    CONSTRAINT media_upload_status_valid CHECK (upload_status IN ('pending', 'ready', 'failed'))
);

CREATE INDEX media_store_status_created_idx
    ON public.media (store_id, upload_status, created_at DESC, id DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.media TO arbah_app;

ALTER TABLE public.media ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.media FORCE ROW LEVEL SECURITY;

CREATE POLICY media_tenant_isolation ON public.media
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
DROP POLICY IF EXISTS media_tenant_isolation ON public.media;
ALTER TABLE IF EXISTS public.media NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.media DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON public.media FROM arbah_app;
DROP TABLE IF EXISTS public.media;
-- +goose StatementEnd
