import { useEffect, useState } from 'react';
import {
  findMatchingVariant,
  useProductPurchase,
} from '@/components/commerce/useProductPurchase';
import { createTranslator } from '@/i18n';
import { buildLocalizedPathname, type SupportedLocale } from '@/i18n/config';
import { formatMoneyLocalized } from '@/i18n/format';
import type { PublicProduct } from '@/lib/types';

interface Props {
  product: PublicProduct;
  locale?: SupportedLocale;
  defaultLocale?: SupportedLocale;
}

const COLOR_HEX_MAP: Readonly<Record<string, string>> = {
  black: '#0A0A0A',
  'jet black': '#0A0A0A',
  white: '#FFFFFF',
  ivory: '#FFFFF0',
  cream: '#F5F0E1',
  beige: '#D9CEB2',
  sand: '#C9B79C',
  khaki: '#A39A7D',
  olive: '#556B2F',
  green: '#2E6F40',
  forest: '#1D462F',
  red: '#C81D25',
  signal: '#D72638',
  crimson: '#9B111E',
  burgundy: '#6E1423',
  blue: '#1E4E8C',
  navy: '#14213D',
  slate: '#475569',
  grey: '#71717A',
  gray: '#71717A',
  charcoal: '#27272A',
  silver: '#CBD5E1',
  yellow: '#EAB308',
  lime: '#D4F500',
  orange: '#EA580C',
  brown: '#5C4033',
  tan: '#B5895A',
  pink: '#E11D74',
  purple: '#6B21A8',
};

function resolveColorHex(value: string): string | null {
  const key = value.trim().toLowerCase();
  if (COLOR_HEX_MAP[key]) return COLOR_HEX_MAP[key]!;
  for (const [name, hex] of Object.entries(COLOR_HEX_MAP)) {
    if (key.includes(name)) return hex;
  }
  return null;
}

function isColorAxis(axisName: string): boolean {
  return /colou?r/i.test(axisName);
}

function isSizeAxis(axisName: string): boolean {
  return /size/i.test(axisName);
}

