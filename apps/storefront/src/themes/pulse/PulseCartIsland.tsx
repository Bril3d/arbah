import { COMMON_COUNTRIES, useCartFlow } from '@/components/commerce/useCartFlow';
import { createTranslator } from '@/i18n';
import type { SupportedLocale } from '@/i18n/config';
import { formatMoneyLocalized } from '@/i18n/format';
import type { Cart } from '@/lib/types';
import { resolvePulseProductImage } from './demo-media';

interface Props {
  initialCart: Cart | null;
  storeCurrency: string;
  locale?: SupportedLocale;
}

export default function PulseCartIsland({ initialCart, storeCurrency, locale = 'en' }: Props) {
  const t = createTranslator(locale);
  const formatMoney = (amount: string | null | undefined, currency: string) =>
    formatMoneyLocalized(amount, currency, locale);
  void t;
  const defaultCountry = storeCurrency === 'TND' ? 'TN' : 'US';
  const {
    cart,
    cur,
    busyKey,
    errorMsg,
    couponCode,
    setCouponCode,
    countryCode,
    setCountryCode,
    regionCode,
    setRegionCode,
    postalCode,
    setPostalCode,
    shippingZoneName,
    shippingMethods,
    mutateCart,
    handleEstimateShipping,
    handleApplyDiscount,
  } = useCartFlow(initialCart, storeCurrency, defaultCountry);

  if (!cart || cart.items.length === 0) {
    return (
      <div className="bg-header text-header-ink border border-ink p-10 sm:p-16 text-center space-y-6">
        <span className="inline-block bg-accent text-accent-ink px-2.5 py-1 text-[10px] font-black uppercase tracking-[0.16em]">
          Bag Empty
        </span>
        <h1 className="font-display text-5xl sm:text-6xl font-black uppercase leading-[0.9] tracking-tight">
          Nothing in your bag yet
        </h1>
        <p className="text-sm text-header-ink/75 max-w-md mx-auto leading-relaxed">
          Explore the latest drop to add pieces and preview live server-calculated shipping, discounts, and tax.
        </p>
        <div className="pt-2">
          <a
            href="/products"
            className="inline-flex items-center gap-3 bg-accent text-accent-ink px-7 py-3.5 text-xs font-black uppercase tracking-[0.16em] hover:opacity-90 transition-opacity"
          >
            <span>Shop the drop</span>
            <span aria-hidden="true">→</span>
          </a>
        </div>
      </div>
    );
  }

  const hasUnavailableItems = cart.items.some((item) => !item.available);

  return (
    <div className="space-y-8">
      {/* Bold condensed header */}
      <div className="border-b-2 border-ink pb-5 flex flex-wrap items-end justify-between gap-4">
        <div className="space-y-1">
          <div className="flex items-center gap-3">
            <h1 className="font-display text-4xl sm:text-6xl font-black uppercase leading-[0.9] tracking-tight text-ink">
              Your bag
            </h1>
            <span className="bg-header text-accent px-2.5 py-1 text-xs font-black uppercase tracking-wider tabular-nums">
              {cart.item_count} {cart.item_count === 1 ? 'item' : 'items'}
            </span>
          </div>
          <p className="text-xs font-bold uppercase tracking-[0.12em] text-ink-muted">
            Prices verified server-side · {cur}
          </p>
        </div>

        <div className="flex items-center gap-4">
          <a
            href="/products"
            className="text-xs font-bold uppercase tracking-[0.12em] text-ink underline underline-offset-4 hover:opacity-70"
          >
            Continue shopping
          </a>
          <button
            type="button"
            disabled={busyKey !== null}
            onClick={() => mutateCart('clear', '/api/storefront/public/cart', 'DELETE')}
            className="text-xs font-bold uppercase tracking-[0.12em] text-ink-muted hover:text-danger underline underline-offset-4 cursor-pointer disabled:opacity-40"
          >
            Clear bag
          </button>
        </div>
      </div>

      {errorMsg && (
        <div role="alert" className="border border-danger bg-danger/5 text-danger text-xs font-semibold p-4">
          {errorMsg}
        </div>
      )}

      {cart.discount_feedback && (
        <div role="status" className="border border-ink bg-accent/25 p-4 text-xs font-semibold text-ink">
          Discount notice: {cart.discount_feedback}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-10 items-start">
        {/* Line items */}
        <div className="lg:col-span-8 divide-y divide-hairline border-t border-b border-hairline">
          {cart.items.map((item) => {
            const optionList = item.variant_options
              ? Object.entries(item.variant_options)
                  .map(([k, v]) => `${k}: ${v}`)
                  .join(' / ')
              : null;
            const maxQty =
              typeof item.available_quantity === 'number' && item.available_quantity > 0
                ? Math.min(item.available_quantity, 99)
                : 99;

            return (
              <article key={item.id} className="py-5 sm:py-6 flex gap-4 sm:gap-6 items-start">
                <a
                  href={`/products/${encodeURIComponent(item.product_slug)}`}
                  className="w-20 sm:w-28 aspect-[3/4] shrink-0 bg-muted border border-hairline overflow-hidden block"
                >
                  {(() => {
                    const thumbSrc =
                      item.image_url ||
                      resolvePulseProductImage({
                        name: item.name,
                        slug: item.product_slug,
                        image_url: item.image_url,
                      })?.src ||
                      null;
                    return thumbSrc ? (
                      <img
                        src={thumbSrc}
                        alt={item.name}
                        className="w-full h-full object-cover object-top"
                      />
                    ) : (
                      <div className="w-full h-full flex items-center justify-center p-2 text-center text-[10px] font-black uppercase tracking-wider text-ink-muted bg-muted">
                        {item.name.slice(0, 12)}
                      </div>
                    );
                  })()}
                </a>

                <div className="flex-1 min-w-0 flex flex-col justify-between gap-4 self-stretch">
                  <div className="flex flex-col sm:flex-row sm:items-start justify-between gap-2">
                    <div className="space-y-1 min-w-0">
                      <a
                        href={`/products/${encodeURIComponent(item.product_slug)}`}
                        className="font-display text-xl sm:text-2xl font-black uppercase leading-tight text-ink hover:underline block"
                      >
                        {item.name}
                      </a>
                      {optionList && (
                        <div className="text-[11px] font-bold uppercase tracking-[0.08em] text-ink-muted">
                          {optionList}
                        </div>
                      )}
                      <div className="flex flex-wrap items-center gap-2 text-[11px] pt-0.5">
                        <span className="font-mono-code text-ink-muted">{item.sku}</span>
                        <span className="text-ink-muted">·</span>
                        <span className="font-semibold text-ink tabular-nums">
                          {formatMoney(item.unit_price, item.currency_code)} ea
                        </span>
                      </div>
                      {item.price_changed && (
                        <span className="inline-block bg-accent/40 border border-ink/20 px-2 py-0.5 text-[10px] font-bold text-ink">
                          Price updated (was {formatMoney(item.added_unit_price, item.currency_code)})
                        </span>
                      )}
                      {!item.available && (
                        <span className="inline-block bg-danger text-white px-2 py-0.5 text-[10px] font-black uppercase">
                          {item.unavailable_reason === 'insufficient_stock'
                            ? 'Insufficient stock'
                            : 'Currently unavailable'}
                        </span>
                      )}
                    </div>

                    <div className="font-display text-2xl font-black tabular-nums text-ink shrink-0">
                      {formatMoney(item.line_subtotal, item.currency_code)}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-3 pt-2">
                    <div className="flex items-center border border-ink bg-canvas">
                      <button
                        type="button"
                        disabled={busyKey !== null || item.quantity <= 1}
                        onClick={() =>
                          mutateCart(`qty-${item.id}`, `/api/storefront/public/cart/items/${item.id}`, 'PATCH', {
                            quantity: item.quantity - 1,
                          })
                        }
                        aria-label={`Decrease quantity of ${item.name}`}
                        className="w-9 h-9 flex items-center justify-center text-ink font-bold hover:bg-muted disabled:opacity-35 cursor-pointer"
                      >
                        −
                      </button>
                      <span className="w-9 text-center text-xs font-black tabular-nums">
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
                        aria-label={`Increase quantity of ${item.name}`}
                        className="w-9 h-9 flex items-center justify-center text-ink font-bold hover:bg-muted disabled:opacity-35 cursor-pointer"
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
                      className="text-[11px] font-bold uppercase tracking-[0.1em] text-ink-muted hover:text-danger underline underline-offset-4 cursor-pointer disabled:opacity-40"
                    >
                      Remove
                    </button>
                  </div>
                </div>
              </article>
            );
          })}
        </div>

        {/* Sticky Void Black Order Summary */}
        <aside className="lg:col-span-4 lg:sticky lg:top-28 bg-header text-header-ink p-6 sm:p-7 space-y-6 border border-ink">
          <h2 className="font-display text-2xl font-black uppercase tracking-tight border-b border-white/15 pb-3 text-header-ink">
            Order summary
          </h2>

          {/* Promo code */}
          <form onSubmit={handleApplyDiscount} className="space-y-2">
            <label htmlFor="pulse-cart-coupon" className="block text-[10px] font-bold uppercase tracking-[0.14em] text-header-ink/70">
              Promo code
            </label>
            <div className="flex">
              <input
                id="pulse-cart-coupon"
                type="text"
                value={couponCode}
                onChange={(e) => setCouponCode(e.target.value)}
                placeholder="ENTER CODE"
                className="flex-1 min-w-0 h-10 px-3 bg-white/10 border border-white/25 text-xs uppercase text-header-ink placeholder:text-header-ink/40 focus:outline-none focus:border-accent"
              />
              <button
                type="submit"
                disabled={busyKey !== null || !couponCode.trim()}
                className="px-4 h-10 bg-accent text-accent-ink text-[11px] font-black uppercase tracking-[0.12em] disabled:opacity-40 cursor-pointer hover:opacity-90"
              >
                Apply
              </button>
            </div>
            {cart.applied_discount_code && (
              <div className="flex items-center justify-between text-xs pt-1">
                <span className="font-bold text-accent uppercase">
                  Active: {cart.applied_discount_code}
                </span>
                <button
                  type="button"
                  disabled={busyKey !== null}
                  onClick={() => mutateCart('rm-disc', '/api/storefront/public/cart/discounts', 'DELETE')}
                  className="text-header-ink/70 hover:text-header-ink underline cursor-pointer text-[11px]"
                >
                  Remove
                </button>
              </div>
            )}
          </form>

          {/* Collapsible shipping estimator */}
          <details className="border-t border-white/15 pt-4 group">
            <summary className="flex items-center justify-between cursor-pointer list-none text-[10px] font-bold uppercase tracking-[0.14em] text-header-ink/80">
              <span>Estimate shipping & tax</span>
              <span className="text-accent font-black group-open:hidden">+</span>
              <span className="text-accent font-black hidden group-open:inline">−</span>
            </summary>

            <form onSubmit={(e) => handleEstimateShipping(e)} className="space-y-2.5 pt-3">
              <select
                aria-label="Country"
                value={COMMON_COUNTRIES.some((c) => c.code === countryCode) ? countryCode : 'CUSTOM'}
                onChange={(e) => {
                  if (e.target.value !== 'CUSTOM') setCountryCode(e.target.value);
                }}
                className="w-full h-9 px-2.5 bg-header border border-white/25 text-xs text-header-ink focus:outline-none focus:border-accent"
              >
                {COMMON_COUNTRIES.map((c) => (
                  <option key={c.code} value={c.code}>{c.label}</option>
                ))}
                <option value="CUSTOM">Other 2-letter ISO code</option>
              </select>
              <div className="grid grid-cols-3 gap-2">
                <input
                  type="text"
                  maxLength={2}
                  value={countryCode}
                  onChange={(e) => setCountryCode(e.target.value.toUpperCase())}
                  aria-label="2-letter country code"
                  placeholder="ISO"
                  className="h-9 px-2 bg-white/10 border border-white/25 text-xs uppercase text-header-ink focus:outline-none focus:border-accent"
                />
                <input
                  type="text"
                  value={regionCode}
                  onChange={(e) => setRegionCode(e.target.value)}
                  aria-label="State or region"
                  placeholder="Region"
                  className="h-9 px-2 bg-white/10 border border-white/25 text-xs text-header-ink placeholder:text-header-ink/40 focus:outline-none focus:border-accent"
                />
                <input
                  type="text"
                  value={postalCode}
                  onChange={(e) => setPostalCode(e.target.value)}
                  aria-label="Postal code"
                  placeholder="Postal"
                  className="h-9 px-2 bg-white/10 border border-white/25 text-xs text-header-ink placeholder:text-header-ink/40 focus:outline-none focus:border-accent"
                />
              </div>
              <button
                type="submit"
                disabled={busyKey !== null || countryCode.trim().length !== 2}
                className="w-full h-9 border border-white/30 text-[11px] font-bold uppercase tracking-[0.12em] text-header-ink hover:border-accent hover:text-accent cursor-pointer disabled:opacity-40"
              >
                {busyKey === 'shipping' ? 'Calculating...' : 'Calculate'}
              </button>

              {shippingMethods.length > 0 && (
                <div className="space-y-1.5 pt-1">
                  {shippingZoneName && (
                    <div className="text-[11px] text-header-ink/60">Zone: {shippingZoneName}</div>
                  )}
                  {shippingMethods.map((m) => (
                    <button
                      key={m.id}
                      type="button"
                      disabled={busyKey !== null}
                      onClick={() => handleEstimateShipping(undefined, m.id)}
                      className={`w-full text-start p-2.5 border text-xs flex items-center justify-between cursor-pointer ${
                        cart.estimated_shipping_method_id === m.id
                          ? 'border-accent bg-accent/15 text-header-ink font-bold'
                          : 'border-white/20 text-header-ink/85 hover:border-white/50'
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
          </details>

          {/* Totals */}
          <dl className="space-y-2.5 pt-4 border-t border-white/15 text-sm tabular-nums">
            <div className="flex justify-between">
              <dt className="text-header-ink/70">Subtotal</dt>
              <dd className="font-semibold text-header-ink">{formatMoney(cart.subtotal, cur)}</dd>
            </div>
            {Number(cart.discount_total) > 0 && (
              <div className="flex justify-between text-accent">
                <dt>Discount</dt>
                <dd>−{formatMoney(cart.discount_total, cur)}</dd>
              </div>
            )}
            <div className="flex justify-between">
              <dt className="text-header-ink/70">
                Shipping{cart.pricing?.shipping_method_name ? ` (${cart.pricing.shipping_method_name})` : ''}
              </dt>
              <dd className="text-header-ink">
                {cart.estimated_shipping_method_id || Number(cart.shipping_total) > 0
                  ? formatMoney(cart.shipping_total, cur)
                  : 'At checkout'}
              </dd>
            </div>
            <div className="flex justify-between">
              <dt className="text-header-ink/70">
                {cart.tax_inclusive ? 'Included tax' : 'Tax'}
              </dt>
              <dd className="text-header-ink">{formatMoney(cart.tax_total, cur)}</dd>
            </div>
            <div className="flex justify-between items-baseline pt-4 border-t border-white/20">
              <dt className="text-xs font-black uppercase tracking-[0.14em] text-header-ink">Estimated total</dt>
              <dd className="font-display text-3xl font-black text-accent leading-none">
                {formatMoney(cart.grand_total, cur)}
              </dd>
            </div>
          </dl>

          <a
            href="/checkout"
            aria-disabled={hasUnavailableItems}
            className={`w-full inline-flex items-center justify-center gap-2.5 py-3.5 px-6 text-xs font-black uppercase tracking-[0.16em] transition-opacity ${
              hasUnavailableItems
                ? 'bg-white/15 text-header-ink/50 pointer-events-none'
                : 'bg-accent text-accent-ink hover:opacity-90'
            }`}
          >
            <span>{hasUnavailableItems ? 'Resolve unavailable items' : 'Proceed to checkout'}</span>
            {!hasUnavailableItems && <span aria-hidden="true">→</span>}
          </a>
        </aside>
      </div>
    </div>
  );
}
