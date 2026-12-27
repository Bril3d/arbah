-- +goose Up
-- +goose StatementBegin

-- Composite indexes tailored to store-scoped merchant analytics queries.
-- Existing indexes retained:
--   orders_store_created_idx (store_id, created_at DESC, id DESC)
--   orders_store_status_created_idx (store_id, order_status, created_at DESC, id DESC)

CREATE INDEX IF NOT EXISTS orders_store_payment_status_created_idx
    ON public.orders (store_id, payment_status, created_at DESC);

CREATE INDEX IF NOT EXISTS order_items_store_created_product_idx
    ON public.order_items (store_id, created_at DESC, order_id)
    INCLUDE (product_id, variant_id, quantity, line_subtotal, discount_amount);

CREATE INDEX IF NOT EXISTS payments_store_method_status_created_idx
    ON public.payments (store_id, payment_method, status, created_at DESC);

CREATE INDEX IF NOT EXISTS payments_store_order_status_idx
    ON public.payments (store_id, order_id, status)
    INCLUDE (amount, refunded_amount, payment_method);

CREATE INDEX IF NOT EXISTS inventory_items_store_tracked_avail_idx
    ON public.inventory_items (store_id, available_quantity ASC, product_id)
    WHERE track_inventory = TRUE;

CREATE INDEX IF NOT EXISTS order_status_history_store_created_idx
    ON public.order_status_history (store_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS payment_events_store_created_idx
    ON public.payment_events (store_id, created_at DESC, id DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS public.payment_events_store_created_idx;
DROP INDEX IF EXISTS public.order_status_history_store_created_idx;
DROP INDEX IF EXISTS public.inventory_items_store_tracked_avail_idx;
DROP INDEX IF EXISTS public.payments_store_order_status_idx;
DROP INDEX IF EXISTS public.payments_store_method_status_created_idx;
DROP INDEX IF EXISTS public.order_items_store_created_product_idx;
DROP INDEX IF EXISTS public.orders_store_payment_status_created_idx;

-- +goose StatementEnd
