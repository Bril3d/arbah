-- +goose Up
-- +goose StatementBegin
-- Update launch plan prices from initial 3-tier placeholders to Arbah's final 4-tier
-- Tunisian SaaS pricing strategy (annual = 10x monthly, saving 2 months).
-- All monetary values use exact integer millimes (1 TND = 1,000 millimes).
-- Existing public.plans grants (read-only SELECT for arbah_app) and FORCE RLS on
-- public.tenant_subscriptions remain completely intact.

UPDATE public.plans
SET
    name = 'Starter',
    description = 'Start selling online with your first Tunisian storefront.',
    monthly_price_millimes = 29000,
    annual_price_millimes = 290000,
    sort_order = 1,
    active = true,
    updated_at = NOW()
WHERE id = 'starter';

UPDATE public.plans
SET
    name = 'Growth',
    description = 'Grow your business with custom domains, discounts, and sales analytics.',
    monthly_price_millimes = 59000,
    annual_price_millimes = 590000,
    sort_order = 2,
    active = true,
    updated_at = NOW()
WHERE id = 'growth';

INSERT INTO public.plans (
    id,
    name,
    description,
    currency_code,
    monthly_price_millimes,
    annual_price_millimes,
    sort_order,
    active
)
VALUES (
    'pro',
    'Pro',
    'Take full control with carrier integration, COD ledger, and operational workflows.',
    'TND',
    99000,
    990000,
    3,
    true
)
ON CONFLICT (id) DO UPDATE
SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    currency_code = EXCLUDED.currency_code,
    monthly_price_millimes = EXCLUDED.monthly_price_millimes,
    annual_price_millimes = EXCLUDED.annual_price_millimes,
    sort_order = EXCLUDED.sort_order,
    active = true,
    updated_at = NOW();

UPDATE public.plans
SET
    name = 'Business',
    description = 'Scale multiple brands with isolated storefronts and granular team access.',
    monthly_price_millimes = 179000,
    annual_price_millimes = 1790000,
    sort_order = 4,
    active = true,
    updated_at = NOW()
WHERE id = 'business';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE public.plans
SET
    description = 'Single branded storefront with Cash on Delivery and multilingual catalog.',
    monthly_price_millimes = 49000,
    annual_price_millimes = 39000,
    sort_order = 1,
    updated_at = NOW()
WHERE id = 'starter';

UPDATE public.plans
SET
    description = 'Growing brands with First Delivery Group integration, COD ledger, and analytics.',
    monthly_price_millimes = 99000,
    annual_price_millimes = 79000,
    sort_order = 2,
    updated_at = NOW()
WHERE id = 'growth';

UPDATE public.plans
SET
    description = 'Multi-store merchants with custom verified domains and granular team roles.',
    monthly_price_millimes = 199000,
    annual_price_millimes = 159000,
    sort_order = 3,
    updated_at = NOW()
WHERE id = 'business';

-- Safe rollback: only delete 'pro' if no tenant_subscriptions reference it; otherwise deactivate.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.tenant_subscriptions WHERE selected_plan_id = 'pro') THEN
        UPDATE public.plans SET active = false, updated_at = NOW() WHERE id = 'pro';
    ELSE
        DELETE FROM public.plans WHERE id = 'pro';
    END IF;
END
$$;
-- +goose StatementEnd
