import { useEffect, useMemo, useRef, useState } from 'react';
import type {
  ApiErrorPayload,
  Cart,
  PublicOrder,
  PublicPaymentMethod,
  PublicShippingMethod,
} from '@/lib/types';

export interface AddressState {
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

export function emptyAddress(country = 'US', region = '', postal = ''): AddressState {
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

export interface CheckoutFlowMessages {
  shippingLookupError?: string;
  noShippingForZone?: (zone: string) => string;
  noShippingZone?: (country: string) => string;
  shippingCheckFailed?: string;
  discountApplyError?: string;
  phoneRequired?: string;
  errorBanner?: string;
  networkError?: string;
  orderPathPrefix?: string;
}

export function useCheckoutFlow(
  initialCart: Cart | null,
  paymentMethods: PublicPaymentMethod[],
  storeCurrency: string,
  defaultCountry = 'US',
  messages?: CheckoutFlowMessages,
) {
  const [cart, setCart] = useState<Cart | null>(initialCart);
  const [customerName, setCustomerName] = useState('');
  const [customerEmail, setCustomerEmail] = useState('');
  const [customerPhone, setCustomerPhone] = useState('');
  const [customerNote, setCustomerNote] = useState('');

  const [shippingAddress, setShippingAddress] = useState<AddressState>(() =>
    emptyAddress(
      initialCart?.estimated_destination?.country_code ?? defaultCountry,
      initialCart?.estimated_destination?.region_code ?? '',
      initialCart?.estimated_destination?.postal_code ?? '',
    ),
  );
  const [billingSameAsShipping, setBillingSameAsShipping] = useState(true);
  const [billingAddress, setBillingAddress] = useState<AddressState>(() => emptyAddress(defaultCountry));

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
        setRatesNote(data.error?.message ?? messages?.shippingLookupError ?? 'Unable to look up shipping rates.');
        return;
      }

      const methods = data.shipping_methods ?? [];
      setShippingZoneName(data.zone?.name ?? null);
      setShippingMethods(methods);

      if (methods.length === 0) {
        setSelectedShippingMethodId('');
        setRatesNote(
          data.zone
            ? (messages?.noShippingForZone
                ? messages.noShippingForZone(data.zone.name)
                : `No shipping methods enabled for ${data.zone.name}.`)
            : (messages?.noShippingZone
                ? messages.noShippingZone(cleanCountry)
                : `No shipping zone configured for ${cleanCountry}.`),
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
      setRatesNote(messages?.shippingCheckFailed ?? 'Failed to check shipping options.');
    } finally {
      setLoadingRates(false);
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function handleApplyDiscount(e?: React.SyntheticEvent) {
    e?.preventDefault();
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
        setErrorMsg(data.error?.message ?? messages?.discountApplyError ?? 'Discount code could not be applied.');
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

    const cleanPhone = customerPhone.trim();
    if (!cleanPhone) {
      setErrorMsg(messages?.phoneRequired ?? 'Phone number is required to place your order.');
      return;
    }

    setErrorMsg(null);
    setSubmitting(true);

    try {
      const body: Record<string, unknown> = {
        customer_name: customerName.trim(),
        customer_email: customerEmail.trim(),
        customer_phone: cleanPhone,
        customer_note: customerNote.trim(),
        payment_method: selectedPaymentMethod,
        shipping_address: {
          ...shippingAddress,
          phone: shippingAddress.phone.trim() || cleanPhone,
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
        setErrorMsg(
          data.error?.message ??
            messages?.errorBanner ??
            'Order could not be placed. Verify all details and try again.',
        );
        setSubmitting(false);
        return;
      }

      window.dispatchEvent(new CustomEvent('arbah:cart-updated', { detail: { itemCount: 0 } }));
      const prefix = messages?.orderPathPrefix ?? '/orders';
      window.location.assign(`${prefix}/${encodeURIComponent(data.order.order_number)}?placed=1`);
    } catch {
      setErrorMsg(
        messages?.networkError ??
          'Network error submitting your order. Please retry safely — duplicate orders are protected.',
      );
      setSubmitting(false);
    }
  }

  return {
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
  };
}
