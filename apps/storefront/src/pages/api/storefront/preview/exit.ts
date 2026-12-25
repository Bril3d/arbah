import type { APIRoute } from 'astro';
import { exitThemePreview } from '@/lib/api-server';
import {
  clearThemePreviewCookie,
  extractCookieValue,
  isRequestHttps,
  THEME_PREVIEW_COOKIE,
} from '@/lib/preview-cookie';
import { extractValidatedHost, verifyRequestOrigin } from '@/lib/tenant';

export const POST: APIRoute = async ({ request }) => {
  const host = extractValidatedHost(request);
  if (!host) {
    return new Response(JSON.stringify({ error: { code: 'invalid_host', message: 'Invalid host.' } }), {
      status: 400,
      headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
    });
  }

  const fetchSite = (request.headers.get('sec-fetch-site') ?? '').trim().toLowerCase();
  if (!request.headers.get('origin') && fetchSite === 'cross-site') {
    return new Response(
      JSON.stringify({ error: { code: 'csrf_origin_mismatch', message: 'Cross-origin request rejected.' } }),
      {
        status: 403,
        headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
      },
    );
  }
  if (!verifyRequestOrigin(request, host)) {
    return new Response(
      JSON.stringify({ error: { code: 'csrf_origin_mismatch', message: 'Cross-origin request rejected.' } }),
      {
        status: 403,
        headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
      },
    );
  }

  const cookieHeader = request.headers.get('cookie');
  const previewToken = extractCookieValue(cookieHeader, THEME_PREVIEW_COOKIE);
  if (previewToken) {
    await exitThemePreview(host, previewToken);
  }

  const isHttps = isRequestHttps(request);
  const accept = (request.headers.get('accept') ?? '').toLowerCase();
  const headers = new Headers({
    'Cache-Control': 'no-store',
    Vary: 'Host, X-Forwarded-Host, Cookie',
  });
  headers.append('Set-Cookie', clearThemePreviewCookie(isHttps));

  if (accept.includes('application/json') && !accept.includes('text/html')) {
    headers.set('Content-Type', 'application/json');
    return new Response(JSON.stringify({ exited: true }), { status: 200, headers });
  }

  headers.set('Location', '/');
  return new Response(null, { status: 303, headers });
};
