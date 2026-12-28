-- +goose Up
-- +goose StatementBegin

-- ============================================================================
-- Multi-Carrier Delivery Integration Foundation
-- Store-owned carrier accounts (encrypted credentials), shipments, and
-- append-only shipment event history with FORCE ROW LEVEL SECURITY.
-- ============================================================================

CREATE TABLE public.store_delivery_integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    provider_id TEXT NOT NULL,
    name TEXT NOT NULL,
    -- Versioned AES-256-GCM ciphertext bound via AAD to (tenant_id, store_id, id).
    -- Never stores plaintext API keys/tokens/secrets.
    credentials_ciphertext TEXT NULL,
    credentials_key_id TEXT NULL,
    -- Strictly non-secret account configuration (e.g. environment, pickup hub label).
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    connection_status TEXT NOT NULL DEFAULT 'untested',
    last_tested_at TIMESTAMPTZ NULL,
    last_test_succeeded_at TIMESTAMPTZ NULL,
    last_error TEXT NOT NULL DEFAULT '',
    webhook_secret_hash TEXT NULL,
    created_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_delivery_integrations_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_delivery_integrations_tenant_store_id_unique
        UNIQUE (tenant_id, store_id, id),
    CONSTRAINT store_delivery_integrations_provider_valid CHECK (
        provider_id ~ '^[a-z][a-z0-9_]{1,49}$'
    ),
    CONSTRAINT store_delivery_integrations_name_valid CHECK (
        char_length(btrim(name)) BETWEEN 1 AND 120
    ),
    CONSTRAINT store_delivery_integrations_status_valid CHECK (
        connection_status IN ('untested', 'connected', 'failed', 'disconnected')
    ),
    CONSTRAINT store_delivery_integrations_config_object CHECK (
        jsonb_typeof(config) = 'object' AND pg_column_size(config) <= 16384
    ),
    CONSTRAINT store_delivery_integrations_error_len CHECK (
        char_length(last_error) <= 500
    ),
    CONSTRAINT store_delivery_integrations_creds_pair CHECK (
        (credentials_ciphertext IS NULL AND credentials_key_id IS NULL)
        OR (
            credentials_ciphertext IS NOT NULL
            AND char_length(btrim(credentials_ciphertext)) > 0
            AND credentials_key_id IS NOT NULL
            AND char_length(btrim(credentials_key_id)) BETWEEN 1 AND 64
        )
    ),
    CONSTRAINT store_delivery_integrations_webhook_hash CHECK (
        webhook_secret_hash IS NULL OR webhook_secret_hash ~ '^[0-9a-f]{64}$'
    )
);

CREATE INDEX store_delivery_integrations_store_idx
    ON public.store_delivery_integrations (store_id, provider_id, created_at DESC);

