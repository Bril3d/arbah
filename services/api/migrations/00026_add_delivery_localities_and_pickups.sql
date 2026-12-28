-- +goose Up
-- +goose StatementBegin

-- ============================================================================
-- First Delivery Group Tunisia Integration Schema Extensions
-- 1. Carrier locality reference data (non-tenant, zero PII).
-- 2. Store-owned pickup batches (FORCE RLS).
-- 3. Shipment columns for locality_id, parcel options, state code, pickup FK.
-- 4. Distributed per-integration carrier rate limiter table + helper.
-- 5. Narrow SECURITY DEFINER tracking scheduler lookup (no PII/secrets).
-- ============================================================================

CREATE TABLE public.delivery_provider_localities (
    provider_id TEXT NOT NULL,
    locality_id INTEGER NOT NULL,
    locality_name TEXT NOT NULL,
    delegation_name TEXT NOT NULL,
    governorate_name TEXT NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (provider_id, locality_id),
    CONSTRAINT delivery_localities_provider_valid CHECK (provider_id ~ '^[a-z][a-z0-9_]{1,49}$'),
    CONSTRAINT delivery_localities_name_not_blank CHECK (char_length(btrim(locality_name)) > 0)
);

CREATE INDEX delivery_localities_provider_gov_idx
    ON public.delivery_provider_localities (provider_id, governorate_name, delegation_name, locality_name);

GRANT SELECT, INSERT, UPDATE ON public.delivery_provider_localities TO arbah_app;

CREATE TABLE public.delivery_pickup_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    integration_id UUID NOT NULL,
    provider_id TEXT NOT NULL,
    provider_pickup_id TEXT NULL,
    status TEXT NOT NULL DEFAULT 'created',
    receipt_url TEXT NULL,
    shipment_count INTEGER NOT NULL DEFAULT 0,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_error TEXT NOT NULL DEFAULT '',
    created_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT delivery_pickup_batches_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT delivery_pickup_batches_integration_fk FOREIGN KEY (tenant_id, store_id, integration_id)
        REFERENCES public.store_delivery_integrations (tenant_id, store_id, id) ON DELETE RESTRICT,
    CONSTRAINT delivery_pickup_batches_tenant_store_id_unique
        UNIQUE (tenant_id, store_id, id),
    CONSTRAINT delivery_pickup_batches_status_valid CHECK (status IN ('created', 'failed', 'cancelled')),
    CONSTRAINT delivery_pickup_batches_count_non_negative CHECK (shipment_count >= 0),
    CONSTRAINT delivery_pickup_batches_metadata_object CHECK (jsonb_typeof(metadata) = 'object' AND pg_column_size(metadata) <= 16384),
    CONSTRAINT delivery_pickup_batches_error_len CHECK (char_length(last_error) <= 500)
);

CREATE UNIQUE INDEX delivery_pickup_batches_provider_id_unique
    ON public.delivery_pickup_batches (integration_id, provider_pickup_id)
    WHERE provider_pickup_id IS NOT NULL;
CREATE INDEX delivery_pickup_batches_store_created_idx
    ON public.delivery_pickup_batches (store_id, created_at DESC);

GRANT SELECT, INSERT, UPDATE ON public.delivery_pickup_batches TO arbah_app;

ALTER TABLE public.delivery_pickup_batches ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.delivery_pickup_batches FORCE ROW LEVEL SECURITY;

CREATE POLICY delivery_pickup_batches_tenant_isolation ON public.delivery_pickup_batches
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

-- Extend shipments with carrier locality, parcel options, state code, and pickup batch link.
ALTER TABLE public.shipments
    ADD COLUMN locality_id INTEGER NULL,
    ADD COLUMN is_fragile BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN allow_open_package BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN exchange_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN package_notes TEXT NOT NULL DEFAULT '',
    ADD COLUMN provider_state_code INTEGER NULL,
    ADD COLUMN pickup_batch_id UUID NULL;

ALTER TABLE public.shipments
    ADD CONSTRAINT shipments_pickup_batch_fk FOREIGN KEY (tenant_id, store_id, pickup_batch_id)
        REFERENCES public.delivery_pickup_batches (tenant_id, store_id, id) ON DELETE SET NULL (pickup_batch_id),
    ADD CONSTRAINT shipments_exchange_count_non_negative CHECK (exchange_count >= 0 AND exchange_count <= 20),
    ADD CONSTRAINT shipments_package_notes_len CHECK (char_length(package_notes) <= 500);

-- Widen normalized status CHECK to safely cover documented First Delivery Group states.
ALTER TABLE public.shipments DROP CONSTRAINT shipments_status_valid;
ALTER TABLE public.shipments
    ADD CONSTRAINT shipments_status_valid CHECK (
        status IN (
            'pending_creation',
            'pending',
            'created',
            'label_generated',
            'pending_pickup',
            'picked_up',
            'in_transit',
            'out_for_delivery',
            'delivered',
            'delivery_failed',
            'exchange',
            'exception',
            'unknown',
            'returned',
            'cancelled',
            'creation_failed'
        )
    );

