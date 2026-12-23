import type { APIRoute } from 'astro';
import {
  fetchPublicCategories,
  fetchPublicProducts,
  resolvePublicStore,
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

  const storeRes = await resolvePublicStore(host);
  if (!storeRes.ok || !storeRes.data?.store) {
    return new Response('<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"/>', {
      status: 404,
      headers,
    });
  }

  const domain = storeRes.data.store.domain;
  const [catRes, prodRes] = await Promise.all([
    fetchPublicCategories(host),
    fetchPublicProducts(host, { limit: 100 }),
  ]);

  const urls: string[] = [
    buildCanonicalUrl(domain, '/'),
    buildCanonicalUrl(domain, '/products'),
  ];

  if (catRes.ok && catRes.data?.categories) {
    for (const c of catRes.data.categories) {
      urls.push(buildCanonicalUrl(domain, `/categories/${encodeURIComponent(c.slug)}`));
    }
  }
  if (prodRes.ok && prodRes.data?.products) {
    for (const p of prodRes.data.products) {
      urls.push(buildCanonicalUrl(domain, `/products/${encodeURIComponent(p.slug)}`));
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
