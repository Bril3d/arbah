-- +goose Up
-- +goose StatementBegin
-- Narrowly scoped read-only lookup returning only the authenticated user's own
-- store memberships and minimal store/tenant workspace metadata for store selection.
-- Strictly fails closed when p_user_id is NULL and never exposes credentials,
-- private store settings, domain verification tokens, or other users' memberships.
CREATE OR REPLACE FUNCTION public.list_user_stores(p_user_id UUID)
RETURNS TABLE (
    store_id UUID,
    tenant_id UUID,
    tenant_name TEXT,
    tenant_slug TEXT,
    store_name TEXT,
    store_slug TEXT,
    store_status TEXT,
    tenant_status TEXT,
    currency_code CHAR(3),
    time_zone TEXT,
    role TEXT,
    created_at TIMESTAMPTZ
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT
        s.id AS store_id,
        t.id AS tenant_id,
        t.name AS tenant_name,
        t.slug AS tenant_slug,
        s.name AS store_name,
        s.slug AS store_slug,
        s.status AS store_status,
        t.status AS tenant_status,
        s.currency_code AS currency_code,
        s.time_zone AS time_zone,
        sm.role AS role,
        sm.created_at AS created_at
    FROM public.store_memberships sm
    INNER JOIN public.stores s
        ON s.tenant_id = sm.tenant_id AND s.id = sm.store_id
    INNER JOIN public.tenants t
        ON t.id = sm.tenant_id
    WHERE p_user_id IS NOT NULL
      AND sm.user_id = p_user_id
    ORDER BY t.name ASC, s.name ASC, s.id ASC;
$$;

REVOKE ALL ON FUNCTION public.list_user_stores(UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.list_user_stores(UUID) TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE EXECUTE ON FUNCTION public.list_user_stores(UUID) FROM arbah_app;
DROP FUNCTION IF EXISTS public.list_user_stores(UUID);
-- +goose StatementEnd
