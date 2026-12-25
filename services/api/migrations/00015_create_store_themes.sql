-- +goose Up
-- +goose StatementBegin
CREATE TABLE public.store_theme_selections (
    store_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    active_theme_key TEXT NOT NULL DEFAULT 'moto',
    revision INTEGER NOT NULL DEFAULT 1,
    switched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    CONSTRAINT store_theme_selections_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_theme_selections_key_valid CHECK (active_theme_key IN ('moto', 'atelier', 'maison')),
    CONSTRAINT store_theme_selections_revision_positive CHECK (revision >= 1)
);

CREATE INDEX store_theme_selections_tenant_idx
    ON public.store_theme_selections (tenant_id);

CREATE TABLE public.store_theme_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    theme_key TEXT NOT NULL,
    theme_version TEXT NOT NULL,
    draft_config JSONB NOT NULL,
    published_config JSONB NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    published_revision INTEGER NULL,
    published_at TIMESTAMPTZ NULL,
    published_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    updated_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_theme_configs_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_theme_configs_store_theme_unique UNIQUE (store_id, theme_key),
    CONSTRAINT store_theme_configs_key_valid CHECK (theme_key IN ('moto', 'atelier', 'maison')),
    CONSTRAINT store_theme_configs_version_semver CHECK (theme_version ~ '^[0-9]+\.[0-9]+\.[0-9]+$'),
    CONSTRAINT store_theme_configs_draft_object CHECK (jsonb_typeof(draft_config) = 'object'),
    CONSTRAINT store_theme_configs_published_object CHECK (published_config IS NULL OR jsonb_typeof(published_config) = 'object'),
    CONSTRAINT store_theme_configs_revision_positive CHECK (revision >= 1),
    CONSTRAINT store_theme_configs_pub_revision_positive CHECK (published_revision IS NULL OR published_revision >= 1)
);

CREATE INDEX store_theme_configs_tenant_store_idx
    ON public.store_theme_configs (tenant_id, store_id);

CREATE TABLE public.store_theme_preview_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    user_id UUID NOT NULL REFERENCES public.users (id) ON DELETE CASCADE,
    theme_key TEXT NOT NULL,
    exchange_code_hash TEXT NOT NULL,
    preview_token_hash TEXT NULL,
    code_expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_theme_preview_sessions_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_theme_preview_sessions_key_valid CHECK (theme_key IN ('moto', 'atelier', 'maison')),
    CONSTRAINT store_theme_preview_sessions_code_hash_hex CHECK (exchange_code_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT store_theme_preview_sessions_token_hash_hex CHECK (preview_token_hash IS NULL OR preview_token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT store_theme_preview_sessions_code_unique UNIQUE (exchange_code_hash),
    CONSTRAINT store_theme_preview_sessions_token_unique UNIQUE (preview_token_hash),
    CONSTRAINT store_theme_preview_sessions_exp_check CHECK (expires_at > created_at),
    CONSTRAINT store_theme_preview_sessions_code_exp_check CHECK (code_expires_at > created_at)
);

CREATE INDEX store_theme_preview_store_user_idx
    ON public.store_theme_preview_sessions (store_id, user_id, expires_at);

GRANT SELECT, INSERT, UPDATE, DELETE ON
    public.store_theme_selections,
    public.store_theme_configs,
    public.store_theme_preview_sessions
TO arbah_app;

ALTER TABLE public.store_theme_selections ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.store_theme_selections FORCE ROW LEVEL SECURITY;
CREATE POLICY store_theme_selections_tenant_isolation ON public.store_theme_selections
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

ALTER TABLE public.store_theme_configs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.store_theme_configs FORCE ROW LEVEL SECURITY;
CREATE POLICY store_theme_configs_tenant_isolation ON public.store_theme_configs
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

ALTER TABLE public.store_theme_preview_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.store_theme_preview_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY store_theme_preview_sessions_tenant_isolation ON public.store_theme_preview_sessions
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

-- Narrowly scoped read-only lookup for public storefront published theme resolution.
-- Strictly projects published_config (never draft_config) for verified, active stores.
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

-- +goose Down
-- +goose StatementBegin
REVOKE EXECUTE ON FUNCTION public.resolve_published_store_theme_by_domain(TEXT) FROM arbah_app;
DROP FUNCTION IF EXISTS public.resolve_published_store_theme_by_domain(TEXT);

DROP POLICY IF EXISTS store_theme_preview_sessions_tenant_isolation ON public.store_theme_preview_sessions;
ALTER TABLE IF EXISTS public.store_theme_preview_sessions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.store_theme_preview_sessions DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS store_theme_configs_tenant_isolation ON public.store_theme_configs;
ALTER TABLE IF EXISTS public.store_theme_configs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.store_theme_configs DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS store_theme_selections_tenant_isolation ON public.store_theme_selections;
ALTER TABLE IF EXISTS public.store_theme_selections NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.store_theme_selections DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON
    public.store_theme_preview_sessions,
    public.store_theme_configs,
    public.store_theme_selections
FROM arbah_app;

DROP TABLE IF EXISTS public.store_theme_preview_sessions;
DROP TABLE IF EXISTS public.store_theme_configs;
DROP TABLE IF EXISTS public.store_theme_selections;
-- +goose StatementEnd
