-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.media
    ADD COLUMN IF NOT EXISTS staging_object_key TEXT NULL,
    ADD COLUMN IF NOT EXISTS verified_sha256 TEXT NULL,
    ADD CONSTRAINT media_staging_object_key_not_blank
        CHECK (staging_object_key IS NULL OR char_length(btrim(staging_object_key)) > 0),
    ADD CONSTRAINT media_staging_object_key_prefix
        CHECK (staging_object_key IS NULL OR staging_object_key LIKE 'staging/%'),
    ADD CONSTRAINT media_staging_object_key_unique
        UNIQUE (staging_object_key),
    ADD CONSTRAINT media_staging_distinct_from_final
        CHECK (staging_object_key IS NULL OR staging_object_key <> object_key),
    ADD CONSTRAINT media_verified_sha256_format
        CHECK (verified_sha256 IS NULL OR verified_sha256 ~ '^[0-9a-f]{64}$');

CREATE INDEX IF NOT EXISTS media_staging_cleanup_idx
    ON public.media (upload_status, expires_at, updated_at, id)
    WHERE staging_object_key IS NOT NULL;

-- Narrow, bounded abandoned-staging cleanup claimer returning only internal media ID and
-- staging_object_key (never final object_key, filenames, or store/user metadata).
-- Safe invariants:
--   * Expired pending rows are transitioned to 'failed' so they can never later become 'ready'.
--   * Ready rows are NEVER modified to failed; only leftover staging_object_key is returned
--     after grace period if post-promotion deletion previously crashed or failed transiently.
CREATE OR REPLACE FUNCTION public.claim_abandoned_media_staging(
    p_grace INTERVAL DEFAULT INTERVAL '5 minutes',
    p_batch_limit INTEGER DEFAULT 100
)
RETURNS TABLE (
    media_id UUID,
    staging_object_key TEXT
)
LANGUAGE SQL
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH candidates AS (
        SELECT m.id, m.upload_status
        FROM public.media m
        WHERE m.staging_object_key IS NOT NULL
          AND m.staging_object_key LIKE 'staging/%'
          AND (
              (m.upload_status = 'pending' AND m.expires_at <= pg_catalog.now() - GREATEST(COALESCE(p_grace, INTERVAL '0 seconds'), INTERVAL '0 seconds'))
              OR (m.upload_status = 'failed' AND m.updated_at <= pg_catalog.now() - GREATEST(COALESCE(p_grace, INTERVAL '0 seconds'), INTERVAL '0 seconds'))
              OR (m.upload_status = 'ready' AND m.updated_at <= pg_catalog.now() - GREATEST(COALESCE(p_grace, INTERVAL '0 seconds'), INTERVAL '0 seconds'))
          )
        ORDER BY m.expires_at ASC, m.id ASC
        LIMIT LEAST(GREATEST(COALESCE(p_batch_limit, 100), 1), 1000)
        FOR UPDATE SKIP LOCKED
    ),
    updated AS (
        UPDATE public.media m
        SET upload_status = CASE WHEN m.upload_status = 'pending' THEN 'failed' ELSE m.upload_status END,
            updated_at = pg_catalog.now()
        FROM candidates c
        WHERE m.id = c.id
        RETURNING m.id, m.staging_object_key
    )
    SELECT u.id, u.staging_object_key FROM updated u;
$$;

-- Clears staging_object_key only when it matches the exact key that was successfully removed
-- from object storage. Never alters upload_status or final object_key.
CREATE OR REPLACE FUNCTION public.clear_media_staging_key(
    p_media_id UUID,
    p_staging_object_key TEXT
)
RETURNS BOOLEAN
LANGUAGE SQL
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH cleared AS (
        UPDATE public.media m
        SET staging_object_key = NULL,
            updated_at = pg_catalog.now()
        WHERE m.id = p_media_id
          AND m.staging_object_key = p_staging_object_key
        RETURNING 1
    )
    SELECT EXISTS (SELECT 1 FROM cleared);
$$;

REVOKE ALL ON FUNCTION public.claim_abandoned_media_staging(INTERVAL, INTEGER) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.claim_abandoned_media_staging(INTERVAL, INTEGER) TO arbah_app;

REVOKE ALL ON FUNCTION public.clear_media_staging_key(UUID, TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.clear_media_staging_key(UUID, TEXT) TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE ALL ON FUNCTION public.clear_media_staging_key(UUID, TEXT) FROM arbah_app;
DROP FUNCTION IF EXISTS public.clear_media_staging_key(UUID, TEXT);

REVOKE ALL ON FUNCTION public.claim_abandoned_media_staging(INTERVAL, INTEGER) FROM arbah_app;
DROP FUNCTION IF EXISTS public.claim_abandoned_media_staging(INTERVAL, INTEGER);

DROP INDEX IF EXISTS public.media_staging_cleanup_idx;

ALTER TABLE public.media
    DROP CONSTRAINT IF EXISTS media_verified_sha256_format,
    DROP CONSTRAINT IF EXISTS media_staging_distinct_from_final,
    DROP CONSTRAINT IF EXISTS media_staging_object_key_unique,
    DROP CONSTRAINT IF EXISTS media_staging_object_key_prefix,
    DROP CONSTRAINT IF EXISTS media_staging_object_key_not_blank,
    DROP COLUMN IF EXISTS verified_sha256,
    DROP COLUMN IF EXISTS staging_object_key;
-- +goose StatementEnd
