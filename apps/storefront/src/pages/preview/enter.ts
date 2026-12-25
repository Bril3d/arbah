import type { APIRoute } from 'astro';
import { exchangeThemePreviewCode } from '@/lib/api-server';
import {
  clearThemePreviewCookie,
  isRequestHttps,
  serializeThemePreviewCookie,
  THEME_PREVIEW_MAX_AGE,
} from '@/lib/preview-cookie';
import { extractValidatedHost } from '@/lib/tenant';

function previewError(status: number, message: string, clearCookieHeader?: string): Response {
  const headers = new Headers({
    'Content-Type': 'text/plain; charset=utf-8',
    'Cache-Control': 'no-store',
    'Referrer-Policy': 'no-referrer',
    'X-Content-Type-Options': 'nosniff',
  });
  if (clearCookieHeader) {
    headers.append('Set-Cookie', clearCookieHeader);
  }
  return new Response(message, { status, headers });
}

export const GET: APIRoute = async ({ request }) => {
  const isHttps = isRequestHttps(request);
  const host = extractValidatedHost(request);
  if (!host) {
    return previewError(400, 'Invalid storefront host.');
  }

  const reqUrl = new URL(request.url);
  const code = (reqUrl.searchParams.get('code') ?? '').trim();
  if (!code || code.length > 256 || /\s/.test(code)) {
    return previewError(400, 'Missing or invalid preview exchange code.', clearThemePreviewCookie(isHttps));
  }

  const res = await exchangeThemePreviewCode(host, code);
  if (!res.ok || !res.data?.preview_token) {
    const status = res.status === 503 ? 503 : res.status === 404 ? 404 : 401;
    return previewError(
      status,
      status === 503
        ? 'Storefront preview service is temporarily unavailable.'
        : 'Preview link is invalid or expired. Start a new preview from Merchant Admin.',
      clearThemePreviewCookie(isHttps),
    );
  }

  const headers = new Headers({
    'Cache-Control': 'no-store',
    'Referrer-Policy': 'no-referrer',
    'X-Content-Type-Options': 'nosniff',
    Vary: 'Host, X-Forwarded-Host',
    Location: '/',
  });
  headers.append(
    'Set-Cookie',
    serializeThemePreviewCookie(res.data.preview_token, isHttps, THEME_PREVIEW_MAX_AGE),
  );

  return new Response(null, { status: 303, headers });
};
