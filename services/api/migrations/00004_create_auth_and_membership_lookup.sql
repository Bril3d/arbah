-- +goose Up
-- +goose StatementBegin
CREATE TABLE user_credentials (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT user_credentials_password_hash_not_blank CHECK (char_length(password_hash) > 0)
);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_activity_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    CONSTRAINT sessions_token_hash_hex CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT sessions_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT sessions_expires_after_created CHECK (expires_at > created_at)
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_active_user_idx ON sessions (user_id, expires_at) WHERE revoked_at IS NULL;

GRANT SELECT, INSERT, UPDATE, DELETE ON user_credentials, sessions TO arbah_app;

-- Allow an authenticated platform user (app.current_user_id set, no active tenant/store context)
-- to read only their own store_memberships rows for pre-tenant store authorization.
-- Whenever app.current_tenant_id or app.current_store_id is set, this policy evaluates to FALSE
-- and only store_memberships_tenant_isolation applies.
CREATE POLICY store_memberships_self_lookup ON store_memberships
    FOR SELECT
    USING (
        NULLIF(current_setting('app.current_tenant_id', true), '') IS NULL
        AND NULLIF(current_setting('app.current_store_id', true), '') IS NULL
        AND user_id = NULLIF(current_setting('app.current_user_id', true), '')::uuid
    );
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP POLICY IF EXISTS store_memberships_self_lookup ON store_memberships;
REVOKE ALL PRIVILEGES ON sessions, user_credentials FROM arbah_app;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS user_credentials;
-- +goose StatementEnd
