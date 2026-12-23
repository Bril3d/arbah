import http, { type IncomingMessage, type ServerResponse } from 'node:http';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

const entryUrl = new URL('../../dist/server/entry.mjs', import.meta.url);
const hasBuild = existsSync(fileURLToPath(entryUrl));

interface MockStoreFixture {
  store_id: string;
  tenant_id: string;
  store_name: string;
  store_slug: string;
  currency_code: string;
  time_zone: string;
  domain: string;
  public_settings: Record<string, unknown>;
}

const STORE_A: MockStoreFixture = {
  store_id: '00000000-0000-0000-0000-000000000101',
  tenant_id: '00000000-0000-0000-0000-000000000001',
  store_name: 'Atelier Alpha',
  store_slug: 'alpha',
  currency_code: 'USD',
  time_zone: 'UTC',
  domain: 'alpha.localhost',
  public_settings: {
    branding: { name: 'Atelier Alpha Goods', tagline: 'Precision everyday tools' },
    palette: { primary: '#1B4332' },
    seo: { title: 'Atelier Alpha — Architectural Goods' },
  },
};

const STORE_B: MockStoreFixture = {
  store_id: '00000000-0000-0000-0000-000000000202',
  tenant_id: '00000000-0000-0000-0000-000000000002',
  store_name: 'Nordic Beta',
  store_slug: 'beta',
  currency_code: 'EUR',
  time_zone: 'Europe/Berlin',
  domain: 'beta.localhost',
  public_settings: {
    branding: { name: 'Nordic Beta Atelier' },
    palette: { primary: '#1D3557' },
    seo: { title: 'Nordic Beta — Ceramic Objects' },
  },
};

