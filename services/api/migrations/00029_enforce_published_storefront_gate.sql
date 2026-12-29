-- +goose Up
-- +goose StatementBegin
-- Enforce explicit storefront publication at the database lookup boundary.
-- Public theme resolution now requires an explicitly published theme configuration
-- (stc.published_config IS NOT NULL) in addition to a verified domain and active
-- store/tenant. Authenticated draft preview continues to use
-- public.resolve_verified_store_by_domain (unchanged) + X-Theme-Preview-Token.
CREATE OR REPLACE FUNCTION public.resolve_published_store_theme_by_domain(p_domain TEXT)
RETURNS TABLE (
    store_id UUID,
    tenant_id UUID,
    store_name TEXT,
    store_slug TEXT,
    currency_code CHAR(3),
    time_zone TEXT,
    domain TEXT,
    theme_key TEXT,
    theme_version TEXT,
    published_revision INTEGER,
    published_at TIMESTAMPTZ,
    published_config JSONB,
    legacy_public_settings JSONB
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
        COALESCE(sts.active_theme_key, 'moto') AS theme_key,
        COALESCE(stc.theme_version, '1.0.0') AS theme_version,
        stc.published_revision AS published_revision,
        stc.published_at AS published_at,
        stc.published_config AS published_config,
        CASE
            WHEN jsonb_typeof(ss.settings -> 'public') = 'object' THEN ss.settings -> 'public'
            ELSE '{}'::jsonb
        END AS legacy_public_settings
    FROM normalized n
    INNER JOIN public.store_domains d
        ON d.domain = n.dom
    INNER JOIN public.stores s
        ON s.tenant_id = d.tenant_id AND s.id = d.store_id
    INNER JOIN public.tenants t
        ON t.id = s.tenant_id
    LEFT JOIN public.store_settings ss
        ON ss.tenant_id = s.tenant_id AND ss.store_id = s.id
    LEFT JOIN public.store_theme_selections sts
        ON sts.tenant_id = s.tenant_id AND sts.store_id = s.id
    INNER JOIN public.store_theme_configs stc
        ON stc.tenant_id = s.tenant_id
       AND stc.store_id = s.id
       AND stc.theme_key = COALESCE(sts.active_theme_key, 'moto')
       AND stc.published_config IS NOT NULL
    WHERE n.dom <> ''
      AND char_length(n.dom) <= 253
      AND n.dom ~ '^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$'
      AND n.dom !~ '\.[0-9]+$'
      AND d.verification_status = 'verified'
      AND s.status = 'active'
      AND t.status = 'active'
    LIMIT 1;
$$;

REVOKE ALL ON FUNCTION public.resolve_published_store_theme_by_domain(TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.resolve_published_store_theme_by_domain(TEXT) TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.resolve_published_store_theme_by_domain(p_domain TEXT)
RETURNS TABLE (
    store_id UUID,
    tenant_id UUID,
    store_name TEXT,
    store_slug TEXT,
    currency_code CHAR(3),
    time_zone TEXT,
    domain TEXT,
    theme_key TEXT,
    theme_version TEXT,
    published_revision INTEGER,
    published_at TIMESTAMPTZ,
    published_config JSONB,
    legacy_public_settings JSONB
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
        COALESCE(sts.active_theme_key, 'moto') AS theme_key,
        COALESCE(stc.theme_version, '1.0.0') AS theme_version,
        stc.published_revision AS published_revision,
        stc.published_at AS published_at,
        stc.published_config AS published_config,
        CASE
            WHEN jsonb_typeof(ss.settings -> 'public') = 'object' THEN ss.settings -> 'public'
            ELSE '{}'::jsonb
        END AS legacy_public_settings
    FROM normalized n
    INNER JOIN public.store_domains d
        ON d.domain = n.dom
    INNER JOIN public.stores s
        ON s.tenant_id = d.tenant_id AND s.id = d.store_id
    INNER JOIN public.tenants t
        ON t.id = s.tenant_id
    LEFT JOIN public.store_settings ss
        ON ss.tenant_id = s.tenant_id AND ss.store_id = s.id
    LEFT JOIN public.store_theme_selections sts
        ON sts.tenant_id = s.tenant_id AND sts.store_id = s.id
    LEFT JOIN public.store_theme_configs stc
        ON stc.tenant_id = s.tenant_id
       AND stc.store_id = s.id
       AND stc.theme_key = COALESCE(sts.active_theme_key, 'moto')
       AND stc.published_config IS NOT NULL
    WHERE n.dom <> ''
      AND char_length(n.dom) <= 253
      AND n.dom ~ '^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$'
      AND n.dom !~ '\.[0-9]+$'
      AND d.verification_status = 'verified'
      AND s.status = 'active'
      AND t.status = 'active'
    LIMIT 1;
$$;

REVOKE ALL ON FUNCTION public.resolve_published_store_theme_by_domain(TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.resolve_published_store_theme_by_domain(TEXT) TO arbah_app;
-- +goose StatementEnd
