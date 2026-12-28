import { useState } from 'react';
import { createTranslator } from '@/i18n';
import { buildLocalizedPathname, type SupportedLocale } from '@/i18n/config';
import { formatMoneyLocalized } from '@/i18n/format';
import type { ApiErrorPayload, Cart, PublicShippingMethod } from '@/lib/types';

interface Props {
  initialCart: Cart | null;
  storeCurrency: string;
  locale?: SupportedLocale;
  defaultLocale?: SupportedLocale;
}

const COMMON_COUNTRIES = [
  { code: 'TN', label: 'Tunisia (TN)' },
  { code: 'FR', label: 'France (FR)' },
  { code: 'US', label: 'United States (US)' },
  { code: 'CA', label: 'Canada (CA)' },
  { code: 'GB', label: 'United Kingdom (GB)' },
  { code: 'DE', label: 'Germany (DE)' },
  { code: 'AE', label: 'United Arab Emirates (AE)' },
  { code: 'SA', label: 'Saudi Arabia (SA)' },
  { code: 'AU', label: 'Australia (AU)' },
];

function emitCartCount(cart: Cart | null) {
  window.dispatchEvent(
    new CustomEvent('arbah:cart-updated', {
      detail: { itemCount: cart ? cart.item_count : 0 },
    }),
  );
}