CREATE TABLE public.shipments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    order_id UUID NOT NULL,
    integration_id UUID NOT NULL,
    provider_id TEXT NOT NULL,
    idempotency_key_hash TEXT NOT NULL,
    external_shipment_id TEXT NULL,
    tracking_number TEXT NULL,
    provider_status TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending_creation',
    currency_code CHAR(3) NOT NULL,
    shipping_fee NUMERIC(12, 2) NULL,
    -- Carrier COD lifecycle (tracks carrier collection/remittance, NOT customer ledger rows).
    cod_expected_amount NUMERIC(12, 2) NOT NULL DEFAULT 0,
    cod_collected_amount NUMERIC(12, 2) NULL,
    cod_remitted_amount NUMERIC(12, 2) NULL,
    cod_status TEXT NOT NULL DEFAULT 'not_applicable',
    label_url TEXT NULL,
    label_storage_key TEXT NULL,
    label_content_type TEXT NULL,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    last_synced_at TIMESTAMPTZ NULL,
    shipped_at TIMESTAMPTZ NULL,
    delivered_at TIMESTAMPTZ NULL,
    cancelled_at TIMESTAMPTZ NULL,
    created_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT shipments_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT shipments_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE RESTRICT,
    CONSTRAINT shipments_integration_fk FOREIGN KEY (tenant_id, store_id, integration_id)
        REFERENCES public.store_delivery_integrations (tenant_id, store_id, id) ON DELETE RESTRICT,
    CONSTRAINT shipments_tenant_store_id_unique
        UNIQUE (tenant_id, store_id, id),
    CONSTRAINT shipments_store_idempotency_unique
        UNIQUE (store_id, idempotency_key_hash),
    CONSTRAINT shipments_idempotency_hash_hex CHECK (
        idempotency_key_hash ~ '^[0-9a-f]{64}$'
    ),
    CONSTRAINT shipments_provider_valid CHECK (
        provider_id ~ '^[a-z][a-z0-9_]{1,49}$'
    ),
    CONSTRAINT shipments_status_valid CHECK (
        status IN (
            'pending_creation',
            'created',
            'label_generated',
            'picked_up',
            'in_transit',
            'out_for_delivery',
            'delivered',
            'delivery_failed',
            'returned',
            'cancelled',
            'creation_failed'
        )
    ),
    CONSTRAINT shipments_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT shipments_shipping_fee_non_negative CHECK (shipping_fee IS NULL OR shipping_fee >= 0),
    CONSTRAINT shipments_cod_expected_non_negative CHECK (cod_expected_amount >= 0),
    CONSTRAINT shipments_cod_collected_non_negative CHECK (cod_collected_amount IS NULL OR cod_collected_amount >= 0),
    CONSTRAINT shipments_cod_remitted_non_negative CHECK (cod_remitted_amount IS NULL OR cod_remitted_amount >= 0),
    CONSTRAINT shipments_cod_status_valid CHECK (
        cod_status IN (
            'not_applicable',
            'pending_collection',
            'collected',
            'discrepancy',
            'remitted',
            'failed',
            'manual_reconciliation_required'
        )
    ),
    CONSTRAINT shipments_attempts_non_negative CHECK (attempt_count >= 0),
    CONSTRAINT shipments_error_len CHECK (char_length(last_error) <= 500),
    CONSTRAINT shipments_external_id_len CHECK (external_shipment_id IS NULL OR char_length(external_shipment_id) <= 160),
    CONSTRAINT shipments_tracking_len CHECK (tracking_number IS NULL OR char_length(tracking_number) <= 120),
    CONSTRAINT shipments_provider_status_len CHECK (char_length(provider_status) <= 120)
);

CREATE INDEX shipments_store_created_idx
    ON public.shipments (store_id, created_at DESC, id DESC);
CREATE INDEX shipments_store_order_idx
    ON public.shipments (store_id, order_id, created_at DESC);
CREATE INDEX shipments_store_status_idx
    ON public.shipments (store_id, status, created_at DESC);
CREATE INDEX shipments_store_cod_status_idx
    ON public.shipments (store_id, cod_status, created_at DESC);
CREATE UNIQUE INDEX shipments_integration_external_id_unique
    ON public.shipments (integration_id, external_shipment_id)
    WHERE external_shipment_id IS NOT NULL;
CREATE INDEX shipments_store_tracking_idx
    ON public.shipments (store_id, tracking_number)
    WHERE tracking_number IS NOT NULL;