export default function PulseProductPurchaseIsland({
  product,
  locale = 'en',
  defaultLocale = 'en',
}: Props) {
  const t = createTranslator(locale);
  const formatMoney = (amount: string | null | undefined, currency: string) =>
    formatMoneyLocalized(amount, currency, locale);
  const href = (path: string) => buildLocalizedPathname(path, locale, defaultLocale);

  const {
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
  } = useProductPurchase(product, {
    addError: t('product.addError'),
    addNetworkError: t('product.addNetworkError'),
  });

  const [sizeGuideOpen, setSizeGuideOpen] = useState(false);

  useEffect(() => {
    if (!sizeGuideOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setSizeGuideOpen(false);
    };
    document.body.style.overflow = 'hidden';
    document.addEventListener('keydown', onKey);
    return () => {
      document.body.style.overflow = '';
      document.removeEventListener('keydown', onKey);
    };
  }, [sizeGuideOpen]);

  return (
    <div className="space-y-6">
      {/* Bold streetwear price + discount block */}
      <div className="space-y-2 pb-5 border-b border-hairline">
        <div className="flex flex-wrap items-center gap-3 tabular-nums">
          <span className="font-display text-3xl sm:text-4xl font-black tracking-tight text-ink leading-none">
            {formatMoney(displayPrice, displayCurrency)}
          </span>
          {showCompare && (
            <span className="text-base text-ink-muted line-through font-medium">
              {formatMoney(comparePrice, displayCurrency)}
            </span>
          )}
          {discountPercent !== null && discountPercent > 0 && (
            <span className="bg-header text-accent px-2.5 py-1 text-[11px] font-black uppercase tracking-[0.12em]">
              {t('product.percentOff', { percent: discountPercent })}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] font-semibold uppercase tracking-[0.08em]">
          <span
            aria-live="polite"
            className={isAvailable ? 'text-ink' : 'text-danger font-bold'}
          >
            {isAvailable
              ? typeof availableQty === 'number' && availableQty <= 5
                ? t('product.onlyLeft', { count: availableQty })
                : typeof availableQty === 'number'
                  ? t('product.inStockCount', { count: availableQty })
                  : t('common.inStock')
              : product.product_type === 'variable' && !activeVariant
                ? t('product.combinationUnavailable')
                : t('product.soldOut')}
          </span>
          {displaySku && (
            <span className="font-mono-code text-ink-muted">
              {t('product.sku')}: <bdi dir="ltr">{displaySku}</bdi>
            </span>
          )}
          {typeof displayWeight === 'number' && displayWeight > 0 && (
            <bdi dir="ltr" className="text-ink-muted tabular-nums">{displayWeight}g</bdi>
          )}
        </div>
      </div>

      {/* Variant selectors: circular color swatches & boxy size buttons */}
      {product.product_type === 'variable' && optionAxes.length > 0 && (
        <div className="space-y-5">
          {optionAxes.map((axis) => {
            const colorMode = isColorAxis(axis.name);
            const sizeMode = isSizeAxis(axis.name);

            return (
              <fieldset key={axis.name} className="space-y-2.5">
                <div className="flex items-center justify-between gap-2">
                  <legend className="text-xs font-black uppercase tracking-[0.12em] text-ink">
                    {axis.name}:{' '}
                    <span className="font-semibold normal-case tracking-normal text-ink-muted">
                      {selectedOptions[axis.name] ?? ''}
                    </span>
                  </legend>
                  {sizeMode && (
                    <button
                      type="button"
                      onClick={() => setSizeGuideOpen(true)}
                      className="inline-flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-[0.08em] text-ink underline underline-offset-4 hover:opacity-70 cursor-pointer"
                    >
                      <svg className="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
                        <path d="M21 7 7 21M16 2l6 6L8 22l-6-6L16 2Z" />
                      </svg>
                      <span>{t('product.sizeGuide')}</span>
                    </button>
                  )}
                </div>

                <div className="flex flex-wrap gap-2.5">
                  {axis.values.map((val) => {
                    const isSelected = selectedOptions[axis.name] === val;
                    const candidateMatch = findMatchingVariant(variants, {
                      ...selectedOptions,
                      [axis.name]: val,
                    });
                    const exists = Boolean(candidateMatch);
                    const hex = colorMode ? resolveColorHex(val) : null;

                    if (colorMode && hex) {
                      return (
                        <button
                          key={val}
                          type="button"
                          onClick={() => handleOptionSelect(axis.name, val)}
                          aria-pressed={isSelected}
                          aria-label={`${axis.name}: ${val}`}
                          title={val}
                          className={`w-9 h-9 rounded-full p-0.5 border-2 transition-all cursor-pointer flex items-center justify-center ${
                            isSelected
                              ? 'border-ink scale-105'
                              : exists
                                ? 'border-transparent hover:border-ink/40'
                                : 'border-transparent opacity-45 hover:opacity-80'
                          }`}
                        >
                          <span
                            className="w-full h-full rounded-full border border-ink/20 block"
                            style={{ backgroundColor: hex }}
                          />
                        </button>
                      );
                    }

                    return (
                      <button
                        key={val}
                        type="button"
                        onClick={() => handleOptionSelect(axis.name, val)}
                        aria-pressed={isSelected}
                        className={`min-w-[48px] h-11 px-4 text-xs font-black uppercase tracking-wider border transition-colors cursor-pointer ${
                          isSelected
                            ? 'bg-header text-accent border-header'
                            : exists
                              ? 'bg-canvas text-ink border-hairline hover:border-ink'
                              : 'bg-muted/60 text-ink-muted/70 border-hairline line-through hover:border-ink'
                        }`}
                      >
                        {val}
                      </button>
                    );
                  })}
                </div>
              </fieldset>
            );
          })}
        </div>
      )}

      {/* Quantity + bold full-width Add to Bag */}
      <div className="flex items-stretch gap-3">
        <div className="flex items-center border border-ink bg-canvas shrink-0">
          <button
            type="button"
            onClick={() => setQuantity((q) => Math.max(1, q - 1))}
            disabled={!isAvailable || quantity <= 1}
            aria-label={t('product.decreaseQty')}
            className="w-10 h-12 flex items-center justify-center text-ink font-bold hover:bg-muted disabled:opacity-35 cursor-pointer"
          >
            −
          </button>
          <input
            type="number"
            dir="ltr"
            min={1}
            max={maxQty}
            value={quantity}
            onChange={(e) => {
              const n = parseInt(e.target.value, 10);
              if (Number.isFinite(n) && n >= 1) {
                setQuantity(Math.min(n, maxQty));
              }
            }}
            aria-label={t('product.quantity')}
            className="w-11 text-center text-sm font-black tabular-nums bg-transparent focus:outline-none"
          />
          <button
            type="button"
            onClick={() => setQuantity((q) => Math.min(maxQty, q + 1))}
            disabled={!isAvailable || quantity >= maxQty}
            aria-label={t('product.increaseQty')}
            className="w-10 h-12 flex items-center justify-center text-ink font-bold hover:bg-muted disabled:opacity-35 cursor-pointer"
          >
            +
          </button>
        </div>

        <button
          type="button"
          onClick={handleAddToBag}
          disabled={!isAvailable || submitting}
          className="flex-1 h-12 bg-header text-accent px-6 text-xs font-black uppercase tracking-[0.16em] inline-flex items-center justify-center gap-2.5 hover:bg-accent hover:text-accent-ink transition-colors disabled:opacity-40 cursor-pointer"
        >
          <svg className="w-4 h-4 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
            <path d="M6 7h12l1 13H5L6 7Z" />
            <path d="M9 7V5a3 3 0 0 1 6 0v2" />
          </svg>
          <span>
            {submitting
              ? t('product.adding')
              : isAvailable
                ? t('product.addToBag')
                : t('product.soldOut')}
          </span>
        </button>
      </div>

      {errorMsg && (
        <div role="alert" className="border border-danger bg-danger/5 text-danger text-xs font-semibold p-3.5">
          {errorMsg}
        </div>
      )}

      {addedCart && (
        <div role="status" className="bg-header text-header-ink p-4 space-y-3 border border-ink">
          <div className="flex items-center justify-between gap-3 text-xs font-bold uppercase tracking-wider">
            <span className="text-accent">{t('product.addedToBag')}</span>
            <span className="tabular-nums">
              {addedCart.item_count} {addedCart.item_count === 1 ? t('cart.itemSingular') : t('cart.itemPlural')} · {formatMoney(addedCart.grand_total, addedCart.currency_code)}
            </span>
          </div>
          <div className="grid grid-cols-2 gap-2.5">
            <a
              href={href('/cart')}
              className="text-center border border-white/30 text-header-ink py-2.5 text-[11px] font-black uppercase tracking-[0.12em] hover:border-accent hover:text-accent transition-colors"
            >
              {t('product.viewBag')}
            </a>
            <a
              href={href('/checkout')}
              className="text-center bg-accent text-accent-ink py-2.5 text-[11px] font-black uppercase tracking-[0.12em] hover:opacity-90 transition-opacity"
            >
              {t('product.checkout')}
            </a>
          </div>
        </div>
      )}

      {/* Truthful 3-item service guarantee bar */}
      <div className="grid grid-cols-3 gap-2 pt-4 border-t border-hairline text-center">
        <div className="space-y-1">
          <svg className="w-4 h-4 mx-auto text-ink" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" aria-hidden="true">
            <path d="M5 17h14M1 3h4l2.7 10.4a2 2 0 0 0 2 1.6h8.7a2 2 0 0 0 2-1.6L22 7H6" />
          </svg>
          <div className="text-[10px] font-black uppercase tracking-wider text-ink">{t('product.trackedShipping')}</div>
          <div className="text-[10px] text-ink-muted leading-tight">{t('product.calculatedAtCheckout')}</div>
        </div>
        <div className="space-y-1 border-x border-hairline px-1">
          <svg className="w-4 h-4 mx-auto text-ink" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" aria-hidden="true">
            <path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
            <path d="M3 3v5h5" />
          </svg>
          <div className="text-[10px] font-black uppercase tracking-wider text-ink">{t('product.easyExchanges')}</div>
          <div className="text-[10px] text-ink-muted leading-tight">{t('product.clearGuidance')}</div>
        </div>
        <div className="space-y-1">
          <svg className="w-4 h-4 mx-auto text-ink" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" aria-hidden="true">
            <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z" />
          </svg>
          <div className="text-[10px] font-black uppercase tracking-wider text-ink">{t('product.secureOrder')}</div>
          <div className="text-[10px] text-ink-muted leading-tight">{t('product.verifiedTotals')}</div>
        </div>
      </div>

      {/* Size guide modal */}
      {sizeGuideOpen && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label={t('product.sizeGuideLabel')}
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/80 backdrop-blur-xs"
          onClick={(e) => {
            if (e.target === e.currentTarget) setSizeGuideOpen(false);
          }}
        >
          <div className="w-full max-w-lg bg-canvas border-2 border-ink p-6 space-y-5">
            <div className="flex items-center justify-between border-b border-hairline pb-3">
              <h2 className="font-display text-2xl font-black uppercase text-ink">{t('product.sizeGuide')}</h2>
              <button
                type="button"
                onClick={() => setSizeGuideOpen(false)}
                aria-label={t('product.closeSizeGuide')}
                className="w-8 h-8 border border-ink flex items-center justify-center text-ink hover:bg-header hover:text-accent cursor-pointer"
              >
                ×
              </button>
            </div>
            <p className="text-xs text-ink-muted">
              {t('product.sizeGuideNote')}
            </p>
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-start border-collapse tabular-nums">
                <thead>
                  <tr className="bg-header text-header-ink uppercase tracking-wider">
                    <th className="py-2 px-3">{t('product.sizeCol')}</th>
                    <th className="py-2 px-3">{t('product.chestCol')}</th>
                    <th className="py-2 px-3">{t('product.lengthCol')}</th>
                    <th className="py-2 px-3">{t('product.shoulderCol')}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-hairline">
                  <tr><td className="py-2 px-3 font-black">S</td><td className="py-2 px-3">56–58</td><td className="py-2 px-3">68</td><td className="py-2 px-3">52</td></tr>
                  <tr><td className="py-2 px-3 font-black">M</td><td className="py-2 px-3">59–61</td><td className="py-2 px-3">71</td><td className="py-2 px-3">54</td></tr>
                  <tr><td className="py-2 px-3 font-black">L</td><td className="py-2 px-3">62–64</td><td className="py-2 px-3">74</td><td className="py-2 px-3">56</td></tr>
                  <tr><td className="py-2 px-3 font-black">XL</td><td className="py-2 px-3">65–67</td><td className="py-2 px-3">76</td><td className="py-2 px-3">58</td></tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
