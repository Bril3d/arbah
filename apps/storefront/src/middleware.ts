import { defineMiddleware } from 'astro:middleware';
import { parseLocalizedPathname } from '@/i18n/config';
import { extractValidatedHost, verifyRequestOrigin } from '@/lib/tenant';

const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS']);

export const onRequest = defineMiddleware(async (context, next) => {
  const { request, url, locals } = context;
  const method = request.method.toUpperCase();

  if (!SAFE_METHODS.has(method)) {
    const host = extractValidatedHost(request);
    if (!host) {
      return new Response(
        JSON.stringify({
          error: { code: 'invalid_host', message: 'Valid storefront hostname is required.' },
        }),
        {
          status: 400,
          headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
        },
      );
    }

    const fetchSite = (request.headers.get('sec-fetch-site') ?? '').trim().toLowerCase();
    if (fetchSite && fetchSite !== 'same-origin' && fetchSite !== 'none') {
      return new Response(
        JSON.stringify({
          error: { code: 'csrf_origin_mismatch', message: 'Cross-site request rejected.' },
        }),
        {
          status: 403,
          headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
        },
      );
    }

    if (!verifyRequestOrigin(request, host)) {
      return new Response(
        JSON.stringify({
          error: { code: 'csrf_origin_mismatch', message: 'Cross-origin request rejected.' },
        }),
        {
          status: 403,
          headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
        },
      );
    }

    return next();
  }

  // Localized URL prefix support (/en/..., /fr/..., /ar/...) without duplicating routes
  // or interfering with Host-based tenant resolution, /api/*, or /preview/*.
  // Preserve locals across Astro's internal rewrite pass so /ar -> / does not clear urlLocale.
  if (locals.urlLocale === undefined) {
    const parsed = parseLocalizedPathname(url.pathname);
    locals.urlLocale = parsed.locale;
    locals.basePathname = parsed.basePathname;

    if (parsed.locale && parsed.basePathname !== url.pathname) {
      return context.rewrite(`${parsed.basePathname}${url.search}`);
    }
  }

  return next();
});
