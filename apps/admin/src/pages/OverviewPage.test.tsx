import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { OverviewPage } from './OverviewPage';
import { adminApi } from '@/lib/admin-api';
import type { Store, StoreRole } from '@/lib/types';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, to, ...props }: { children: React.ReactNode; to?: string }) => (
    <a href={to ?? '#'} {...props}>
      {children}
    </a>
  ),
}));

let mockStore: Store = {
  id: 'store-a',
  tenant_id: 'tenant-a',
  name: 'PULSE',
  slug: 'pulse',
  status: 'active',
  currency_code: 'TND',
  time_zone: 'Africa/Tunis',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};
let mockRole: StoreRole = 'owner';

vi.mock('@/lib/store-context', () => ({
  useStoreSession: () => ({
    store: mockStore,
    role: mockRole,
    canManage: mockRole === 'owner' || mockRole === 'admin',
    canOperate: true,
    canOwn: mockRole === 'owner',
    tenantStores: [mockStore],
  }),
}));

vi.mock('recharts', async () => {
  const actual = await vi.importActual<typeof import('recharts')>('recharts');
  return {
    ...actual,
    ResponsiveContainer: ({ children }: { children: React.ReactNode }) => (
      <div style={{ width: 640, height: 280 }}>{children}</div>
    ),
  };
});

function renderWithQC(qc?: QueryClient) {
  const client =
    qc ??
    new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
  return {
    qc: client,
    ...render(
      <QueryClientProvider client={client}>
        <OverviewPage />
      </QueryClientProvider>,
    ),
  };
}

