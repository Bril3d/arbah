-- +goose Up
-- +goose StatementBegin
CREATE TABLE public.payment_methods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    provider TEXT NOT NULL,
    method_type TEXT NOT NULL,
    display_name TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    configuration JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT payment_methods_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT payment_methods_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT payment_methods_store_method_type_unique UNIQUE (store_id, method_type),
    CONSTRAINT payment_methods_provider_format CHECK (provider ~ '^[a-z0-9][a-z0-9_-]{0,49}$'),
    CONSTRAINT payment_methods_type_format CHECK (method_type ~ '^[a-z0-9][a-z0-9_-]{0,49}$'),
    CONSTRAINT payment_methods_display_name_not_blank CHECK (char_length(btrim(display_name)) > 0),
    CONSTRAINT payment_methods_config_object CHECK (jsonb_typeof(configuration) = 'object')
);

CREATE INDEX payment_methods_store_enabled_sort_idx
    ON public.payment_methods (store_id, enabled, sort_order ASC, id ASC);

CREATE TABLE public.payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    order_id UUID NOT NULL,
    payment_method_id UUID NULL,
    provider TEXT NOT NULL,
    payment_method TEXT NOT NULL,
    amount NUMERIC(12, 2) NOT NULL,
    refunded_amount NUMERIC(12, 2) NOT NULL DEFAULT 0,
    currency_code CHAR(3) NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    provider_transaction_ref TEXT NULL,
    collected_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    collected_at TIMESTAMPTZ NULL,
    collection_note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT payments_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT payments_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT payments_method_fk FOREIGN KEY (tenant_id, store_id, payment_method_id)
        REFERENCES public.payment_methods (tenant_id, store_id, id) ON DELETE SET NULL (payment_method_id),
    CONSTRAINT payments_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT payments_provider_format CHECK (provider ~ '^[a-z0-9][a-z0-9_-]{0,49}$'),
    CONSTRAINT payments_method_format CHECK (payment_method ~ '^[a-z0-9][a-z0-9_-]{0,49}$'),
    CONSTRAINT payments_amount_non_negative CHECK (amount >= 0),
    CONSTRAINT payments_refunded_bounds CHECK (refunded_amount >= 0 AND refunded_amount <= amount),
    CONSTRAINT payments_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT payments_status_valid CHECK (status IN (
        'pending', 'authorized', 'paid', 'failed', 'cancelled', 'refund_pending', 'refunded', 'partially_refunded'
    )),
    CONSTRAINT payments_tx_ref_not_blank CHECK (provider_transaction_ref IS NULL OR char_length(btrim(provider_transaction_ref)) > 0)
);

CREATE UNIQUE INDEX payments_provider_tx_ref_unique
    ON public.payments (store_id, provider, provider_transaction_ref)
    WHERE provider_transaction_ref IS NOT NULL;
CREATE UNIQUE INDEX payments_order_cod_active_unique
    ON public.payments (order_id)
    WHERE payment_method = 'cod' AND status IN ('pending', 'paid');
CREATE INDEX payments_store_created_idx
    ON public.payments (store_id, created_at DESC, id DESC);
CREATE INDEX payments_order_idx
    ON public.payments (order_id, created_at DESC, id DESC);

CREATE TABLE public.payment_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    payment_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    event_reference TEXT NULL,
    actor_user_id UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT payment_events_payment_fk FOREIGN KEY (tenant_id, store_id, payment_id)
        REFERENCES public.payments (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT payment_events_type_not_blank CHECK (char_length(btrim(event_type)) > 0),
    CONSTRAINT payment_events_ref_not_blank CHECK (event_reference IS NULL OR char_length(btrim(event_reference)) > 0),
    CONSTRAINT payment_events_metadata_object CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE UNIQUE INDEX payment_events_store_ref_unique
    ON public.payment_events (store_id, event_reference)
    WHERE event_reference IS NOT NULL;
CREATE INDEX payment_events_payment_created_idx
    ON public.payment_events (payment_id, created_at ASC, id ASC);

GRANT SELECT, INSERT, UPDATE ON public.payment_methods, public.payments TO arbah_app;
GRANT SELECT, INSERT ON public.payment_events TO arbah_app;

ALTER TABLE public.payment_methods ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_methods FORCE ROW LEVEL SECURITY;
CREATE POLICY payment_methods_tenant_isolation ON public.payment_methods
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

ALTER TABLE public.payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payments FORCE ROW LEVEL SECURITY;
CREATE POLICY payments_tenant_isolation ON public.payments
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

ALTER TABLE public.payment_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_events FORCE ROW LEVEL SECURITY;
CREATE POLICY payment_events_tenant_isolation ON public.payment_events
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
DROP POLICY IF EXISTS payment_events_tenant_isolation ON public.payment_events;
ALTER TABLE IF EXISTS public.payment_events NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.payment_events DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS payments_tenant_isolation ON public.payments;
ALTER TABLE IF EXISTS public.payments NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.payments DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS payment_methods_tenant_isolation ON public.payment_methods;
ALTER TABLE IF EXISTS public.payment_methods NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.payment_methods DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON
    public.payment_events,
    public.payments,
    public.payment_methods
FROM arbah_app;

DROP TABLE IF EXISTS public.payment_events;
DROP TABLE IF EXISTS public.payments;
DROP TABLE IF EXISTS public.payment_methods;
-- +goose StatementEnd