CREATE TABLE public.shipment_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    shipment_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    normalized_status TEXT NULL,
    provider_status TEXT NOT NULL DEFAULT '',
    provider_event_id TEXT NULL,
    source TEXT NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    -- Redacted non-secret metadata (no credentials, raw PII, or full addresses).
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT shipment_events_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT shipment_events_shipment_fk FOREIGN KEY (tenant_id, store_id, shipment_id)
        REFERENCES public.shipments (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT shipment_events_type_valid CHECK (
        event_type IN (
            'shipment_created',
            'shipment_creation_failed',
            'label_generated',
            'picked_up',
            'in_transit',
            'out_for_delivery',
            'delivered',
            'delivery_failed',
            'returned',
            'cancelled',
            'cod_collected',
            'cod_discrepancy',
            'cod_remitted',
            'provider_status_changed'
        )
    ),
    CONSTRAINT shipment_events_source_valid CHECK (
        source IN ('api', 'webhook', 'tracking_sync', 'merchant', 'system')
    ),
    CONSTRAINT shipment_events_provider_status_len CHECK (char_length(provider_status) <= 120),
    CONSTRAINT shipment_events_provider_event_id_len CHECK (provider_event_id IS NULL OR char_length(provider_event_id) <= 200),
    CONSTRAINT shipment_events_message_len CHECK (char_length(message) <= 500),
    CONSTRAINT shipment_events_metadata_object CHECK (
        jsonb_typeof(metadata) = 'object' AND pg_column_size(metadata) <= 16384
    )
);

CREATE UNIQUE INDEX shipment_events_idempotency_unique
    ON public.shipment_events (shipment_id, provider_event_id)
    WHERE provider_event_id IS NOT NULL;
CREATE INDEX shipment_events_shipment_occurred_idx
    ON public.shipment_events (shipment_id, occurred_at DESC, created_at DESC);
CREATE INDEX shipment_events_store_created_idx
    ON public.shipment_events (store_id, created_at DESC);

-- Strict least-privilege grants (append-only shipment_events).
GRANT SELECT, INSERT, UPDATE, DELETE ON public.store_delivery_integrations TO arbah_app;
GRANT SELECT, INSERT, UPDATE ON public.shipments TO arbah_app;
GRANT SELECT, INSERT ON public.shipment_events TO arbah_app;

-- FORCE ROW LEVEL SECURITY on all three tenant-owned tables.
ALTER TABLE public.store_delivery_integrations ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.store_delivery_integrations FORCE ROW LEVEL SECURITY;

CREATE POLICY store_delivery_integrations_tenant_isolation ON public.store_delivery_integrations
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

ALTER TABLE public.shipments ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.shipments FORCE ROW LEVEL SECURITY;

CREATE POLICY shipments_tenant_isolation ON public.shipments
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

ALTER TABLE public.shipment_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.shipment_events FORCE ROW LEVEL SECURITY;

CREATE POLICY shipment_events_tenant_isolation ON public.shipment_events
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

-- Narrow SECURITY DEFINER lookup solely for authenticated/signature-verified
-- provider webhook routes to locate the owning (tenant_id, store_id) of a
-- specific integration WITHOUT granting arbah_app cross-tenant SELECT.
-- Returns zero rows when disabled or disconnected.
CREATE OR REPLACE FUNCTION public.resolve_delivery_integration_for_webhook(
    p_provider_id TEXT,
    p_integration_id UUID
)
RETURNS TABLE (
    integration_id UUID,
    tenant_id UUID,
    store_id UUID,
    provider_id TEXT
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT i.id, i.tenant_id, i.store_id, i.provider_id
    FROM public.store_delivery_integrations i
    INNER JOIN public.stores s ON s.tenant_id = i.tenant_id AND s.id = i.store_id
    INNER JOIN public.tenants t ON t.id = i.tenant_id
    WHERE i.id = p_integration_id
      AND i.provider_id = p_provider_id
      AND i.enabled = TRUE
      AND i.credentials_ciphertext IS NOT NULL
      AND s.status = 'active'
      AND t.status = 'active'
    LIMIT 1;
$$;

REVOKE ALL ON FUNCTION public.resolve_delivery_integration_for_webhook(TEXT, UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.resolve_delivery_integration_for_webhook(TEXT, UUID) TO arbah_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS public.resolve_delivery_integration_for_webhook(TEXT, UUID);
DROP TABLE IF EXISTS public.shipment_events;
DROP TABLE IF EXISTS public.shipments;
DROP TABLE IF EXISTS public.store_delivery_integrations;
-- +goose StatementEnd
