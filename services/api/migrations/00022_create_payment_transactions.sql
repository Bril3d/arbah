-- +goose Up
-- +goose StatementBegin
-- Guarantee at the database layer that every payment_transactions row references
-- an order_id belonging to the exact same tenant, store, and payment record.
ALTER TABLE public.payments
    ADD CONSTRAINT payments_tenant_store_order_id_unique
        UNIQUE (tenant_id, store_id, order_id, id);

CREATE TABLE public.payment_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    payment_id UUID NOT NULL,
    order_id UUID NOT NULL,
    transaction_type TEXT NOT NULL,
    status TEXT NOT NULL,
    direction TEXT NOT NULL,
    amount NUMERIC(12, 2) NOT NULL,
    currency_code CHAR(3) NOT NULL,
    provider TEXT NOT NULL,
    provider_reference TEXT NULL,
    idempotency_key TEXT NOT NULL,
    related_transaction_id UUID NULL,
    actor_user_id UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    reason TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT payment_transactions_payment_order_fk
        FOREIGN KEY (tenant_id, store_id, order_id, payment_id)
        REFERENCES public.payments (tenant_id, store_id, order_id, id) ON DELETE RESTRICT,
    CONSTRAINT payment_transactions_tenant_store_id_unique
        UNIQUE (tenant_id, store_id, id),
    CONSTRAINT payment_transactions_related_fk
        FOREIGN KEY (tenant_id, store_id, related_transaction_id)
        REFERENCES public.payment_transactions (tenant_id, store_id, id) ON DELETE RESTRICT,
    CONSTRAINT payment_transactions_type_valid
        CHECK (transaction_type IN ('collection', 'refund', 'reversal', 'fee', 'adjustment')),
    CONSTRAINT payment_transactions_status_valid
        CHECK (status IN ('pending', 'succeeded', 'failed', 'reversed')),
    CONSTRAINT payment_transactions_direction_valid
        CHECK (direction IN ('inflow', 'outflow')),
    CONSTRAINT payment_transactions_type_status_direction_valid
        CHECK (
            (transaction_type = 'collection' AND direction = 'inflow' AND status IN ('pending', 'succeeded', 'failed', 'reversed'))
            OR (transaction_type = 'refund' AND direction = 'outflow' AND status IN ('pending', 'succeeded', 'failed'))
            OR (transaction_type = 'reversal' AND direction = 'outflow' AND status IN ('pending', 'succeeded', 'failed'))
            OR (transaction_type = 'fee' AND direction = 'outflow' AND status IN ('succeeded', 'failed'))
            OR (transaction_type = 'adjustment' AND direction IN ('inflow', 'outflow') AND status = 'succeeded')
        ),
    CONSTRAINT payment_transactions_amount_positive CHECK (amount > 0),
    CONSTRAINT payment_transactions_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT payment_transactions_provider_format CHECK (provider ~ '^[a-z0-9][a-z0-9_-]{0,49}$'),
    CONSTRAINT payment_transactions_provider_ref_not_blank
        CHECK (provider_reference IS NULL OR char_length(btrim(provider_reference)) > 0),
    CONSTRAINT payment_transactions_idempotency_not_blank
        CHECK (char_length(btrim(idempotency_key)) > 0),
    CONSTRAINT payment_transactions_adjustment_reason_required
        CHECK (transaction_type <> 'adjustment' OR char_length(btrim(reason)) > 0),
    CONSTRAINT payment_transactions_reversal_related_required
        CHECK (transaction_type <> 'reversal' OR related_transaction_id IS NOT NULL),
    CONSTRAINT payment_transactions_not_self_related
        CHECK (related_transaction_id IS NULL OR related_transaction_id <> id),
    CONSTRAINT payment_transactions_metadata_object
        CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE UNIQUE INDEX payment_transactions_store_idempotency_unique
    ON public.payment_transactions (store_id, idempotency_key);

CREATE UNIQUE INDEX payment_transactions_store_provider_ref_unique
    ON public.payment_transactions (store_id, provider, provider_reference)
    WHERE provider_reference IS NOT NULL;