describe.runIf(hasBuild)('Storefront SSR & BFF Multi-Tenant Isolation E2E', () => {
  let mockApiServer: http.Server;
  let storefrontServer: http.Server;
  let storefrontPort = 0;
  const cartItemsByDomain = new Map<string, number>();
  const placedOrdersByNumber = new Map<string, { domain: string; token: string; order: Record<string, unknown> }>();
  const idempKeys = new Set<string>();

  beforeAll(async () => {
    mockApiServer = http.createServer(async (req: IncomingMessage, res: ServerResponse) => {
      const fwdHost = (req.headers['x-forwarded-host'] as string | undefined) ?? '';
      const host = fwdHost.toLowerCase();
      const url = new URL(req.url ?? '/', 'http://127.0.0.1');

      const chunks: Buffer[] = [];
      for await (const c of req) chunks.push(c as Buffer);
      const rawBody = Buffer.concat(chunks).toString('utf8');

      const sendJson = (status: number, body: unknown, extraHeaders: Record<string, string> = {}) => {
        res.writeHead(status, { 'Content-Type': 'application/json', ...extraHeaders });
        res.end(JSON.stringify(body));
      };

      const store = host === STORE_A.domain ? STORE_A : host === STORE_B.domain ? STORE_B : null;
      if (!store) {
        return sendJson(404, { error: { code: 'store_not_found', message: 'storefront not found' } });
      }

      if (url.pathname === '/api/v1/public/store-resolution') {
        return sendJson(200, { store });
      }
      if (url.pathname === '/api/v1/public/categories') {
        return sendJson(200, {
          categories:
            store === STORE_A
              ? [{ id: 'cat-a1', name: 'Desk Hardware', slug: 'desk-hardware', description: 'Machined brass tools', sort_order: 1 }]
              : [{ id: 'cat-b1', name: 'Stoneware', slug: 'stoneware', description: 'Kiln ceramics', sort_order: 1 }],
        });
      }
      if (url.pathname === '/api/v1/public/products') {
        const products =
          store === STORE_A
            ? [
                {
                  id: 'prod-a1',
                  store_id: STORE_A.store_id,
                  name: 'Alpha Brass Ruler',
                  slug: 'alpha-brass-ruler',
                  description: 'Solid brass 30cm architectural scale.',
                  short_description: '30cm brass scale',
                  product_type: 'simple',
                  sku: 'ABR-30',
                  price: '45.00',
                  currency_code: 'USD',
                  seo_title: 'Alpha Brass Ruler',
                  seo_description: '30cm solid brass scale.',
                  in_stock: true,
                },
              ]
            : [
                {
                  id: 'prod-b1',
                  store_id: STORE_B.store_id,
                  name: 'Beta Pour Carafe',
                  slug: 'beta-pour-carafe',
                  description: 'Matte glazed stoneware vessel.',
                  short_description: 'Glazed vessel',
                  product_type: 'simple',
                  sku: 'BPC-01',
                  price: '68.00',
                  currency_code: 'EUR',
                  seo_title: 'Beta Pour Carafe',
                  seo_description: 'Glazed ceramic carafe.',
                  in_stock: true,
                },
              ];
        return sendJson(200, { products, pagination: { page: 1, limit: 20, total: products.length } });
      }
      if (url.pathname === '/api/v1/public/products/alpha-brass-ruler' && store === STORE_A) {
        return sendJson(200, {
          product: {
            id: 'prod-a1',
            store_id: STORE_A.store_id,
            name: 'Alpha Brass Ruler',
            slug: 'alpha-brass-ruler',
            description: 'Solid brass architectural scale.',
            short_description: '30cm brass scale',
            product_type: 'simple',
            sku: 'ABR-30',
            price: '45.00',
            currency_code: 'USD',
            seo_title: 'Alpha Brass Ruler — Custom SEO',
            seo_description: 'Custom product SEO description.',
            in_stock: true,
            available_quantity: 8,
          },
        });
      }
      if (url.pathname.startsWith('/api/v1/public/products/')) {
        return sendJson(404, { error: { code: 'not_found', message: 'not found' } });
      }
      if (url.pathname === '/api/v1/public/cart/items' && req.method === 'POST') {
        const prev = cartItemsByDomain.get(host) ?? 0;
        const parsed = JSON.parse(rawBody) as { quantity: number };
        const qty = prev + parsed.quantity;
        cartItemsByDomain.set(host, qty);
        return sendJson(
          200,
          {
            cart: {
              id: `cart-${store.store_slug}`,
              store_id: store.store_id,
              status: 'active',
              currency_code: store.currency_code,
              item_count: qty,
              subtotal: (qty * 45).toFixed(2),
              discount_total: '0.00',
              shipping_total: '0.00',
              tax_total: '0.00',
              tax_inclusive: false,
              grand_total: (qty * 45).toFixed(2),
              items: [],
              expires_at: new Date(Date.now() + 3600_000).toISOString(),
              created_at: new Date().toISOString(),
              updated_at: new Date().toISOString(),
            },
          },
          { 'Set-Cookie': `arbah_cart=tok-${store.store_slug}; Path=/; HttpOnly; SameSite=Lax` },
        );
      }
      if (url.pathname === '/api/v1/public/orders' && req.method === 'POST') {
        const idemp = String(req.headers['idempotency-key'] ?? '');
        if (idemp && idempKeys.has(idemp)) {
          const existing = placedOrdersByNumber.get('ORD-000001')!;
          return sendJson(200, { order: existing.order, idempotency_replayed: true });
        }
        if (idemp) idempKeys.add(idemp);
        const order = {
          store_id: store.store_id,
          order_number: 'ORD-000001',
          customer_name: 'Alice Buyer',
          currency_code: store.currency_code,
          subtotal: '45.00',
          discount_total: '0.00',
          tax_total: '4.50',
          shipping_total: '10.00',
          grand_total: '59.50',
          tax_inclusive: false,
          order_status: 'pending',
          payment_status: 'pending',
          fulfillment_status: 'unfulfilled',
          refund_required: false,
          items: [
            {
              id: 'oi-1',
              product_name: 'Alpha Brass Ruler',
              sku: 'ABR-30',
              unit_price: '45.00',
              currency_code: store.currency_code,
              quantity: 1,
              line_subtotal: '45.00',
              discount_amount: '0.00',
              tax_rate_percent: '10.0000',
              tax_amount: '4.50',
              created_at: new Date().toISOString(),
            },
          ],
          addresses: [],
          timeline: [{ event_type: 'order_created', order_status: 'pending', created_at: new Date().toISOString() }],
          created_at: new Date().toISOString(),
          updated_at: new Date().toISOString(),
        };
        placedOrdersByNumber.set('ORD-000001', { domain: host, token: 'secret-guest-token', order });
        return sendJson(201, { order, guest_access_token: 'secret-guest-token' });
      }
      if (url.pathname === '/api/v1/public/orders/ORD-000001' && req.method === 'GET') {
        const hdrToken = req.headers['x-order-access-token'];
        const entry = placedOrdersByNumber.get('ORD-000001');
        if (!entry || entry.domain !== host || hdrToken !== entry.token) {
          return sendJson(404, { error: { code: 'not_found', message: 'not found' } });
        }
        return sendJson(200, { order: entry.order });
      }

      return sendJson(404, { error: { code: 'not_found', message: 'not found' } });
    });

    await new Promise<void>((resolve) => mockApiServer.listen(0, '127.0.0.1', resolve));
    const apiPort = (mockApiServer.address() as { port: number }).port;

    process.env['ASTRO_NODE_AUTOSTART'] = 'disabled';
    process.env['API_BASE_URL'] = `http://127.0.0.1:${apiPort}/api/v1`;
    process.env['STOREFRONT_TRUST_FORWARDED_HOST'] = 'false';

    const mod = (await import(entryUrl.href)) as {
      handler: (req: IncomingMessage, res: ServerResponse) => void;
    };
    storefrontServer = http.createServer(mod.handler);
    await new Promise<void>((resolve) => storefrontServer.listen(0, '127.0.0.1', resolve));
    storefrontPort = (storefrontServer.address() as { port: number }).port;
  });

  afterAll(async () => {
    await new Promise<void>((resolve) => storefrontServer?.close(() => resolve()));
    await new Promise<void>((resolve) => mockApiServer?.close(() => resolve()));
  });

  async function reqStorefront(
    host: string,
    path: string,
    init: { method?: string; headers?: Record<string, string>; body?: string } = {},
  ): Promise<{
    status: number;
    headers: http.IncomingHttpHeaders;
    setCookies: string[];
    text: string;
  }> {
    return new Promise((resolve, reject) => {
      const req = http.request(
        {
          hostname: '127.0.0.1',
          port: storefrontPort,
          path,
          method: init.method ?? 'GET',
          headers: {
            Host: host,
            ...init.headers,
          },
        },
        (res) => {
          const chunks: Buffer[] = [];
          res.on('data', (chunk) => chunks.push(chunk as Buffer));
          res.on('end', () => {
            const setCookies = Array.isArray(res.headers['set-cookie'])
              ? res.headers['set-cookie']
              : res.headers['set-cookie']
                ? [res.headers['set-cookie']]
                : [];
            resolve({
              status: res.statusCode ?? 0,
              headers: res.headers,
              setCookies,
              text: Buffer.concat(chunks).toString('utf8'),
            });
          });
        },
      );
      req.on('error', reject);
      if (init.body) req.write(init.body);
      req.end();
    });
  }

  it('isolates storefronts, branding, catalog, SEO canonicals, and sitemaps by hostname', async () => {
    const resA = await reqStorefront('alpha.localhost:4321', '/');
    const htmlA = resA.text;
    expect(resA.status).toBe(200);
    expect(resA.headers['cache-control']).toBe('private, no-store');
    expect(htmlA).toContain('Atelier Alpha Goods');
    expect(htmlA).toContain('Alpha Brass Ruler');
    expect(htmlA).not.toContain('Nordic Beta');
    expect(htmlA).not.toContain('Beta Pour Carafe');
    expect(htmlA).toContain('<link rel="canonical" href="http://alpha.localhost/">');

    const resB = await reqStorefront('beta.localhost:4321', '/');
    const htmlB = resB.text;
    expect(resB.status).toBe(200);
    expect(htmlB).toContain('Nordic Beta Atelier');
    expect(htmlB).toContain('Beta Pour Carafe');
    expect(htmlB).not.toContain('Atelier Alpha Goods');
    expect(htmlB).not.toContain('Alpha Brass Ruler');

    // Store A product cannot be resolved on Store B domain.
    const crossRes = await reqStorefront('beta.localhost:4321', '/products/alpha-brass-ruler');
    expect(crossRes.status).toBe(404);

    // Product detail on Store A renders custom SEO + JSON-LD.
    const pdpRes = await reqStorefront('alpha.localhost:4321', '/products/alpha-brass-ruler');
    const pdpHtml = pdpRes.text;
    expect(pdpRes.status).toBe(200);
    expect(pdpHtml).toContain('Alpha Brass Ruler — Custom SEO');
    expect(pdpHtml).toContain('"@type":"Product"');

    // Sitemap contains only Store A URLs.
    const smRes = await reqStorefront('alpha.localhost:4321', '/sitemap.xml');
    const smXml = smRes.text;
    expect(smRes.status).toBe(200);
    expect(smXml).toContain('http://alpha.localhost/products/alpha-brass-ruler');
    expect(smXml).not.toContain('beta.localhost');
  });

  it('rejects unknown or unverified domains cleanly without leaking internal data', async () => {
    const unknownRes = await reqStorefront('unknown.localhost:4321', '/');
    const html = unknownRes.text;
    expect(unknownRes.status).toBe(404);
    expect(html).toContain('Storefront unavailable');
    expect(html).not.toContain('Atelier Alpha');
  });

  it('runs guest cart -> checkout -> idempotent duplicate protection -> HttpOnly order receipt SSR', async () => {
    const addRes = await reqStorefront('alpha.localhost:4321', '/api/storefront/public/cart/items', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Origin: 'http://alpha.localhost:4321',
      },
      body: JSON.stringify({ product_id: 'prod-a1', quantity: 1 }),
    });
    expect(addRes.status).toBe(200);
    expect(addRes.setCookies.some((c) => c.startsWith('arbah_cart=tok-alpha'))).toBe(true);

    // Submitting checkout sets HttpOnly receipt cookie for /orders/ORD-000001.
    const idemp = 'e2e-checkout-key-1';
    const orderRes = await reqStorefront('alpha.localhost:4321', '/api/storefront/public/orders', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Origin: 'http://alpha.localhost:4321',
        Cookie: 'arbah_cart=tok-alpha',
        'Idempotency-Key': idemp,
      },
      body: JSON.stringify({
        customer_name: 'Alice Buyer',
        customer_email: 'alice@example.com',
        payment_method: 'cod',
        shipping_address: { full_name: 'Alice Buyer', line1: '1 Main', city: 'NYC', country_code: 'US' },
        billing_same_as_shipping: true,
      }),
    });
    expect(orderRes.status).toBe(201);
    const receiptCookie = orderRes.setCookies.find((c) => c.startsWith('arbah_order_receipt='));
    expect(receiptCookie).toBeTruthy();

    // Replaying identical checkout with same Idempotency-Key returns 200 idempotently.
    const replayRes = await reqStorefront('alpha.localhost:4321', '/api/storefront/public/orders', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Origin: 'http://alpha.localhost:4321',
        Cookie: 'arbah_cart=tok-alpha',
        'Idempotency-Key': idemp,
      },
      body: JSON.stringify({}),
    });
    expect(replayRes.status).toBe(200);

    // Accessing /orders/ORD-000001 WITHOUT receipt cookie returns 401 token prompt (no leak).
    const unauthOrderPage = await reqStorefront('alpha.localhost:4321', '/orders/ORD-000001');
    expect(unauthOrderPage.status).toBe(401);

    // Accessing /orders/ORD-000001 WITH HttpOnly receipt cookie renders confirmed receipt SSR!
    const receiptCookiePair = receiptCookie!.split(';')[0]!;
    const authOrderPage = await reqStorefront('alpha.localhost:4321', '/orders/ORD-000001?placed=1', {
      headers: { Cookie: receiptCookiePair },
    });
    const orderHtml = authOrderPage.text;
    expect(authOrderPage.status).toBe(200);
    expect(orderHtml).toContain('ORD-000001');
    expect(orderHtml).toContain('$59.50');
    expect(orderHtml).toContain('secret-guest-token');
  });
});