export default function CartIsland({
  initialCart,
  storeCurrency,
  locale = 'en',
  defaultLocale = 'en',
}: Props) {
  const t = createTranslator(locale);
  const formatMoney = (amount: string | null | undefined, currency: string) =>
    formatMoneyLocalized(amount, currency, locale);
  const href = (path: string) => buildLocalizedPathname(path, locale, defaultLocale);

  const [cart, setCart] = useState<Cart | null>(initialCart);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [couponCode, setCouponCode] = useState('');
  const [countryCode, setCountryCode] = useState(
    initialCart?.estimated_destination?.country_code ?? (storeCurrency === 'TND' ? 'TN' : 'US'),
  );
  const [regionCode, setRegionCode] = useState(
    initialCart?.estimated_destination?.region_code ?? '',
  );
  const [postalCode, setPostalCode] = useState(
    initialCart?.estimated_destination?.postal_code ?? '',
  );
  const [shippingZoneName, setShippingZoneName] = useState<string | null>(null);
  const [shippingMethods, setShippingMethods] = useState<PublicShippingMethod[]>([]);

  const cur = cart?.currency_code ?? storeCurrency;

  async function mutateCart(
    key: string,
    url: string,
    method: 'PATCH' | 'DELETE' | 'POST',
    body?: Record<string, unknown>,
  ) {
    setBusyKey(key);
    setErrorMsg(null);
    try {
      const resp = await fetch(url, {
        method,
        credentials: 'same-origin',
        headers: body ? { 'Content-Type': 'application/json' } : undefined,
        body: body ? JSON.stringify(body) : undefined,
      });
      const data = (await resp.json().catch(() => ({}))) as {
        cart?: Cart;
        zone?: { id: string; name: string } | null;
        shipping_methods?: PublicShippingMethod[];
      } & ApiErrorPayload;

      if (!resp.ok || !data.cart) {
        setErrorMsg(data.error?.message ?? t('cart.updateError'));
        return;
      }
      setCart(data.cart);
      emitCartCount(data.cart);
      if (data.zone !== undefined) {
        setShippingZoneName(data.zone ? data.zone.name : null);
      }
      if (Array.isArray(data.shipping_methods)) {
        setShippingMethods(data.shipping_methods);
      }
    } catch {
      setErrorMsg(t('cart.connectionError'));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleEstimateShipping(e?: React.SyntheticEvent, chosenMethodId?: string) {
    e?.preventDefault();
    await mutateCart('shipping', '/api/storefront/public/cart/shipping-estimate', 'POST', {
      country_code: countryCode.trim().toUpperCase(),
      region_code: regionCode.trim(),
      postal_code: postalCode.trim(),
      shipping_method_id: chosenMethodId ?? undefined,
    });
  }

  async function handleApplyDiscount(e: React.SyntheticEvent) {
    e.preventDefault();
    const cleaned = couponCode.trim();
    if (!cleaned) return;
    await mutateCart('discount', '/api/storefront/public/cart/discounts', 'POST', {
      code: cleaned,
    });
  }

  if (!cart || cart.items.length === 0) {
    return (
      <div className="bg-surface border border-hairline p-10 sm:p-14 text-center space-y-5 card-radius">
        <h1 className="font-display text-3xl sm:text-4xl font-bold text-ink">{t('cart.emptyTitle')}</h1>
        <p className="text-sm text-ink-muted max-w-md mx-auto">
          {t('cart.emptyDescription')}
        </p>
        <div>
          <a
            href={href('/products')}
            className="inline-block bg-accent text-accent-ink px-6 py-3 text-sm font-semibold control-radius hover:opacity-90 transition-opacity"
          >
            {t('common.browseCatalog')}
          </a>
        </div>
      </div>
    );
  }

  const hasUnavailableItems = cart.items.some((item) => !item.available);

  return (
    <div className="space-y-8">
      <div className="border-b border-hairline pb-5 flex flex-wrap items-baseline justify-between gap-4">
        <div>
          <h1 className="font-display text-3xl sm:text-4xl font-bold tracking-tight text-ink">
            {t('cart.title')}
          </h1>
          <p className="text-sm text-ink-muted mt-1 tabular-nums">
            {cart.item_count} {cart.item_count === 1 ? t('cart.itemSingular') : t('cart.itemPlural')} · {cur}
          </p>
        </div>

        <button
          type="button"
          disabled={busyKey !== null}
          onClick={() => mutateCart('clear', '/api/storefront/public/cart', 'DELETE')}
          className="text-xs font-medium text-ink-muted hover:text-danger underline underline-offset-4 cursor-pointer disabled:opacity-40"
        >
          {t('cart.clearCart')}
        </button>
      </div>

      {errorMsg && (
        <div role="alert" className="border border-danger/30 bg-danger/5 text-danger text-sm p-4 control-radius">
          {errorMsg}
        </div>
      )}

      {cart.discount_feedback && (
        <div role="status" className="border border-highlight/40 bg-muted p-4 text-sm text-ink control-radius">
          {t('cart.discountNotice')}: {cart.discount_feedback}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-10 items-start">
        <div className="lg:col-span-8 space-y-4">
          {cart.items.map((item) => {
            const optionList = item.variant_options
              ? Object.entries(item.variant_options).map(([k, v]) => `${k}: ${v}`).join(', ')
              : null;
            const maxQty =
              typeof item.available_quantity === 'number' && item.available_quantity > 0
                ? Math.min(item.available_quantity, 99)
                : 99;

            return (
              <div
                key={item.id}
                className="bg-surface border border-hairline p-5 sm:p-6 flex flex-col sm:flex-row gap-5 justify-between card-radius"
              >
                <div className="space-y-1.5 min-w-0">
                  <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                    <a
                      href={href(`/products/${encodeURIComponent(item.product_slug)}`)}
                      className="font-display text-lg font-semibold text-ink hover:underline underline-offset-4"
                    >
                      {item.name}
                    </a>
                    <span className="font-mono-code text-xs text-ink-muted">
                      {t('product.sku')}: <bdi dir="ltr">{item.sku}</bdi>
                    </span>
                  </div>

                  {optionList && <div className="text-xs text-ink-muted">{optionList}</div>}

                  <div className="flex flex-wrap items-center gap-3 text-xs tabular-nums pt-1">
                    <span className="font-medium text-ink">
                      {formatMoney(item.unit_price, item.currency_code)} {t('cart.each')}
                    </span>
                    {item.price_changed && (
                      <span className="px-2 py-0.5 bg-muted border border-hairline text-ink">
                        {t('cart.priceUpdated', {
                          price: formatMoney(item.added_unit_price, item.currency_code),
                        })}
                      </span>
                    )}
                    {!item.available && (
                      <span className="px-2 py-0.5 bg-danger/10 border border-danger/30 text-danger font-medium">
                        {item.unavailable_reason === 'insufficient_stock'
                          ? t('cart.insufficientStock')
                          : t('cart.currentlyUnavailable')}
                      </span>
                    )}
                  </div>
                </div>

                <div className="flex sm:flex-col items-center sm:items-end justify-between gap-3 shrink-0">
                  <div className="text-base font-semibold tabular-nums text-ink">
                    {formatMoney(item.line_subtotal, item.currency_code)}
                  </div>

                  <div className="flex items-center gap-3">
                    <div className="flex items-center border border-hairline bg-canvas control-radius">
                      <button
                        type="button"
                        disabled={busyKey !== null || item.quantity <= 1}
                        onClick={() =>
                          mutateCart(`qty-${item.id}`, `/api/storefront/public/cart/items/${item.id}`, 'PATCH', {
                            quantity: item.quantity - 1,
                          })
                        }
                        aria-label={t('cart.decreaseQty', { name: item.name })}
                        className="w-8 h-8 flex items-center justify-center text-ink hover:bg-muted disabled:opacity-40 cursor-pointer"
                      >
                        −
                      </button>
                      <span className="w-8 text-center text-xs font-medium tabular-nums">
                        {item.quantity}
                      </span>
                      <button
                        type="button"
                        disabled={busyKey !== null || item.quantity >= maxQty}
                        onClick={() =>
                          mutateCart(`qty-${item.id}`, `/api/storefront/public/cart/items/${item.id}`, 'PATCH', {
                            quantity: item.quantity + 1,
                          })
                        }
                        aria-label={t('cart.increaseQty', { name: item.name })}
                        className="w-8 h-8 flex items-center justify-center text-ink hover:bg-muted disabled:opacity-40 cursor-pointer"
                      >
                        +
                      </button>
                    </div>

                    <button
                      type="button"
                      disabled={busyKey !== null}
                      onClick={() =>
                        mutateCart(`rm-${item.id}`, `/api/storefront/public/cart/items/${item.id}`, 'DELETE')
                      }
                      className="text-xs text-ink-muted hover:text-danger underline underline-offset-4 cursor-pointer disabled:opacity-40"
                    >
                      {t('cart.remove')}
                    </button>
                  </div>
                </div>
              </div>
            );
          })}
        </div>

        <aside className="lg:col-span-4 space-y-6">
          <div className="bg-surface border border-hairline p-6 space-y-5 card-radius">
            <h2 className="font-display text-xl font-bold text-ink border-b border-hairline pb-3">
              {t('cart.orderSummary')}
            </h2>

            <form onSubmit={handleApplyDiscount} className="space-y-2">
              <label htmlFor="cart-coupon" className="block text-xs font-medium text-ink-muted">
                {t('cart.discountCode')}
              </label>
              <div className="flex gap-2">
                <input
                  id="cart-coupon"
                  type="text"
                  dir="ltr"
                  value={couponCode}
                  onChange={(e) => setCouponCode(e.target.value)}
                  placeholder={t('cart.enterCode')}
                  className="flex-1 h-10 px-3 bg-canvas border border-hairline text-sm text-ink uppercase control-radius"
                />
                <button
                  type="submit"
                  disabled={busyKey !== null || !couponCode.trim()}
                  className="px-4 h-10 border border-ink bg-surface text-xs font-semibold text-ink hover:bg-muted disabled:opacity-40 control-radius cursor-pointer"
                >
                  {t('cart.apply')}
                </button>
              </div>
              {cart.applied_discount_code && (
                <div className="flex items-center justify-between text-xs pt-1">
                  <span className="font-medium text-success">
                    {t('cart.codeActive', { code: cart.applied_discount_code })}
                  </span>
                  <button
                    type="button"
                    disabled={busyKey !== null}
                    onClick={() => mutateCart('rm-disc', '/api/storefront/public/cart/discounts', 'DELETE')}
                    className="text-ink-muted hover:text-danger underline cursor-pointer"
                  >
                    {t('cart.remove')}
                  </button>
                </div>
              )}
            </form>

            <form onSubmit={(e) => handleEstimateShipping(e)} className="space-y-3 pt-3 border-t border-hairline">
              <div className="text-xs font-medium text-ink-muted">{t('cart.estimateShippingTax')}</div>
              <div className="grid grid-cols-1 gap-2">
                <select
                  aria-label={t('cart.country')}
                  value={COMMON_COUNTRIES.some((c) => c.code === countryCode) ? countryCode : 'CUSTOM'}
                  onChange={(e) => {
                    if (e.target.value !== 'CUSTOM') {
                      setCountryCode(e.target.value);
                    }
                  }}
                  className="h-9 px-2.5 bg-canvas border border-hairline text-xs text-ink control-radius"
                >
                  {COMMON_COUNTRIES.map((c) => (
                    <option key={c.code} value={c.code}>{c.label}</option>
                  ))}
                  <option value="CUSTOM">{t('cart.otherCountryCode')}</option>
                </select>
                <div className="grid grid-cols-3 gap-2">
                  <input
                    type="text"
                    maxLength={2}
                    dir="ltr"
                    value={countryCode}
                    onChange={(e) => setCountryCode(e.target.value.toUpperCase())}
                    aria-label={t('cart.countryCodeLabel')}
                    placeholder="TN"
                    className="h-9 px-2.5 bg-canvas border border-hairline text-xs uppercase text-ink control-radius"
                  />
                  <input
                    type="text"
                    value={regionCode}
                    onChange={(e) => setRegionCode(e.target.value)}
                    aria-label={t('cart.regionLabel')}
                    placeholder={t('cart.regionPlaceholder')}
                    className="h-9 px-2.5 bg-canvas border border-hairline text-xs text-ink control-radius"
                  />
                  <input
                    type="text"
                    dir="ltr"
                    value={postalCode}
                    onChange={(e) => setPostalCode(e.target.value)}
                    aria-label={t('cart.postalLabel')}
                    placeholder={t('cart.postalPlaceholder')}
                    className="h-9 px-2.5 bg-canvas border border-hairline text-xs text-ink control-radius"
                  />
                </div>
              </div>
              <button
                type="submit"
                disabled={busyKey !== null || countryCode.trim().length !== 2}
                className="w-full h-9 border border-hairline bg-canvas hover:border-ink text-xs font-semibold text-ink control-radius cursor-pointer disabled:opacity-40"
              >
                {busyKey === 'shipping' ? t('cart.calculating') : t('cart.estimateShipping')}
              </button>

              {shippingMethods.length > 0 && (
                <div className="space-y-1.5 pt-1">
                  {shippingZoneName && (
                    <div className="text-xs text-ink-muted">{t('cart.zoneLabel', { zone: shippingZoneName })}</div>
                  )}
                  {shippingMethods.map((m) => (
                    <button
                      key={m.id}
                      type="button"
                      disabled={busyKey !== null}
                      onClick={() => handleEstimateShipping(undefined, m.id)}
                      className={`w-full text-start p-2.5 border text-xs flex items-center justify-between control-radius cursor-pointer ${
                        cart.estimated_shipping_method_id === m.id
                          ? 'border-accent bg-muted font-medium'
                          : 'border-hairline bg-canvas hover:border-ink'
                      }`}
                    >
                      <span>{m.name}</span>
                      <span className="tabular-nums">
                        {formatMoney(m.estimated_cost ?? m.base_price, m.currency_code)}
                      </span>
                    </button>
                  ))}
                </div>
              )}
            </form>

            <dl className="space-y-2.5 pt-4 border-t border-hairline text-sm tabular-nums">
              <div className="flex justify-between">
                <dt className="text-ink-muted">{t('cart.subtotal')}</dt>
                <dd className="font-medium text-ink">{formatMoney(cart.subtotal, cur)}</dd>
              </div>
              {Number(cart.discount_total) > 0 && (
                <div className="flex justify-between text-success">
                  <dt>{t('cart.discounts')}</dt>
                  <dd>−{formatMoney(cart.discount_total, cur)}</dd>
                </div>
              )}
              <div className="flex justify-between">
                <dt className="text-ink-muted">
                  {t('cart.shipping')}{cart.pricing?.shipping_method_name ? ` (${cart.pricing.shipping_method_name})` : ''}
                </dt>
                <dd className="text-ink">
                  {cart.estimated_shipping_method_id || Number(cart.shipping_total) > 0
                    ? formatMoney(cart.shipping_total, cur)
                    : t('cart.calculatedAtCheckout')}
                </dd>
              </div>
              <div className="flex justify-between">
                <dt className="text-ink-muted">
                  {cart.tax_inclusive ? t('cart.includedTax') : t('cart.estimatedTax')}
                </dt>
                <dd className="text-ink">{formatMoney(cart.tax_total, cur)}</dd>
              </div>
              <div className="flex justify-between pt-3 border-t border-hairline text-base font-semibold text-ink">
                <dt>{t('cart.estimatedTotal')}</dt>
                <dd>{formatMoney(cart.grand_total, cur)}</dd>
              </div>
            </dl>

            <a
              href={href('/checkout')}
              aria-disabled={hasUnavailableItems}
              className={`block w-full text-center py-3 px-6 text-sm font-semibold control-radius transition-opacity ${
                hasUnavailableItems
                  ? 'bg-muted text-ink-muted pointer-events-none'
                  : 'bg-accent text-accent-ink hover:opacity-90'
              }`}
            >
              {hasUnavailableItems ? t('cart.resolveUnavailable') : t('cart.proceedToCheckout')}
            </a>
          </div>
        </aside>
      </div>
    </div>
  );
}
