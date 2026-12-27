-- +goose Up
-- +goose StatementBegin
-- Forward remediation migration for LEDGER-004 (keeps 00022 immutable).
-- 1. Enforce currency_code equality between payment_transactions and payments at the DB layer.
ALTER TABLE public.payments
    ADD CONSTRAINT payments_tenant_store_order_id_currency_unique
        UNIQUE (tenant_id, store_id, order_id, id, currency_code);

ALTER TABLE public.payment_transactions
    DROP CONSTRAINT IF EXISTS payment_transactions_payment_order_fk;

ALTER TABLE public.payment_transactions
    ADD CONSTRAINT payment_transactions_payment_order_currency_fk
        FOREIGN KEY (tenant_id, store_id, order_id, payment_id, currency_code)
        REFERENCES public.payments (tenant_id, store_id, order_id, id, currency_code)
        ON DELETE RESTRICT;

-- 2. Disallow direct insertion of collection rows with status='reversed'.
--    Reversals are strictly separate append-only 'reversal' rows.
ALTER TABLE public.payment_transactions
    DROP CONSTRAINT IF EXISTS payment_transactions_type_status_direction_valid;

ALTER TABLE public.payment_transactions
    ADD CONSTRAINT payment_transactions_type_status_direction_valid
        CHECK (
            (transaction_type = 'collection' AND direction = 'inflow' AND status IN ('pending', 'succeeded', 'failed'))
            OR (transaction_type = 'refund' AND direction = 'outflow' AND status IN ('pending', 'succeeded', 'failed'))
            OR (transaction_type = 'reversal' AND direction = 'outflow' AND status IN ('pending', 'succeeded', 'failed'))
            OR (transaction_type = 'fee' AND direction = 'outflow' AND status IN ('succeeded', 'failed'))
            OR (transaction_type = 'adjustment' AND direction IN ('inflow', 'outflow') AND status = 'succeeded')
        );

DROP INDEX IF EXISTS public.payment_transactions_payment_collection_unique;

CREATE UNIQUE INDEX payment_transactions_payment_collection_unique
    ON public.payment_transactions (payment_id)
    WHERE transaction_type = 'collection' AND status = 'succeeded';

-- 3. Enforce related_transaction_id integrity at the DB layer:
--    Reversals may ONLY reference a succeeded 'collection' belonging to the exact same
--    tenant, store, order, payment, and currency.
CREATE OR REPLACE FUNCTION public.validate_payment_transaction_related()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_rel RECORD;
BEGIN
    IF NEW.related_transaction_id IS NULL THEN
        RETURN NEW;
    END IF;

    SELECT id, tenant_id, store_id, order_id, payment_id, currency_code, transaction_type, status
    INTO v_rel
    FROM public.payment_transactions
    WHERE id = NEW.related_transaction_id;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'related_transaction_id % does not exist', NEW.related_transaction_id
            USING ERRCODE = '23503';
    END IF;

    IF v_rel.tenant_id <> NEW.tenant_id
       OR v_rel.store_id <> NEW.store_id
       OR v_rel.order_id <> NEW.order_id
       OR v_rel.payment_id <> NEW.payment_id
       OR v_rel.currency_code <> NEW.currency_code THEN
        RAISE EXCEPTION 'related_transaction_id must match tenant, store, order, payment, and currency'
            USING ERRCODE = '23514';
    END IF;

    IF NEW.transaction_type = 'reversal' THEN
        IF v_rel.transaction_type <> 'collection' OR v_rel.status <> 'succeeded' THEN
            RAISE EXCEPTION 'reversal must reference a succeeded collection transaction (got type=% status=%)',
                v_rel.transaction_type, v_rel.status
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_payment_transactions_validate_related
    BEFORE INSERT ON public.payment_transactions
    FOR EACH ROW
    EXECUTE FUNCTION public.validate_payment_transaction_related();

-- 4. Tighten pending-row immutability:
--    - DELETE blocked unconditionally.
--    - UPDATE on non-pending rows blocked unconditionally.
--    - UPDATE on pending rows MUST transition status to 'succeeded' or 'failed'
--      (no meaningless in-place edits leaving status='pending').
--    - Locks actor_user_id and reason in addition to all core accounting fields.
--    - Prohibits overwriting an already-assigned provider_reference.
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
       OR NEW.actor_user_id IS DISTINCT FROM OLD.actor_user_id
       OR NEW.reason IS DISTINCT FROM OLD.reason
       OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'immutable accounting fields of payment_transactions cannot be modified'
            USING ERRCODE = '55000';
    END IF;

    IF OLD.provider_reference IS NOT NULL AND NEW.provider_reference IS DISTINCT FROM OLD.provider_reference THEN
        RAISE EXCEPTION 'assigned provider_reference on payment_transactions cannot be overwritten'
            USING ERRCODE = '55000';
    END IF;

    IF NEW.status NOT IN ('succeeded', 'failed') THEN
        RAISE EXCEPTION 'pending payment_transactions rows may only finalize to succeeded or failed (got %)', NEW.status
            USING ERRCODE = '55000';
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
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

DROP TRIGGER IF EXISTS trg_payment_transactions_validate_related ON public.payment_transactions;
DROP FUNCTION IF EXISTS public.validate_payment_transaction_related();

DROP INDEX IF EXISTS public.payment_transactions_payment_collection_unique;

CREATE UNIQUE INDEX payment_transactions_payment_collection_unique
    ON public.payment_transactions (payment_id)
    WHERE transaction_type = 'collection' AND status IN ('succeeded', 'reversed');

ALTER TABLE public.payment_transactions
    DROP CONSTRAINT IF EXISTS payment_transactions_type_status_direction_valid;

ALTER TABLE public.payment_transactions
    ADD CONSTRAINT payment_transactions_type_status_direction_valid
        CHECK (
            (transaction_type = 'collection' AND direction = 'inflow' AND status IN ('pending', 'succeeded', 'failed', 'reversed'))
            OR (transaction_type = 'refund' AND direction = 'outflow' AND status IN ('pending', 'succeeded', 'failed'))
            OR (transaction_type = 'reversal' AND direction = 'outflow' AND status IN ('pending', 'succeeded', 'failed'))
            OR (transaction_type = 'fee' AND direction = 'outflow' AND status IN ('succeeded', 'failed'))
            OR (transaction_type = 'adjustment' AND direction IN ('inflow', 'outflow') AND status = 'succeeded')
        );

ALTER TABLE public.payment_transactions
    DROP CONSTRAINT IF EXISTS payment_transactions_payment_order_currency_fk;

ALTER TABLE public.payment_transactions
    ADD CONSTRAINT payment_transactions_payment_order_fk
        FOREIGN KEY (tenant_id, store_id, order_id, payment_id)
        REFERENCES public.payments (tenant_id, store_id, order_id, id)
        ON DELETE RESTRICT;

ALTER TABLE public.payments
    DROP CONSTRAINT IF EXISTS payments_tenant_store_order_id_currency_unique;
-- +goose StatementEnd
