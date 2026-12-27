import { useState } from 'react';
import type { ApiErrorPayload, Cart, PublicShippingMethod } from '@/lib/types';

export const COMMON_COUNTRIES = [
  { code: 'TN', label: 'Tunisia (TN)' },
  { code: 'FR', label: 'France (FR)' },
  { code: 'DE', label: 'Germany (DE)' },
  { code: 'US', label: 'United States (US)' },
  { code: 'CA', label: 'Canada (CA)' },
  { code: 'GB', label: 'United Kingdom (GB)' },
  { code: 'AE', label: 'United Arab Emirates (AE)' },
  { code: 'SA', label: 'Saudi Arabia (SA)' },
  { code: 'AU', label: 'Australia (AU)' },
];

export function emitCartCount(cart: Cart | null) {
  window.dispatchEvent(
    new CustomEvent('arbah:cart-updated', {
      detail: { itemCount: cart ? cart.item_count : 0 },
    }),
  );
}

export interface CartFlowMessages {
  updateError?: string;
  connectionError?: string;
}

export function useCartFlow(
  initialCart: Cart | null,
  storeCurrency: string,
  defaultCountry = 'US',
  messages?: CartFlowMessages,
) {
  const [cart, setCart] = useState<Cart | null>(initialCart);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [couponCode, setCouponCode] = useState('');
  const [countryCode, setCountryCode] = useState(
    initialCart?.estimated_destination?.country_code ?? defaultCountry,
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
        setErrorMsg(data.error?.message ?? messages?.updateError ?? 'Unable to update your shopping cart.');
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
      setErrorMsg(messages?.connectionError ?? 'Connection issue while updating your cart. Please try again.');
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
    setCouponCode('');
  }

  return {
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
  };
}
