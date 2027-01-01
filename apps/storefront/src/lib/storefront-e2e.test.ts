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

function makeMotoThemePayload(overrides: {
  store_id: string;
  store_name: string;
  store_slug: string;
  currency_code: string;
  domain: string;
  theme_key?: string;
  header_bg?: string;
  accent_primary?: string;
  hero_heading?: string;
  home_sections?: Array<Record<string, unknown>>;
  show_compatibility_notice?: boolean;
  is_draft?: boolean;
  revision?: number;
}) {
  return {
    store_id: overrides.store_id,
    store_name: overrides.store_name,
    store_slug: overrides.store_slug,
    currency_code: overrides.currency_code,
    time_zone: 'UTC',
    domain: overrides.domain,
    theme_key: overrides.theme_key ?? 'moto',
    theme_version: '1.0.0',
    revision: overrides.revision ?? 1,
    published_at: overrides.is_draft ? null : '2026-12-24T12:00:00Z',
    is_draft: Boolean(overrides.is_draft),
    config: {
      global_settings: {
        branding: {
          brand_name: overrides.store_name,
          tagline: `${overrides.store_name} workshop catalog`,
          logo_url: null,
          announcement: null,
        },
        tokens: {
          palette_preset: 'paddock_light',
          bg_canvas: '#F4F5F6',
          bg_surface: '#FFFFFF',
          bg_muted: '#E8EBEE',
          header_bg: overrides.header_bg ?? '#14181F',
          text_ink: '#14181F',
          text_muted: '#4A5568',
          border_hairline: '#D2D7DF',
          accent_primary: overrides.accent_primary ?? '#C83E1D',
          accent_secondary: '#1E3A5F',
          font_preset: 'moto_industrial',
          radius_preset: 'machined',
        },
        header: {
          show_search: true,
          search_placeholder: 'Search parts, SKUs, bikes',
          show_order_lookup: true,
        },
        footer: {
          support_note: 'Workshop support Mon-Sat',
          show_store_meta: true,
        },
        seo: {
          title: `${overrides.store_name} — Moto Store`,
          description: 'Motorcycle parts and machines',
        },
      },
      pages: {
        home: {
          sections: overrides.home_sections ?? [
            {
              id: 'hero-main',
              type: 'hero_showcase',
              enabled: true,
              settings: {
                heading: overrides.hero_heading ?? overrides.store_name,
                subheading: 'Live workshop stock and verified SKUs.',
                primary_cta_label: 'Shop catalog',
                primary_cta_href: '/products',
                image_url: 'javascript:alert(99)',
                show_search_bar: true,
                highlights: ['Live inventory', 'SKU search'],
              },
            },
            {
              id: 'categories-overview',
              type: 'category_grid',
              enabled: true,
              settings: {
                heading: 'Shop by category',
                subheading: 'Active departments',
                max_items: 6,
                layout: 'grid',
              },
            },
            {
              id: 'featured-newest',
              type: 'featured_products',
              enabled: true,
              settings: {
                heading: 'In-stock arrivals',
                subheading: 'Ready to ship',
                filter: 'newest',
                limit: 8,
                columns: 4,
              },
            },
          ],
        },
        catalog: {
          sections: [],
          settings: {
            grid_columns: 4,
            show_sku_on_cards: true,
            show_stock_badge: true,
            show_category_pills: true,
          },
        },
        product: {
          sections: [],
          settings: {
            show_specs_table: true,
            show_weight: true,
            show_compatibility_notice: Boolean(overrides.show_compatibility_notice),
          },
        },
      },
    },
  };
}

