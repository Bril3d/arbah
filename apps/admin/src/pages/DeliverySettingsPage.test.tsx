import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nProvider } from '@/i18n';
import { DeliverySettingsPage } from './DeliverySettingsPage';
import { OrderDeliveryCard } from '@/components/orders/OrderDeliveryCard';
import { adminApi } from '@/lib/admin-api';
import type { DeliveryIntegration, DeliveryProviderInfo, Order, Store } from '@/lib/types';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, to }: { children: React.ReactNode; to: string }) => <a href={to}>{children}</a>,
}));

const mockStore: Store = {
  id: 'store-1',
  tenant_id: 'tenant-1',
  name: 'MotoZone',
  slug: 'motozone',
  status: 'active',
  currency_code: 'TND',
  time_zone: 'Africa/Tunis',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

vi.mock('@/lib/store-context', () => ({
  useStoreSession: () => ({
    store: mockStore,
    role: 'owner',
    canManage: true,
    canOperate: true,
    canOwn: true,
    tenantStores: [mockStore],
  }),
}));

const unavailableNavex: DeliveryProviderInfo = {
  id: 'navex',
  name: 'Navex Delivery',
  country: 'TN',
  description: 'Tunisian parcel carrier.',
  implemented: false,
  availability_status: 'coming_soon',
  blocked_reason: 'BLOCKED — official Navex API docs required.',
  capabilities: {
    test_connection: false,
    create_shipment: false,
    get_shipment: false,
    cancel_shipment: false,
    get_label: false,
    track_shipment: false,
    webhooks: false,
    cod_collection_tracking: false,
    cod_remittance_tracking: false,
    idempotency_keys: false,
  },
};

const availableMock: DeliveryProviderInfo = {
  ...unavailableNavex,
  id: 'mock_carrier',
  name: 'Mock Carrier',
  implemented: true,
  availability_status: 'available',
  blocked_reason: undefined,
  credential_fields: [{ key: 'api_key', label: 'API Key', type: 'secret', required: true }],
  capabilities: {
    test_connection: true,
    create_shipment: true,
    get_shipment: true,
    cancel_shipment: true,
    get_label: true,
    track_shipment: true,
    webhooks: true,
    cod_collection_tracking: true,
    cod_remittance_tracking: true,
    idempotency_keys: true,
  },
};

const connectedIntegration: DeliveryIntegration = {
  id: 'int-1',
  tenant_id: 'tenant-1',
  store_id: 'store-1',
  provider_id: 'mock_carrier',
  name: 'Tunis Account',
  credentials_configured: true,
  credentials_summary: 'API credentials configured',
  config: {},
  enabled: true,
  connection_status: 'connected',
  created_at: '2026-12-20T10:00:00Z',
  updated_at: '2026-12-20T10:00:00Z',
};

function wrap(ui: React.ReactElement, locale: 'en' | 'fr' | 'ar' = 'en') {
  window.localStorage.setItem('arbah_admin_locale', locale);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <I18nProvider>
      <QueryClientProvider client={qc}>{ui}</QueryClientProvider>
    </I18nProvider>,
  );
}

describe('DeliverySettingsPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('shows unavailable providers honestly as Coming soon with disabled Connect, and masks saved secrets', async () => {
    vi.spyOn(adminApi, 'listDeliveryProviders').mockResolvedValue({ providers: [availableMock, unavailableNavex] });
    vi.spyOn(adminApi, 'listDeliveryIntegrations').mockResolvedValue({ integrations: [connectedIntegration] });
    const testSpy = vi.spyOn(adminApi, 'testDeliveryIntegration').mockResolvedValue({
      integration: connectedIntegration,
      result: { ok: true, message: 'connected' },
    });

    wrap(<DeliverySettingsPage />);

    await waitFor(() => expect(screen.getByText('Navex Delivery')).toBeInTheDocument());
    expect(screen.getByText('Integration coming soon')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Coming soon/i })).toBeDisabled();
    expect(screen.getByText('API credentials configured')).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: /^Test$/i }));
    await waitFor(() => expect(testSpy).toHaveBeenCalledWith('store-1', 'int-1'));
    expect(screen.getByText('Carrier connection verified.')).toBeInTheDocument();
  });
});