-- Distributed per-integration carrier rate limiting table (shared by API & worker).
CREATE TABLE public.delivery_provider_rate_limits (
    integration_id UUID NOT NULL,
    bucket TEXT NOT NULL,
    next_allowed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (integration_id, bucket),
    CONSTRAINT delivery_rate_limit_bucket_len CHECK (char_length(btrim(bucket)) BETWEEN 1 AND 64)
);

CREATE OR REPLACE FUNCTION public.try_acquire_delivery_rate_limit(
    p_integration_id UUID,
    p_bucket TEXT,
    p_min_interval INTERVAL
)
RETURNS TABLE (
    allowed BOOLEAN,
    retry_after_ms INTEGER
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_now TIMESTAMPTZ := pg_catalog.clock_timestamp();
    v_next TIMESTAMPTZ;
    v_safe_interval INTERVAL := GREATEST(COALESCE(p_min_interval, INTERVAL '1 second'), INTERVAL '100 milliseconds');
BEGIN
    INSERT INTO public.delivery_provider_rate_limits (integration_id, bucket, next_allowed_at, updated_at)
    VALUES (p_integration_id, p_bucket, v_now, v_now)
    ON CONFLICT (integration_id, bucket) DO NOTHING;

    SELECT r.next_allowed_at
    INTO v_next
    FROM public.delivery_provider_rate_limits r
    WHERE r.integration_id = p_integration_id AND r.bucket = p_bucket
    FOR UPDATE;

    IF v_next <= v_now THEN
        UPDATE public.delivery_provider_rate_limits
        SET next_allowed_at = v_now + v_safe_interval,
            updated_at = v_now
        WHERE integration_id = p_integration_id AND bucket = p_bucket;
        allowed := TRUE;
        retry_after_ms := 0;
        RETURN NEXT;
        RETURN;
    END IF;

    allowed := FALSE;
    retry_after_ms := GREATEST(1, pg_catalog.ceil(EXTRACT(EPOCH FROM (v_next - v_now)) * 1000)::integer);
    RETURN NEXT;
END;
$$;

REVOKE ALL ON FUNCTION public.try_acquire_delivery_rate_limit(UUID, TEXT, INTERVAL) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.try_acquire_delivery_rate_limit(UUID, TEXT, INTERVAL) TO arbah_app;

-- Narrow scheduler query returning only IDs for non-terminal shipments due for tracking poll.
CREATE OR REPLACE FUNCTION public.list_shipments_due_for_tracking(
    p_stale_after INTERVAL DEFAULT INTERVAL '30 minutes',
    p_limit INTEGER DEFAULT 50
)
RETURNS TABLE (
    shipment_id UUID,
    tenant_id UUID,
    store_id UUID,
    integration_id UUID,
    provider_id TEXT
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT s.id, s.tenant_id, s.store_id, s.integration_id, s.provider_id
    FROM public.shipments s
    INNER JOIN public.store_delivery_integrations i
        ON i.tenant_id = s.tenant_id AND i.store_id = s.store_id AND i.id = s.integration_id
    INNER JOIN public.stores st
        ON st.tenant_id = s.tenant_id AND st.id = s.store_id
    INNER JOIN public.tenants t
        ON t.id = s.tenant_id
    WHERE s.status NOT IN ('pending_creation', 'creation_failed', 'delivered', 'returned', 'cancelled')
      AND s.tracking_number IS NOT NULL
      AND i.enabled = TRUE
      AND i.credentials_ciphertext IS NOT NULL
      AND st.status = 'active'
      AND t.status = 'active'
      AND (s.last_synced_at IS NULL OR s.last_synced_at <= pg_catalog.now() - p_stale_after)
    ORDER BY COALESCE(s.last_synced_at, s.created_at) ASC, s.id ASC
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200);
$$;

REVOKE ALL ON FUNCTION public.list_shipments_due_for_tracking(INTERVAL, INTEGER) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.list_shipments_due_for_tracking(INTERVAL, INTEGER) TO arbah_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS public.list_shipments_due_for_tracking(INTERVAL, INTEGER);
DROP FUNCTION IF EXISTS public.try_acquire_delivery_rate_limit(UUID, TEXT, INTERVAL);
DROP TABLE IF EXISTS public.delivery_provider_rate_limits;

ALTER TABLE public.shipments DROP CONSTRAINT IF EXISTS shipments_pickup_batch_fk;
ALTER TABLE public.shipments DROP CONSTRAINT IF EXISTS shipments_exchange_count_non_negative;
ALTER TABLE public.shipments DROP CONSTRAINT IF EXISTS shipments_package_notes_len;
ALTER TABLE public.shipments
    DROP COLUMN IF EXISTS locality_id,
    DROP COLUMN IF EXISTS is_fragile,
    DROP COLUMN IF EXISTS allow_open_package,
    DROP COLUMN IF EXISTS exchange_count,
    DROP COLUMN IF EXISTS package_notes,
    DROP COLUMN IF EXISTS provider_state_code,
    DROP COLUMN IF EXISTS pickup_batch_id;

DROP TABLE IF EXISTS public.delivery_pickup_batches;
DROP TABLE IF EXISTS public.delivery_provider_localities;
-- +goose StatementEnd
