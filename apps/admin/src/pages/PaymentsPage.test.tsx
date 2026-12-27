import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { PaymentsPage } from './PaymentsPage';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import type { Payment, Store } from '@/lib/types';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, to, ...props }: { children: React.ReactNode; to?: string }) => (
    <a href={to ?? '#'} {...props}>
      {children}
    </a>
  ),
}));

const mockStore: Store = {
  id: 'store-p',
  tenant_id: 'tenant-p',
  name: 'Ledger Store',
  slug: 'ledger-store',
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

function renderPayments() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <PaymentsPage />
    </QueryClientProvider>,
  );
}

describe('PaymentsPage ledger remediation (LEDGER-007)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(adminApi, 'listPaymentMethods').mockResolvedValue({ payment_methods: [] });
    vi.spyOn(adminApi, 'getPaymentReconciliation').mockResolvedValue({
      reconciliation: {
        generated_at: '2026-12-27T12:00:00Z',
        summary: {
          currency_code: 'TND',
          total_collections: '200.00',
          total_refunds: '60.00',
          total_reversals: '100.00',
          total_fees: '0.00',
          total_adjustments_inflow: '0.00',
          total_adjustments_outflow: '0.00',
          net_cash_retained: '40.00',
          pending_collections: '0.00',
          pending_cod_collections: '0.00',
          pending_refunds: '10.00',
          pending_reversals: '0.00',
          outstanding_refund_amount: '0.00',
          unreconciled_payments_count: 0,
          legacy_paid_without_ledger: 0,
        },
        findings: [],
      },
    });
  });

  it('pre-fills backend remaining refundable amount, shows reversed badges, disables zero-balance refund, and paginates ledger', async () => {
    const user = userEvent.setup();
    const payments: Payment[] = [
      {
        id: 'pay-partial',
        tenant_id: 'tenant-p',
        store_id: 'store-p',
        order_id: 'ord-1',
        order_number: 'ORD-0001',
        provider: 'cod',
        payment_method: 'cod',
        amount: '100.00',
        refunded_amount: '60.00',
        reversed_amount: '0.00',
        pending_refund_amount: '10.00',
        pending_reversal_amount: '0.00',
        remaining_refundable_amount: '30.00',
        effective_payment_state: 'partially_refunded',
        currency_code: 'TND',
        status: 'partially_refunded',
        created_at: '2026-12-20T10:00:00Z',
        updated_at: '2026-12-21T10:00:00Z',
      },
      {
        id: 'pay-rev',
        tenant_id: 'tenant-p',
        store_id: 'store-p',
        order_id: 'ord-2',
        order_number: 'ORD-0002',
        provider: 'cod',
        payment_method: 'cod',
        amount: '100.00',
        refunded_amount: '0.00',
        reversed_amount: '100.00',
        pending_refund_amount: '0.00',
        pending_reversal_amount: '0.00',
        remaining_refundable_amount: '0.00',
        effective_payment_state: 'reversed',
        currency_code: 'TND',
        status: 'paid',
        created_at: '2026-12-22T10:00:00Z',
        updated_at: '2026-12-22T10:00:00Z',
      },
    ];
    vi.spyOn(adminApi, 'listPayments').mockResolvedValue({
      payments,
      pagination: { page: 1, limit: 25, total: 2 },
    });
    const txSpy = vi.spyOn(adminApi, 'listPaymentTransactions').mockResolvedValue({
      transactions: [
        {
          id: 'tx-1',
          tenant_id: 'tenant-p',
          store_id: 'store-p',
          payment_id: 'pay-partial',
          order_id: 'ord-1',
          order_number: 'ORD-0001',
          transaction_type: 'collection',
          status: 'succeeded',
          direction: 'inflow',
          amount: '100.00',
          currency_code: 'TND',
          provider: 'cod',
          idempotency_key: 'k-1',
          occurred_at: '2026-12-20T12:00:00Z',
          created_at: '2026-12-20T12:00:00Z',
          metadata: {},
        },
      ],
      pagination: { page: 1, limit: 25, total: 30 },
    });
    vi.spyOn(adminApi, 'refundPayment').mockRejectedValue(
      new ApiError(409, 'conflict', 'refund amount exceeds remaining eligible balance'),
    );

    renderPayments();

    await waitFor(() => {
      expect(screen.getByText('reversed')).toBeInTheDocument();
    });

    const refundButtons = screen.getAllByRole('button', { name: /record refund/i });
    expect(refundButtons[0]).toBeEnabled();
    expect(refundButtons[1]).toBeDisabled();

    // Opening refund dialog must pre-fill backend remaining_refundable_amount (30.00), NOT 100.00!
    await user.click(refundButtons[0]!);
    const amtInput = await screen.findByLabelText(/amount \(tnd\)/i);
    expect(amtInput).toHaveValue('30.00');
    expect(screen.getByText(/Remaining refundable \(authoritative\)/i)).toBeInTheDocument();

    // Verify 409 conflict displays clearly inside dialog.
    await user.type(screen.getByLabelText(/reason/i), 'customer return');
    const submitBtns = screen.getAllByRole('button', { name: /record refund/i });
    await user.click(submitBtns[submitBtns.length - 1]!);
    await waitFor(() => {
      expect(screen.getAllByText(/exceeds remaining eligible balance/i).length).toBeGreaterThanOrEqual(1);
    });

    // Close dialog and test ledger pagination Next -> page 2.
    await user.click(screen.getByRole('button', { name: /cancel/i }));
    await user.click(screen.getByRole('button', { name: /next/i }));
    await waitFor(() => {
      expect(txSpy).toHaveBeenCalledWith('store-p', { page: 2, limit: 25 });
    });
  });
});
