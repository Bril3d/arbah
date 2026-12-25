import { describe, expect, it } from 'vitest';
import {
  ALL,
  MAX_PROXY_BODY_BYTES,
  isAllowedStorefrontProxyRoute,
  readBoundedBody,
} from '@/pages/api/storefront/[...path]';

function makeChunkedRequest(chunks: Uint8Array[]): Request {
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const ch of chunks) controller.enqueue(ch);
      controller.close();
    },
  });
  return new Request('http://shop-a.localhost:4321/api/storefront/public/orders', {
    method: 'POST',
    headers: {
      Host: 'shop-a.localhost:4321',
      Origin: 'http://shop-a.localhost:4321',
      'Content-Type': 'application/json',
    },
    body: stream,
    // @ts-expect-error Node/undici requires duplex for streaming request bodies
    duplex: 'half',
  });
}

describe('Storefront BFF Proxy (AUD-009)', () => {
  it('streams and cancels oversized chunked body without Content-Length before buffering', async () => {
    let emitted = 0;
    const stream = new ReadableStream<Uint8Array>({
      pull(controller) {
        emitted += 1;
        controller.enqueue(new Uint8Array(16 * 1024));
        if (emitted > 20) controller.close();
      },
    });
    const req = new Request('http://shop-a.localhost:4321/api/storefront/public/orders', {
      method: 'POST',
      headers: {
        Host: 'shop-a.localhost:4321',
        Origin: 'http://shop-a.localhost:4321',
        'Content-Type': 'application/json',
      },
      body: stream,
      // @ts-expect-error duplex required by undici
      duplex: 'half',
    });

    const res = await readBoundedBody(req, MAX_PROXY_BODY_BYTES);
    expect(res).toEqual({ ok: false, status: 413 });
    expect(emitted).toBeLessThanOrEqual(6);
  });

  it('rejects oversized declared Content-Length immediately', async () => {
    const req = new Request('http://shop-a.localhost:4321/api/storefront/public/orders', {
      method: 'POST',
      headers: {
        'Content-Length': String(MAX_PROXY_BODY_BYTES + 1),
      },
      body: '{}',
    });
    const res = await readBoundedBody(req, MAX_PROXY_BODY_BYTES);
    expect(res).toEqual({ ok: false, status: 413 });
  });

  it('reads normal multi-chunk JSON body accurately', async () => {
    const enc = new TextEncoder();
    const req = makeChunkedRequest([enc.encode('{"note":'), enc.encode('"hello"}')]);
    const res = await readBoundedBody(req, MAX_PROXY_BODY_BYTES);
    expect(res).toEqual({ ok: true, text: '{"note":"hello"}' });
  });

  it('handles empty request bodies cleanly', async () => {
    const req = new Request('http://shop-a.localhost:4321/api/storefront/public/cart', {
      method: 'DELETE',
    });
    const res = await readBoundedBody(req, MAX_PROXY_BODY_BYTES);
    expect(res).toEqual({ ok: true, text: '' });
  });

  it('rejects unsupported methods and disallowed paths with 404', async () => {
    expect(isAllowedStorefrontProxyRoute('PUT', 'public/orders')).toBe(false);
    expect(isAllowedStorefrontProxyRoute('POST', 'auth/login')).toBe(false);
    expect(isAllowedStorefrontProxyRoute('GET', '../secret')).toBe(false);

    const resp = await ALL({
      params: { path: 'auth/login' },
      request: new Request('http://shop-a.localhost:4321/api/storefront/auth/login', {
        method: 'POST',
        headers: { Host: 'shop-a.localhost:4321' },
      }),
    } as unknown as Parameters<typeof ALL>[0]);
    expect(resp.status).toBe(404);
  });
});
