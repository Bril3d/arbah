import { useMemo, useState } from 'react';
import { extractOptionAxes, formatMoney } from '@/lib/format';
import type { ApiErrorPayload, Cart, PublicProduct, PublicVariant } from '@/lib/types';

interface Props {
  product: PublicProduct;
}

function findMatchingVariant(
  variants: PublicVariant[],
  selected: Record<string, string>,
): PublicVariant | null {
  return (
    variants.find((v) =>
      Object.entries(selected).every(([axis, val]) => v.options[axis] === val),
    ) ?? null
  );
}

export default function ProductPurchaseIsland({ product }: Props) {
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
    const next = { ...selectedOptions, [axisName]: value };
    setSelectedOptions(next);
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
        setErrorMsg(body.error?.message ?? 'Unable to add this item to your cart.');
        return;
      }

      setAddedCart(body.cart);
      window.dispatchEvent(
        new CustomEvent('arbah:cart-updated', {
          detail: { itemCount: body.cart.item_count },
        }),
      );
    } catch {
      setErrorMsg('Network error while adding to your cart. Please try again.');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="space-y-2 pb-5 border-b border-hairline">
        <div className="flex items-baseline gap-3 tabular-nums">
          <span className="text-2xl font-semibold text-ink">
            {formatMoney(displayPrice, displayCurrency)}
          </span>
          {showCompare && (
            <span className="text-sm text-ink-muted line-through">
              {formatMoney(comparePrice, displayCurrency)}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-ink-muted">
          <span aria-live="polite" className={isAvailable ? 'text-success font-medium' : 'text-danger font-medium'}>
            {isAvailable
              ? typeof availableQty === 'number'
                ? `${availableQty} available`
                : 'In stock'
              : product.product_type === 'variable' && !activeVariant
                ? 'Combination unavailable'
                : 'Out of stock'}
          </span>
          {displaySku && (
            <span className="font-mono-code bg-muted px-2 py-0.5 border border-hairline text-ink">
              SKU: {displaySku}
            </span>
          )}
          {typeof displayWeight === 'number' && displayWeight > 0 && (
            <span className="tabular-nums">{displayWeight}g</span>
          )}
        </div>
      </div>

      {product.product_type === 'variable' && optionAxes.length > 0 && (
        <div className="space-y-4">
          {optionAxes.map((axis) => (
            <fieldset key={axis.name} className="space-y-2">
              <legend className="text-xs font-semibold text-ink">
                {axis.name}: <span className="font-normal text-ink-muted">{selectedOptions[axis.name] ?? ''}</span>
              </legend>
              <div className="flex flex-wrap gap-2">
                {axis.values.map((val) => {
                  const isSelected = selectedOptions[axis.name] === val;
                  const candidateMatch = findMatchingVariant(variants, {
                    ...selectedOptions,
                    [axis.name]: val,
                  });
                  const exists = Boolean(candidateMatch);
                  return (
                    <button
                      key={val}
                      type="button"
                      onClick={() => handleOptionSelect(axis.name, val)}
                      aria-pressed={isSelected}
                      className={`px-3.5 py-2 text-sm border control-radius transition-colors cursor-pointer ${
                        isSelected
                          ? 'bg-accent text-accent-ink border-accent font-medium'
                          : exists
                            ? 'bg-surface text-ink border-hairline hover:border-ink'
                            : 'bg-muted/60 text-ink-muted border-hairline hover:border-ink'
                      }`}
                    >
                      {val}
                    </button>
                  );
                })}
              </div>
            </fieldset>
          ))}
        </div>
      )}

      <div className="flex items-stretch gap-3">
        <div className="flex items-center border border-hairline bg-surface control-radius">
          <button
            type="button"
            onClick={() => setQuantity((q) => Math.max(1, q - 1))}
            disabled={!isAvailable || quantity <= 1}
            aria-label="Decrease quantity"
            className="w-10 h-11 flex items-center justify-center text-ink hover:bg-muted disabled:opacity-40 cursor-pointer"
          >
            −
          </button>
          <input
            type="number"
            min={1}
            max={maxQty}
            value={quantity}
            onChange={(e) => {
              const n = parseInt(e.target.value, 10);
              if (Number.isFinite(n) && n >= 1) {
                setQuantity(Math.min(n, maxQty));
              }
            }}
            aria-label="Quantity"
            className="w-12 text-center text-sm font-medium tabular-nums bg-transparent focus:outline-none"
          />
          <button
            type="button"
            onClick={() => setQuantity((q) => Math.min(maxQty, q + 1))}
            disabled={!isAvailable || quantity >= maxQty}
            aria-label="Increase quantity"
            className="w-10 h-11 flex items-center justify-center text-ink hover:bg-muted disabled:opacity-40 cursor-pointer"
          >
            +
          </button>
        </div>

        <button
          type="button"
          onClick={handleAddToBag}
          disabled={!isAvailable || submitting}
          className="flex-1 bg-accent text-accent-ink px-6 py-3 text-sm font-semibold control-radius transition-opacity hover:opacity-90 disabled:opacity-40 cursor-pointer"
        >
          {submitting ? 'Adding to cart...' : isAvailable ? 'Add to cart' : 'Out of stock'}
        </button>
      </div>

      {errorMsg && (
        <div role="alert" className="border border-danger/30 bg-danger/5 text-danger text-sm p-3.5 control-radius">
          {errorMsg}
        </div>
      )}

      {addedCart && (
        <div
          role="status"
          className="border border-hairline bg-muted/60 p-4 control-radius space-y-3"
        >
          <div className="flex items-center justify-between text-sm">
            <span className="font-medium text-ink">Added to your cart</span>
            <span className="tabular-nums text-ink-muted">
              {addedCart.item_count} {addedCart.item_count === 1 ? 'item' : 'items'} · {formatMoney(addedCart.grand_total, addedCart.currency_code)}
            </span>
          </div>
          <div className="flex gap-3">
            <a
              href="/cart"
              className="flex-1 text-center border border-ink bg-surface text-ink py-2 text-xs font-semibold control-radius hover:bg-muted transition-colors"
            >
              View cart
            </a>
            <a
              href="/checkout"
              className="flex-1 text-center bg-accent text-accent-ink py-2 text-xs font-semibold control-radius hover:opacity-90 transition-opacity"
            >
              Proceed to checkout
            </a>
          </div>
        </div>
      )}
    </div>
  );
}
