import { useMemo, useState } from 'react';
import { extractOptionAxes } from '@/lib/format';
import type { ApiErrorPayload, Cart, PublicProduct, PublicVariant } from '@/lib/types';

export function findMatchingVariant(
  variants: PublicVariant[],
  selected: Record<string, string>,
): PublicVariant | null {
  return (
    variants.find((v) =>
      Object.entries(selected).every(([axis, val]) => v.options[axis] === val),
    ) ?? null
  );
}

export interface ProductPurchaseMessages {
  addError?: string;
  addNetworkError?: string;
}

export function useProductPurchase(product: PublicProduct, messages?: ProductPurchaseMessages) {
  const variants = product.variants ?? [];
  const optionAxes = useMemo(() => extractOptionAxes(variants), [variants]);

  const initialVariant = useMemo(() => {
    if (product.product_type !== 'variable' || variants.length === 0) return null;
    return variants.find((v) => v.in_stock) ?? variants[0] ?? null;
  }, [product.product_type, variants]);

  const [selectedOptions, setSelectedOptions] = useState<Record<string, string>>(() => {
    return initialVariant ? { ...initialVariant.options } : {};
  });
  const [quantity, setQuantity] = useState<number>(1);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [addedCart, setAddedCart] = useState<Cart | null>(null);

  const activeVariant = useMemo(() => {
    if (product.product_type !== 'variable') return null;
    return findMatchingVariant(variants, selectedOptions);
  }, [product.product_type, variants, selectedOptions]);

  const isAvailable =
    product.product_type === 'simple' ? product.in_stock : Boolean(activeVariant?.in_stock);

  const availableQty =
    product.product_type === 'simple'
      ? product.available_quantity
      : activeVariant?.available_quantity;

  const displayPrice =
    product.product_type === 'simple'
      ? product.price ?? '0.00'
      : activeVariant?.price ?? product.min_price ?? '0.00';

  const comparePrice =
    product.product_type === 'simple'
      ? product.compare_at_price
      : activeVariant?.compare_at_price;

  const showCompare =
    Boolean(comparePrice) && Number(comparePrice) > Number(displayPrice);

  const discountPercent = showCompare && Number(comparePrice) > 0
    ? Math.round(((Number(comparePrice) - Number(displayPrice)) / Number(comparePrice)) * 100)
    : null;

  const displayCurrency =
    product.product_type === 'simple'
      ? product.currency_code
      : activeVariant?.currency_code ?? product.currency_code;

  const displaySku =
    product.product_type === 'simple' ? product.sku : activeVariant?.sku;

  const displayWeight =
    product.product_type === 'simple'
      ? product.weight_grams
      : activeVariant?.weight_grams ?? product.weight_grams;

  const maxQty =
    typeof availableQty === 'number' && availableQty > 0 ? Math.min(availableQty, 99) : 99;

  function handleOptionSelect(axisName: string, value: string) {
    setErrorMsg(null);
    setSelectedOptions((prev) => ({ ...prev, [axisName]: value }));
    setQuantity(1);
  }

  async function handleAddToBag() {
    if (!isAvailable || submitting) return;
    setSubmitting(true);
    setErrorMsg(null);

    try {
      const payload: { product_id: string; variant_id?: string; quantity: number } = {
        product_id: product.id,
        quantity,
      };
      if (product.product_type === 'variable' && activeVariant) {
        payload.variant_id = activeVariant.id;
      }

      const resp = await fetch('/api/storefront/public/cart/items', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });

      const body = (await resp.json().catch(() => ({}))) as { cart?: Cart } & ApiErrorPayload;
      if (!resp.ok || !body.cart) {
        setErrorMsg(body.error?.message ?? messages?.addError ?? 'Unable to add this item to your cart.');
        return;
      }

      setAddedCart(body.cart);
      window.dispatchEvent(
        new CustomEvent('arbah:cart-updated', {
          detail: { itemCount: body.cart.item_count },
        }),
      );
    } catch {
      setErrorMsg(messages?.addNetworkError ?? 'Network error while adding to your cart. Please try again.');
    } finally {
      setSubmitting(false);
    }
  }

  return {
    variants,
    optionAxes,
    selectedOptions,
    activeVariant,
    quantity,
    setQuantity,
    maxQty,
    submitting,
    errorMsg,
    addedCart,
    isAvailable,
    availableQty,
    displayPrice,
    comparePrice,
    showCompare,
    discountPercent,
    displayCurrency,
    displaySku,
    displayWeight,
    handleOptionSelect,
    handleAddToBag,
  };
}
