-- +goose Up
-- +goose StatementBegin
-- Durable PostgreSQL-backed background job queue with FORCE ROW LEVEL SECURITY.
-- Cross-tenant claiming/recovery/completion executes strictly through narrow
-- SECURITY DEFINER functions; actual job payloads execute inside WithTenantTx
-- using the claimed job's (tenant_id, store_id).
CREATE TABLE public.background_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    job_type TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending',
    priority INTEGER NOT NULL DEFAULT 0,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 5,
    run_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_until TIMESTAMPTZ NULL,
    worker_id TEXT NULL,
    last_error TEXT NULL,
    idempotency_key TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ NULL,
    completed_at TIMESTAMPTZ NULL,
    CONSTRAINT background_jobs_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT background_jobs_type_valid CHECK (char_length(btrim(job_type)) > 0 AND char_length(job_type) <= 100),
    CONSTRAINT background_jobs_payload_object CHECK (jsonb_typeof(payload) = 'object' AND pg_column_size(payload) <= 65536),
    CONSTRAINT background_jobs_status_valid CHECK (status IN ('pending', 'processing', 'completed', 'failed', 'dead_letter', 'cancelled')),
    CONSTRAINT background_jobs_attempt_count_non_negative CHECK (attempt_count >= 0),
    CONSTRAINT background_jobs_max_attempts_range CHECK (max_attempts BETWEEN 1 AND 20),
    CONSTRAINT background_jobs_idempotency_len CHECK (idempotency_key IS NULL OR (char_length(btrim(idempotency_key)) > 0 AND char_length(idempotency_key) <= 200)),
    CONSTRAINT background_jobs_error_len CHECK (last_error IS NULL OR char_length(last_error) <= 1000)
);

-- Prevent duplicate active or already-completed jobs for the same logical key while
-- allowing explicit merchant retries after a job reaches failed/dead_letter/cancelled.
CREATE UNIQUE INDEX background_jobs_type_idempotency_active_idx
    ON public.background_jobs (job_type, idempotency_key)
    WHERE idempotency_key IS NOT NULL AND status IN ('pending', 'processing', 'completed');

CREATE INDEX background_jobs_dequeue_idx
    ON public.background_jobs (priority DESC, run_at ASC, created_at ASC, id ASC)
    WHERE status = 'pending';

CREATE INDEX background_jobs_lease_expiry_idx
    ON public.background_jobs (locked_until ASC, id ASC)
    WHERE status = 'processing';

CREATE INDEX background_jobs_store_status_idx
    ON public.background_jobs (store_id, status, created_at DESC);

GRANT SELECT, INSERT, UPDATE ON public.background_jobs TO arbah_app;

ALTER TABLE public.background_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.background_jobs FORCE ROW LEVEL SECURITY;

CREATE POLICY background_jobs_tenant_isolation ON public.background_jobs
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

-- Atomically claim one highest-priority due job using FOR UPDATE SKIP LOCKED.
CREATE OR REPLACE FUNCTION public.claim_next_background_job(
    p_worker_id TEXT,
    p_lease INTERVAL DEFAULT INTERVAL '2 minutes',
    p_job_types TEXT[] DEFAULT NULL
)
RETURNS TABLE (
    id UUID,
    tenant_id UUID,
    store_id UUID,
    job_type TEXT,
    payload JSONB,
    priority INTEGER,
    attempt_count INTEGER,
    max_attempts INTEGER,
    run_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ
)
LANGUAGE SQL
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH candidate AS (
        SELECT j.id
        FROM public.background_jobs j
        WHERE j.status = 'pending'
          AND j.run_at <= pg_catalog.now()
          AND (p_job_types IS NULL OR pg_catalog.cardinality(p_job_types) = 0 OR j.job_type = ANY(p_job_types))
        ORDER BY j.priority DESC, j.run_at ASC, j.created_at ASC, j.id ASC
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    ),
    claimed AS (
        UPDATE public.background_jobs j
        SET status = 'processing',
            attempt_count = j.attempt_count + 1,
            worker_id = pg_catalog.left(pg_catalog.btrim(COALESCE(p_worker_id, 'worker')), 128),
            locked_until = pg_catalog.now() + GREATEST(COALESCE(p_lease, INTERVAL '2 minutes'), INTERVAL '10 seconds'),
            started_at = pg_catalog.now(),
            updated_at = pg_catalog.now()
        FROM candidate c
        WHERE j.id = c.id
        RETURNING j.id, j.tenant_id, j.store_id, j.job_type, j.payload,
                  j.priority, j.attempt_count, j.max_attempts, j.run_at,
                  j.created_at, j.started_at
    )
    SELECT * FROM claimed;
