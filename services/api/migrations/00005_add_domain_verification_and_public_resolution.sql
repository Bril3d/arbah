-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.store_domains
    ADD COLUMN IF NOT EXISTS verification_token_hash TEXT,
    ADD COLUMN IF NOT EXISTS verification_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ;

ALTER TABLE public.store_domains
    ADD CONSTRAINT store_domains_verification_token_hash_format
        CHECK (verification_token_hash IS NULL OR verification_token_hash ~ '^[0-9a-f]{64}$'),
    ADD CONSTRAINT store_domains_verification_challenge_pair
        CHECK ((verification_token_hash IS NULL) = (verification_expires_at IS NULL));

CREATE INDEX IF NOT EXISTS store_domains_verified_domain_idx
    ON public.store_domains (domain)
    WHERE verification_status = 'verified';

-- Narrowly scoped read-only lookup for public storefront host resolution.
-- Leaves FORCE ROW LEVEL SECURITY enabled on tenants, stores, store_domains,
-- and store_settings while exposing only active, verified public metadata for
-- a single exact normalized hostname.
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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE EXECUTE ON FUNCTION public.resolve_verified_store_by_domain(TEXT) FROM arbah_app;
DROP FUNCTION IF EXISTS public.resolve_verified_store_by_domain(TEXT);

DROP INDEX IF EXISTS public.store_domains_verified_domain_idx;

ALTER TABLE public.store_domains
    DROP CONSTRAINT IF EXISTS store_domains_verification_challenge_pair,
    DROP CONSTRAINT IF EXISTS store_domains_verification_token_hash_format,
    DROP COLUMN IF EXISTS verified_at,
    DROP COLUMN IF EXISTS verification_expires_at,
    DROP COLUMN IF EXISTS verification_token_hash;
-- +goose StatementEnd
