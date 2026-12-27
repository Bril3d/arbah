import { useEffect, useMemo, useRef, useState } from 'react';
import { createTranslator } from '@/i18n';
import { buildLocalizedPathname, type SupportedLocale } from '@/i18n/config';
import { formatMoneyLocalized } from '@/i18n/format';
import type {
  ApiErrorPayload,
  Cart,
  PublicOrder,
  PublicPaymentMethod,
  PublicShippingMethod,
} from '@/lib/types';

interface Props {
  initialCart: Cart | null;
  paymentMethods: PublicPaymentMethod[];
  storeCurrency: string;
  locale?: SupportedLocale;
  defaultLocale?: SupportedLocale;
}

interface AddressState {
  full_name: string;
  phone: string;
  line1: string;
  line2: string;
  city: string;
  state_region: string;
  postal_code: string;
  country_code: string;
  instructions: string;
}

function emptyAddress(country = 'US', region = '', postal = ''): AddressState {
  return {
    full_name: '',
    phone: '',
    line1: '',
    line2: '',
    city: '',
    state_region: region,
    postal_code: postal,
    country_code: country,
    instructions: '',
  };
}

export default function CheckoutIsland({
  initialCart,
  paymentMethods,
  storeCurrency,
  locale = 'en',
  defaultLocale = 'en',
}: Props) {
  const t = createTranslator(locale);
  const formatMoney = (amount: string | null | undefined, currency: string) =>
    formatMoneyLocalized(amount, currency, locale);
  const href = (path: string) => buildLocalizedPathname(path, locale, defaultLocale);

  const [cart, setCart] = useState<Cart | null>(initialCart);
  const [customerName, setCustomerName] = useState('');
  const [customerEmail, setCustomerEmail] = useState('');
  const [customerPhone, setCustomerPhone] = useState('');
  const [customerNote, setCustomerNote] = useState('');

  const [shippingAddress, setShippingAddress] = useState<AddressState>(() =>
    emptyAddress(
      initialCart?.estimated_destination?.country_code ?? (storeCurrency === 'TND' ? 'TN' : 'US'),
      initialCart?.estimated_destination?.region_code ?? '',
      initialCart?.estimated_destination?.postal_code ?? '',
    ),
  );
  const [billingSameAsShipping, setBillingSameAsShipping] = useState(true);
  const [billingAddress, setBillingAddress] = useState<AddressState>(() =>
    emptyAddress(storeCurrency === 'TND' ? 'TN' : 'US'),
  );

  const [shippingZoneName, setShippingZoneName] = useState<string | null>(null);
  const [shippingMethods, setShippingMethods] = useState<PublicShippingMethod[]>([]);
  const [selectedShippingMethodId, setSelectedShippingMethodId] = useState<string>(
    initialCart?.estimated_shipping_method_id ?? '',
  );
  const [loadingRates, setLoadingRates] = useState(false);
  const [ratesNote, setRatesNote] = useState<string | null>(null);

  const [selectedPaymentMethod, setSelectedPaymentMethod] = useState<string>(
    paymentMethods[0]?.method_type ?? '',
  );

  const [couponInput, setCouponInput] = useState('');
  const [busyCoupon, setBusyCoupon] = useState(false);

  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  // One idempotency key per checkout payload snapshot to prevent accidental duplicate orders.
  const idempKeyRef = useRef<string>(
    typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(36).slice(2)}`,
  );

  const payloadFingerprint = useMemo(
    () =>
      JSON.stringify({
        customerName,
        customerEmail,
        customerPhone,
        customerNote,
        shippingAddress,
        billingSameAsShipping,
        billingAddress,
        selectedShippingMethodId,
        selectedPaymentMethod,
        code: cart?.applied_discount_code ?? '',
      }),
    [
      customerName,
      customerEmail,
      customerPhone,
      customerNote,
      shippingAddress,
      billingSameAsShipping,
      billingAddress,
      selectedShippingMethodId,
      selectedPaymentMethod,
      cart?.applied_discount_code,
    ],
  );

  const prevFingerprintRef = useRef<string>(payloadFingerprint);
  useEffect(() => {
    if (prevFingerprintRef.current !== payloadFingerprint) {
      prevFingerprintRef.current = payloadFingerprint;
      if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
        idempKeyRef.current = crypto.randomUUID();
      }
    }
  }, [payloadFingerprint]);

  const cur = cart?.currency_code ?? storeCurrency;

  async function refreshShippingRates(
    country: string,
    region: string,
    postal: string,
    explicitMethodId?: string,
  ) {
    const cleanCountry = country.trim().toUpperCase();
    if (!/^[A-Z]{2}$/.test(cleanCountry)) {
      setShippingMethods([]);
      setShippingZoneName(null);
      return;
    }

    setLoadingRates(true);
    setRatesNote(null);
    try {
      const qs = new URLSearchParams({ country_code: cleanCountry });
      if (region.trim()) qs.set('region_code', region.trim());
      if (postal.trim()) qs.set('postal_code', postal.trim());

      const resp = await fetch(`/api/storefront/public/shipping-methods?${qs.toString()}`, {
        credentials: 'same-origin',
      });
      const data = (await resp.json().catch(() => ({}))) as {
        zone?: { id: string; name: string } | null;
        shipping_methods?: PublicShippingMethod[];
      } & ApiErrorPayload;

      if (!resp.ok) {
        setShippingMethods([]);
        setShippingZoneName(null);
        setRatesNote(data.error?.message ?? t('checkout.shippingLookupError'));
        return;
      }

      const methods = data.shipping_methods ?? [];
      setShippingZoneName(data.zone?.name ?? null);
      setShippingMethods(methods);

      if (methods.length === 0) {
        setSelectedShippingMethodId('');
        setRatesNote(
          data.zone
            ? t('checkout.noShippingForZone', { zone: data.zone.name })
            : t('checkout.noShippingZone', { country: cleanCountry }),
        );
        return;
      }

      const chosen =
        methods.find((m) => m.id === (explicitMethodId ?? selectedShippingMethodId))?.id ??
        methods[0]?.id ??
        '';
      if (chosen) {
        setSelectedShippingMethodId(chosen);
        await syncCartEstimate(cleanCountry, region.trim(), postal.trim(), chosen);
      }
    } catch {
      setRatesNote(t('checkout.shippingCheckFailed'));
    } finally {
      setLoadingRates(false);
    }
  }

  async function syncCartEstimate(
    country: string,
    region: string,
    postal: string,
    shippingMethodId: string,
  ) {
    try {
      const resp = await fetch('/api/storefront/public/cart/shipping-estimate', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          country_code: country,
          region_code: region,
          postal_code: postal,
          shipping_method_id: shippingMethodId || undefined,
        }),
      });
      const data = (await resp.json().catch(() => ({}))) as { cart?: Cart } & ApiErrorPayload;
      if (resp.ok && data.cart) {
        setCart(data.cart);
        setErrorMsg(null);
      } else if (data.error?.message) {
        setRatesNote(data.error.message);
      }
    } catch {
      // Non-fatal preview sync failure; order endpoint validates authoritatively.
    }
  }

  useEffect(() => {
    if (cart && cart.items.length > 0 && /^[A-Z]{2}$/.test(shippingAddress.country_code)) {
      void refreshShippingRates(
        shippingAddress.country_code,
        shippingAddress.state_region,
        shippingAddress.postal_code,
        selectedShippingMethodId || undefined,
      );
    }
    // Run once on initial mount when cart exists.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function handleApplyDiscount(e: React.SyntheticEvent) {
    e.preventDefault();
    const cleaned = couponInput.trim();
    if (!cleaned || busyCoupon) return;
    setBusyCoupon(true);
    setErrorMsg(null);
    try {
      const resp = await fetch('/api/storefront/public/cart/discounts', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code: cleaned }),
      });
      const data = (await resp.json().catch(() => ({}))) as { cart?: Cart } & ApiErrorPayload;
      if (!resp.ok || !data.cart) {
        setErrorMsg(data.error?.message ?? t('checkout.discountApplyError'));
        return;
      }
      setCart(data.cart);
      setCouponInput('');
    } finally {
      setBusyCoupon(false);
    }
  }

  async function handleRemoveDiscount() {
    if (busyCoupon) return;
    setBusyCoupon(true);
    setErrorMsg(null);
    try {
      const resp = await fetch('/api/storefront/public/cart/discounts', {
        method: 'DELETE',
        credentials: 'same-origin',
      });
      const data = (await resp.json().catch(() => ({}))) as { cart?: Cart } & ApiErrorPayload;
      if (resp.ok && data.cart) {
        setCart(data.cart);
      }
    } finally {
      setBusyCoupon(false);
    }
  }

  async function handleSubmitOrder(e: React.SyntheticEvent) {
    e.preventDefault();
    if (submitting || !cart || cart.items.length === 0) return;

    setErrorMsg(null);
    setSubmitting(true);

    try {
      const body: Record<string, unknown> = {
        customer_name: customerName.trim(),
        customer_email: customerEmail.trim(),
        customer_phone: customerPhone.trim(),
        customer_note: customerNote.trim(),
        payment_method: selectedPaymentMethod,
        shipping_address: {
          ...shippingAddress,
          country_code: shippingAddress.country_code.trim().toUpperCase(),
        },
        billing_same_as_shipping: billingSameAsShipping,
      };
      if (selectedShippingMethodId) {
        body['shipping_method_id'] = selectedShippingMethodId;
      }
      if (cart.applied_discount_code) {
        body['discount_code'] = cart.applied_discount_code;
      }
      if (!billingSameAsShipping) {
        body['billing_address'] = {
          ...billingAddress,
          country_code: billingAddress.country_code.trim().toUpperCase(),
        };
      }

      const resp = await fetch('/api/storefront/public/orders', {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          'Idempotency-Key': idempKeyRef.current,
        },
        body: JSON.stringify(body),
      });

      const data = (await resp.json().catch(() => ({}))) as {
        order?: PublicOrder;
      } & ApiErrorPayload;

      if (!resp.ok || !data.order) {
        setErrorMsg(data.error?.message ?? t('checkout.errorBanner'));
        setSubmitting(false);
        return;
      }

      window.dispatchEvent(new CustomEvent('arbah:cart-updated', { detail: { itemCount: 0 } }));
      window.location.assign(href(`/orders/${encodeURIComponent(data.order.order_number)}`) + '?placed=1');
    } catch {
      setErrorMsg(t('checkout.networkError'));
      setSubmitting(false);
    }
  }

  if (!cart || cart.items.length === 0) {
    return (
      <div className="bg-surface border border-hairline p-10 sm:p-14 text-center space-y-5 card-radius">
        <h1 className="font-display text-3xl font-bold text-ink">{t('checkout.emptyTitle')}</h1>
        <p className="text-sm text-ink-muted max-w-md mx-auto">
          {t('checkout.emptyDescription')}
        </p>
        <div>
          <a
            href={href('/products')}
            className="inline-block bg-accent text-accent-ink px-6 py-3 text-sm font-semibold control-radius"
          >
            {t('common.browseCatalog')}
          </a>
        </div>
      </div>
    );
  }

  return (
    <form onSubmit={handleSubmitOrder} className="grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-12 items-start">
      <div className="lg:col-span-7 space-y-8">
        {errorMsg && (
          <div role="alert" className="border border-danger/30 bg-danger/5 text-danger text-sm p-4 control-radius">
            {errorMsg}
          </div>
        )}

        <section className="bg-surface border border-hairline p-6 sm:p-8 space-y-5 card-radius">
          <h2 className="font-display text-xl font-bold text-ink border-b border-hairline pb-3">
            {t('checkout.contactInfo')}
          </h2>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1">
              <label htmlFor="co-name" className="block text-xs font-medium text-ink-muted">
                {t('checkout.fullName')} *
              </label>
              <input
                id="co-name"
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
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="co-email" className="block text-xs font-medium text-ink-muted">
                {t('checkout.email')} *
              </label>
              <input
                id="co-email"
                required
                type="email"
                dir="ltr"
                value={customerEmail}
                onChange={(e) => setCustomerEmail(e.target.value)}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="co-phone" className="block text-xs font-medium text-ink-muted">
                {t('checkout.phone')} *
              </label>
              <input
                id="co-phone"
                required
                type="tel"
                dir="ltr"
                autoComplete="tel"
                value={customerPhone}
                onChange={(e) => setCustomerPhone(e.target.value)}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="co-note" className="block text-xs font-medium text-ink-muted">
                {t('checkout.customerNote')}
              </label>
              <input
                id="co-note"
                type="text"
                value={customerNote}
                onChange={(e) => setCustomerNote(e.target.value)}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
          </div>
        </section>

        <section className="bg-surface border border-hairline p-6 sm:p-8 space-y-5 card-radius">
          <h2 className="font-display text-xl font-bold text-ink border-b border-hairline pb-3">
            {t('checkout.shippingAddress')}
          </h2>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="sm:col-span-2 space-y-1">
              <label htmlFor="ship-full" className="block text-xs font-medium text-ink-muted">
                {t('checkout.recipientFullName')} *
              </label>
              <input
                id="ship-full"
                required
                type="text"
                value={shippingAddress.full_name}
                onChange={(e) => setShippingAddress((s) => ({ ...s, full_name: e.target.value }))}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="sm:col-span-2 space-y-1">
              <label htmlFor="ship-line1" className="block text-xs font-medium text-ink-muted">
                {t('checkout.addressLine1')} *
              </label>
              <input
                id="ship-line1"
                required
                type="text"
                value={shippingAddress.line1}
                onChange={(e) => setShippingAddress((s) => ({ ...s, line1: e.target.value }))}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="sm:col-span-2 space-y-1">
              <label htmlFor="ship-line2" className="block text-xs font-medium text-ink-muted">
                {t('checkout.addressLine2')}
              </label>
              <input
                id="ship-line2"
                type="text"
                value={shippingAddress.line2}
                onChange={(e) => setShippingAddress((s) => ({ ...s, line2: e.target.value }))}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="ship-city" className="block text-xs font-medium text-ink-muted">
                {t('checkout.city')} *
              </label>
              <input
                id="ship-city"
                required
                type="text"
                value={shippingAddress.city}
                onChange={(e) => setShippingAddress((s) => ({ ...s, city: e.target.value }))}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="ship-region" className="block text-xs font-medium text-ink-muted">
                {t('checkout.region')}
              </label>
              <input
                id="ship-region"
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
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="ship-postal" className="block text-xs font-medium text-ink-muted">
                {t('checkout.postalCode')}
              </label>
              <input
                id="ship-postal"
                type="text"
                dir="ltr"
                value={shippingAddress.postal_code}
                onChange={(e) => setShippingAddress((s) => ({ ...s, postal_code: e.target.value }))}
                onBlur={() =>
                  void refreshShippingRates(
                    shippingAddress.country_code,
                    shippingAddress.state_region,
                    shippingAddress.postal_code,
                  )
                }
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
              />
            </div>
            <div className="space-y-1">
              <label htmlFor="ship-country" className="block text-xs font-medium text-ink-muted">
                {t('checkout.country')} *
              </label>
              <input
                id="ship-country"
                required
                maxLength={2}
                type="text"
                dir="ltr"
                value={shippingAddress.country_code}
                onChange={(e) => {
                  const val = e.target.value.toUpperCase();
                  setShippingAddress((s) => ({ ...s, country_code: val }));
                  if (/^[A-Z]{2}$/.test(val)) {
                    void refreshShippingRates(val, shippingAddress.state_region, shippingAddress.postal_code);
                  }
                }}
                className="w-full h-10 px-3 bg-canvas border border-hairline text-sm uppercase text-ink control-radius"
              />
            </div>
          </div>

          <label className="flex items-center gap-2.5 text-sm text-ink pt-2 cursor-pointer">
            <input
              type="checkbox"
              checked={billingSameAsShipping}
              onChange={(e) => setBillingSameAsShipping(e.target.checked)}
              className="w-4 h-4 accent-accent"
            />
            <span>{t('checkout.billingSameAsShipping')}</span>
          </label>

          {!billingSameAsShipping && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-4 border-t border-hairline">
              <div className="sm:col-span-2 space-y-1">
                <label htmlFor="bill-full" className="block text-xs font-medium text-ink-muted">
                  {t('checkout.billingFullName')} *
                </label>
                <input
                  id="bill-full"
                  required={!billingSameAsShipping}
                  type="text"
                  value={billingAddress.full_name}
                  onChange={(e) => setBillingAddress((s) => ({ ...s, full_name: e.target.value }))}
                  className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
                />
              </div>
              <div className="sm:col-span-2 space-y-1">
                <label htmlFor="bill-line1" className="block text-xs font-medium text-ink-muted">
                  {t('checkout.billingAddressLine1')} *
                </label>
                <input
                  id="bill-line1"
                  required={!billingSameAsShipping}
                  type="text"
                  value={billingAddress.line1}
                  onChange={(e) => setBillingAddress((s) => ({ ...s, line1: e.target.value }))}
                  className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
                />
              </div>
              <div className="space-y-1">
                <label htmlFor="bill-city" className="block text-xs font-medium text-ink-muted">
                  {t('checkout.billingCity')} *
                </label>
                <input
                  id="bill-city"
                  required={!billingSameAsShipping}
                  type="text"
                  value={billingAddress.city}
                  onChange={(e) => setBillingAddress((s) => ({ ...s, city: e.target.value }))}
                  className="w-full h-10 px-3 bg-canvas border border-hairline text-sm text-ink control-radius"
                />
              </div>
              <div className="space-y-1">
                <label htmlFor="bill-country" className="block text-xs font-medium text-ink-muted">
                  {t('checkout.billingCountry')} *
                </label>
                <input
                  id="bill-country"
                  required={!billingSameAsShipping}
                  maxLength={2}
                  type="text"
                  dir="ltr"
                  value={billingAddress.country_code}
                  onChange={(e) =>
                    setBillingAddress((s) => ({ ...s, country_code: e.target.value.toUpperCase() }))
                  }
                  className="w-full h-10 px-3 bg-canvas border border-hairline text-sm uppercase text-ink control-radius"
                />
              </div>
            </div>
          )}
        </section>

        <section className="bg-surface border border-hairline p-6 sm:p-8 space-y-4 card-radius">
          <div className="flex items-center justify-between border-b border-hairline pb-3">
            <h2 className="font-display text-xl font-bold text-ink">{t('checkout.deliveryMethod')}</h2>
            <button
              type="button"
              onClick={() =>
                void refreshShippingRates(
                  shippingAddress.country_code,
                  shippingAddress.state_region,
                  shippingAddress.postal_code,
                )
              }
              className="text-xs font-medium text-ink-muted hover:text-ink underline cursor-pointer"
            >
              {loadingRates ? t('checkout.refreshing') : t('checkout.refreshRates')}
            </button>
          </div>

          {shippingZoneName && (
            <div className="text-xs text-ink-muted">{t('checkout.shippingZone', { zone: shippingZoneName })}</div>
          )}

          {shippingMethods.length > 0 ? (
            <div className="space-y-2.5">
              {shippingMethods.map((m) => (
                <label
                  key={m.id}
                  className={`flex items-start justify-between gap-4 p-4 border control-radius cursor-pointer ${
                    selectedShippingMethodId === m.id
                      ? 'border-accent bg-muted/60'
                      : 'border-hairline bg-canvas hover:border-ink'
                  }`}
                >
                  <div className="flex items-start gap-3">
                    <input
                      type="radio"
                      name="shipping_method_id"
                      value={m.id}
                      checked={selectedShippingMethodId === m.id}
                      onChange={() => {
                        setSelectedShippingMethodId(m.id);
                        void syncCartEstimate(
                          shippingAddress.country_code.trim().toUpperCase(),
                          shippingAddress.state_region.trim(),
                          shippingAddress.postal_code.trim(),
                          m.id,
                        );
                      }}
                      className="mt-1 accent-accent"
                    />
                    <div>
                      <div className="text-sm font-medium text-ink">{m.name}</div>
                      {m.description && (
                        <div className="text-xs text-ink-muted mt-0.5">{m.description}</div>
                      )}
                    </div>
                  </div>
                  <div className="text-sm font-semibold tabular-nums text-ink">
                    {formatMoney(m.estimated_cost ?? m.base_price, m.currency_code)}
                  </div>
                </label>
              ))}
            </div>
          ) : (
            <div className="text-xs text-ink-muted bg-canvas border border-hairline p-4 control-radius">
              {ratesNote ?? t('checkout.enterCountryForRates')}
            </div>
          )}
        </section>

        <section className="bg-surface border border-hairline p-6 sm:p-8 space-y-4 card-radius">
          <h2 className="font-display text-xl font-bold text-ink border-b border-hairline pb-3">
            {t('checkout.paymentMethod')}
          </h2>
          {paymentMethods.length > 0 ? (
            <div className="space-y-2.5">
              {paymentMethods.map((pm) => (
                <label
                  key={pm.id}
                  className={`flex items-center justify-between p-4 border control-radius cursor-pointer ${
                    selectedPaymentMethod === pm.method_type
                      ? 'border-accent bg-muted/60'
                      : 'border-hairline bg-canvas hover:border-ink'
                  }`}
                >
                  <div className="flex items-center gap-3">
                    <input
                      type="radio"
                      name="payment_method"
                      value={pm.method_type}
                      checked={selectedPaymentMethod === pm.method_type}
                      onChange={() => setSelectedPaymentMethod(pm.method_type)}
                      className="accent-accent"
                    />
                    <div>
                      <div className="text-sm font-medium text-ink">{pm.display_name}</div>
                      <div className="text-xs text-ink-muted">{pm.provider.toUpperCase()}</div>
                    </div>
                  </div>
                </label>
              ))}
            </div>
          ) : (
            <p className="text-xs text-ink-muted">
              {t('checkout.noOnlinePayments')}
            </p>
          )}
        </section>
      </div>

      <aside className="lg:col-span-5 lg:sticky lg:top-28 bg-surface border border-hairline p-6 sm:p-8 space-y-5 card-radius">
        <h2 className="font-display text-xl font-bold text-ink border-b border-hairline pb-3">
          {t('checkout.orderReview')}
        </h2>

        <ul className="divide-y divide-hairline max-h-80 overflow-y-auto pe-1">
          {cart.items.map((item) => (
            <li key={item.id} className="py-3 flex justify-between gap-4 text-sm">
              <div className="min-w-0">
                <div className="font-medium text-ink truncate">
                  {item.name} × {item.quantity}
                </div>
                {item.variant_options && (
                  <div className="text-xs text-ink-muted">
                    {Object.entries(item.variant_options).map(([k, v]) => `${k}: ${v}`).join(', ')}
                  </div>
                )}
              </div>
              <div className="font-medium tabular-nums text-ink shrink-0">
                {formatMoney(item.line_subtotal, item.currency_code)}
              </div>
            </li>
          ))}
        </ul>

        <div className="pt-3 border-t border-hairline space-y-2">
          <div className="flex gap-2">
            <input
              type="text"
              dir="ltr"
              value={couponInput}
              onChange={(e) => setCouponInput(e.target.value)}
              placeholder={t('checkout.discountCode')}
              aria-label={t('checkout.discountCode')}
              className="flex-1 h-9 px-3 bg-canvas border border-hairline text-xs uppercase text-ink control-radius"
            />
            <button
              type="button"
              disabled={busyCoupon || !couponInput.trim()}
              onClick={handleApplyDiscount}
              className="px-3.5 h-9 border border-ink bg-surface text-xs font-semibold text-ink hover:bg-muted disabled:opacity-40 control-radius cursor-pointer"
            >
              {t('checkout.applyDiscount')}
            </button>
          </div>
          {cart.applied_discount_code && (
            <div className="flex items-center justify-between text-xs text-success">
              <span>{t('checkout.appliedCode', { code: cart.applied_discount_code })}</span>
              <button
                type="button"
                disabled={busyCoupon}
                onClick={handleRemoveDiscount}
                className="text-ink-muted hover:text-danger underline cursor-pointer"
              >
                {t('checkout.removeDiscount')}
              </button>
            </div>
          )}
        </div>

        <dl className="space-y-2 pt-3 border-t border-hairline text-sm tabular-nums">
          <div className="flex justify-between">
            <dt className="text-ink-muted">{t('checkout.subtotal')}</dt>
            <dd className="text-ink">{formatMoney(cart.subtotal, cur)}</dd>
          </div>
          {Number(cart.discount_total) > 0 && (
            <div className="flex justify-between text-success">
              <dt>{t('checkout.discount')}</dt>
              <dd>−{formatMoney(cart.discount_total, cur)}</dd>
            </div>
          )}
          <div className="flex justify-between">
            <dt className="text-ink-muted">{t('checkout.shipping')}</dt>
            <dd className="text-ink">{formatMoney(cart.shipping_total, cur)}</dd>
          </div>
          <div className="flex justify-between">
            <dt className="text-ink-muted">{cart.tax_inclusive ? t('checkout.includedTax') : t('checkout.tax')}</dt>
            <dd className="text-ink">{formatMoney(cart.tax_total, cur)}</dd>
          </div>
          <div className="flex justify-between pt-3 border-t border-hairline text-lg font-semibold text-ink">
            <dt>{t('checkout.total')}</dt>
            <dd>{formatMoney(cart.grand_total, cur)}</dd>
          </div>
        </dl>

        <button
          type="submit"
          disabled={submitting}
          className="w-full bg-accent text-accent-ink py-3.5 px-6 text-sm font-semibold control-radius hover:opacity-90 disabled:opacity-50 transition-opacity cursor-pointer"
        >
          {submitting ? t('checkout.placingOrder') : t('checkout.placeOrder')}
        </button>
      </aside>
    </form>
  );
}