$$;

-- Recover abandoned jobs whose worker lease expired (e.g., process crash or OOM kill).
CREATE OR REPLACE FUNCTION public.recover_expired_background_jobs(
    p_batch_limit INTEGER DEFAULT 100
)
RETURNS INTEGER
LANGUAGE SQL
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH expired AS (
        SELECT j.id, j.attempt_count, j.max_attempts
        FROM public.background_jobs j
        WHERE j.status = 'processing'
          AND j.locked_until IS NOT NULL
          AND j.locked_until <= pg_catalog.now()
        ORDER BY j.locked_until ASC, j.id ASC
        LIMIT LEAST(GREATEST(COALESCE(p_batch_limit, 100), 1), 500)
        FOR UPDATE SKIP LOCKED
    ),
    recovered AS (
        UPDATE public.background_jobs j
        SET status = CASE WHEN e.attempt_count >= e.max_attempts THEN 'dead_letter' ELSE 'pending' END,
            locked_until = NULL,
            worker_id = NULL,
            last_error = CASE
                WHEN e.attempt_count >= e.max_attempts THEN 'worker lease expired after maximum attempts'
                ELSE 'worker lease expired; rescheduled'
            END,
            run_at = pg_catalog.now(),
            updated_at = pg_catalog.now()
        FROM expired e
        WHERE j.id = e.id
        RETURNING 1
    )
    SELECT pg_catalog.count(*)::integer FROM recovered;
$$;

-- Mark a claimed job completed only if still owned by p_worker_id.
CREATE OR REPLACE FUNCTION public.complete_background_job(
    p_job_id UUID,
    p_worker_id TEXT
)
RETURNS BOOLEAN
LANGUAGE SQL
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH done AS (
        UPDATE public.background_jobs j
        SET status = 'completed',
            locked_until = NULL,
            worker_id = NULL,
            last_error = NULL,
            completed_at = pg_catalog.now(),
            updated_at = pg_catalog.now()
        WHERE j.id = p_job_id
          AND j.status = 'processing'
          AND j.worker_id = pg_catalog.left(pg_catalog.btrim(COALESCE(p_worker_id, 'worker')), 128)
        RETURNING 1
    )
    SELECT EXISTS (SELECT 1 FROM done);
$$;

-- Record job failure: reschedule with backoff when retryable & attempts remain;
-- move to dead_letter when retries are exhausted; mark failed when permanently invalid.
CREATE OR REPLACE FUNCTION public.fail_background_job(
    p_job_id UUID,
    p_worker_id TEXT,
    p_error TEXT,
    p_retryable BOOLEAN,
    p_retry_after INTERVAL DEFAULT INTERVAL '5 seconds'
)
RETURNS TEXT
LANGUAGE SQL
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH updated AS (
        UPDATE public.background_jobs j
        SET status = CASE
                WHEN NOT COALESCE(p_retryable, false) THEN 'failed'
                WHEN j.attempt_count >= j.max_attempts THEN 'dead_letter'
                ELSE 'pending'
            END,
            locked_until = NULL,
            worker_id = NULL,
            last_error = pg_catalog.left(COALESCE(p_error, 'job execution failed'), 500),
            run_at = CASE
                WHEN COALESCE(p_retryable, false) AND j.attempt_count < j.max_attempts
                    THEN pg_catalog.now() + GREATEST(COALESCE(p_retry_after, INTERVAL '5 seconds'), INTERVAL '1 second')
                ELSE j.run_at
            END,
            updated_at = pg_catalog.now()
        WHERE j.id = p_job_id
          AND j.status = 'processing'
          AND j.worker_id = pg_catalog.left(pg_catalog.btrim(COALESCE(p_worker_id, 'worker')), 128)
        RETURNING j.status
    )
    SELECT COALESCE((SELECT status FROM updated), '');
$$;

