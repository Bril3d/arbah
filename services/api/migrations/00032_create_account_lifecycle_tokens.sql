-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.users
    ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ NULL;

CREATE TABLE IF NOT EXISTS public.account_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT account_tokens_purpose_valid CHECK (purpose IN ('email_verification', 'password_reset')),
    CONSTRAINT account_tokens_hash_hex CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT account_tokens_hash_unique UNIQUE (token_hash),
    CONSTRAINT account_tokens_expires_after_created CHECK (expires_at > created_at)
);

CREATE INDEX IF NOT EXISTS account_tokens_active_user_purpose_idx
    ON public.account_tokens (user_id, purpose, created_at DESC)
    WHERE consumed_at IS NULL AND revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS account_tokens_expiry_idx
    ON public.account_tokens (expires_at)
    WHERE consumed_at IS NULL;

CREATE INDEX IF NOT EXISTS account_tokens_user_purpose_created_idx
    ON public.account_tokens (user_id, purpose, created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.account_tokens TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE ALL PRIVILEGES ON public.account_tokens FROM arbah_app;
DROP TABLE IF EXISTS public.account_tokens;
ALTER TABLE public.users
    DROP COLUMN IF EXISTS email_verified_at;
-- +goose StatementEnd
