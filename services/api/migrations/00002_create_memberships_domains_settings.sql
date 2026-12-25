-- +goose Up
-- +goose StatementBegin
CREATE TABLE store_memberships (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_memberships_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES stores(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_memberships_role_valid CHECK (role IN ('owner', 'admin', 'staff')),
    CONSTRAINT store_memberships_store_user_unique UNIQUE (store_id, user_id)
);

CREATE INDEX store_memberships_tenant_user_idx ON store_memberships (tenant_id, user_id);
CREATE INDEX store_memberships_user_id_idx ON store_memberships (user_id);

CREATE TABLE store_domains (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    store_id UUID NOT NULL,
    domain TEXT NOT NULL,
    verification_status TEXT NOT NULL DEFAULT 'pending',
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_domains_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES stores(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_domains_domain_normalized CHECK (
        domain = lower(btrim(domain))
        AND char_length(domain) > 0
        AND domain ~ '^[a-z0-9.-]+$'
        AND domain NOT LIKE '.%'
        AND domain NOT LIKE '%.'
        AND domain NOT LIKE '%..%'
    ),
    CONSTRAINT store_domains_verification_status_valid CHECK (
        verification_status IN ('pending', 'verified', 'failed')
    ),
    CONSTRAINT store_domains_domain_unique UNIQUE (domain)
);

CREATE UNIQUE INDEX store_domains_one_primary_per_store_idx
    ON store_domains (store_id)
    WHERE is_primary = TRUE;
CREATE INDEX store_domains_tenant_store_idx ON store_domains (tenant_id, store_id);

CREATE TABLE store_settings (
    store_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT store_settings_store_fk FOREIGN KEY (tenant_id, store_id)
        REFERENCES stores(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT store_settings_object_check CHECK (jsonb_typeof(settings) = 'object')
);

CREATE INDEX store_settings_tenant_id_idx ON store_settings (tenant_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON store_memberships, store_domains, store_settings TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE ALL PRIVILEGES ON store_memberships, store_domains, store_settings FROM arbah_app;
DROP TABLE IF EXISTS store_settings;
DROP TABLE IF EXISTS store_domains;
DROP TABLE IF EXISTS store_memberships;
-- +goose StatementEnd
