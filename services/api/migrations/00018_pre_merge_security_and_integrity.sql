-- +goose Up
-- +goose StatementBegin

-- ============================================================================
-- AUD-002: Store invitations (replaces direct email-based membership lookup)
-- Eliminates platform email enumeration and unconsented membership attachment.
-- ============================================================================
CREATE TABLE public.store_invitations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    email TEXT NOT NULL,
    role TEXT NOT NULL,
    token_hash TEXT NOT NULL,
    created_by UUID NOT NULL REFERENCES public.users (id) ON DELETE RESTRICT,
    expires_at TIMESTAMPTZ NOT NULL,
    accepted_at TIMESTAMPTZ NULL,
    accepted_by UUID NULL REFERENCES public.users (id) ON DELETE SET NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_invitations_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES public.stores (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_invitations_email_normalized CHECK (
        email = lower(btrim(email)) AND char_length(email) > 3 AND position('@' IN email) > 1
    ),
    CONSTRAINT store_invitations_role_valid CHECK (role IN ('owner', 'admin', 'staff')),
    CONSTRAINT store_invitations_token_hash_hex CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT store_invitations_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT store_invitations_expires_after_created CHECK (expires_at > created_at)
);

CREATE UNIQUE INDEX store_invitations_pending_store_email_unique
    ON public.store_invitations (store_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE INDEX store_invitations_store_created_idx
    ON public.store_invitations (store_id, created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.store_invitations TO arbah_app;

ALTER TABLE public.store_invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.store_invitations FORCE ROW LEVEL SECURITY;

CREATE POLICY store_invitations_tenant_isolation ON public.store_invitations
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

-- Narrowly scoped invitation acceptance helper.
-- Verifies token hash, expiration, non-revoked/non-accepted state, server-side
-- user email match, and active tenant/store before creating membership.
CREATE OR REPLACE FUNCTION public.accept_store_invitation(
    p_token_hash TEXT,
    p_user_id UUID,
    p_now TIMESTAMPTZ DEFAULT NOW()
)
RETURNS TABLE (
    invitation_id UUID,
    tenant_id UUID,
    store_id UUID,
    role TEXT
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_user_email TEXT;
    v_inv RECORD;
    v_tenant_status TEXT;
    v_store_status TEXT;
BEGIN
    IF p_token_hash IS NULL OR p_token_hash !~ '^[0-9a-f]{64}$' OR p_user_id IS NULL THEN
        RETURN;
    END IF;

    SELECT lower(btrim(u.email))
    INTO v_user_email
    FROM public.users u
    WHERE u.id = p_user_id;

    IF v_user_email IS NULL THEN
        RETURN;
    END IF;

    SELECT i.id, i.tenant_id, i.store_id, i.email, i.role, i.expires_at, i.accepted_at, i.revoked_at
    INTO v_inv
    FROM public.store_invitations i
    WHERE i.token_hash = p_token_hash
    FOR UPDATE;

    IF NOT FOUND THEN
        RETURN;
    END IF;

    IF v_inv.accepted_at IS NOT NULL OR v_inv.revoked_at IS NOT NULL OR v_inv.expires_at <= p_now THEN
        RETURN;
    END IF;

    IF lower(btrim(v_inv.email)) <> v_user_email THEN
        RETURN;
    END IF;

    SELECT t.status, s.status
    INTO v_tenant_status, v_store_status
    FROM public.stores s
    INNER JOIN public.tenants t ON t.id = s.tenant_id
    WHERE s.tenant_id = v_inv.tenant_id AND s.id = v_inv.store_id
    FOR SHARE;

    IF NOT FOUND OR v_tenant_status <> 'active' OR v_store_status <> 'active' THEN
        RETURN;
    END IF;

    INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role)
    VALUES (v_inv.tenant_id, v_inv.store_id, p_user_id, v_inv.role)
    ON CONFLICT ON CONSTRAINT store_memberships_store_user_unique DO NOTHING;

    UPDATE public.store_invitations AS si
    SET accepted_at = p_now,
        accepted_by = p_user_id
    WHERE si.id = v_inv.id;

    invitation_id := v_inv.id;
    tenant_id := v_inv.tenant_id;
    store_id := v_inv.store_id;
    role := v_inv.role;
    RETURN NEXT;
END;
$$;

REVOKE ALL ON FUNCTION public.accept_store_invitation(TEXT, UUID, TIMESTAMPTZ) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.accept_store_invitation(TEXT, UUID, TIMESTAMPTZ) TO arbah_app;

-- ============================================================================
-- AUD-004: Partial unique index on verified domains (blocks domain squatting)
-- Unverified claims are scoped per store; only verified ownership is globally unique.
-- ============================================================================
ALTER TABLE public.store_domains DROP CONSTRAINT IF EXISTS store_domains_domain_unique;

CREATE UNIQUE INDEX store_domains_verified_domain_unique
    ON public.store_domains (domain)
    WHERE verification_status = 'verified';

CREATE UNIQUE INDEX store_domains_store_domain_unique
    ON public.store_domains (store_id, domain);

-- Narrow status check exposing no tenant_id or store_id.
CREATE OR REPLACE FUNCTION public.is_domain_verified(p_domain TEXT)
RETURNS BOOLEAN
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM public.store_domains sd
        WHERE sd.domain = lower(btrim(p_domain))
          AND sd.verification_status = 'verified'
    );
$$;

REVOKE ALL ON FUNCTION public.is_domain_verified(TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.is_domain_verified(TEXT) TO arbah_app;

-- ============================================================================
-- AUD-005: Narrow status helper for verifying active tenant & store state
-- ============================================================================
CREATE OR REPLACE FUNCTION public.get_store_access_status(p_tenant_id UUID, p_store_id UUID)
RETURNS TABLE (
    tenant_status TEXT,
    store_status TEXT
)
LANGUAGE SQL
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT t.status, s.status
    FROM public.stores s
    INNER JOIN public.tenants t ON t.id = s.tenant_id
    WHERE s.tenant_id = p_tenant_id
      AND s.id = p_store_id
    LIMIT 1;
$$;

REVOKE ALL ON FUNCTION public.get_store_access_status(UUID, UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.get_store_access_status(UUID, UUID) TO arbah_app;

-- ============================================================================
-- AUD-014: Track payments requiring refund after late paid webhook on cancelled order
-- ============================================================================
ALTER TABLE public.payments
    ADD COLUMN IF NOT EXISTS refund_required BOOLEAN NOT NULL DEFAULT FALSE;

-- ============================================================================
-- AUD-019: Track reserved_quantity before/after on inventory_movements so
-- quantity_before/quantity_after consistently represent stock_quantity.
-- ============================================================================
ALTER TABLE public.inventory_movements
    ADD COLUMN IF NOT EXISTS reserved_before INTEGER NULL,
    ADD COLUMN IF NOT EXISTS reserved_after INTEGER NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.inventory_movements
    DROP COLUMN IF EXISTS reserved_after,
    DROP COLUMN IF EXISTS reserved_before;

ALTER TABLE public.payments
    DROP COLUMN IF EXISTS refund_required;

REVOKE EXECUTE ON FUNCTION public.get_store_access_status(UUID, UUID) FROM arbah_app;
DROP FUNCTION IF EXISTS public.get_store_access_status(UUID, UUID);

REVOKE EXECUTE ON FUNCTION public.is_domain_verified(TEXT) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION public.is_domain_verified(TEXT) FROM arbah_app;
DROP FUNCTION IF EXISTS public.is_domain_verified(TEXT);

DROP INDEX IF EXISTS public.store_domains_store_domain_unique;
DROP INDEX IF EXISTS public.store_domains_verified_domain_unique;

-- Note: Down migration restores global constraint only if no duplicate pending rows exist.
ALTER TABLE public.store_domains
    ADD CONSTRAINT store_domains_domain_unique UNIQUE (domain);

REVOKE EXECUTE ON FUNCTION public.accept_store_invitation(TEXT, UUID, TIMESTAMPTZ) FROM arbah_app;
DROP FUNCTION IF EXISTS public.accept_store_invitation(TEXT, UUID, TIMESTAMPTZ);

DROP POLICY IF EXISTS store_invitations_tenant_isolation ON public.store_invitations;
ALTER TABLE IF EXISTS public.store_invitations NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.store_invitations DISABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON public.store_invitations FROM arbah_app;
DROP TABLE IF EXISTS public.store_invitations;
-- +goose StatementEnd
