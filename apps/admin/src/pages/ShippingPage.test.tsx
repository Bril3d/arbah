import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider } from '@/lib/auth-context';
import { clearMemoryCsrf } from '@/lib/api-client';
import { StoreProvider } from '@/lib/store-context';
import { ShippingPage } from './ShippingPage';

if (typeof globalThis.ResizeObserver === 'undefined') {
  globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
}

function jsonRes(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const sampleStore = {
  id: 'store-1',
  tenant_id: 'tenant-1',
  name: 'Apex Moto',
  slug: 'apex-moto',
  status: 'active',
  currency_code: 'USD',
  time_zone: 'UTC',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const ownerUser = { id: 'user-owner', email: 'owner@apex.test', name: 'Owner' };

function renderShipping() {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <AuthProvider>
        <StoreProvider storeId={sampleStore.id}>{() => <ShippingPage />}</StoreProvider>
      </AuthProvider>
    </QueryClientProvider>,
  );
}

describe('ShippingPage data integrity (AUD-021)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    clearMemoryCsrf();
  });

  it('preserves advanced and unknown conditions when editing a shipping method name', async () => {
    let patchedBody: Record<string, unknown> | null = null;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-1' });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [{ id: 'm1', tenant_id: 'tenant-1', store_id: 'store-1', user_id: ownerUser.id, email: ownerUser.email, name: ownerUser.name, role: 'owner', created_at: '2026-01-01T00:00:00Z' }],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith('/shipping/settings')) {
        return jsonRes({ settings: { store_id: 'store-1', tax_inclusive: false, missing_weight_policy: 'reject', default_weight_grams: 0, updated_at: '2026-01-01T00:00:00Z' } });
      }
      if (url.endsWith('/shipping/zones')) {
        return jsonRes({ zones: [{ id: 'zone-1', tenant_id: 'tenant-1', store_id: 'store-1', name: 'Domestic', countries: ['US'], regions: [], postal_patterns: [], priority: 10, enabled: true, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z' }] });
      }
      if (url.endsWith('/shipping/methods') && (!init?.method || init.method === 'GET')) {
        return jsonRes({
          methods: [
            {
              id: 'm-1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              zone_id: 'zone-1',
              name: 'Tiered Courier',
              description: 'Heavy parts',
              method_type: 'weight_based',
              price: '5.00',
              currency_code: 'USD',
              conditions: {
                tiers: [{ max_weight_grams: 5000, price: '12.00' }],
                max_weight_grams: 20000,
                require_minimum: true,
                custom_carrier_flag: 'express_v2',
              },
              sort_order: 1,
              enabled: true,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/shipping/methods/m-1') && init?.method === 'PATCH') {
        patchedBody = JSON.parse(String(init.body)) as Record<string, unknown>;
        return jsonRes({ method: { id: 'm-1', ...patchedBody } });
      }
      return jsonRes({});
    });

    renderShipping();
    await screen.findByText('Tiered Courier');

    const editBtns = screen.getAllByRole('button', { name: /^edit$/i });
    fireEvent.click(editBtns[editBtns.length - 1]!);

    const nameInput = await screen.findByDisplayValue('Tiered Courier');
    fireEvent.change(nameInput, { target: { value: 'Tiered Courier Renamed' } });
    fireEvent.click(screen.getByRole('button', { name: /save method/i }));

    await waitFor(() => expect(patchedBody).not.toBeNull());
    const saved = patchedBody as unknown as Record<string, unknown>;
    expect(saved.name).toBe('Tiered Courier Renamed');
    expect(saved.conditions).toEqual({
      tiers: [{ max_weight_grams: 5000, price: '12.00' }],
      max_weight_grams: 20000,
      require_minimum: true,
      custom_carrier_flag: 'express_v2',
    });
  });

  it('disables Save policy and shows error banner when shipping settings fetch fails', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [{ id: 'm1', tenant_id: 'tenant-1', store_id: 'store-1', user_id: ownerUser.id, email: ownerUser.email, name: ownerUser.name, role: 'owner', created_at: '2026-01-01T00:00:00Z' }],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith('/shipping/settings')) {
        return jsonRes({ error: { code: 'internal_error', message: 'settings unavailable' } }, 500);
      }
      if (url.endsWith('/shipping/zones')) return jsonRes({ zones: [] });
      if (url.endsWith('/shipping/methods')) {
        return jsonRes({ error: { code: 'internal_error', message: 'methods unavailable' } }, 500);
      }
      return jsonRes({});
    });

    renderShipping();
    await screen.findByText(/saving is disabled to prevent overwriting existing settings/i);
    expect(screen.getByRole('button', { name: /save policy/i })).toBeDisabled();
    expect(screen.getByText('methods unavailable')).toBeInTheDocument();
  });
});
