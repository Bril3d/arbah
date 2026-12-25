-- +goose Up
-- +goose StatementBegin
CREATE TABLE public.store_order_sequences (
    tenant_id UUID NOT NULL,
    store_id UUID PRIMARY KEY,
    next_number BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT store_order_sequences_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_order_sequences_positive CHECK (next_number >= 1)
);

CREATE TABLE public.orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    cart_id UUID NOT NULL,
    idempotency_key_hash TEXT NULL,
    idempotency_request_hash TEXT NULL,
    order_number TEXT NOT NULL,
    customer_name TEXT NOT NULL,
    customer_email TEXT NOT NULL,
    customer_phone TEXT NOT NULL DEFAULT '',
    currency_code CHAR(3) NOT NULL,
    subtotal NUMERIC(12, 2) NOT NULL,
    discount_total NUMERIC(12, 2) NOT NULL DEFAULT 0,
    tax_total NUMERIC(12, 2) NOT NULL DEFAULT 0,
    shipping_total NUMERIC(12, 2) NOT NULL DEFAULT 0,
    grand_total NUMERIC(12, 2) NOT NULL,
    order_status TEXT NOT NULL DEFAULT 'pending',
    payment_status TEXT NOT NULL DEFAULT 'unpaid',
    fulfillment_status TEXT NOT NULL DEFAULT 'unfulfilled',
    refund_required BOOLEAN NOT NULL DEFAULT FALSE,
    customer_note TEXT NOT NULL DEFAULT '',
    tracking_number TEXT NULL,
    shipping_carrier TEXT NULL,
    fulfillment_note TEXT NOT NULL DEFAULT '',
    guest_access_token_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT orders_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT orders_cart_fk FOREIGN KEY (tenant_id, store_id, cart_id)
        REFERENCES public.carts (tenant_id, store_id, id) ON DELETE RESTRICT,
    CONSTRAINT orders_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT orders_cart_unique UNIQUE (cart_id),
    CONSTRAINT orders_store_order_number_unique UNIQUE (store_id, order_number),
    CONSTRAINT orders_guest_token_hash_unique UNIQUE (guest_access_token_hash),
    CONSTRAINT orders_guest_token_hash_not_blank CHECK (char_length(btrim(guest_access_token_hash)) > 0),
    CONSTRAINT orders_order_number_not_blank CHECK (char_length(btrim(order_number)) > 0),
    CONSTRAINT orders_customer_name_not_blank CHECK (char_length(btrim(customer_name)) > 0),
    CONSTRAINT orders_customer_email_not_blank CHECK (char_length(btrim(customer_email)) > 0),
    CONSTRAINT orders_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT orders_subtotal_non_negative CHECK (subtotal >= 0),
    CONSTRAINT orders_discount_non_negative CHECK (discount_total >= 0),
    CONSTRAINT orders_tax_non_negative CHECK (tax_total >= 0),
    CONSTRAINT orders_shipping_non_negative CHECK (shipping_total >= 0),
    CONSTRAINT orders_grand_total_non_negative CHECK (grand_total >= 0),
    CONSTRAINT orders_status_valid CHECK (order_status IN ('pending', 'confirmed', 'processing', 'shipped', 'delivered', 'cancelled')),
    CONSTRAINT orders_payment_status_valid CHECK (payment_status IN ('unpaid', 'pending', 'paid', 'failed', 'refunded', 'partially_refunded')),
    CONSTRAINT orders_fulfillment_status_valid CHECK (fulfillment_status IN ('unfulfilled', 'partially_fulfilled', 'fulfilled')),
    CONSTRAINT orders_idempotency_pair_check CHECK (
        (idempotency_key_hash IS NULL AND idempotency_request_hash IS NULL)
        OR (idempotency_key_hash IS NOT NULL AND idempotency_request_hash IS NOT NULL)
    )
);

CREATE UNIQUE INDEX orders_store_idempotency_unique
    ON public.orders (store_id, idempotency_key_hash)
    WHERE idempotency_key_hash IS NOT NULL;
CREATE INDEX orders_store_created_idx
    ON public.orders (store_id, created_at DESC, id DESC);
CREATE INDEX orders_store_status_created_idx
    ON public.orders (store_id, order_status, created_at DESC, id DESC);

