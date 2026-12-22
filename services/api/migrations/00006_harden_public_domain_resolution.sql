-- +goose Up
-- +goose StatementBegin
-- Ensure unprivileged roles cannot create shadowing objects in public or inherit
-- execute access on future functions created by the migration owner by default.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;

-- Harden resolve_verified_store_by_domain:
-- 1. Pin search_path strictly to pg_catalog, pg_temp (no public schema in search_path; pg_temp last).
-- 2. Enforce strict DNS hostname format and length validation inside SQL as defense in depth.
-- 3. Schema-qualify all referenced tables and keep query strictly parameterized & read-only.
CREATE OR REPLACE FUNCTION public.resolve_verified_store_by_domain(p_domain TEXT)
RETURNS TABLE (
    store_id UUID,
    tenant_id UUID,
    store_name TEXT,
    store_slug TEXT,
    currency_code CHAR(3),
    time_zone TEXT,
    domain TEXT,
    public_settings JSONB
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    WITH normalized AS (
        SELECT lower(regexp_replace(btrim(p_domain), '\.$', '')) AS dom
        WHERE p_domain IS NOT NULL
    )
    SELECT
        s.id AS store_id,
        s.tenant_id AS tenant_id,
        s.name AS store_name,
        s.slug AS store_slug,
        s.currency_code AS currency_code,
        s.time_zone AS time_zone,
        d.domain AS domain,
        CASE
            WHEN jsonb_typeof(ss.settings -> 'public') = 'object' THEN ss.settings -> 'public'
            ELSE '{}'::jsonb
        END AS public_settings
    FROM normalized n
    INNER JOIN public.store_domains d
        ON d.domain = n.dom
    INNER JOIN public.stores s
        ON s.tenant_id = d.tenant_id AND s.id = d.store_id
    INNER JOIN public.tenants t
        ON t.id = s.tenant_id
    LEFT JOIN public.store_settings ss
        ON ss.tenant_id = s.tenant_id AND ss.store_id = s.id
    WHERE n.dom <> ''
      AND char_length(n.dom) <= 253
      AND n.dom ~ '^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$'
      AND n.dom !~ '\.[0-9]+$'
      AND d.verification_status = 'verified'
      AND s.status = 'active'
      AND t.status = 'active'
    LIMIT 1;
$$;

REVOKE ALL ON FUNCTION public.resolve_verified_store_by_domain(TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.resolve_verified_store_by_domain(TEXT) TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.resolve_verified_store_by_domain(p_domain TEXT)
RETURNS TABLE (
    store_id UUID,
    tenant_id UUID,
    store_name TEXT,
    store_slug TEXT,
    currency_code CHAR(3),
    time_zone TEXT,
    domain TEXT,
    public_settings JSONB
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT
        s.id AS store_id,
        s.tenant_id AS tenant_id,
        s.name AS store_name,
        s.slug AS store_slug,
        s.currency_code AS currency_code,
        s.time_zone AS time_zone,
        d.domain AS domain,
        CASE
            WHEN jsonb_typeof(ss.settings -> 'public') = 'object' THEN ss.settings -> 'public'
            ELSE '{}'::jsonb
        END AS public_settings
    FROM public.store_domains d
    INNER JOIN public.stores s
        ON s.tenant_id = d.tenant_id AND s.id = d.store_id
    INNER JOIN public.tenants t
        ON t.id = s.tenant_id
    LEFT JOIN public.store_settings ss
        ON ss.tenant_id = s.tenant_id AND ss.store_id = s.id
    WHERE p_domain IS NOT NULL
      AND char_length(btrim(p_domain)) > 0
      AND d.domain = lower(btrim(p_domain))
      AND d.verification_status = 'verified'
      AND s.status = 'active'
      AND t.status = 'active'
    LIMIT 1;
$$;

REVOKE ALL ON FUNCTION public.resolve_verified_store_by_domain(TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.resolve_verified_store_by_domain(TEXT) TO arbah_app;

ALTER DEFAULT PRIVILEGES GRANT EXECUTE ON FUNCTIONS TO PUBLIC;
-- +goose StatementEnd
