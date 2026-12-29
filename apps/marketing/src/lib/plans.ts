import type { BillingInterval, Locale, PlanId } from './site-config';

/**
 * Canonical fallback plan definitions matching services/api/migrations/00028_update_plans_four_tier_pricing.sql.
 * Runtime pages hydrate live prices from GET /api/v1/plans; translations hold localized labels only,
 * never independently editable price amounts.
 *
 * All monetary figures are stored in exact integer millimes (1 TND = 1,000 millimes).
 */
export interface CanonicalPlanPrice {
  id: PlanId;
  name: string;
  currencyCode: 'TND';
  monthlyPriceMillimes: number;
  annualPriceMillimes: number;
  sortOrder: number;
  featured?: boolean;
}

export const CANONICAL_PLANS: readonly CanonicalPlanPrice[] = [
  {
    id: 'starter',
    name: 'Starter',
    currencyCode: 'TND',
    monthlyPriceMillimes: 29_000,
    annualPriceMillimes: 290_000,
    sortOrder: 1,
  },
  {
    id: 'growth',
    name: 'Growth',
    currencyCode: 'TND',
    monthlyPriceMillimes: 59_000,
    annualPriceMillimes: 590_000,
    sortOrder: 2,
    featured: true,
  },
  {
    id: 'pro',
    name: 'Pro',
    currencyCode: 'TND',
    monthlyPriceMillimes: 99_000,
    annualPriceMillimes: 990_000,
    sortOrder: 3,
  },
  {
    id: 'business',
    name: 'Business',
    currencyCode: 'TND',
    monthlyPriceMillimes: 179_000,
    annualPriceMillimes: 1_790_000,
    sortOrder: 4,
  },
] as const;

export function getCanonicalPlan(id: string | null | undefined): CanonicalPlanPrice {
  return CANONICAL_PLANS.find((p) => p.id === id) ?? CANONICAL_PLANS[0]!;
}

/** Exact integer savings when paying annual instead of 12 monthly payments. */
export function annualSavingsMillimes(plan: CanonicalPlanPrice): number {
  return Math.max(0, plan.monthlyPriceMillimes * 12 - plan.annualPriceMillimes);
}

/** Secondary monthly-equivalent figure for display under the actual annual charge. */
export function monthlyEquivalentTND(plan: CanonicalPlanPrice): string {
  const equiv = plan.annualPriceMillimes / 12 / 1000;
  return equiv.toFixed(2);
}

/** Formats whole-dinar or millime amounts cleanly using Western digits across EN/FR/AR for pricing clarity. */
export function formatWholeTND(millimes: number, locale: Locale): string {
  const dinars = Math.round(millimes / 1000);
  if (locale === 'fr') {
    return dinars.toLocaleString('fr-TN').replace(/\u202f|\u00a0/g, ' ');
  }
  return dinars.toLocaleString('en-US');
}

export function formatChargeAmount(plan: CanonicalPlanPrice, billing: BillingInterval, locale: Locale): string {
  const millimes = billing === 'annual' ? plan.annualPriceMillimes : plan.monthlyPriceMillimes;
  return formatWholeTND(millimes, locale);
}