CREATE UNIQUE INDEX payment_transactions_payment_collection_unique
    ON public.payment_transactions (payment_id)
    WHERE transaction_type = 'collection' AND status IN ('succeeded', 'reversed');

CREATE UNIQUE INDEX payment_transactions_related_reversal_unique
    ON public.payment_transactions (related_transaction_id)
    WHERE transaction_type = 'reversal' AND status IN ('pending', 'succeeded') AND related_transaction_id IS NOT NULL;

CREATE INDEX payment_transactions_store_occurred_idx
    ON public.payment_transactions (store_id, occurred_at DESC, id DESC);

CREATE INDEX payment_transactions_store_type_status_occurred_idx
    ON public.payment_transactions (store_id, transaction_type, status, occurred_at DESC)
    INCLUDE (amount, direction, currency_code, payment_id);

CREATE INDEX payment_transactions_payment_occurred_idx
    ON public.payment_transactions (payment_id, occurred_at ASC, id ASC);

CREATE INDEX payment_transactions_order_occurred_idx
    ON public.payment_transactions (order_id, occurred_at ASC, id ASC);

-- Enforce append-only immutability for terminal financial transactions.
-- Only pending rows may finalize to succeeded or failed, and core accounting fields
-- (amount, currency, type, direction, ownership, idempotency_key) are never mutable.
CREATE OR REPLACE FUNCTION public.enforce_payment_transaction_immutability()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'payment_transactions rows are immutable and cannot be deleted'
            USING ERRCODE = '55000';
    END IF;

    IF OLD.status <> 'pending' THEN
        RAISE EXCEPTION 'terminal payment_transactions rows (status=%) are immutable', OLD.status
            USING ERRCODE = '55000';
    END IF;

    IF NEW.id IS DISTINCT FROM OLD.id
       OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
       OR NEW.store_id IS DISTINCT FROM OLD.store_id
       OR NEW.payment_id IS DISTINCT FROM OLD.payment_id
       OR NEW.order_id IS DISTINCT FROM OLD.order_id
       OR NEW.transaction_type IS DISTINCT FROM OLD.transaction_type
       OR NEW.direction IS DISTINCT FROM OLD.direction
       OR NEW.amount IS DISTINCT FROM OLD.amount
       OR NEW.currency_code IS DISTINCT FROM OLD.currency_code
       OR NEW.provider IS DISTINCT FROM OLD.provider
       OR NEW.idempotency_key IS DISTINCT FROM OLD.idempotency_key
       OR NEW.related_transaction_id IS DISTINCT FROM OLD.related_transaction_id
       OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'immutable accounting fields of payment_transactions cannot be modified'
            USING ERRCODE = '55000';
    END IF;

    IF NEW.status NOT IN ('pending', 'succeeded', 'failed') THEN
        RAISE EXCEPTION 'invalid pending payment_transaction transition from % to %', OLD.status, NEW.status
            USING ERRCODE = '55000';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_payment_transactions_immutability
    BEFORE UPDATE OR DELETE ON public.payment_transactions
    FOR EACH ROW
    EXECUTE FUNCTION public.enforce_payment_transaction_immutability();

GRANT SELECT, INSERT, UPDATE ON public.payment_transactions TO arbah_app;

ALTER TABLE public.payment_transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_transactions FORCE ROW LEVEL SECURITY;

CREATE POLICY payment_transactions_tenant_isolation ON public.payment_transactions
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
DROP POLICY IF EXISTS payment_transactions_tenant_isolation ON public.payment_transactions;
ALTER TABLE IF EXISTS public.payment_transactions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.payment_transactions DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON public.payment_transactions FROM arbah_app;

DROP TRIGGER IF EXISTS trg_payment_transactions_immutability ON public.payment_transactions;
DROP FUNCTION IF EXISTS public.enforce_payment_transaction_immutability();

DROP TABLE IF EXISTS public.payment_transactions;

ALTER TABLE public.payments
    DROP CONSTRAINT IF EXISTS payments_tenant_store_order_id_unique;
-- +goose StatementEnd
