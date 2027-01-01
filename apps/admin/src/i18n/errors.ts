import { ApiError } from '@/lib/api-client';
import type { SupportedLocale } from './config';

export type TranslateFn = (key: string, params?: Record<string, string | number>) => string;

/**
 * Stable backend `error.code` values mapped under `common.apiErrors.<code>`.
 * Keep in sync with Go API handlers and `common.ts` across en/fr/ar.
 */
export const KNOWN_API_ERROR_CODES = new Set([
  'invalid_credentials',
  'unauthenticated',
  'unauthorized',
  'forbidden',
  'not_found',
  'store_not_found',
  'conflict',
  'revision_conflict',
  'idempotency_conflict',
  'email_exists',
  'invalid_input',
  'invalid_json',
  'invalid_host',
  'invalid_store_id',
  'invalid_plan',
  'invalid_token',
  'invalid_content',
  'invalid_signature',
  'invalid_cart_token',
  'already_verified',
  'cooldown_active',
  'rate_limited',
  'csrf_failed',
  'csrf_bootstrap_failed',
  'csrf_missing',
  'service_busy',
  'payload_too_large',
  'network_error',
  'internal_error',
  'insufficient_stock',
  'invalid_transition',
  'invalid_payment_transition',
  'amount_mismatch',
  'discount_invalid',
  'discount_usage_exceeded',
  'dns_mismatch',
  'dns_verification_failed',
  'dns_verification_unavailable',
  'shipping_unavailable',
  'payment_method_unavailable',
  'unsupported_provider',
  'missing_product_weight',
  'cart_expired',
  'cart_required',
  'empty_cart',
  'api_error',
]);

/**
 * Codes whose backend message carries actionable non-sensitive diagnostic detail
 * (e.g. which DNS TXT record was missing) that should be preserved when present.
 */
const DIAGNOSTIC_DETAIL_CODES = new Set(['dns_mismatch', 'dns_verification_failed']);

/**
 * Centralizes API error localization by preferring stable backend `error.code`
 * mappings over arbitrary raw English message strings.
 *
 * Security & contract notes:
 * - Never exposes raw internal details for unknown 5xx errors.
 * - Falls back gracefully to a localized HTTP-status message or caller fallback key.
 */
export function localizeApiError(
  err: unknown,
  t: TranslateFn,
  fallbackKey = 'common.errors.generic',
  options?: { locale?: SupportedLocale },
): string {
  if (err instanceof ApiError) {
    const code = err.code?.trim().toLowerCase();

    if (code && DIAGNOSTIC_DETAIL_CODES.has(code)) {
      const detail = err.message?.trim();
      const base = t(`common.apiErrors.${code}`);
      if (detail && detail.toLowerCase() !== base.toLowerCase()) {
        return detail;
      }
      if (base !== `common.apiErrors.${code}`) return base;
    }

    if (code === 'conflict' && options?.locale === 'en' && err.message?.trim()) {
      return err.message.trim();
    }

    if (code && KNOWN_API_ERROR_CODES.has(code)) {
      const key = `common.apiErrors.${code}`;
      const translated = t(key);
      if (translated !== key) return translated;
    }

    if (err.status === 401) return t('common.apiErrors.unauthenticated');
    if (err.status === 403) return t('common.errors.forbidden');
    if (err.status === 404) return t('common.errors.notFound');
    if (err.status === 409) return t('common.errors.conflict');
    if (err.status === 413) return t('common.apiErrors.payload_too_large');
    if (err.status === 429) return t('common.apiErrors.rate_limited');
    if (err.status === 503) return t('common.apiErrors.service_busy');
    if (err.status >= 500) return t('common.apiErrors.internal_error');
  }

  return t(fallbackKey);
}
