-- +goose Up
-- +goose StatementBegin
CREATE TABLE public.plans (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    currency_code CHAR(3) NOT NULL DEFAULT 'TND',
    monthly_price_millimes BIGINT NOT NULL,
    annual_price_millimes BIGINT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT plans_id_format CHECK (id ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
    CONSTRAINT plans_name_not_blank CHECK (char_length(btrim(name)) > 0),
    CONSTRAINT plans_currency_iso CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT plans_monthly_non_negative CHECK (monthly_price_millimes >= 0),
    CONSTRAINT plans_annual_non_negative CHECK (annual_price_millimes >= 0)
);

-- Seed canonical launch plan identifiers (prices stored in exact integer millimes; zero floats).
-- Adjust rates here or via future admin billing tooling; client query params never override DB values.
INSERT INTO public.plans (id, name, description, currency_code, monthly_price_millimes, annual_price_millimes, sort_order, active)
VALUES
    ('starter', 'Starter', 'Single branded storefront with Cash on Delivery and multilingual catalog.', 'TND', 49000, 39000, 1, true),
    ('growth', 'Growth', 'Growing brands with First Delivery Group integration, COD ledger, and analytics.', 'TND', 99000, 79000, 2, true),
    ('business', 'Business', 'Multi-store merchants with custom verified domains and granular team roles.', 'TND', 199000, 159000, 3, true)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE public.tenant_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES public.tenants(id) ON DELETE RESTRICT,
    selected_plan_id TEXT NOT NULL REFERENCES public.plans(id) ON DELETE RESTRICT,
    selected_billing_interval TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending_activation',
    business_type TEXT NOT NULL,
    contact_phone TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_subscriptions_tenant_unique UNIQUE (tenant_id),
    CONSTRAINT tenant_subscriptions_billing_valid CHECK (selected_billing_interval IN ('monthly', 'annual')),
    CONSTRAINT tenant_subscriptions_status_valid CHECK (status IN ('pending_activation', 'active', 'past_due', 'cancelled')),
    CONSTRAINT tenant_subscriptions_business_type_valid CHECK (
        business_type IN (
            'fashion',
            'electronics',
            'food_groceries',
            'beauty_cosmetics',
            'home_living',
            'sports',
            'accessories',
            'automotive',
            'health_wellness',
            'gifts_handmade',
            'other'
        )
    ),
    CONSTRAINT tenant_subscriptions_phone_not_blank CHECK (char_length(btrim(contact_phone)) >= 8)
);

CREATE INDEX tenant_subscriptions_plan_idx ON public.tenant_subscriptions (selected_plan_id, status);

ALTER TABLE public.tenant_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.tenant_subscriptions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_subscriptions_tenant_isolation ON public.tenant_subscriptions
    FOR ALL
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

-- Platform plans are read-only for the runtime application role.
GRANT SELECT ON public.plans TO arbah_app;
GRANT SELECT, INSERT, UPDATE ON public.tenant_subscriptions TO arbah_app;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE ALL PRIVILEGES ON public.tenant_subscriptions FROM arbah_app;
REVOKE ALL PRIVILEGES ON public.plans FROM arbah_app;
DROP POLICY IF EXISTS tenant_subscriptions_tenant_isolation ON public.tenant_subscriptions;
ALTER TABLE IF EXISTS public.tenant_subscriptions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS public.tenant_subscriptions DISABLE ROW LEVEL SECURITY;
DROP TABLE IF EXISTS public.tenant_subscriptions;
DROP TABLE IF EXISTS public.plans;
-- +goose StatementEnd