describe('OverviewPage analytics dashboard', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    mockRole = 'owner';
    mockStore = {
      ...mockStore,
      id: 'store-a',
      name: 'PULSE',
      currency_code: 'TND',
    };
  });

  it('renders backend KPIs clearly separating collected revenue and pending COD, without fake visitors', async () => {
    vi.spyOn(adminApi, 'getAnalyticsOverview').mockResolvedValue({
      currency_code: 'TND',
      time_zone: 'Africa/Tunis',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '2026-11-28', to_date: '2026-12-27' },
      metrics: {
        gross_merchandise_value: '1000.00',
        discounts: '50.00',
        net_sales: '950.00',
        shipping_charges: '24.00',
        tax_total: '0.00',
        gross_sales: '974.00',
        confirmed_sales: '974.00',
        amount_paid: '620.00',
        amount_refunded: '0.00',
        net_cash_retained: '620.00',
        collected_revenue: '620.00',
        outstanding_refund_amount: '0.00',
        pending_payment_value: '354.00',
        pending_cod_amount: '354.00',
        refunded_amount: '0.00',
        cancelled_value: '80.00',
        average_order_value: '324.67',
        total_orders: 4,
        qualifying_orders: 3,
        confirmed_orders: 3,
        paid_orders: 2,
        pending_orders: 0,
        cancelled_orders: 1,
        units_sold: 6,
      },
      inventory: {
        tracked_items: 10,
        low_stock_count: 2,
        out_of_stock_count: 1,
        total_available: 40,
        total_reserved: 3,
        low_stock_threshold: 5,
      },
      comparisons: {
        gross_sales: { previous: '0.00', delta: '974.00', change_percent: null },
        net_sales: { previous: '0.00', delta: '950.00', change_percent: null },
        confirmed_sales: { previous: '0.00', delta: '974.00', change_percent: null },
        collected_revenue: { previous: '310.00', delta: '310.00', change_percent: '100.00' },
        pending_cod_amount: { previous: '0.00', delta: '354.00', change_percent: null },
        average_order_value: { previous: '0.00', delta: '324.67', change_percent: null },
        total_orders: { previous: 2, delta: 2, change_percent: '100.00' },
        units_sold: { previous: 3, delta: 3, change_percent: '100.00' },
      },
      unsupported_metrics: ['visitors', 'sessions', 'conversion_rate'],
      metric_cohort_note: 'Cohort note.',
    });
    vi.spyOn(adminApi, 'getAnalyticsRevenue').mockResolvedValue({
      currency_code: 'TND',
      time_zone: 'Africa/Tunis',
      granularity: 'day',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '2026-11-28', to_date: '2026-12-27' },
      points: [
        {
          bucket_start: '2026-12-25T00:00:00Z',
          gross_sales: '974.00',
          amount_paid: '620.00',
          amount_refunded: '0.00',
          net_cash_retained: '620.00',
          collected_revenue: '620.00',
          pending_cod_amount: '354.00',
          cancelled_value: '0.00',
          order_count: 3,
        },
      ],
    });
    vi.spyOn(adminApi, 'getAnalyticsOrders').mockResolvedValue({
      currency_code: 'TND',
      time_zone: 'Africa/Tunis',
      granularity: 'day',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '2026-11-28', to_date: '2026-12-27' },
      total_orders: 4,
      cancelled_orders: 1,
      cancellation_rate: '25.00',
      by_order_status: [{ status: 'delivered', count: 2, value: '620.00' }],
      by_payment_status: [{ status: 'paid', count: 2, value: '620.00' }],
      by_payment_method: [{ payment_method: 'cod', count: 3, amount: '974.00' }],
      trends: [{ bucket_start: '2026-12-25T00:00:00Z', total_orders: 4, pending_orders: 0, confirmed_orders: 3, cancelled_orders: 1 }],
    });
    vi.spyOn(adminApi, 'getAnalyticsProducts').mockResolvedValue({
      currency_code: 'TND',
      time_zone: 'Africa/Tunis',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '2026-11-28', to_date: '2026-12-27' },
      sort: 'revenue',
      items: [],
      pagination: { page: 1, limit: 5, total: 0 },
    });
    vi.spyOn(adminApi, 'getAnalyticsInventory').mockResolvedValue({
      summary: { tracked_items: 10, low_stock_count: 2, out_of_stock_count: 1, total_available: 40, total_reserved: 3, low_stock_threshold: 5 },
      filter: 'all',
      items: [],
      pagination: { page: 1, limit: 8, total: 0 },
    });
    vi.spyOn(adminApi, 'getAnalyticsRecentActivity').mockResolvedValue({ time_zone: 'Africa/Tunis', items: [] });
    vi.spyOn(adminApi, 'getAnalyticsCashFlow').mockResolvedValue({
      currency_code: 'TND',
      time_zone: 'Africa/Tunis',
      granularity: 'day',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '2026-11-28', to_date: '2026-12-27' },
      summary: {
        collections_total: '500.00',
        refunds_total: '50.00',
        reversals_total: '0.00',
        fees_total: '10.00',
        adjustments_inflow: '0.00',
        adjustments_outflow: '0.00',
        adjustments_net: '0.00',
        net_cash_retained: '440.00',
        pending_collections_total: '354.00',
        pending_cod_total: '354.00',
        pending_refunds_total: '0.00',
        pending_reversals_total: '0.00',
        outstanding_refund_obligations: '0.00',
        collection_count: 2,
        refund_count: 1,
        reversal_count: 0,
        fee_count: 1,
        adjustment_count: 0,
        failed_collection_count: 0,
        legacy_paid_payments_without_ledger: 0,
        has_pre_ledger_payments: false,
      },
      points: [],
      historical_data_note: 'Ledger note.',
    });
    vi.spyOn(adminApi, 'listOrders').mockResolvedValue({ orders: [], pagination: { page: 1, limit: 8, total: 0 } });

    renderWithQC();

    await waitFor(() => {
      expect(screen.getAllByText(/620\.00/).length).toBeGreaterThanOrEqual(1);
    });
    expect(screen.getAllByText(/354\.00/).length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText(/Money collected/i)).toBeInTheDocument();
    expect(screen.getByText(/440\.00/)).toBeInTheDocument();
    expect(screen.getByText(/Paid: TND\s*620\.00/i)).toBeInTheDocument();
    expect(screen.getByText(/Not counted as collected revenue/i)).toBeInTheDocument();
    expect(screen.getAllByText(/\+100\.00% vs prev/i).length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText(/conversion rate:\s*\d/i)).not.toBeInTheDocument();
  });

  it('shows dash placeholders while loading and error banner on failure (never zero fallback)', async () => {
    vi.spyOn(adminApi, 'getAnalyticsOverview').mockRejectedValue(new Error('Analytics unavailable'));
    vi.spyOn(adminApi, 'getAnalyticsRevenue').mockRejectedValue(new Error('fail'));
    vi.spyOn(adminApi, 'getAnalyticsOrders').mockRejectedValue(new Error('fail'));
    vi.spyOn(adminApi, 'getAnalyticsProducts').mockRejectedValue(new Error('fail'));
    vi.spyOn(adminApi, 'getAnalyticsInventory').mockRejectedValue(new Error('fail'));
    vi.spyOn(adminApi, 'getAnalyticsRecentActivity').mockRejectedValue(new Error('fail'));
    vi.spyOn(adminApi, 'getAnalyticsCashFlow').mockRejectedValue(new Error('fail'));
    vi.spyOn(adminApi, 'listOrders').mockResolvedValue({ orders: [], pagination: { page: 1, limit: 8, total: 0 } });

    renderWithQC();

    await waitFor(() => {
      expect(screen.getByText(/Unable to load store analytics/i)).toBeInTheDocument();
    });
    expect(screen.getAllByText('Unavailable').length).toBeGreaterThanOrEqual(4);
  });

  it('prevents analytics API calls for staff role', async () => {
    mockRole = 'staff';
    const ovSpy = vi.spyOn(adminApi, 'getAnalyticsOverview');
    vi.spyOn(adminApi, 'listOrders').mockResolvedValue({ orders: [], pagination: { page: 1, limit: 8, total: 0 } });

    renderWithQC();

    await waitFor(() => {
      expect(screen.getByText(/Financial analytics restricted/i)).toBeInTheDocument();
    });
    expect(ovSpy).not.toHaveBeenCalled();
  });

  it('refetches with updated range when switching date preset and isolates cache by storeId', async () => {
    const user = userEvent.setup();
    const ovSpy = vi.spyOn(adminApi, 'getAnalyticsOverview').mockResolvedValue({
      currency_code: 'TND',
      time_zone: 'Africa/Tunis',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '2026-12-21', to_date: '2026-12-27' },
      metrics: {
        gross_merchandise_value: '0.00', discounts: '0.00', net_sales: '0.00', shipping_charges: '0.00',
        tax_total: '0.00', gross_sales: '0.00', confirmed_sales: '0.00', amount_paid: '0.00',
        amount_refunded: '0.00', net_cash_retained: '0.00', collected_revenue: '0.00',
        outstanding_refund_amount: '0.00',
        pending_payment_value: '0.00', pending_cod_amount: '0.00', refunded_amount: '0.00', cancelled_value: '0.00',
        average_order_value: '0.00', total_orders: 0, qualifying_orders: 0, confirmed_orders: 0,
        paid_orders: 0, pending_orders: 0, cancelled_orders: 0, units_sold: 0,
      },
      inventory: { tracked_items: 0, low_stock_count: 0, out_of_stock_count: 0, total_available: 0, total_reserved: 0, low_stock_threshold: 5 },
      unsupported_metrics: ['visitors', 'sessions', 'conversion_rate'],
      metric_cohort_note: 'Note.',
    });
    vi.spyOn(adminApi, 'getAnalyticsRevenue').mockResolvedValue({
      currency_code: 'TND', time_zone: 'Africa/Tunis', granularity: 'day',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '', to_date: '' }, points: [],
    });
    vi.spyOn(adminApi, 'getAnalyticsOrders').mockResolvedValue({
      currency_code: 'TND', time_zone: 'Africa/Tunis', granularity: 'day',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '', to_date: '' },
      total_orders: 0, cancelled_orders: 0, cancellation_rate: '0.00',
      by_order_status: [], by_payment_status: [], by_payment_method: [], trends: [],
    });
    vi.spyOn(adminApi, 'getAnalyticsProducts').mockResolvedValue({
      currency_code: 'TND', time_zone: 'Africa/Tunis',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '', to_date: '' },
      sort: 'revenue', items: [], pagination: { page: 1, limit: 5, total: 0 },
    });
    vi.spyOn(adminApi, 'getAnalyticsInventory').mockResolvedValue({
      summary: { tracked_items: 0, low_stock_count: 0, out_of_stock_count: 0, total_available: 0, total_reserved: 0, low_stock_threshold: 5 },
      filter: 'all', items: [], pagination: { page: 1, limit: 8, total: 0 },
    });
    vi.spyOn(adminApi, 'getAnalyticsRecentActivity').mockResolvedValue({ time_zone: 'Africa/Tunis', items: [] });
    vi.spyOn(adminApi, 'getAnalyticsCashFlow').mockResolvedValue({
      currency_code: 'TND',
      time_zone: 'Africa/Tunis',
      granularity: 'day',
      range: { from: '', to: '', time_zone: 'Africa/Tunis', from_date: '', to_date: '' },
      summary: {
        collections_total: '0.00',
        refunds_total: '0.00',
        reversals_total: '0.00',
        fees_total: '0.00',
        adjustments_inflow: '0.00',
        adjustments_outflow: '0.00',
        adjustments_net: '0.00',
        net_cash_retained: '0.00',
        pending_collections_total: '0.00',
        pending_cod_total: '0.00',
        pending_refunds_total: '0.00',
        pending_reversals_total: '0.00',
        outstanding_refund_obligations: '0.00',
        collection_count: 0,
        refund_count: 0,
        reversal_count: 0,
        fee_count: 0,
        adjustment_count: 0,
        failed_collection_count: 0,
        legacy_paid_payments_without_ledger: 0,
        has_pre_ledger_payments: false,
      },
      points: [],
      historical_data_note: 'Note.',
    });
    vi.spyOn(adminApi, 'listOrders').mockResolvedValue({ orders: [], pagination: { page: 1, limit: 8, total: 0 } });

    const { qc, rerender } = renderWithQC();
    await waitFor(() => expect(ovSpy).toHaveBeenCalledTimes(1));

    await user.click(screen.getByRole('button', { name: '7 days' }));
    await waitFor(() => expect(ovSpy).toHaveBeenCalledTimes(2));

    // Switch store -> must call API with store-b and never reuse store-a cache.
    mockStore = { ...mockStore, id: 'store-b', name: 'MOTO' };
    rerender(
      <QueryClientProvider client={qc}>
        <OverviewPage />
      </QueryClientProvider>,
    );
    await waitFor(() => {
      expect(ovSpy).toHaveBeenCalledWith('store-b', expect.anything());
    });
  });
});
