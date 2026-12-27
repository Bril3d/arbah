import { useCheckoutFlow } from '@/components/commerce/useCheckoutFlow';
import { formatMoney } from '@/lib/format';
import type { Cart, PublicPaymentMethod } from '@/lib/types';
import { resolvePulseProductImage } from './demo-media';

interface Props {
  initialCart: Cart | null;
  paymentMethods: PublicPaymentMethod[];
  storeCurrency: string;
}

const inputCls =
  'w-full h-11 px-3.5 bg-canvas border border-hairline text-sm text-ink placeholder:text-ink-muted/60 focus:outline-none focus:border-ink focus:ring-1 focus:ring-ink';
const labelCls = 'block text-[10px] font-black uppercase tracking-[0.12em] text-ink-muted mb-1.5';

export default function PulseCheckoutIsland({ initialCart, paymentMethods, storeCurrency }: Props) {
  const defaultCountry = storeCurrency === 'TND' ? 'TN' : 'US';
  const {
    cart,
    cur,
    customerName,
    setCustomerName,
    customerEmail,
    setCustomerEmail,
    customerPhone,
    setCustomerPhone,
    customerNote,
    setCustomerNote,
    shippingAddress,
    setShippingAddress,
    billingSameAsShipping,
    setBillingSameAsShipping,
    billingAddress,
    setBillingAddress,
    shippingZoneName,
    shippingMethods,
    selectedShippingMethodId,
    setSelectedShippingMethodId,
    loadingRates,
    ratesNote,
    selectedPaymentMethod,
    setSelectedPaymentMethod,
    couponInput,
    setCouponInput,
    busyCoupon,
    submitting,
    errorMsg,
    refreshShippingRates,
    syncCartEstimate,
    handleApplyDiscount,
    handleRemoveDiscount,
    handleSubmitOrder,
  } = useCheckoutFlow(initialCart, paymentMethods, storeCurrency, defaultCountry);

  if (!cart || cart.items.length === 0) {
    return (
      <div className="bg-header text-header-ink border border-ink p-12 sm:p-16 text-center space-y-5">
        <span className="inline-block bg-accent text-accent-ink px-2.5 py-1 text-[10px] font-black uppercase tracking-[0.16em]">
          No items
        </span>
        <h2 className="font-display text-4xl sm:text-5xl font-black uppercase leading-none">
          Your bag is empty
        </h2>
        <p className="text-sm text-header-ink/75 max-w-md mx-auto">
          Add pieces from the catalog before proceeding to checkout.
        </p>
        <div className="pt-2">
          <a
            href="/products"
            className="inline-flex items-center gap-2 bg-accent text-accent-ink px-6 py-3.5 text-xs font-black uppercase tracking-[0.14em]"
          >
            Browse drops →
          </a>
        </div>
      </div>
    );
  }

  return (
    <form onSubmit={handleSubmitOrder} className="grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-12 items-start">
      <div className="lg:col-span-7 space-y-7">
        {errorMsg && (
          <div role="alert" className="border-2 border-danger bg-danger/5 text-danger text-xs font-bold p-4">
            {errorMsg}
          </div>
        )}

        {/* 01 Contact */}
        <section className="bg-surface border border-hairline p-6 sm:p-7 space-y-5">
          <div className="flex items-center gap-3 border-b border-hairline pb-3.5">
            <span className="w-7 h-7 bg-header text-accent text-xs font-black flex items-center justify-center tabular-nums">
              01
            </span>
            <h2 className="font-display text-2xl font-black uppercase tracking-tight text-ink">
              Contact details
            </h2>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label htmlFor="pco-name" className={labelCls}>Full name *</label>
              <input
                id="pco-name"
                required
                type="text"
                value={customerName}
                onChange={(e) => {
                  const val = e.target.value;
                  setCustomerName(val);
                  if (!shippingAddress.full_name) {
                    setShippingAddress((s) => ({ ...s, full_name: val }));
                  }
                }}
                className={inputCls}
              />
            </div>
            <div>
              <label htmlFor="pco-email" className={labelCls}>Email address *</label>
              <input
                id="pco-email"
                required
                type="email"
                value={customerEmail}
                onChange={(e) => setCustomerEmail(e.target.value)}
                className={inputCls}
              />
            </div>
            <div>
              <label htmlFor="pco-phone" className={labelCls}>Phone number *</label>
              <input
                id="pco-phone"
                required
                type="tel"
                autoComplete="tel"
                value={customerPhone}
                onChange={(e) => setCustomerPhone(e.target.value)}
                className={inputCls}
              />
            </div>
            <div>
              <label htmlFor="pco-note" className={labelCls}>Delivery note</label>
              <input
                id="pco-note"
                type="text"
                value={customerNote}
                onChange={(e) => setCustomerNote(e.target.value)}
                className={inputCls}
              />
            </div>
          </div>
        </section>

        {/* 02 Shipping Address */}
        <section className="bg-surface border border-hairline p-6 sm:p-7 space-y-5">
          <div className="flex items-center gap-3 border-b border-hairline pb-3.5">
            <span className="w-7 h-7 bg-header text-accent text-xs font-black flex items-center justify-center tabular-nums">
              02
            </span>
            <h2 className="font-display text-2xl font-black uppercase tracking-tight text-ink">
              Shipping address
            </h2>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="sm:col-span-2">
              <label htmlFor="pship-full" className={labelCls}>Recipient full name *</label>
              <input
                id="pship-full"
                required
                type="text"
                value={shippingAddress.full_name}
                onChange={(e) => setShippingAddress((s) => ({ ...s, full_name: e.target.value }))}
                className={inputCls}
              />
            </div>
            <div className="sm:col-span-2">
              <label htmlFor="pship-line1" className={labelCls}>Address line 1 *</label>
              <input
                id="pship-line1"
                required
                type="text"
                value={shippingAddress.line1}
                onChange={(e) => setShippingAddress((s) => ({ ...s, line1: e.target.value }))}
                className={inputCls}
              />
            </div>
            <div className="sm:col-span-2">
              <label htmlFor="pship-line2" className={labelCls}>Address line 2</label>
              <input
                id="pship-line2"
                type="text"
                value={shippingAddress.line2}
                onChange={(e) => setShippingAddress((s) => ({ ...s, line2: e.target.value }))}
                className={inputCls}
              />
            </div>
            <div>
              <label htmlFor="pship-city" className={labelCls}>City *</label>
              <input
                id="pship-city"
                required
                type="text"
                value={shippingAddress.city}
                onChange={(e) => setShippingAddress((s) => ({ ...s, city: e.target.value }))}
                className={inputCls}
              />
            </div>
            <div>
              <label htmlFor="pship-region" className={labelCls}>State / Region</label>
              <input
                id="pship-region"
                type="text"
                value={shippingAddress.state_region}
                onChange={(e) => setShippingAddress((s) => ({ ...s, state_region: e.target.value }))}
                onBlur={() =>
                  void refreshShippingRates(
                    shippingAddress.country_code,
                    shippingAddress.state_region,
                    shippingAddress.postal_code,
                  )
                }
                className={inputCls}
              />
            </div>
            <div>
              <label htmlFor="pship-postal" className={labelCls}>Postal code</label>
              <input
                id="pship-postal"
                type="text"
                value={shippingAddress.postal_code}
                onChange={(e) => setShippingAddress((s) => ({ ...s, postal_code: e.target.value }))}
                onBlur={() =>
                  void refreshShippingRates(
                    shippingAddress.country_code,
                    shippingAddress.state_region,
                    shippingAddress.postal_code,
                  )
                }
                className={inputCls}
              />
            </div>
            <div>
              <label htmlFor="pship-country" className={labelCls}>Country (ISO) *</label>
              <input
                id="pship-country"
                required
                maxLength={2}
                type="text"
                value={shippingAddress.country_code}
                onChange={(e) => {
                  const val = e.target.value.toUpperCase();
                  setShippingAddress((s) => ({ ...s, country_code: val }));
                  if (/^[A-Z]{2}$/.test(val)) {
                    void refreshShippingRates(val, shippingAddress.state_region, shippingAddress.postal_code);
                  }
                }}
                className={`${inputCls} uppercase`}
              />
            </div>
          </div>

          <label className="flex items-center gap-2.5 text-xs font-bold text-ink pt-2 cursor-pointer">
            <input
              type="checkbox"
              checked={billingSameAsShipping}
              onChange={(e) => setBillingSameAsShipping(e.target.checked)}
              className="w-4 h-4 accent-header"
            />
            <span>Billing address matches shipping address</span>
          </label>

          {!billingSameAsShipping && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-4 border-t border-hairline">
              <div className="sm:col-span-2">
                <label htmlFor="pbill-full" className={labelCls}>Billing full name *</label>
                <input
                  id="pbill-full"
                  required={!billingSameAsShipping}
                  type="text"
                  value={billingAddress.full_name}
                  onChange={(e) => setBillingAddress((s) => ({ ...s, full_name: e.target.value }))}
                  className={inputCls}
                />
              </div>
              <div className="sm:col-span-2">
                <label htmlFor="pbill-line1" className={labelCls}>Billing address line 1 *</label>
                <input
                  id="pbill-line1"
                  required={!billingSameAsShipping}
                  type="text"
                  value={billingAddress.line1}
                  onChange={(e) => setBillingAddress((s) => ({ ...s, line1: e.target.value }))}
                  className={inputCls}
                />
              </div>
              <div>
                <label htmlFor="pbill-city" className={labelCls}>Billing city *</label>
                <input
                  id="pbill-city"
                  required={!billingSameAsShipping}
                  type="text"
                  value={billingAddress.city}
                  onChange={(e) => setBillingAddress((s) => ({ ...s, city: e.target.value }))}
                  className={inputCls}
                />
              </div>
              <div>
                <label htmlFor="pbill-country" className={labelCls}>Billing country (ISO) *</label>
                <input
                  id="pbill-country"
                  required={!billingSameAsShipping}
                  maxLength={2}
                  type="text"
                  value={billingAddress.country_code}
                  onChange={(e) =>
                    setBillingAddress((s) => ({ ...s, country_code: e.target.value.toUpperCase() }))
                  }
                  className={`${inputCls} uppercase`}
                />
              </div>
            </div>
          )}
        </section>

        {/* 03 Delivery Method */}
        <section className="bg-surface border border-hairline p-6 sm:p-7 space-y-4">
          <div className="flex items-center justify-between gap-3 border-b border-hairline pb-3.5">
            <div className="flex items-center gap-3">
              <span className="w-7 h-7 bg-header text-accent text-xs font-black flex items-center justify-center tabular-nums">
                03
              </span>
              <h2 className="font-display text-2xl font-black uppercase tracking-tight text-ink">
                Delivery method
              </h2>
            </div>
            <button
              type="button"
              onClick={() =>
                void refreshShippingRates(
                  shippingAddress.country_code,
                  shippingAddress.state_region,
                  shippingAddress.postal_code,
                )
              }
              className="text-[11px] font-bold uppercase tracking-[0.1em] text-ink-muted hover:text-ink underline underline-offset-4 cursor-pointer"
            >
              {loadingRates ? 'Refreshing...' : 'Refresh'}
            </button>
          </div>

          {shippingZoneName && (
            <div className="text-[11px] font-bold uppercase tracking-wider text-ink-muted">
              Zone: {shippingZoneName}
            </div>
          )}

          {shippingMethods.length > 0 ? (
            <div className="space-y-2.5">
              {shippingMethods.map((m) => {
                const selected = selectedShippingMethodId === m.id;
                return (
                  <label
                    key={m.id}
                    className={`flex items-start justify-between gap-4 p-4 border cursor-pointer transition-colors ${
                      selected ? 'border-2 border-ink bg-muted/60' : 'border-hairline hover:border-ink'
                    }`}
                  >
                    <div className="flex items-start gap-3">
                      <input
                        type="radio"
                        name="shipping_method_id"
                        value={m.id}
                        checked={selected}
                        onChange={() => {
                          setSelectedShippingMethodId(m.id);
                          void syncCartEstimate(
                            shippingAddress.country_code.trim().toUpperCase(),
                            shippingAddress.state_region.trim(),
                            shippingAddress.postal_code.trim(),
                            m.id,
                          );
                        }}
                        className="mt-1 accent-header"
                      />
                      <div>
                        <div className="text-sm font-black uppercase tracking-wide text-ink">{m.name}</div>
                        {m.description && (
                          <div className="text-xs text-ink-muted mt-0.5">{m.description}</div>
                        )}
                      </div>
                    </div>
                    <div className="text-sm font-black tabular-nums text-ink shrink-0">
                      {formatMoney(m.estimated_cost ?? m.base_price, m.currency_code)}
                    </div>
                  </label>
                );
              })}
            </div>
          ) : (
            <div className="text-xs text-ink-muted bg-muted/60 border border-hairline p-4">
              {ratesNote ?? 'Enter a valid 2-letter country code to fetch delivery rates.'}
            </div>
          )}
        </section>

        {/* 04 Payment Method */}
        <section className="bg-surface border border-hairline p-6 sm:p-7 space-y-4">
          <div className="flex items-center gap-3 border-b border-hairline pb-3.5">
            <span className="w-7 h-7 bg-header text-accent text-xs font-black flex items-center justify-center tabular-nums">
              04
            </span>
            <h2 className="font-display text-2xl font-black uppercase tracking-tight text-ink">
              Payment method
            </h2>
          </div>

          {paymentMethods.length > 0 ? (
            <div className="space-y-2.5">
              {paymentMethods.map((pm) => {
                const selected = selectedPaymentMethod === pm.method_type;
                return (
                  <label
                    key={pm.id}
                    className={`flex items-center justify-between p-4 border cursor-pointer transition-colors ${
                      selected ? 'border-2 border-ink bg-muted/60' : 'border-hairline hover:border-ink'
                    }`}
                  >
                    <div className="flex items-center gap-3">
                      <input
                        type="radio"
                        name="payment_method"
                        value={pm.method_type}
                        checked={selected}
                        onChange={() => setSelectedPaymentMethod(pm.method_type)}
                        className="accent-header"
                      />
                      <div>
                        <div className="text-sm font-black uppercase tracking-wide text-ink">{pm.display_name}</div>
                        <div className="text-[11px] font-semibold uppercase tracking-wider text-ink-muted">{pm.provider}</div>
                      </div>
                    </div>
                  </label>
                );
              })}
            </div>
          ) : (
            <p className="text-xs text-ink-muted">
              No online payment providers enabled yet; orders submit for store collection.
            </p>
          )}
        </section>
      </div>

      {/* Sticky Void Black Order Review */}
      <aside className="lg:col-span-5 lg:sticky lg:top-28 bg-header text-header-ink border border-ink p-6 sm:p-7 space-y-5">
        <div className="flex items-baseline justify-between border-b border-white/15 pb-3">
          <h2 className="font-display text-2xl font-black uppercase tracking-tight text-header-ink">
            Order review
          </h2>
          <span className="text-[11px] font-bold uppercase tracking-[0.12em] text-accent tabular-nums">
            {cart.item_count} {cart.item_count === 1 ? 'piece' : 'pieces'}
          </span>
        </div>

        <ul className="divide-y divide-white/10 max-h-80 overflow-y-auto pe-1">
          {cart.items.map((item) => (
            <li key={item.id} className="py-3 flex gap-3.5 items-center text-sm">
              <div className="w-12 h-16 shrink-0 bg-white/10 border border-white/15 overflow-hidden flex items-center justify-center">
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
                    <img src={thumbSrc} alt={item.name} className="w-full h-full object-cover object-top" />
                  ) : (
                    <span className="text-[9px] font-black uppercase text-header-ink/60">×{item.quantity}</span>
                  );
                })()}
              </div>
              <div className="flex-1 min-w-0">
                <div className="text-xs font-bold uppercase tracking-wide text-header-ink truncate">
                  {item.name}
                </div>
                <div className="text-[11px] text-header-ink/60 tabular-nums">
                  Qty {item.quantity}
                  {item.variant_options
                    ? ` · ${Object.values(item.variant_options).join(' / ')}`
                    : ''}
                </div>
              </div>
              <div className="text-xs font-black tabular-nums text-header-ink shrink-0">
                {formatMoney(item.line_subtotal, item.currency_code)}
              </div>
            </li>
          ))}
        </ul>

        {/* Promo input */}
        <div className="pt-3 border-t border-white/15 space-y-2">
          <div className="flex">
            <input
              type="text"
              value={couponInput}
              onChange={(e) => setCouponInput(e.target.value)}
              placeholder="PROMO CODE"
              aria-label="Discount code"
              className="flex-1 min-w-0 h-10 px-3 bg-white/10 border border-white/25 text-xs uppercase text-header-ink placeholder:text-header-ink/40 focus:outline-none focus:border-accent"
            />
            <button
              type="button"
              disabled={busyCoupon || !couponInput.trim()}
              onClick={() => void handleApplyDiscount()}
              className="px-4 h-10 bg-white/15 border border-s-0 border-white/25 text-[11px] font-black uppercase tracking-wider text-header-ink hover:bg-accent hover:text-accent-ink disabled:opacity-40 cursor-pointer transition-colors"
            >
              Apply
            </button>
          </div>
          {cart.applied_discount_code && (
            <div className="flex items-center justify-between text-xs text-accent">
              <span className="font-bold uppercase">Applied: {cart.applied_discount_code}</span>
              <button
                type="button"
                disabled={busyCoupon}
                onClick={handleRemoveDiscount}
                className="text-header-ink/70 hover:text-header-ink underline cursor-pointer text-[11px]"
              >
                Remove
              </button>
            </div>
          )}
        </div>

        <dl className="space-y-2.5 pt-3 border-t border-white/15 text-sm tabular-nums">
          <div className="flex justify-between">
            <dt className="text-header-ink/70">Subtotal</dt>
            <dd className="text-header-ink">{formatMoney(cart.subtotal, cur)}</dd>
          </div>
          {Number(cart.discount_total) > 0 && (
            <div className="flex justify-between text-accent">
              <dt>Discount</dt>
              <dd>−{formatMoney(cart.discount_total, cur)}</dd>
            </div>
          )}
          <div className="flex justify-between">
            <dt className="text-header-ink/70">Shipping</dt>
            <dd className="text-header-ink">{formatMoney(cart.shipping_total, cur)}</dd>
          </div>
          <div className="flex justify-between">
            <dt className="text-header-ink/70">{cart.tax_inclusive ? 'Included tax' : 'Tax'}</dt>
            <dd className="text-header-ink">{formatMoney(cart.tax_total, cur)}</dd>
          </div>
          <div className="flex justify-between items-baseline pt-4 border-t border-white/20">
            <dt className="text-xs font-black uppercase tracking-[0.14em] text-header-ink">Total</dt>
            <dd className="font-display text-3xl font-black text-accent leading-none">
              {formatMoney(cart.grand_total, cur)}
            </dd>
          </div>
        </dl>

        <button
          type="submit"
          disabled={submitting}
          className="w-full h-12 bg-accent text-accent-ink px-6 text-xs font-black uppercase tracking-[0.16em] inline-flex items-center justify-center gap-2 hover:opacity-90 disabled:opacity-50 transition-opacity cursor-pointer"
        >
          <span>{submitting ? 'Placing order...' : 'Place order'}</span>
          {!submitting && <span aria-hidden="true">→</span>}
        </button>
      </aside>
    </form>
  );
}
