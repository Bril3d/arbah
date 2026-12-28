import { useState } from 'react';
import { createTranslator } from '@/i18n';
import { buildLocalizedPathname, type SupportedLocale } from '@/i18n/config';
import type { ApiErrorPayload, PublicOrder } from '@/lib/types';

interface Props {
  initialOrderNumber?: string;
  locale?: SupportedLocale;
  defaultLocale?: SupportedLocale;
}

export default function OrderLookupIsland({
  initialOrderNumber = '',
  locale = 'en',
  defaultLocale = 'en',
}: Props) {
  const t = createTranslator(locale);
  const [orderNumber, setOrderNumber] = useState(initialOrderNumber);
  const [accessToken, setAccessToken] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  async function handleLookup(e: React.SyntheticEvent) {
    e.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setErrorMsg(null);

    try {
      const resp = await fetch('/api/storefront/public/orders/lookup', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          order_number: orderNumber.trim().toUpperCase(),
          access_token: accessToken.trim(),
        }),
      });
      const data = (await resp.json().catch(() => ({}))) as {
        order?: PublicOrder;
      } & ApiErrorPayload;

      if (!resp.ok || !data.order) {
        setErrorMsg(
          resp.status === 429
            ? t('order.tooManyAttempts')
            : t('order.notFound'),
        );
        setSubmitting(false);
        return;
      }

      const target = buildLocalizedPathname(
        `/orders/${encodeURIComponent(data.order.order_number)}`,
        locale,
        defaultLocale,
      );
      window.location.assign(target);
    } catch {
      setErrorMsg(t('order.lookupNetworkError'));
      setSubmitting(false);
    }
  }

  return (
    <form onSubmit={handleLookup} className="bg-surface border border-hairline p-6 sm:p-8 space-y-5 max-w-lg card-radius">
      {errorMsg && (
        <div role="alert" className="border border-danger/30 bg-danger/5 text-danger text-sm p-3.5 control-radius">
          {errorMsg}
        </div>
      )}

      <div className="space-y-1">
        <label htmlFor="lookup-num" className="block text-xs font-medium text-ink-muted">
          {t('order.orderNumber')} *
        </label>
        <input
          id="lookup-num"
          required
          type="text"
          dir="ltr"
          value={orderNumber}
          onChange={(e) => setOrderNumber(e.target.value)}
          placeholder="ORD-000001"
          className="w-full h-10 px-3 bg-canvas border border-hairline text-sm uppercase tabular-nums text-ink control-radius"
        />
      </div>

      <div className="space-y-1">
        <label htmlFor="lookup-token" className="block text-xs font-medium text-ink-muted">
          {t('order.accessToken')} *
        </label>
        <input
          id="lookup-token"
          required
          type="password"
          dir="ltr"
          autoComplete="off"
          value={accessToken}
          onChange={(e) => setAccessToken(e.target.value)}
          placeholder={t('order.accessTokenPlaceholder')}
          className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
        />
      </div>

      <button
        type="submit"
        disabled={submitting}
        className="w-full bg-accent text-accent-ink py-3 px-5 text-sm font-semibold control-radius hover:opacity-90 disabled:opacity-50 cursor-pointer"
      >
        {submitting ? t('order.checkingOrder') : t('order.findOrder')}
      </button>
    </form>
  );
}
