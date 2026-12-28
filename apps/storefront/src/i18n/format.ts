import { getLocaleBcp47, type SupportedLocale } from './config';
import type { PublicProduct } from '@/lib/types';

export function formatMoneyLocalized(
  amountStr: string | null | undefined,
  currencyCode: string,
  locale: SupportedLocale = 'en',
): string {
  const num = Number(amountStr ?? '0');
  if (!Number.isFinite(num)) {
    return `${currencyCode} ${amountStr ?? '0.00'}`;
  }
  try {
    return new Intl.NumberFormat(getLocaleBcp47(locale), {
      style: 'currency',
      currency: currencyCode || 'USD',
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(num);
  } catch {
    return `${currencyCode} ${num.toFixed(2)}`;
  }
}

export function formatPriceRangeLocalized(
  product: PublicProduct,
  locale: SupportedLocale = 'en',
): string {
  const cur = product.currency_code;
  if (product.product_type === 'simple') {
    return formatMoneyLocalized(product.price, cur, locale);
  }
  if (product.min_price && product.max_price && product.min_price !== product.max_price) {
    return `${formatMoneyLocalized(product.min_price, cur, locale)} – ${formatMoneyLocalized(product.max_price, cur, locale)}`;
  }
  return formatMoneyLocalized(product.min_price ?? product.max_price ?? '0.00', cur, locale);
}

export function formatTimestampLocalized(
  iso: string,
  timeZone: string,
  locale: SupportedLocale = 'en',
): string {
  try {
    return new Intl.DateTimeFormat(getLocaleBcp47(locale), {
      dateStyle: 'medium',
      timeStyle: 'short',
      timeZone: timeZone || 'UTC',
    }).format(new Date(iso));
  } catch {
    return new Date(iso).toUTCString();
  }
}
