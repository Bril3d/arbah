import { getLocaleBcp47, type SupportedLocale } from './config';

export function formatMoneyLocalized(
  amount: string | null | undefined,
  currency: string,
  locale: SupportedLocale = 'en',
): string {
  const num = Number(amount ?? '0');
  if (!Number.isFinite(num)) {
    return `${currency} ${amount ?? '0.00'}`;
  }
  try {
    return new Intl.NumberFormat(getLocaleBcp47(locale), {
      style: 'currency',
      currency: currency || 'USD',
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(num);
  } catch {
    return `${currency} ${num.toFixed(2)}`;
  }
}

export function formatNumberLocalized(
  value: number,
  locale: SupportedLocale = 'en',
  options?: Intl.NumberFormatOptions,
): string {
  if (!Number.isFinite(value)) return '0';
  try {
    return new Intl.NumberFormat(getLocaleBcp47(locale), options).format(value);
  } catch {
    return String(value);
  }
}

export function formatDateTimeLocalized(
  iso: string | null | undefined,
  timeZone = 'UTC',
  locale: SupportedLocale = 'en',
): string {
  if (!iso) return '—';
  try {
    return new Intl.DateTimeFormat(getLocaleBcp47(locale), {
      dateStyle: 'medium',
      timeStyle: 'short',
      timeZone: timeZone || 'UTC',
    }).format(new Date(iso));
  } catch {
    return new Date(iso).toISOString();
  }
}

export function formatDateShortLocalized(
  iso: string | null | undefined,
  timeZone = 'UTC',
  locale: SupportedLocale = 'en',
): string {
  if (!iso) return '—';
  try {
    return new Intl.DateTimeFormat(getLocaleBcp47(locale), {
      month: 'short',
      day: 'numeric',
      timeZone: timeZone || 'UTC',
    }).format(new Date(iso));
  } catch {
    return iso;
  }
}

export function formatRelativeTimeLocalized(
  iso: string | null | undefined,
  locale: SupportedLocale = 'en',
  nowMs: number = Date.now(),
): string {
  if (!iso) return '—';
  const target = new Date(iso).getTime();
  if (!Number.isFinite(target)) return '—';
  const diffSec = Math.round((target - nowMs) / 1000);
  const absSec = Math.abs(diffSec);
  try {
    const rtf = new Intl.RelativeTimeFormat(getLocaleBcp47(locale), { numeric: 'auto' });
    if (absSec < 60) return rtf.format(diffSec, 'second');
    if (absSec < 3600) return rtf.format(Math.round(diffSec / 60), 'minute');
    if (absSec < 86_400) return rtf.format(Math.round(diffSec / 3600), 'hour');
    return rtf.format(Math.round(diffSec / 86_400), 'day');
  } catch {
    return formatDateTimeLocalized(iso, 'UTC', locale);
  }
}
