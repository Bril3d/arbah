import type { APIRoute } from 'astro';
import { getApiBaseUrl } from '@/lib/api-server';
import { serializeOrderReceiptCookie } from '@/lib/order-cookie';
import { extractValidatedHost, verifyRequestOrigin } from '@/lib/tenant';
import type { PublicOrder } from '@/lib/types';

const ALLOWED_EXACT_PATHS = new Set([
  'GET:public/cart',
  'POST:public/cart/items',
  'DELETE:public/cart',
  'POST:public/cart/discounts',
  'DELETE:public/cart/discounts',
  'POST:public/cart/shipping-estimate',
  'GET:public/shipping-methods',
  'GET:public/payment-methods',
  'POST:public/orders',
  'POST:public/orders/lookup',
]);

const CART_ITEM_ID_RE = /^public\/cart\/items\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function isAllowedStorefrontProxyRoute(method: string, relPath: string): boolean {
  const upperMethod = method.toUpperCase();
  if (relPath.includes('..') || relPath.startsWith('/')) {
    return false;
  }
  if (ALLOWED_EXACT_PATHS.has(`${upperMethod}:${relPath}`)) {
    return true;
  }
  if ((upperMethod === 'PATCH' || upperMethod === 'DELETE') && CART_ITEM_ID_RE.test(relPath)) {
    return true;
  }
  return false;
}

function jsonError(status: number, code: string, message: string): Response {
  return new Response(JSON.stringify({ error: { code, message } }), {
    status,
    headers: {
      'Content-Type': 'application/json',
      'Cache-Control': 'no-store',
    },
  });
}

export const ALL: APIRoute = async ({ params, request }) => {
  const relPath = (params['path'] ?? '').replace(/^\/+|\/+$/g, '');
  const method = request.method.toUpperCase();

  if (!isAllowedStorefrontProxyRoute(method, relPath)) {
    return jsonError(404, 'not_found', 'Endpoint not available.');
  }

  const host = extractValidatedHost(request);
  if (!host) {
    return jsonError(400, 'invalid_host', 'Valid storefront hostname is required.');
  }

  if (method !== 'GET' && method !== 'HEAD' && !verifyRequestOrigin(request, host)) {
    return jsonError(403, 'csrf_origin_mismatch', 'Cross-origin mutation rejected.');
  }

  const reqUrl = new URL(request.url);
  const targetUrl = `${getApiBaseUrl()}/${relPath}${reqUrl.search}`;

  const upstreamHeaders: Record<string, string> = {
    Accept: 'application/json',
    'X-Forwarded-Host': host,
  };

  const cookie = request.headers.get('cookie');
  if (cookie) {
    upstreamHeaders['Cookie'] = cookie;
  }
  const idempotencyKey = request.headers.get('idempotency-key');
  if (idempotencyKey) {
    upstreamHeaders['Idempotency-Key'] = idempotencyKey;
  }

  let bodyText: string | undefined;
  if (method !== 'GET' && method !== 'HEAD') {
    bodyText = await request.text();
    if (bodyText) {
      upstreamHeaders['Content-Type'] = 'application/json';
    }
  }

  let upstreamResp: Response;
  try {
    upstreamResp = await fetch(targetUrl, {
      method,
      headers: upstreamHeaders,
      body: bodyText ?? undefined,
    });
  } catch {
    return jsonError(503, 'upstream_unavailable', 'Storefront API is temporarily unavailable.');
  }

  const respText = await upstreamResp.text();
  const outHeaders = new Headers({
    'Content-Type': upstreamResp.headers.get('content-type') ?? 'application/json',
    'Cache-Control': 'no-store',
    Vary: 'Host, X-Forwarded-Host, Cookie',
  });

  const getSetCookie = (upstreamResp.headers as Headers & { getSetCookie?: () => string[] }).getSetCookie;
  if (typeof getSetCookie === 'function') {
    for (const c of getSetCookie.call(upstreamResp.headers)) {
      outHeaders.append('Set-Cookie', c);
    }
  }

  // On successful guest order creation or lookup, store the access token in a short-lived
  // same-origin HttpOnly cookie scoped to /orders instead of exposing tokens in URLs or localStorage.
  if (
    upstreamResp.ok &&
    (relPath === 'public/orders' || relPath === 'public/orders/lookup') &&
    respText
  ) {
    try {
      const parsed = JSON.parse(respText) as {
        order?: PublicOrder;
        guest_access_token?: string;
      };
      const isHttps = reqUrl.protocol === 'https:' || request.headers.get('x-forwarded-proto') === 'https';
      if (relPath === 'public/orders' && parsed.order?.order_number && parsed.guest_access_token) {
        outHeaders.append(
          'Set-Cookie',
          serializeOrderReceiptCookie(
            {
              orderNumber: parsed.order.order_number,
              accessToken: parsed.guest_access_token,
            },
            isHttps,
          ),
        );
      } else if (relPath === 'public/orders/lookup' && parsed.order?.order_number && bodyText) {
        const lookupReq = JSON.parse(bodyText) as { access_token?: string };
        if (lookupReq.access_token) {
          outHeaders.append(
            'Set-Cookie',
            serializeOrderReceiptCookie(
              {
                orderNumber: parsed.order.order_number,
                accessToken: lookupReq.access_token.trim(),
              },
              isHttps,
            ),
          );
        }
      }
    } catch {
      // Non-fatal; return upstream body intact.
    }
  }

  return new Response(respText, {
    status: upstreamResp.status,
    headers: outHeaders,
  });
};
