import type { APIRoute } from 'astro';
import { fetchPublicTheme, unwrapThemeResolution } from '@/lib/api-server';
import { buildCanonicalUrl } from '@/lib/format';
import { extractValidatedHost } from '@/lib/tenant';

export const GET: APIRoute = async ({ request }) => {
  const host = extractValidatedHost(request);
  const headers = {
    'Content-Type': 'text/plain; charset=utf-8',
    'Cache-Control': 'private, no-store',
    Vary: 'Host, X-Forwarded-Host',
  };

  if (!host) {
    return new Response('User-agent: *\nDisallow: /\n', { status: 400, headers });
  }

  const res = await fetchPublicTheme(host);
  const theme = res.ok ? unwrapThemeResolution(res.data) : null;
  if (!theme) {
    return new Response('User-agent: *\nDisallow: /\n', { status: 404, headers });
  }

  const sitemapUrl = buildCanonicalUrl(theme.domain, '/sitemap.xml');
  const body = [
    'User-agent: *',
    'Allow: /',
    'Disallow: /cart',
    'Disallow: /checkout',
    'Disallow: /orders/',
    'Disallow: /api/',
    `Sitemap: ${sitemapUrl}`,
    '',
  ].join('\n');

  return new Response(body, { status: 200, headers });
};
