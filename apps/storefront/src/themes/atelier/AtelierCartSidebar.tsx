import { useEffect, useState } from 'react';
import type { SupportedLocale } from '@/i18n/config';
import { formatMoneyLocalized } from '@/i18n/format';

interface CartItem {
  id: string;
  product_name?: string;
  name?: string;
  variant_name?: string | null;
  product_slug?: string;
  image_url?: string | null;
  quantity: number;
  unit_price?: string;
  line_total?: string;
}

interface Props {
  currency: string;
  locale: SupportedLocale;
  cartHref: string;
  checkoutHref: string;
  catalogHref: string;
}

export default function AtelierCartSidebar({
  currency,
  locale,
  cartHref,
  checkoutHref,
  catalogHref,
}: Props) {
  const [items, setItems] = useState<CartItem[]>([]);
  const [subtotal, setSubtotal] = useState<string>('0.00');
  const [loaded, setLoaded] = useState(false);

  const labels =
    locale === 'ar'
      ? {
          title: 'سلة التسوق',
          viewAll: 'عرض الكل',
          emptyTitle: 'سلتك فارغة حاليًا',
          emptySub: 'أضيفي مستحضراتك المفضلة لتظهر هنا فورًا.',
          browse: 'تصفّحي المنتجات',
          subtotal: 'المجموع الفرعي',
          checkout: 'إتمام الطلب',
        }
      : locale === 'fr'
        ? {
            title: 'Votre panier',
            viewAll: 'Voir tout',
            emptyTitle: 'Votre panier est vide',
            emptySub: 'Ajoutez vos soins favoris pour les retrouver ici.',
            browse: 'Parcourir la boutique',
            subtotal: 'Sous-total',
            checkout: 'Commander',
          }
        : {
            title: 'Your Cart',
            viewAll: 'View All',
            emptyTitle: 'Your bag is empty',
            emptySub: 'Add your favorite beauty essentials to see them here.',
            browse: 'Shop Essentials',
            subtotal: 'Subtotal',
            checkout: 'Checkout',
          };

  const fetchCart = async () => {
    if (typeof window !== 'undefined' && window.location.pathname.includes('/showcase/')) {
      setLoaded(true);
      return;
    }
    try {
      const res = await fetch('/api/storefront/public/cart', { credentials: 'same-origin' });
      if (!res.ok) {
        setLoaded(true);
        return;
      }
      const data = await res.json();
      const cart = data.cart ?? data;
      setItems(Array.isArray(cart.items) ? cart.items : []);
      setSubtotal(String(cart.subtotal ?? '0.00'));
    } catch {
      // Quietly keep empty state if preview/showcase has no backend session
    } finally {
      setLoaded(true);
    }
  };

  useEffect(() => {
    fetchCart();
    const onUpdate = () => {
      fetchCart();
    };
    window.addEventListener('arbah:cart-updated', onUpdate);
    return () => window.removeEventListener('arbah:cart-updated', onUpdate);
  }, []);

  const totalQty = items.reduce((s, it) => s + Number(it.quantity || 0), 0);

  return (
    <div className="rounded-[20px] border border-hairline bg-white p-5 space-y-4 shadow-[0_6px_24px_rgba(88,50,62,0.05)]">
      <div className="flex items-center justify-between gap-2 pb-3 border-b border-hairline">
        <h2 className="font-display text-base font-semibold text-ink">
          {labels.title} <span className="font-ui text-xs text-ink-muted tabular-nums">({totalQty})</span>
        </h2>
        <a href={cartHref} className="text-xs font-semibold text-accent hover:underline">
          {labels.viewAll}
        </a>
      </div>

      {!loaded ? (
        <div className="py-6 text-center text-xs text-ink-muted">...</div>
      ) : items.length === 0 ? (
        <div className="py-5 text-center space-y-3">
          <div className="w-11 h-11 mx-auto rounded-full bg-muted text-accent flex items-center justify-center">
            <svg className="w-5 h-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8">
              <path strokeLinecap="round" strokeLinejoin="round" d="M6 7h12l1 13H5L6 7Z" />
              <path strokeLinecap="round" d="M9 7V5.5a3 3 0 0 1 6 0V7" />
            </svg>
          </div>
          <p className="text-sm font-semibold text-ink">{labels.emptyTitle}</p>
          <p className="text-xs text-ink-muted leading-relaxed">{labels.emptySub}</p>
          <a
            href={catalogHref}
            className="inline-flex w-full items-center justify-center rounded-full bg-accent text-accent-ink py-2.5 px-4 text-xs font-semibold hover:opacity-90 transition-opacity"
          >
            {labels.browse}
          </a>
        </div>
      ) : (
        <div className="space-y-4">
          <ul className="space-y-3 max-h-[260px] overflow-y-auto pe-1">
            {items.slice(0, 5).map((item) => {
              const title = item.product_name || item.name || 'Item';
              const line = item.line_total || item.unit_price || '0.00';
              return (
                <li key={item.id} className="flex items-center gap-3">
                  <div className="w-12 h-12 rounded-xl bg-[#FDF8F9] border border-hairline overflow-hidden shrink-0 flex items-center justify-center">
                    {item.image_url ? (
                      <img src={item.image_url} alt={title} className="w-full h-full object-cover" />
                    ) : (
                      <span className="text-xs text-accent">✦</span>
                    )}
                  </div>
                  <div className="flex-1 min-w-0">
                    <p className="text-xs font-semibold text-ink truncate">{title}</p>
                    {item.variant_name && <p className="text-[11px] text-ink-muted truncate">{item.variant_name}</p>}
                    <p className="text-[11px] text-ink-muted tabular-nums">× {item.quantity}</p>
                  </div>
                  <span className="text-xs font-bold text-ink tabular-nums shrink-0">
                    <bdi dir="ltr">{formatMoneyLocalized(line, currency, locale)}</bdi>
                  </span>
                </li>
              );
            })}
          </ul>

          <div className="pt-3 border-t border-hairline space-y-3">
            <div className="flex items-center justify-between text-sm">
              <span className="text-ink-muted font-medium">{labels.subtotal}</span>
              <span className="font-bold text-ink tabular-nums">
                <bdi dir="ltr">{formatMoneyLocalized(subtotal, currency, locale)}</bdi>
              </span>
            </div>
            <a
              href={checkoutHref}
              className="inline-flex w-full items-center justify-center gap-2 rounded-full bg-accent text-accent-ink py-2.5 px-4 text-xs font-bold hover:opacity-90 transition-opacity"
            >
              <span>{labels.checkout}</span>
              <span className="rtl-flip">→</span>
            </a>
          </div>
        </div>
      )}
    </div>
  );
}
