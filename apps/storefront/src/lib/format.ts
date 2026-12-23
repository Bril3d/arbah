import type { PublicProduct, PublicStoreResolution, PublicVariant } from './types';

export function formatMoney(amountStr: string | null | undefined, currencyCode: string): string {
  const num = Number(amountStr ?? '0');
  if (!Number.isFinite(num)) {
    return `${currencyCode} ${amountStr ?? '0.00'}`;
  }
  try {
    return new Intl.NumberFormat('en-US', {
      style: 'currency',
      currency: currencyCode || 'USD',
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(num);
  } catch {
    return `${currencyCode} ${num.toFixed(2)}`;
  }
}

export function formatPriceRange(product: PublicProduct): string {
  const cur = product.currency_code;
  if (product.product_type === 'simple') {
    return formatMoney(product.price, cur);
  }
  if (product.min_price && product.max_price && product.min_price !== product.max_price) {
    return `${formatMoney(product.min_price, cur)} – ${formatMoney(product.max_price, cur)}`;
  }
  return formatMoney(product.min_price ?? product.max_price ?? '0.00', cur);
}

export function formatTimestamp(iso: string, timeZone: string): string {
  try {
    return new Intl.DateTimeFormat('en-US', {
      dateStyle: 'medium',
      timeStyle: 'short',
      timeZone: timeZone || 'UTC',
    }).format(new Date(iso));
  } catch {
    return new Date(iso).toUTCString();
  }
}

export function buildCanonicalUrl(domain: string, pathname: string, protocol = 'https:'): string {
  const proto = domain.endsWith('.localhost') || domain.endsWith('.local') || domain.endsWith('.test') ? 'http:' : protocol;
  const cleanPath = pathname.startsWith('/') ? pathname : `/${pathname}`;
  return `${proto}//${domain}${cleanPath}`;
}

export function buildProductImageFallback(product: PublicProduct): string | null {
  if (product.categories) {
    for (const cat of product.categories) {
      if (cat.image_url) {
        return cat.image_url;
      }
    }
  }
  return null;
}

export function buildProductJsonLd(
  store: PublicStoreResolution,
  product: PublicProduct,
  canonicalUrl: string,
): Record<string, unknown> {
  const offers: Record<string, unknown>[] = [];
  if (product.product_type === 'simple' && product.price) {
    offers.push({
      '@type': 'Offer',
      sku: product.sku ?? undefined,
      priceCurrency: product.currency_code,
      price: product.price,
      availability: product.in_stock ? 'https://schema.org/InStock' : 'https://schema.org/OutOfStock',
      url: canonicalUrl,
    });
  } else if (product.variants && product.variants.length > 0) {
    for (const v of product.variants) {
      offers.push({
        '@type': 'Offer',
        sku: v.sku,
        priceCurrency: v.currency_code,
        price: v.price,
        availability: v.in_stock ? 'https://schema.org/InStock' : 'https://schema.org/OutOfStock',
        url: canonicalUrl,
      });
    }
  }

  return {
    '@context': 'https://schema.org',
    '@type': 'Product',
    name: product.name,
    description: product.seo_description || product.short_description || product.description,
    sku: product.sku ?? undefined,
    brand: product.brand ? { '@type': 'Brand', name: product.brand } : { '@type': 'Brand', name: store.store_name },
    url: canonicalUrl,
    offers: offers.length === 1 ? offers[0] : offers,
  };
}

export function extractOptionAxes(variants: PublicVariant[]): Array<{ name: string; values: string[] }> {
  const map = new Map<string, string[]>();
  for (const v of variants) {
    for (const [k, val] of Object.entries(v.options)) {
      const existing = map.get(k) ?? [];
      if (!existing.includes(val)) {
        existing.push(val);
      }
      map.set(k, existing);
    }
  }
  return Array.from(map.entries()).map(([name, values]) => ({ name, values }));
}
