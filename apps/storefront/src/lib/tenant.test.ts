import { describe, expect, it } from 'vitest';
import { isAllowedStorefrontProxyRoute } from '@/pages/api/storefront/[...path]';
import { resolveRequestHostname, verifyRequestOrigin } from './tenant';

describe('resolveRequestHostname', () => {
  it('normalizes valid multi-label hosts and strips ports/trailing dots', () => {
    expect(
      resolveRequestHostname({
        hostHeader: 'Shop-A.Localhost:4321',
        forwardedHostHeader: null,
        trustForwardedHost: false,
        isDevMode: false,
      }),
    ).toBe('shop-a.localhost');

    expect(
      resolveRequestHostname({
        hostHeader: 'store.Example.COM.',
        forwardedHostHeader: null,
        trustForwardedHost: false,
        isDevMode: false,
      }),
    ).toBe('store.example.com');
  });

  it('ignores untrusted X-Forwarded-Host headers', () => {
    expect(
      resolveRequestHostname({
        hostHeader: 'shop-a.localhost:4321',
        forwardedHostHeader: 'evil-tenant.example.com',
        trustForwardedHost: false,
        isDevMode: false,
      }),
    ).toBe('shop-a.localhost');
  });

  it('uses X-Forwarded-Host only when proxy is explicitly trusted', () => {
    expect(
      resolveRequestHostname({
        hostHeader: '127.0.0.1:4321',
        forwardedHostHeader: 'shop-b.example.com',
        trustForwardedHost: true,
        isDevMode: false,
      }),
    ).toBe('shop-b.example.com');
  });

  it('rejects raw IPs, single-label hosts, paths, and spoofed comma lists', () => {
    for (const bad of ['localhost', '127.0.0.1', '[::1]:4321', 'a.example/path', 'a.example,b.example', 'a.123']) {
      expect(
        resolveRequestHostname({
          hostHeader: bad,
          forwardedHostHeader: null,
          trustForwardedHost: false,
          isDevMode: false,
        }),
      ).toBeNull();
    }
  });

  it('applies dev fallback host ONLY in dev mode for bare localhost', () => {
    expect(
      resolveRequestHostname({
        hostHeader: 'localhost:4321',
        forwardedHostHeader: null,
        trustForwardedHost: false,
        isDevMode: true,
        devFallbackHost: 'shop-a.localhost',
      }),
    ).toBe('shop-a.localhost');

    expect(
      resolveRequestHostname({
        hostHeader: 'localhost:4321',
        forwardedHostHeader: null,
        trustForwardedHost: false,
        isDevMode: false,
        devFallbackHost: 'shop-a.localhost',
      }),
    ).toBeNull();
  });
});

describe('verifyRequestOrigin and BFF route allowlist', () => {
  it('enforces same-origin host checks', () => {
    const okReq = new Request('http://shop-a.localhost:4321/api/storefront/public/cart', {
      method: 'POST',
      headers: { Origin: 'http://shop-a.localhost:4321' },
    });
    expect(verifyRequestOrigin(okReq, 'shop-a.localhost')).toBe(true);

    const evilReq = new Request('http://shop-a.localhost:4321/api/storefront/public/cart', {
      method: 'POST',
      headers: { Origin: 'https://attacker.example.com' },
    });
    expect(verifyRequestOrigin(evilReq, 'shop-a.localhost')).toBe(false);
  });

  it('permits only whitelisted public storefront endpoints', () => {
    expect(isAllowedStorefrontProxyRoute('POST', 'public/cart/items')).toBe(true);
    expect(
      isAllowedStorefrontProxyRoute('PATCH', 'public/cart/items/11111111-1111-4111-8111-111111111111'),
    ).toBe(true);
    expect(isAllowedStorefrontProxyRoute('POST', 'public/orders')).toBe(true);

    expect(isAllowedStorefrontProxyRoute('GET', 'orders')).toBe(false);
    expect(isAllowedStorefrontProxyRoute('POST', 'discounts')).toBe(false);
    expect(isAllowedStorefrontProxyRoute('GET', '../tenants')).toBe(false);
    expect(isAllowedStorefrontProxyRoute('PATCH', 'public/cart/items/not-a-uuid')).toBe(false);
  });
});