describe.runIf(hasBuild)('Storefront SSR & BFF Multi-Tenant Isolation E2E', () => {
  let mockApiServer: http.Server;
  let storefrontServer: http.Server;
  let storefrontPort = 0;
  const cartItemsByDomain = new Map<string, number>();
  const placedOrdersByNumber = new Map<string, { domain: string; token: string; order: Record<string, unknown> }>();
  const idempKeys = new Set<string>();
  const activePreviewTokens = new Set<string>();
  const revokedPreviewTokens = new Set<string>();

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

      // Legacy stores (404 on /public/theme to exercise graceful fallback)
      const legacyStore = host === STORE_A.domain ? STORE_A : host === STORE_B.domain ? STORE_B : null;
      const motoDomains = new Set([
        'moto-a.localhost',
        'moto-b.localhost',
        'empty-moto.localhost',
        'all-disabled.localhost',
      ]);

      if (!legacyStore && !motoDomains.has(host)) {
        return sendJson(404, { error: { code: 'store_not_found', message: 'storefront not found' } });
      }

      if (url.pathname === '/api/v1/public/theme') {
        if (legacyStore) {
          const branding = (legacyStore.public_settings['branding'] as Record<string, string> | undefined) ?? {};
          const seo = (legacyStore.public_settings['seo'] as Record<string, string> | undefined) ?? {};
          const palette = (legacyStore.public_settings['palette'] as Record<string, string> | undefined) ?? {};
          return sendJson(
            200,
            makeMotoThemePayload({
              store_id: legacyStore.store_id,
              store_name: branding['name'] ?? legacyStore.store_name,
              store_slug: legacyStore.store_slug,
              currency_code: legacyStore.currency_code,
              domain: legacyStore.domain,
              accent_primary: palette['primary'] ?? '#1B4332',
              home_sections: [
                {
                  id: 'hero-main',
                  type: 'hero_showcase',
                  enabled: true,
                  settings: {
                    heading: seo['title'] ?? legacyStore.store_name,
                    subheading: branding['tagline'] ?? '',
                    primary_cta_label: 'Browse catalog',
                    primary_cta_href: '/products',
                  },
                },
                {
                  id: 'featured-newest',
                  type: 'featured_products',
                  enabled: true,
                  settings: {
                    heading: 'Featured products',
                    filter: 'newest',
                    limit: 6,
                    columns: 4,
                  },
                },
              ],
            }),
          );
        }
        if (host === 'moto-a.localhost') {
          return sendJson(
            200,
            makeMotoThemePayload({
              store_id: '00000000-0000-0000-0000-000000000301',
              store_name: 'Apex Moto Supply',
              store_slug: 'apex-moto',
              currency_code: 'USD',
              domain: 'moto-a.localhost',
              show_compatibility_notice: true,
              home_sections: [
                {
                  id: 'hero-main',
                  type: 'hero_showcase',
                  enabled: true,
                  settings: {
                    heading: 'Published Apex Moto <script>alert("xss")</script>',
                    subheading: 'Street bikes and workshop spares.',
                    primary_cta_label: 'Shop catalog',
                    primary_cta_href: '/products',
                    image_url: 'javascript:alert(1)',
                  },
                },
                {
                  id: 'story-1',
                  type: 'brand_story',
                  enabled: true,
                  settings: {
                    heading: 'Workshop Heritage',
                    body: 'Built by track mechanics.\n\nVerified parts only.',
                    callouts: [{ label: 'Founded', value: '2018' }],
                  },
                },
                {
                  id: 'featured-newest',
                  type: 'featured_products',
                  enabled: true,
                  settings: {
                    heading: 'In-stock arrivals',
                    filter: 'newest',
                    limit: 6,
                    columns: 4,
                  },
                },
              ],
            }),
          );
        }
        if (host === 'moto-b.localhost') {
          return sendJson(
            200,
            makeMotoThemePayload({
              store_id: '00000000-0000-0000-0000-000000000302',
              store_name: 'Brembo Spares Depot',
              store_slug: 'spares-depot',
              currency_code: 'EUR',
              domain: 'moto-b.localhost',
              theme_key: 'legacy_stub', // Unknown/stub theme should fall back cleanly to Moto
              header_bg: '#F4F5F6',
              home_sections: [
                {
                  id: 'hero-main',
                  type: 'hero_showcase',
                  enabled: true,
                  settings: {
                    heading: 'OEM Brake & Service Parts',
                    subheading: 'Spare parts warehouse.',
                    primary_cta_label: 'Browse parts',
                    primary_cta_href: '/products',
                  },
                },
                {
                  id: 'empty-bikes-shelf',
                  type: 'featured_products',
                  enabled: true,
                  settings: {
                    heading: 'Complete Motorcycles Shelf',
                    filter: 'category',
                    category_slug: 'motorcycles',
                    limit: 4,
                    columns: 4,
                  },
                },
                {
                  id: 'active-spares-shelf',
                  type: 'featured_products',
                  enabled: true,
                  settings: {
                    heading: 'Active Spare Parts',
                    filter: 'newest',
                    limit: 4,
                    columns: 4,
                  },
                },
              ],
            }),
          );
        }
        if (host === 'empty-moto.localhost') {
          return sendJson(
            200,
            makeMotoThemePayload({
              store_id: '00000000-0000-0000-0000-000000000303',
              store_name: 'Empty Paddock',
              store_slug: 'empty-paddock',
              currency_code: 'USD',
              domain: 'empty-moto.localhost',
              hero_heading: 'Empty Paddock Opening Soon',
            }),
          );
        }
        if (host === 'all-disabled.localhost') {
          return sendJson(
            200,
            makeMotoThemePayload({
              store_id: '00000000-0000-0000-0000-000000000304',
              store_name: 'Minimal Fallback Moto',
              store_slug: 'minimal-moto',
              currency_code: 'USD',
              domain: 'all-disabled.localhost',
              hero_heading: 'Hidden Hero',
              home_sections: [
                {
                  id: 'hero-disabled',
                  type: 'hero_showcase',
                  enabled: false,
                  settings: { heading: 'Should Never Render' },
                },
              ],
            }),
          );
        }
      }

      if (url.pathname === '/api/v1/public/theme-preview/exchange' && req.method === 'POST') {
        const parsed = JSON.parse(rawBody || '{}') as Record<string, unknown>;
        const keys = Object.keys(parsed);
        if (keys.length !== 1 || keys[0] !== 'exchange_code') {
          return sendJson(400, { error: { code: 'invalid_json', message: 'unexpected request payload' } });
        }
        const code = parsed['exchange_code'];
        if (host === 'moto-a.localhost' && code === 'valid-code-moto-a') {
          const tok = 'preview-tok-moto-a-1';
          activePreviewTokens.add(tok);
          return sendJson(200, {
            preview_token: tok,
            theme_key: 'moto',
            expires_at: new Date(Date.now() + 900_000).toISOString(),
          });
        }
        return sendJson(401, { error: { code: 'unauthorized', message: 'invalid exchange code' } });
      }

      if (url.pathname === '/api/v1/public/theme-preview' && req.method === 'GET') {
        const tok = String(req.headers['x-theme-preview-token'] ?? '');
        if (host === 'moto-a.localhost' && activePreviewTokens.has(tok) && !revokedPreviewTokens.has(tok)) {
          return sendJson(
            200,
            makeMotoThemePayload({
              store_id: '00000000-0000-0000-0000-000000000301',
              store_name: 'Apex Moto Supply',
              store_slug: 'apex-moto',
              currency_code: 'USD',
              domain: 'moto-a.localhost',
              hero_heading: 'Draft Winter Brake Promo',
              is_draft: true,
              revision: 7,
            }),
          );
        }
        return sendJson(401, { error: { code: 'unauthorized', message: 'expired or invalid token' } });
      }

      if (url.pathname === '/api/v1/public/theme-preview/exit' && req.method === 'POST') {
        const tok = String(req.headers['x-theme-preview-token'] ?? '');
        if (tok) {
          revokedPreviewTokens.add(tok);
          activePreviewTokens.delete(tok);
        }
        return sendJson(200, { revoked: true });
      }

      if (url.pathname === '/api/v1/public/store-resolution') {
        if (!legacyStore) {
          return sendJson(404, { error: { code: 'store_not_found', message: 'not found' } });
        }
        return sendJson(200, { store: legacyStore });
      }

      if (url.pathname === '/api/v1/public/categories') {
        if (legacyStore === STORE_A) {
          return sendJson(200, {
            categories: [{ id: 'cat-a1', name: 'Desk Hardware', slug: 'desk-hardware', description: 'Machined brass tools', sort_order: 1 }],
          });
        }
        if (legacyStore === STORE_B) {
          return sendJson(200, {
            categories: [{ id: 'cat-b1', name: 'Stoneware', slug: 'stoneware', description: 'Kiln ceramics', sort_order: 1 }],
          });
        }
        if (host === 'moto-a.localhost') {
          return sendJson(200, {
            categories: [{ id: 'cat-ma1', name: 'Brake Systems', slug: 'brake-systems', description: 'Pads and rotors', sort_order: 1 }],
          });
        }
        if (host === 'moto-b.localhost') {
          return sendJson(200, {
            categories: [{ id: 'cat-mb1', name: 'Brake Pads', slug: 'brake-pads', description: 'Sintered pads', sort_order: 1 }],
          });
        }
        return sendJson(200, { categories: [] });
      }

      if (url.pathname === '/api/v1/public/categories/motorcycles/products' && host === 'moto-b.localhost') {
        return sendJson(200, { products: [], pagination: { page: 1, limit: 20, total: 0 } });
      }

      if (url.pathname === '/api/v1/public/products') {
        if (legacyStore) {
          const products =
            legacyStore === STORE_A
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

        if (host === 'moto-a.localhost') {
          const qParam = (url.searchParams.get('q') ?? '').trim().toUpperCase();
          const all = [
            {
              id: 'prod-ma1',
              store_id: '00000000-0000-0000-0000-000000000301',
              name: 'Sintered Front Brake Pads',
              slug: 'sintered-brake-pads',
              description: 'High-friction sintered copper alloy pads.',
              short_description: 'Track-grade sintered front brake pad set',
              product_type: 'simple',
              brand: 'Brembo',
              sku: 'BRK-4420',
              price: '64.00',
              currency_code: 'USD',
              weight_grams: 340,
              seo_title: 'Sintered Front Brake Pads',
              seo_description: 'Track-grade sintered front brake pad set.',
              categories: [{ id: 'cat-ma1', name: 'Brake Systems', slug: 'brake-systems', description: 'Pads', sort_order: 1 }],
              in_stock: true,
              available_quantity: 14,
            },
          ];
          const filtered = qParam
            ? all.filter((p) => p.sku.includes(qParam) || p.name.toUpperCase().includes(qParam))
            : all;
          return sendJson(200, { products: filtered, pagination: { page: 1, limit: 20, total: filtered.length } });
        }

        if (host === 'moto-b.localhost') {
          const all = [
            {
              id: 'prod-mb1',
              store_id: '00000000-0000-0000-0000-000000000302',
              name: 'Ceramic Rear Pad Set',
              slug: 'ceramic-rear-pad-set',
              description: 'Street commuter pad set.',
              short_description: 'OEM replacement rear pads',
              product_type: 'simple',
              brand: 'Nissin',
              sku: 'NIS-901',
              price: '39.00',
              currency_code: 'EUR',
              seo_title: 'Ceramic Rear Pad Set',
              seo_description: 'OEM replacement rear pads.',
              in_stock: true,
            },
          ];
          return sendJson(200, { products: all, pagination: { page: 1, limit: 20, total: all.length } });
        }

        return sendJson(200, { products: [], pagination: { page: 1, limit: 20, total: 0 } });
      }

      if (url.pathname === '/api/v1/public/products/alpha-brass-ruler' && legacyStore === STORE_A) {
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

      if (url.pathname === '/api/v1/public/products/sintered-brake-pads' && host === 'moto-a.localhost') {
        return sendJson(200, {
          product: {
            id: 'prod-ma1',
            store_id: '00000000-0000-0000-0000-000000000301',
            name: 'Sintered Front Brake Pads',
            slug: 'sintered-brake-pads',
            description: 'High-friction sintered copper alloy pads.',
            short_description: 'Track-grade sintered front brake pad set',
            product_type: 'simple',
            brand: 'Brembo',
            sku: 'BRK-4420',
            price: '64.00',
            currency_code: 'USD',
            weight_grams: 340,
            seo_title: 'Sintered Front Brake Pads — Édition «Pro» · دراجة نارية & オートバイ',
            seo_description: 'Track-grade sintered front brake pad set.',
            categories: [{ id: 'cat-ma1', name: 'Brake Systems', slug: 'brake-systems', description: 'Pads', sort_order: 1 }],
            in_stock: true,
            available_quantity: 14,
          },
        });
      }

      if (url.pathname.startsWith('/api/v1/public/products/')) {
        return sendJson(404, { error: { code: 'not_found', message: 'not found' } });
      }

      if (url.pathname === '/api/v1/public/cart/items' && req.method === 'POST' && legacyStore) {
        const prev = cartItemsByDomain.get(host) ?? 0;
        const parsed = JSON.parse(rawBody) as { quantity: number };
        const qty = prev + parsed.quantity;
        cartItemsByDomain.set(host, qty);
        return sendJson(
          200,
          {
            cart: {
              id: `cart-${legacyStore.store_slug}`,
              store_id: legacyStore.store_id,
              status: 'active',
              currency_code: legacyStore.currency_code,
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
          { 'Set-Cookie': `arbah_cart=tok-${legacyStore.store_slug}; Path=/; HttpOnly; SameSite=Lax` },
        );
      }

      if (url.pathname === '/api/v1/public/orders' && req.method === 'POST' && legacyStore) {
        const idemp = String(req.headers['idempotency-key'] ?? '');
        if (idemp && idempKeys.has(idemp)) {
          const existing = placedOrdersByNumber.get('ORD-000001')!;
          return sendJson(200, { order: existing.order, idempotency_replayed: true });
        }
        if (idemp) idempKeys.add(idemp);
        const order = {
          store_id: legacyStore.store_id,
          order_number: 'ORD-000001',
          customer_name: 'Alice Buyer',
          currency_code: legacyStore.currency_code,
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
              currency_code: legacyStore.currency_code,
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

      if (url.pathname === '/api/v1/public/orders/ORD-000001' && req.method === 'GET' && legacyStore) {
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

  it('renders Moto Flagship theme via /public/theme, escapes XSS, falls back from stub themes, and handles sparse/empty stores', async () => {
    // Store Moto A: published Moto sections, escaped XSS, real brand story
    const motoARes = await reqStorefront('moto-a.localhost:4321', '/');
    expect(motoARes.status).toBe(200);
    expect(motoARes.headers['cache-control']).toBe('private, no-store');
    expect(motoARes.headers['vary']).toBe('Host, X-Forwarded-Host, Cookie');
    expect(motoARes.text).toContain('Apex Moto Supply');
    expect(motoARes.text).toContain('Space+Grotesk');
    expect(motoARes.text).toContain('--arbah-header-bg:#14181F');
    expect(motoARes.text).toContain('Workshop Heritage');
    expect(motoARes.text).toContain('Sintered Front Brake Pads');
    expect(motoARes.text).toContain('BRK-4420');
    expect(motoARes.text).toContain('images.unsplash.com/photo-');
    expect(motoARes.text).toContain('/favicon.ico');
    expect(motoARes.text).not.toContain('<script>alert("xss")</script>');
    expect(motoARes.text).not.toContain('javascript:alert(1)');
    expect(motoARes.text).not.toContain('Draft Preview Mode');

    // Store Moto B: stub theme ('atelier') falls back deterministically to Moto,
    // computes dark header ink on light header_bg, and hides empty category shelf
    const motoBRes = await reqStorefront('moto-b.localhost:4321', '/');
    expect(motoBRes.status).toBe(200);
    expect(motoBRes.text).toContain('Brembo Spares Depot');
    expect(motoBRes.text).toContain('--arbah-header-ink:#181816');
    expect(motoBRes.text).toContain('Ceramic Rear Pad Set');
    expect(motoBRes.text).not.toContain('Complete Motorcycles Shelf');

    // Empty store shows honest empty state (no fake products)
    const emptyRes = await reqStorefront('empty-moto.localhost:4321', '/');
    expect(emptyRes.status).toBe(200);
    expect(emptyRes.text).toContain('No active products published yet');

    // All-disabled home sections renders minimal landing fallback
    const disabledRes = await reqStorefront('all-disabled.localhost:4321', '/');
    expect(disabledRes.status).toBe(200);
    expect(disabledRes.text).toContain('Minimal Fallback Moto');
    expect(disabledRes.text).not.toContain('Should Never Render');
    expect(disabledRes.text).toContain('Browse catalog');
  });

  it('supports SKU search and renders PDP Technical Specifications without fake vehicle compatibility', async () => {
    const searchRes = await reqStorefront('moto-a.localhost:4321', '/products?q=BRK-4420');
    expect(searchRes.status).toBe(200);
    expect(searchRes.text).toContain('Sintered Front Brake Pads');
    expect(searchRes.text).toContain('BRK-4420');

    const pdpRes = await reqStorefront('moto-a.localhost:4321', '/products/sintered-brake-pads');
    expect(pdpRes.status).toBe(200);
    expect(pdpRes.text).toContain('Technical specifications');
    expect(pdpRes.text).toContain('340 g');
    expect(pdpRes.text).toContain('Brembo');
    expect(pdpRes.text).toContain('Contact store support with your vehicle model or VIN to verify fitment before ordering.');
    expect(pdpRes.text).not.toContain('Verified vehicle compatibility');
    // Verify Unicode, accented characters, punctuation, and non-Latin scripts survive SSR untouched
    expect(pdpRes.text).toContain('Sintered Front Brake Pads — Édition «Pro» · دراجة نارية &amp; オートバイ');
    expect(pdpRes.text).not.toContain('â€”');
    // Verify PDP renders interactive 3-thumbnail demo gallery
    expect(pdpRes.text).toContain('data-pdp-thumb');
  });

  it('enforces HttpOnly draft preview enter -> render -> expired 401 fallback -> same-origin exit', async () => {
    // 1. Enter preview exchanges code server-side and sets HttpOnly cookie, stripping ?code=
    const enterRes = await reqStorefront('moto-a.localhost:4321', '/preview/enter?code=valid-code-moto-a');
    expect(enterRes.status).toBe(303);
    expect(enterRes.headers['location']).toBe('/');
    expect(enterRes.headers['referrer-policy']).toBe('no-referrer');
    expect(enterRes.headers['cache-control']).toBe('no-store');
    const previewCookie = enterRes.setCookies.find((c) => c.startsWith('arbah_theme_preview='));
    expect(previewCookie).toBeTruthy();
    expect(previewCookie).toContain('HttpOnly');
    expect(previewCookie).toContain('SameSite=Lax');

    // 2. Unauthenticated shopper NEVER sees draft preview
    const publicRes = await reqStorefront('moto-a.localhost:4321', '/');
    expect(publicRes.status).toBe(200);
    expect(publicRes.text).not.toContain('Draft Winter Brake Promo');
    expect(publicRes.text).not.toContain('Draft Preview Mode');

    // 3. Authenticated preview cookie renders draft config and preview banner
    const cookiePair = previewCookie!.split(';')[0]!;
    const previewRes = await reqStorefront('moto-a.localhost:4321', '/', {
      headers: { Cookie: cookiePair },
    });
    expect(previewRes.status).toBe(200);
    expect(previewRes.text).toContain('Draft Preview Mode');
    expect(previewRes.text.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ')).toContain('Draft Winter Brake Promo');

    // 4. Cross-origin exit attempt is rejected with 403
    const evilExit = await reqStorefront('moto-a.localhost:4321', '/api/storefront/preview/exit', {
      method: 'POST',
      headers: {
        Cookie: cookiePair,
        Origin: 'https://attacker.example.com',
      },
    });
    expect(evilExit.status).toBe(403);

    // 5. Same-origin exit clears cookie and revokes upstream token
    const exitRes = await reqStorefront('moto-a.localhost:4321', '/api/storefront/preview/exit', {
      method: 'POST',
      headers: {
        Cookie: cookiePair,
        Origin: 'http://moto-a.localhost:4321',
      },
    });
    expect(exitRes.status).toBe(303);
    expect(exitRes.headers['location']).toBe('/');
    const clearedCookie = exitRes.setCookies.find((c) => c.startsWith('arbah_theme_preview='));
    expect(clearedCookie).toContain('Max-Age=0');

    // 6. Reusing revoked/expired preview cookie gracefully clears it and renders published theme
    const staleRes = await reqStorefront('moto-a.localhost:4321', '/', {
      headers: { Cookie: cookiePair },
    });
    expect(staleRes.status).toBe(200);
    const stalePlain = staleRes.text.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ');
    expect(stalePlain).toContain('Published Apex Moto');
    expect(stalePlain).not.toContain('Draft Winter Brake Promo');
    expect(staleRes.setCookies.some((c) => c.startsWith('arbah_theme_preview=') && c.includes('Max-Age=0'))).toBe(true);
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