CREATE TABLE public.order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    order_id UUID NOT NULL,
    product_id UUID NULL,
    variant_id UUID NULL,
    product_name TEXT NOT NULL,
    sku TEXT NOT NULL,
    variant_description TEXT NOT NULL DEFAULT '',
    variant_options JSONB NULL,
    image_url TEXT NULL,
    unit_price NUMERIC(12, 2) NOT NULL,
    currency_code CHAR(3) NOT NULL,
    quantity INTEGER NOT NULL,
    line_subtotal NUMERIC(12, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT order_items_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT order_items_product_fk FOREIGN KEY (tenant_id, store_id, product_id)
        REFERENCES public.products (tenant_id, store_id, id) ON DELETE SET NULL (product_id),
    CONSTRAINT order_items_variant_fk FOREIGN KEY (tenant_id, store_id, product_id, variant_id)
        REFERENCES public.product_variants (tenant_id, store_id, product_id, id) ON DELETE SET NULL (variant_id),
    CONSTRAINT order_items_tenant_store_id_unique UNIQUE (tenant_id, store_id, id),
    CONSTRAINT order_items_product_name_not_blank CHECK (char_length(btrim(product_name)) > 0),
    CONSTRAINT order_items_sku_not_blank CHECK (char_length(btrim(sku)) > 0),
    CONSTRAINT order_items_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT order_items_unit_price_non_negative CHECK (unit_price >= 0),
    CONSTRAINT order_items_quantity_positive CHECK (quantity > 0),
    CONSTRAINT order_items_line_subtotal_non_negative CHECK (line_subtotal >= 0)
);

CREATE INDEX order_items_order_created_idx
    ON public.order_items (order_id, created_at ASC, id ASC);

CREATE TABLE public.order_addresses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    order_id UUID NOT NULL,
    address_type TEXT NOT NULL,
    full_name TEXT NOT NULL,
    phone TEXT NOT NULL DEFAULT '',
    line1 TEXT NOT NULL,
    line2 TEXT NOT NULL DEFAULT '',
    city TEXT NOT NULL,
    state_region TEXT NOT NULL DEFAULT '',
    postal_code TEXT NOT NULL DEFAULT '',
    country_code CHAR(2) NOT NULL,
    instructions TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT order_addresses_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT order_addresses_order_type_unique UNIQUE (order_id, address_type),
    CONSTRAINT order_addresses_type_valid CHECK (address_type IN ('shipping', 'billing')),
    CONSTRAINT order_addresses_full_name_not_blank CHECK (char_length(btrim(full_name)) > 0),
    CONSTRAINT order_addresses_line1_not_blank CHECK (char_length(btrim(line1)) > 0),
    CONSTRAINT order_addresses_city_not_blank CHECK (char_length(btrim(city)) > 0),
    CONSTRAINT order_addresses_country_iso CHECK (country_code ~ '^[A-Z]{2}$')
);

CREATE TABLE public.order_status_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    order_id UUID NOT NULL,
    actor_type TEXT NOT NULL,
    actor_user_id UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    event_type TEXT NOT NULL,
    previous_order_status TEXT NULL,
    new_order_status TEXT NOT NULL,
    previous_fulfillment_status TEXT NULL,
    new_fulfillment_status TEXT NULL,
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT order_history_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT order_history_actor_type_valid CHECK (actor_type IN ('customer', 'staff', 'system')),
    CONSTRAINT order_history_event_type_not_blank CHECK (char_length(btrim(event_type)) > 0)
);

CREATE INDEX order_status_history_order_created_idx
    ON public.order_status_history (order_id, created_at ASC, id ASC);

CREATE TABLE public.inventory_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    order_id UUID NOT NULL,
    order_item_id UUID NOT NULL,
    inventory_item_id UUID NOT NULL,
    product_id UUID NULL,
    variant_id UUID NULL,
    quantity INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'reserved',
    reserved_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    released_at TIMESTAMPTZ NULL,
    fulfilled_at TIMESTAMPTZ NULL,
    CONSTRAINT inventory_reservations_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT inventory_reservations_order_item_fk FOREIGN KEY (tenant_id, store_id, order_item_id)
        REFERENCES public.order_items (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT inventory_reservations_inventory_fk FOREIGN KEY (tenant_id, store_id, inventory_item_id)
        REFERENCES public.inventory_items (tenant_id, store_id, id) ON DELETE CASCADE,
    CONSTRAINT inventory_reservations_order_item_unique UNIQUE (order_item_id),
    CONSTRAINT inventory_reservations_quantity_positive CHECK (quantity > 0),
    CONSTRAINT inventory_reservations_status_valid CHECK (status IN ('reserved', 'released', 'fulfilled'))
);