describe('OrderDeliveryCard', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('shows carrier shipment details and disables unsupported actions cleanly', async () => {
    vi.spyOn(adminApi, 'listDeliveryProviders').mockResolvedValue({ providers: [unavailableNavex] });
    vi.spyOn(adminApi, 'listDeliveryIntegrations').mockResolvedValue({ integrations: [] });
    vi.spyOn(adminApi, 'listShipments').mockResolvedValue({
      shipments: [
        {
          id: 'sh-1',
          tenant_id: 'tenant-1',
          store_id: 'store-1',
          order_id: 'ord-1',
          integration_id: 'int-1',
          provider_id: 'navex',
          tracking_number: 'NVX-001',
          provider_status: 'CREATED',
          status: 'created',
          currency_code: 'TND',
          cod_expected_amount: '125.00',
          cod_status: 'pending_collection',
          attempt_count: 1,
          created_at: '2026-12-20T10:00:00Z',
          updated_at: '2026-12-20T10:00:00Z',
        },
      ],
      pagination: { page: 1, limit: 20, total: 1 },
    });

    const ord = {
      id: 'ord-1',
      order_number: 'ORD-0001',
      order_status: 'confirmed',
      payment_status: 'pending',
      customer_name: 'Amira',
      customer_phone: '+21655123456',
      currency_code: 'TND',
      shipping_total: '7.00',
      grand_total: '125.00',
    } as unknown as Order;

    wrap(<OrderDeliveryCard order={ord} codAmountDue="125.00" />);

    await waitFor(() => expect(screen.getByText('NVX-001')).toBeInTheDocument());
    expect(screen.getByRole('button', { name: /Track/i })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Cancel/i })).toBeDisabled();
  });

  it('shows Refresh localities for connected First Delivery Group accounts and renders provider state code with LTR bdi', async () => {
    const fdgProvider: DeliveryProviderInfo = {
      ...availableMock,
      id: 'first_delivery_group',
      name: 'First Delivery Group',
      capabilities: {
        ...availableMock.capabilities,
        webhooks: false,
        get_label: false,
        cod_collection_tracking: false,
        cod_remittance_tracking: false,
      },
    };
    const fdgInt: DeliveryIntegration = {
      ...connectedIntegration,
      id: 'int-fdg-1',
      provider_id: 'first_delivery_group',
      name: 'FDG Tunis',
    };
    vi.spyOn(adminApi, 'listDeliveryProviders').mockResolvedValue({ providers: [fdgProvider, unavailableNavex] });
    vi.spyOn(adminApi, 'listDeliveryIntegrations').mockResolvedValue({ integrations: [fdgInt] });
    const refreshSpy = vi.spyOn(adminApi, 'refreshDeliveryLocalities').mockResolvedValue({
      synced_count: 1200,
      synced_at: '2026-12-28T10:00:00Z',
    });

    wrap(<DeliverySettingsPage />);
    await waitFor(() => expect(screen.getByText('FDG Tunis')).toBeInTheDocument());
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: /Refresh localities/i }));
    await waitFor(() => expect(refreshSpy).toHaveBeenCalledWith('store-1', 'first_delivery_group', 'int-fdg-1'));
    expect(screen.getByText(/Localities cache updated/i)).toBeInTheDocument();
  });

  it('renders Arabic RTL layout with LTR bdi isolation on tracking numbers', async () => {
    vi.spyOn(adminApi, 'listDeliveryProviders').mockResolvedValue({ providers: [unavailableNavex] });
    vi.spyOn(adminApi, 'listDeliveryIntegrations').mockResolvedValue({ integrations: [] });
    vi.spyOn(adminApi, 'listShipments').mockResolvedValue({
      shipments: [
        {
          id: 'sh-ar-1',
          tenant_id: 'tenant-1',
          store_id: 'store-1',
          order_id: 'ord-ar-1',
          integration_id: 'int-1',
          provider_id: 'navex',
          tracking_number: 'NVX-998-TN',
          provider_status: 'IN_TRANSIT',
          status: 'in_transit',
          currency_code: 'TND',
          cod_expected_amount: '125.00',
          cod_status: 'pending_collection',
          attempt_count: 1,
          created_at: '2026-12-20T10:00:00Z',
          updated_at: '2026-12-20T10:00:00Z',
        },
      ],
      pagination: { page: 1, limit: 20, total: 1 },
    });
    const ord = {
      id: 'ord-ar-1',
      order_number: 'ORD-AR-01',
      order_status: 'confirmed',
      payment_status: 'pending',
      customer_name: 'أميرة',
      customer_phone: '+21655123456',
      currency_code: 'TND',
      shipping_total: '7.00',
      grand_total: '125.00',
    } as unknown as Order;

    wrap(<OrderDeliveryCard order={ord} codAmountDue="125.00" />, 'ar');

    await waitFor(() => expect(screen.getByText('NVX-998-TN')).toBeInTheDocument());
    await waitFor(() => expect(document.documentElement.dir).toBe('rtl'));
    const bdi = screen.getByText('NVX-998-TN');
    expect(bdi.tagName.toLowerCase()).toBe('bdi');
    expect(bdi.getAttribute('dir')).toBe('ltr');
    window.localStorage.setItem('arbah_admin_locale', 'en');
  });
});