-- Aggregate-only queue depth metrics (no tenant IDs, store IDs, or payloads exposed).
CREATE OR REPLACE FUNCTION public.get_background_job_metrics()
RETURNS TABLE (
    status TEXT,
    job_count BIGINT
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT j.status, pg_catalog.count(*)::bigint
    FROM public.background_jobs j
    WHERE j.status IN ('pending', 'processing', 'failed', 'dead_letter')
    GROUP BY j.status;
$$;

REVOKE ALL ON FUNCTION public.claim_next_background_job(TEXT, INTERVAL, TEXT[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.claim_next_background_job(TEXT, INTERVAL, TEXT[]) TO arbah_app;

REVOKE ALL ON FUNCTION public.recover_expired_background_jobs(INTEGER) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.recover_expired_background_jobs(INTEGER) TO arbah_app;

REVOKE ALL ON FUNCTION public.complete_background_job(UUID, TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.complete_background_job(UUID, TEXT) TO arbah_app;

REVOKE ALL ON FUNCTION public.fail_background_job(UUID, TEXT, TEXT, BOOLEAN, INTERVAL) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.fail_background_job(UUID, TEXT, TEXT, BOOLEAN, INTERVAL) TO arbah_app;

REVOKE ALL ON FUNCTION public.get_background_job_metrics() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.get_background_job_metrics() TO arbah_app;

-- Extend public.media for asynchronous variant processing while keeping resolve_ready_media
-- strictly gated to upload_status = 'ready' AND object_key NOT LIKE 'staging/%'.
ALTER TABLE public.media
    DROP CONSTRAINT IF EXISTS media_upload_status_valid,
    ADD CONSTRAINT media_upload_status_valid
        CHECK (upload_status IN ('pending', 'processing', 'ready', 'failed')),
    ADD COLUMN IF NOT EXISTS promotion_id UUID NULL,
    ADD COLUMN IF NOT EXISTS processing_error TEXT NULL,
    ADD COLUMN IF NOT EXISTS processing_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS processed_at TIMESTAMPTZ NULL,
    ADD CONSTRAINT media_processing_error_len
        CHECK (processing_error IS NULL OR char_length(processing_error) <= 500),
    ADD CONSTRAINT media_processing_attempts_non_negative
        CHECK (processing_attempts >= 0);

-- Sweep leftover staging keys on 'processing' rows too (without changing upload_status),
-- in case staging deletion crashed transiently after promotion.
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
              OR (m.upload_status IN ('processing', 'failed', 'ready') AND m.updated_at <= pg_catalog.now() - GREATEST(COALESCE(p_grace, INTERVAL '0 seconds'), INTERVAL '0 seconds'))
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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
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

UPDATE public.media SET upload_status = 'failed' WHERE upload_status = 'processing';

ALTER TABLE public.media
    DROP CONSTRAINT IF EXISTS media_processing_attempts_non_negative,
    DROP CONSTRAINT IF EXISTS media_processing_error_len,
    DROP COLUMN IF EXISTS processed_at,
    DROP COLUMN IF EXISTS processing_attempts,
    DROP COLUMN IF EXISTS processing_error,
    DROP COLUMN IF EXISTS promotion_id,
    DROP CONSTRAINT IF EXISTS media_upload_status_valid,
    ADD CONSTRAINT media_upload_status_valid
        CHECK (upload_status IN ('pending', 'ready', 'failed'));

REVOKE ALL ON FUNCTION public.get_background_job_metrics() FROM arbah_app;
DROP FUNCTION IF EXISTS public.get_background_job_metrics();

REVOKE ALL ON FUNCTION public.fail_background_job(UUID, TEXT, TEXT, BOOLEAN, INTERVAL) FROM arbah_app;
DROP FUNCTION IF EXISTS public.fail_background_job(UUID, TEXT, TEXT, BOOLEAN, INTERVAL);

REVOKE ALL ON FUNCTION public.complete_background_job(UUID, TEXT) FROM arbah_app;
DROP FUNCTION IF EXISTS public.complete_background_job(UUID, TEXT);

REVOKE ALL ON FUNCTION public.recover_expired_background_jobs(INTEGER) FROM arbah_app;
DROP FUNCTION IF EXISTS public.recover_expired_background_jobs(INTEGER);

REVOKE ALL ON FUNCTION public.claim_next_background_job(TEXT, INTERVAL, TEXT[]) FROM arbah_app;
DROP FUNCTION IF EXISTS public.claim_next_background_job(TEXT, INTERVAL, TEXT[]);

DROP POLICY IF EXISTS background_jobs_tenant_isolation ON public.background_jobs;
ALTER TABLE IF EXISTS public.background_jobs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.background_jobs DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON public.background_jobs FROM arbah_app;
DROP TABLE IF EXISTS public.background_jobs;
-- +goose StatementEnd
