import React from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createMemoryHistory } from '@tanstack/react-router';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider } from './auth-context';
import { clearMemoryCsrf } from './api-client';
import { StoreProvider } from './store-context';
import { createAdminRouter } from '@/router';
import { InventoryPage } from '@/pages/InventoryPage';
import { MediaLibraryPage } from '@/pages/MediaLibraryPage';

function jsonRes(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const sampleStore = {
  id: 'store-1',
  tenant_id: 'tenant-1',
  name: 'Roastery Goods',
  slug: 'roastery-goods',
  status: 'active',
  currency_code: 'USD',
  time_zone: 'UTC',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const ownerUser = {
  id: 'user-owner',
  email: 'owner@roastery.test',
  name: 'Sam Owner',
};

function renderRoute(initialEntry: string) {
  const router = createAdminRouter(createMemoryHistory({ initialEntries: [initialEntry] }));
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  const view = render(
    <QueryClientProvider client={qc}>
      <AuthProvider>
        <RouterProvider router={router} />
      </AuthProvider>
    </QueryClientProvider>,
  );

  return { router, qc, ...view };
}

function renderStorePage(ui: React.ReactNode) {
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={qc}>
      <AuthProvider>
        <StoreProvider storeId={sampleStore.id}>{() => ui}</StoreProvider>
      </AuthProvider>
    </QueryClientProvider>,
  );
}

describe('Admin dashboard workflows & isolation', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    clearMemoryCsrf();
    window.localStorage.clear();
    window.sessionStorage.clear();
  });

  it('redirects unauthenticated visitors from protected deep links to login and signs in cleanly', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) {
        return jsonRes({ authenticated: false, user: null }, 200);
      }
      if (url.endsWith('/auth/login')) {
        return jsonRes({ user: ownerUser, csrf_token: 'csrf-123' }, 200);
      }
      if (url.endsWith(`/stores/${sampleStore.id}`)) {
        return jsonRes({ store: sampleStore }, 200);
      }
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) {
        return jsonRes({ stores: [sampleStore] });
      }
      if (url.includes('/products')) {
        return jsonRes({ products: [], pagination: { page: 1, limit: 20, total: 0 } });
      }
      if (url.includes('/categories')) {
        return jsonRes({ categories: [] });
      }
      return jsonRes({});
    });

    const { router } = renderRoute(`/stores/${sampleStore.id}/products`);

    await screen.findByText('Sign in to your account');
    expect(router.state.location.pathname).toBe('/login');

    fireEvent.change(screen.getByLabelText('Email'), { target: { value: ownerUser.email } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'super-secure-password' } });
    fireEvent.click(screen.getByRole('button', { name: /^sign in$/i }));

    await screen.findByText('No products found');
    expect(router.state.location.pathname).toBe(`/stores/${sampleStore.id}/products`);
    expect(window.localStorage.getItem('token')).toBeNull();
    expect(fetchMock).toHaveBeenCalled();
  });

  it('denies cross-store access cleanly on 403 without leaking store data', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser }, 200);
      if (url.endsWith('/stores/forbidden-store')) {
        return jsonRes({ error: { code: 'forbidden', message: 'access denied' } }, 403);
      }
      return jsonRes({}, 404);
    });

    renderRoute('/stores/forbidden-store');

    await screen.findByText('Store access denied');
    expect(screen.getByText(/do not have verified membership/i)).toBeInTheDocument();
  });

  it('hides manage-only navigation items for staff members while preserving operations links', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({ error: { code: 'forbidden', message: 'insufficient role' } }, 403);
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.includes('/orders')) return jsonRes({ orders: [], pagination: { page: 1, limit: 10, total: 0 } });
      if (url.includes('/products')) return jsonRes({ products: [], pagination: { page: 1, limit: 10, total: 0 } });
      if (url.includes('/payments')) return jsonRes({ payments: [], pagination: { page: 1, limit: 10, total: 0 } });
      return jsonRes({});
    });

    renderRoute(`/stores/${sampleStore.id}`);

    await screen.findByText('Recent orders');
    expect(screen.getByText('staff')).toBeInTheDocument();
    expect(screen.getAllByText('Orders').length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText('Inventory').length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText('Domains')).not.toBeInTheDocument();
    expect(screen.queryByText('Team')).not.toBeInTheDocument();
  });

  it('supports inventory adjustment submission and updates movement history', async () => {
    let adjusted = false;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser }, 200);
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-token' }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.includes('/products?') || url.endsWith('/products')) {
        return jsonRes({
          products: [
            {
              id: 'prod-1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              name: 'House Espresso',
              slug: 'house-espresso',
              description: '',
              short_description: '',
              status: 'active',
              product_type: 'simple',
              sku: 'ESP-1',
              price: '18.00',
              currency_code: 'USD',
              seo_title: '',
              seo_description: '',
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
          pagination: { page: 1, limit: 50, total: 1 },
        });
      }
      if (url.endsWith('/products/prod-1/inventory')) {
        return jsonRes({
          items: [
            {
              id: 'inv-1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              product_id: 'prod-1',
              stock_quantity: adjusted ? 15 : 3,
              reserved_quantity: 0,
              available_quantity: adjusted ? 15 : 3,
              track_inventory: true,
              allow_negative: false,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/products/prod-1/inventory/movements')) {
        return jsonRes({
          movements: adjusted
            ? [
                {
                  id: 'mv-1',
                  tenant_id: 'tenant-1',
                  store_id: 'store-1',
                  inventory_item_id: 'inv-1',
                  product_id: 'prod-1',
                  delta: 12,
                  quantity_before: 3,
                  quantity_after: 15,
                  movement_type: 'adjustment',
                  reason: 'Fresh roast batch',
                  created_at: '2026-01-02T00:00:00Z',
                },
              ]
            : [],
          pagination: { page: 1, limit: 25, total: adjusted ? 1 : 0 },
        });
      }
      if (url.endsWith('/products/prod-1/inventory/adjustments') && init?.method === 'POST') {
        adjusted = true;
        return jsonRes({
          item: { id: 'inv-1', stock_quantity: 15, reserved_quantity: 0, available_quantity: 15 },
          movement: { id: 'mv-1', delta: 12, quantity_before: 3, quantity_after: 15, reason: 'Fresh roast batch' },
        });
      }
      return jsonRes({});
    });

    renderStorePage(<InventoryPage />);

    await screen.findByText('Low stock');
    fireEvent.click(screen.getByRole('button', { name: /adjust/i }));

    fireEvent.change(screen.getByLabelText(/quantity delta/i), { target: { value: '12' } });
    fireEvent.change(screen.getByLabelText(/reason/i), { target: { value: 'Fresh roast batch' } });
    fireEvent.click(screen.getByRole('button', { name: /record adjustment/i }));

    await screen.findByText('Stock adjustment recorded.');
    await screen.findByText('Fresh roast batch');
  });

  it('completes presigned media upload workflow directly to object storage without S3 credentials', async () => {
    let uploadedReady = false;
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser }, 200);
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-token' }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.includes('/media/upload-authorizations') && init?.method === 'POST') {
        return jsonRes(
          {
            media: { id: 'med-1', original_filename: 'beans.png', upload_status: 'pending' },
            upload: {
              url: 'http://minio.local:9000/arbah-media/store-1/med-1.png?sig=abc',
              method: 'PUT',
              expires_at: '2026-01-02T00:00:00Z',
              headers: { 'Content-Type': 'image/png' },
            },
          },
          201,
        );
      }
      if (url.startsWith('http://minio.local:9000')) {
        expect(init?.method).toBe('PUT');
        return new Response(null, { status: 200 });
      }
      if (url.endsWith('/media/med-1/complete') && init?.method === 'POST') {
        uploadedReady = true;
        return jsonRes({
          media: {
            id: 'med-1',
            original_filename: 'beans.png',
            mime_type: 'image/png',
            file_size_bytes: 1200,
            upload_status: 'ready',
            alt_text: 'Coffee bag',
            url: 'http://minio.local:9000/arbah-media/store-1/med-1.png',
            created_at: '2026-01-01T00:00:00Z',
          },
        });
      }
      if (url.includes('/media')) {
        return jsonRes({
          media: uploadedReady
            ? [
                {
                  id: 'med-1',
                  tenant_id: 'tenant-1',
                  store_id: 'store-1',
                  object_key: 'store-1/med-1.png',
                  original_filename: 'beans.png',
                  mime_type: 'image/png',
                  file_size_bytes: 1200,
                  alt_text: 'Coffee bag',
                  upload_status: 'ready',
                  url: 'http://minio.local:9000/arbah-media/store-1/med-1.png',
                  expires_at: '2026-01-02T00:00:00Z',
                  created_by: ownerUser.id,
                  created_at: '2026-01-01T00:00:00Z',
                  updated_at: '2026-01-01T00:00:00Z',
                },
              ]
            : [],
          pagination: { page: 1, limit: 24, total: uploadedReady ? 1 : 0 },
        });
      }
      return jsonRes({});
    });

    const { container } = renderStorePage(<MediaLibraryPage />);
    await screen.findByText('No media assets');

    const input = container.querySelector('input[type="file"]') as HTMLInputElement;
    const file = new File([new Uint8Array([137, 80, 78, 71])], 'beans.png', { type: 'image/png' });
    fireEvent.change(input, { target: { files: [file] } });

    await screen.findByText('beans.png uploaded and verified.');
    await screen.findByText('beans.png');
    expect(fetchMock.mock.calls.some(([u]) => String(u).includes('minio.local:9000'))).toBe(true);
  });

  it('confirms COD collection in PaymentsPage and displays DNS error cleanly in DomainsPage', async () => {
    let codPaid = false;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser }, 200);
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-token' }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith('/payment-methods')) {
        return jsonRes({
          payment_methods: [
            {
              id: 'pm-cod',
              provider: 'cod',
              method_type: 'cod',
              display_name: 'Cash on Delivery',
              enabled: true,
              configuration: {},
              sort_order: 0,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/payments?') || url.endsWith('/payments')) {
        return jsonRes({
          payments: [
            {
              id: 'pay-1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              order_id: 'ord-1',
              order_number: 'ORD-1001',
              provider: 'cod',
              payment_method: 'cod',
              amount: '42.00',
              refunded_amount: '0.00',
              currency_code: 'USD',
              status: codPaid ? 'paid' : 'pending',
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
          pagination: { page: 1, limit: 25, total: 1 },
        });
      }
      if (url.endsWith('/payments/pay-1/confirm-cod') && init?.method === 'POST') {
        codPaid = true;
        return jsonRes({ payment: { id: 'pay-1', status: 'paid' } });
      }
      if (url.endsWith(`/stores/${sampleStore.id}/domains`) && (!init?.method || init.method === 'GET')) {
        return jsonRes({
          domains: [
            {
              id: 'dom-1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              domain: 'shop.roastery.test',
              verification_status: 'pending',
              is_primary: false,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/domains/dom-1/verify') && init?.method === 'POST') {
        return jsonRes(
          { error: { code: 'dns_mismatch', message: 'TXT record not found at _arbah-verify' } },
          422,
        );
      }
      return jsonRes({});
    });

    const paymentsView = renderRoute(`/stores/${sampleStore.id}/payments`);
    await screen.findByText('ORD-1001');
    fireEvent.click(screen.getByRole('button', { name: /confirm cod/i }));
    fireEvent.click(screen.getByRole('button', { name: /confirm paid/i }));
    await screen.findByText('COD payment marked as collected/paid.');
    paymentsView.unmount();

    renderRoute(`/stores/${sampleStore.id}/domains`);
    await screen.findByText('shop.roastery.test');
    fireEvent.click(screen.getByRole('button', { name: /verify dns/i }));
    await waitFor(() => {
      expect(screen.getByText('TXT record not found at _arbah-verify')).toBeInTheDocument();
    });
  });

  it('renders CategoriesPage hierarchy from router', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.includes('/categories')) {
        return jsonRes({
          categories: [
            {
              id: 'c1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              name: 'Coffee',
              slug: 'coffee',
              description: '',
              sort_order: 1,
              is_active: true,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
            {
              id: 'c2',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              parent_id: 'c1',
              name: 'Single Origin',
              slug: 'single-origin',
              description: '',
              sort_order: 2,
              is_active: true,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      return jsonRes({});
    });

    renderRoute(`/stores/${sampleStore.id}/categories`);

    await screen.findByText('Single Origin');
    expect(screen.getAllByText('Coffee').length).toBeGreaterThanOrEqual(2);
  });

  it('lists authenticated user stores from GET /auth/stores with role badges on /stores', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser }, 200);
      if (url.endsWith('/auth/stores')) {
        return jsonRes({
          stores: [
            {
              id: 'store-moto',
              tenant_id: 'tenant-moto',
              tenant_name: 'MotoZone Group',
              tenant_slug: 'motozone-group',
              tenant_status: 'active',
              name: 'MotoZone',
              slug: 'motozone',
              status: 'active',
              currency_code: 'TND',
              time_zone: 'Africa/Tunis',
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      return jsonRes({});
    });

    renderRoute('/stores');

    await screen.findByText('MotoZone');
    expect(screen.getByText('MotoZone Group')).toBeInTheDocument();
    expect(screen.getByText('owner')).toBeInTheDocument();
    expect(screen.getByText('TND')).toBeInTheDocument();
    expect(screen.queryByText(/does not yet expose a global GET \/auth\/stores/i)).not.toBeInTheDocument();
  });

  it('redirects immediately to /login on Sign out without page refresh', async () => {
    let loggedOut = false;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) {
        return jsonRes(loggedOut ? { authenticated: false, user: null } : { authenticated: true, user: ownerUser }, 200);
      }
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-token' }, 200);
      if (url.endsWith('/auth/logout') && init?.method === 'POST') {
        loggedOut = true;
        return jsonRes({ status: 'logged_out' }, 200);
      }
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore }, 200);
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.includes('/orders')) return jsonRes({ orders: [], pagination: { page: 1, limit: 10, total: 0 } });
      if (url.includes('/products')) return jsonRes({ products: [], pagination: { page: 1, limit: 10, total: 0 } });
      if (url.includes('/payments')) return jsonRes({ payments: [], pagination: { page: 1, limit: 10, total: 0 } });
      return jsonRes({});
    });

    const { router } = renderRoute(`/stores/${sampleStore.id}`);
    await screen.findByText('Recent orders');

    fireEvent.click(screen.getByRole('button', { name: /sign out/i }));

    await screen.findByText('Sign in to your account');
    expect(router.state.location.pathname).toBe('/login');
    expect(router.state.location.searchStr).toBe('');
    expect(loggedOut).toBe(true);
  });

  it('clears cached tenant/store/order data on 401 expiration before User B logs in (AUD-011)', async () => {
    const userA = { id: 'user-a', email: 'alice@tenant-a.test', name: 'Alice A' };
    const userB = { id: 'user-b', email: 'bob@tenant-b.test', name: 'Bob B' };
    const storeA = { ...sampleStore, id: 'store-a', tenant_id: 'tenant-a', name: 'Alice Private Store', slug: 'alice-store' };
    const storeB = { ...sampleStore, id: 'store-b', tenant_id: 'tenant-b', name: 'Bob Fresh Store', slug: 'bob-store' };
    let sessionState: 'a' | 'expired' | 'b' = 'a';

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) {
        if (sessionState === 'a') return jsonRes({ authenticated: true, user: userA }, 200);
        if (sessionState === 'b') return jsonRes({ authenticated: true, user: userB }, 200);
        return jsonRes({ authenticated: false, user: null }, 200);
      }
      if (url.endsWith('/auth/login') && init?.method === 'POST') {
        sessionState = 'b';
        return jsonRes({ user: userB, csrf_token: 'csrf-b' }, 200);
      }
      if (url.endsWith('/auth/stores')) {
        if (sessionState === 'a') {
          return jsonRes({
            stores: [
              {
                id: storeA.id,
                tenant_id: storeA.tenant_id,
                tenant_name: 'Tenant A Corp',
                tenant_slug: 'tenant-a',
                tenant_status: 'active',
                name: storeA.name,
                slug: storeA.slug,
                status: 'active',
                currency_code: 'USD',
                time_zone: 'UTC',
                role: 'owner',
                created_at: '2026-01-01T00:00:00Z',
              },
            ],
          });
        }
        return jsonRes({
          stores: [
            {
              id: storeB.id,
              tenant_id: storeB.tenant_id,
              tenant_name: 'Tenant B Corp',
              tenant_slug: 'tenant-b',
              tenant_status: 'active',
              name: storeB.name,
              slug: storeB.slug,
              status: 'active',
              currency_code: 'USD',
              time_zone: 'UTC',
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/stores/store-a') && sessionState === 'b') {
        return jsonRes({ error: { code: 'forbidden', message: 'cross-tenant access denied' } }, 403);
      }
      if (url.endsWith('/stores/store-a')) return jsonRes({ store: storeA }, 200);
      if (url.endsWith('/stores/store-a/members')) {
        return jsonRes({
          members: [{ id: 'ma', tenant_id: 'tenant-a', store_id: 'store-a', user_id: userA.id, email: userA.email, name: userA.name, role: 'owner', created_at: '2026-01-01T00:00:00Z' }],
        });
      }
      if (url.includes('/tenants/tenant-a/stores')) return jsonRes({ stores: [storeA] });
      if (url.includes('/orders') && sessionState === 'expired') {
        return jsonRes({ error: { code: 'unauthorized', message: 'session expired' } }, 401);
      }
      if (url.includes('/orders')) {
        return jsonRes({
          orders: [
            {
              id: 'ord-a-secret',
              order_number: 'ORD-SECRET-A',
              customer_name: 'Secret Customer A',
              customer_email: 'secret@alice.test',
              currency_code: 'USD',
              grand_total: '999.00',
              order_status: 'pending',
              payment_status: 'pending',
              fulfillment_status: 'unfulfilled',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
          pagination: { page: 1, limit: 10, total: 1 },
        });
      }
      if (url.includes('/products')) return jsonRes({ products: [], pagination: { page: 1, limit: 10, total: 0 } });
      if (url.includes('/payments')) return jsonRes({ payments: [], pagination: { page: 1, limit: 10, total: 0 } });
      return jsonRes({});
    });

    const { router, qc } = renderRoute('/stores/store-a');
    await screen.findByText('ORD-SECRET-A');
    expect(qc.getQueryData(['auth', 'stores', 'user-a'])).toBeDefined();

    // Simulate User A session expiration returning 401 on an authenticated store request.
    sessionState = 'expired';
    const { apiRequest } = await import('./api-client');
    await expect(apiRequest('/orders', { storeId: 'store-a' })).rejects.toThrow();

    await screen.findByText('Sign in to your account');
    expect(router.state.location.pathname).toBe('/login');
    expect(qc.getQueryData(['auth', 'stores', 'user-a'])).toBeUndefined();
    expect(qc.getQueryData(['tenant', 'tenant-a', 'stores'])).toBeUndefined();
    expect(
      qc.getQueryCache().getAll().some((q) => JSON.stringify(q.state.data ?? '').includes('ORD-SECRET-A')),
    ).toBe(false);

    // Log in as User B in the same tab.
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: userB.email } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'Bob-Strong-Password-1!' } });
    fireEvent.click(screen.getByRole('button', { name: /^sign in$/i }));

    await screen.findByText('Bob Fresh Store');
    expect(screen.queryByText('Alice Private Store')).not.toBeInTheDocument();
    expect(screen.queryByText('ORD-SECRET-A')).not.toBeInTheDocument();
    expect(
      qc.getQueryCache().getAll().some((q) => JSON.stringify(q.state.data ?? '').includes('tenant-a')),
    ).toBe(false);
  });
});