CREATE INDEX inventory_reservations_order_status_idx
    ON public.inventory_reservations (order_id, status);

-- Allow guest-initiated inventory movements and link reservation/release movements to orders.
ALTER TABLE public.inventory_movements
    ALTER COLUMN performed_by DROP NOT NULL,
    ADD COLUMN order_id UUID NULL,
    ADD COLUMN movement_type TEXT NOT NULL DEFAULT 'adjustment',
    ADD CONSTRAINT inventory_movements_order_fk FOREIGN KEY (tenant_id, store_id, order_id)
        REFERENCES public.orders (tenant_id, store_id, id) ON DELETE SET NULL (order_id),
    ADD CONSTRAINT inventory_movements_type_valid CHECK (movement_type IN ('adjustment', 'reserve', 'release', 'fulfill'));

CREATE INDEX inventory_movements_order_idx
    ON public.inventory_movements (order_id)
    WHERE order_id IS NOT NULL;

GRANT SELECT, INSERT, UPDATE ON public.store_order_sequences TO arbah_app;
GRANT SELECT, INSERT, UPDATE ON public.orders TO arbah_app;
GRANT SELECT, INSERT ON public.order_items, public.order_addresses, public.order_status_history TO arbah_app;
GRANT SELECT, INSERT, UPDATE ON public.inventory_reservations TO arbah_app;

ALTER TABLE public.store_order_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.store_order_sequences FORCE ROW LEVEL SECURITY;
CREATE POLICY store_order_sequences_tenant_isolation ON public.store_order_sequences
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

ALTER TABLE public.orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.orders FORCE ROW LEVEL SECURITY;
CREATE POLICY orders_tenant_isolation ON public.orders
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

ALTER TABLE public.order_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.order_items FORCE ROW LEVEL SECURITY;
CREATE POLICY order_items_tenant_isolation ON public.order_items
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

ALTER TABLE public.order_addresses ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.order_addresses FORCE ROW LEVEL SECURITY;
CREATE POLICY order_addresses_tenant_isolation ON public.order_addresses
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

ALTER TABLE public.order_status_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.order_status_history FORCE ROW LEVEL SECURITY;
CREATE POLICY order_status_history_tenant_isolation ON public.order_status_history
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

ALTER TABLE public.inventory_reservations ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.inventory_reservations FORCE ROW LEVEL SECURITY;
CREATE POLICY inventory_reservations_tenant_isolation ON public.inventory_reservations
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
DROP POLICY IF EXISTS inventory_reservations_tenant_isolation ON public.inventory_reservations;
ALTER TABLE IF EXISTS public.inventory_reservations NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.inventory_reservations DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS order_status_history_tenant_isolation ON public.order_status_history;
ALTER TABLE IF EXISTS public.order_status_history NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.order_status_history DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS order_addresses_tenant_isolation ON public.order_addresses;
ALTER TABLE IF EXISTS public.order_addresses NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.order_addresses DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS order_items_tenant_isolation ON public.order_items;
ALTER TABLE IF EXISTS public.order_items NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.order_items DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS orders_tenant_isolation ON public.orders;
ALTER TABLE IF EXISTS public.orders NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.orders DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS store_order_sequences_tenant_isolation ON public.store_order_sequences;
ALTER TABLE IF EXISTS public.store_order_sequences NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.store_order_sequences DISABLE ROW LEVEL SECURITY;

DROP INDEX IF EXISTS inventory_movements_order_idx;
ALTER TABLE public.inventory_movements
    DROP CONSTRAINT IF EXISTS inventory_movements_type_valid,
    DROP CONSTRAINT IF EXISTS inventory_movements_order_fk,
    DROP COLUMN IF EXISTS movement_type,
    DROP COLUMN IF EXISTS order_id;
DELETE FROM public.inventory_movements WHERE performed_by IS NULL;
ALTER TABLE public.inventory_movements
    ALTER COLUMN performed_by SET NOT NULL;

REVOKE ALL PRIVILEGES ON
    public.inventory_reservations,
    public.order_status_history,
    public.order_addresses,
    public.order_items,
    public.orders,
    public.store_order_sequences
FROM arbah_app;

DROP TABLE IF EXISTS public.inventory_reservations;
DROP TABLE IF EXISTS public.order_status_history;
DROP TABLE IF EXISTS public.order_addresses;
DROP TABLE IF EXISTS public.order_items;
DROP TABLE IF EXISTS public.orders;
DROP TABLE IF EXISTS public.store_order_sequences;
-- +goose StatementEnd
