import type { APIRoute } from 'astro';
import { buildLocalizedPathname, resolveStoreLocaleConfig } from '@/i18n/config';
import {
  fetchPublicCategories,
  fetchPublicProducts,
  fetchPublicTheme,
  unwrapThemeResolution,
} from '@/lib/api-server';
import { buildCanonicalUrl } from '@/lib/format';
import { extractValidatedHost } from '@/lib/tenant';

function escapeXml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&apos;');
}

export const GET: APIRoute = async ({ request }) => {
  const headers = {
    'Content-Type': 'application/xml; charset=utf-8',
    'Cache-Control': 'private, no-store',
    Vary: 'Host, X-Forwarded-Host',
  };

  const host = extractValidatedHost(request);
  if (!host) {
    return new Response('<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"/>', {
      status: 400,
      headers,
    });
  }

  const themeRes = await fetchPublicTheme(host);
  const theme = themeRes.ok ? unwrapThemeResolution(themeRes.data) : null;
  if (!theme) {
    return new Response('<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"/>', {
      status: 404,
      headers,
    });
  }

  const domain = theme.domain;
  const localeConfig = resolveStoreLocaleConfig(theme.locale);
  const [catRes, prodRes] = await Promise.all([
    fetchPublicCategories(host),
    fetchPublicProducts(host, { limit: 100 }),
  ]);

  const basePaths: string[] = ['/', '/products'];
  if (catRes.ok && catRes.data?.categories) {
    for (const c of catRes.data.categories) {
      basePaths.push(`/categories/${encodeURIComponent(c.slug)}`);
    }
  }
  if (prodRes.ok && prodRes.data?.products) {
    for (const p of prodRes.data.products) {
      basePaths.push(`/products/${encodeURIComponent(p.slug)}`);
    }
  }

  const urls: string[] = [];
  for (const basePath of basePaths) {
    for (const loc of localeConfig.enabled_locales) {
      urls.push(
        buildCanonicalUrl(domain, buildLocalizedPathname(basePath, loc, localeConfig.default_locale)),
      );
    }
  }

  const xml = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ...urls.map((u) => `  <url><loc>${escapeXml(u)}</loc></url>`),
    '</urlset>',
  ].join('\n');

  return new Response(xml, { status: 200, headers });
};
