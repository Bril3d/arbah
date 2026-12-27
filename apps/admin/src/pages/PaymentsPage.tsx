import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { Payment } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { EmptyState, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';

export function PaymentsPage() {
  const { store, canManage } = useStoreSession();
  const qc = useQueryClient();

  const methodsQuery = useQuery({
    queryKey: ['store', store.id, 'payment-methods'],
    queryFn: () => adminApi.listPaymentMethods(store.id),
  });

  const paymentsQuery = useQuery({
    queryKey: ['store', store.id, 'payments'],
    queryFn: () => adminApi.listPayments(store.id, { page: 1, limit: 25 }),
  });

  const transactionsQuery = useQuery({
    queryKey: ['store', store.id, 'payment-transactions'],
    queryFn: () => adminApi.listPaymentTransactions(store.id, { page: 1, limit: 25 }),
    enabled: canManage,
  });

  const reconciliationQuery = useQuery({
    queryKey: ['store', store.id, 'payment-reconciliation'],
    queryFn: () => adminApi.getPaymentReconciliation(store.id),
    enabled: canManage,
  });

  const [codTarget, setCodTarget] = useState<Payment | null>(null);
  const [codNote, setCodNote] = useState('');
  const [codIdempKey, setCodIdempKey] = useState('');
  const [refundTarget, setRefundTarget] = useState<Payment | null>(null);
  const [refundAmount, setRefundAmount] = useState('');
  const [refundReason, setRefundReason] = useState('');
  const [refundIdempKey, setRefundIdempKey] = useState('');
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const enableCodMutation = useMutation({
    mutationFn: () =>
      adminApi.createPaymentMethod(store.id, {
        provider: 'cod',
        method_type: 'cod',
        display_name: 'Cash on Delivery',
        enabled: true,
        configuration: {},
        sort_order: 1,
      }),
    onSuccess: async () => {
      setFeedback({ tone: 'success', msg: 'Cash on Delivery method added to store.' });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'payment-methods'] });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : 'Failed.' }),
  });

  const toggleMethodMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      adminApi.updatePaymentMethod(store.id, id, { enabled }),
    onSuccess: async () => {
      setFeedback({ tone: 'success', msg: 'Payment method updated.' });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'payment-methods'] });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : 'Failed.' }),
  });

  const confirmCodMutation = useMutation({
    mutationFn: () => adminApi.confirmCOD(store.id, codTarget!.id, codNote.trim(), codIdempKey || undefined),
    onSuccess: async () => {
      setCodTarget(null);
      setCodNote('');
      setCodIdempKey('');
      setFeedback({ tone: 'success', msg: 'COD payment marked as collected/paid.' });
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['store', store.id, 'payments'] }),
        qc.invalidateQueries({ queryKey: ['store', store.id, 'payment-transactions'] }),
        qc.invalidateQueries({ queryKey: ['store', store.id, 'payment-reconciliation'] }),
        qc.invalidateQueries({ queryKey: ['store', store.id, 'analytics'] }),
      ]);
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : 'Failed.' }),
  });

  const refundMutation = useMutation({
    mutationFn: () =>
      adminApi.refundPayment(
        store.id,
        refundTarget!.id,
        refundAmount.trim(),
        refundReason.trim(),
        refundIdempKey || undefined,
      ),
    onSuccess: async () => {
      setRefundTarget(null);
      setRefundAmount('');
      setRefundReason('');
      setRefundIdempKey('');
      setFeedback({ tone: 'success', msg: 'Manual refund recorded in financial ledger.' });
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['store', store.id, 'payments'] }),
        qc.invalidateQueries({ queryKey: ['store', store.id, 'payment-transactions'] }),
        qc.invalidateQueries({ queryKey: ['store', store.id, 'payment-reconciliation'] }),
        qc.invalidateQueries({ queryKey: ['store', store.id, 'analytics'] }),
      ]);
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : 'Failed.' }),
  });

  const methods = methodsQuery.data?.payment_methods ?? [];
  const payments = paymentsQuery.data?.payments ?? [];
  const transactions = transactionsQuery.data?.transactions ?? [];
  const recon = reconciliationQuery.data?.reconciliation;
  const hasCOD = methods.some((m) => m.method_type === 'cod');

  return (
    <div className="space-y-6">
      <PageHeader
        title="Payments"
        description="Configure Cash on Delivery and verify or record manual collections and refunds."
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Card>
        <CardHeader className="flex flex-row items-center justify-between gap-4">
          <div>
            <CardTitle>Store payment methods</CardTitle>
            <CardDescription>Online payment gateways are not integrated yet; COD is active for local collection.</CardDescription>
          </div>
          {canManage && !hasCOD && (
            <Button size="sm" onClick={() => enableCodMutation.mutate()} disabled={enableCodMutation.isPending}>
              Enable Cash on Delivery
            </Button>
          )}
        </CardHeader>
        <CardContent>
          {methodsQuery.isLoading ? (
            <LoadingRows rows={2} />
          ) : methods.length === 0 ? (
            <EmptyState
              title="No payment methods configured"
              description="Enable Cash on Delivery so storefront guests can place orders."
            />
          ) : (
            <div className="divide-y divide-border border border-border rounded-md">
              {methods.map((m) => (
                <div key={m.id} className="p-4 flex items-center justify-between gap-4">
                  <div>
                    <div className="text-sm font-medium">{m.display_name}</div>
                    <div className="text-xs font-mono text-muted-foreground">
                      provider: {m.provider} · type: {m.method_type}
                    </div>
                  </div>
                  <div className="flex items-center gap-3">
                    <Badge variant={m.enabled ? 'success' : 'secondary'}>
                      {m.enabled ? 'Enabled' : 'Disabled'}
                    </Badge>
                    {canManage && (
                      <Switch
                        checked={m.enabled}
                        aria-label={`Toggle ${m.display_name}`}
                        onCheckedChange={(checked) =>
                          toggleMethodMutation.mutate({ id: m.id, enabled: checked })
                        }
                      />
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Payment ledger</CardTitle>
          <CardDescription>Authorized staff can confirm COD cash collection; store admins/owners can record manual refunds.</CardDescription>
        </CardHeader>
        <CardContent>
          {paymentsQuery.isLoading ? (
            <LoadingRows rows={4} />
          ) : payments.length === 0 ? (
            <EmptyState
              title="No payments recorded"
              description="Payment entries appear automatically when orders are placed with a configured method."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Order</TableHead>
                  <TableHead>Method</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="text-right">Amount</TableHead>
                  <TableHead className="text-right">Refunded</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {payments.map((p) => (
                  <TableRow key={p.id}>
                    <TableCell className="font-mono text-xs">
                      <Link
                        to="/stores/$storeId/orders/$orderId"
                        params={{ storeId: store.id, orderId: p.order_id }}
                        className="text-primary hover:underline"
                      >
                        {p.order_number || p.order_id.slice(0, 8)}
                      </Link>
                    </TableCell>
                    <TableCell className="text-xs uppercase font-medium">
                      {p.payment_method} ({p.provider})
                    </TableCell>
                    <TableCell>
                      <Badge variant={p.status === 'paid' ? 'success' : p.status === 'refunded' ? 'destructive' : 'outline'}>
                        {p.status}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right font-medium tabular-nums">
                      {formatMoney(p.amount, p.currency_code)}
                    </TableCell>
                    <TableCell className="text-right tabular-nums text-xs text-muted-foreground">
                      {formatMoney(p.refunded_amount, p.currency_code)}
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground tabular-nums">
                      {formatDateTime(p.created_at, store.time_zone)}
                    </TableCell>
                    <TableCell className="text-right space-x-2">
                      {p.payment_method === 'cod' && p.status === 'pending' && (
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => {
                            setCodTarget(p);
                            setCodIdempKey(`cod-ui-${p.id}-${Date.now()}`);
                          }}
                        >
                          Confirm COD
                        </Button>
                      )}
                      {canManage && (p.status === 'paid' || p.status === 'partially_refunded') && (
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => {
                            setRefundTarget(p);
                            setRefundAmount(p.amount);
                            setRefundIdempKey(`refund-ui-${p.id}-${Date.now()}`);
                          }}
                        >
                          Record refund
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      {canManage && (
        <>
          <Card>
            <CardHeader>
              <CardTitle>Reconciliation summary</CardTitle>
              <CardDescription>
                Read-only comparison of payment state against immutable ledger transactions. Discrepancies are never silently repaired.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              {reconciliationQuery.isLoading ? (
                <LoadingRows rows={3} />
              ) : reconciliationQuery.isError || !recon ? (
                <InlineBanner tone="error" message="Unable to load reconciliation report." />
              ) : (
                <>
                  {recon.summary.historical_data_note && (
                    <InlineBanner tone="info" message={recon.summary.historical_data_note} />
                  )}
                  <div className="grid grid-cols-2 md:grid-cols-4 gap-3 text-xs">
                    <div className="rounded-md border border-border p-3">
                      <div className="text-muted-foreground">Collections</div>
                      <div className="mt-1 text-sm font-semibold tabular-nums">
                        {formatMoney(recon.summary.total_collections, recon.summary.currency_code)}
                      </div>
                    </div>
                    <div className="rounded-md border border-border p-3">
                      <div className="text-muted-foreground">Refunds / Reversals</div>
                      <div className="mt-1 text-sm font-semibold tabular-nums">
                        {formatMoney(recon.summary.total_refunds, recon.summary.currency_code)} /{' '}
                        {formatMoney(recon.summary.total_reversals, recon.summary.currency_code)}
                      </div>
                    </div>
                    <div className="rounded-md border border-border p-3">
                      <div className="text-muted-foreground">Net cash retained</div>
                      <div className="mt-1 text-sm font-semibold tabular-nums">
                        {formatMoney(recon.summary.net_cash_retained, recon.summary.currency_code)}
                      </div>
                    </div>
                    <div className="rounded-md border border-border p-3">
                      <div className="text-muted-foreground">Unreconciled payments</div>
                      <div className="mt-1 text-sm font-semibold tabular-nums">
                        {recon.summary.unreconciled_payments_count}
                      </div>
                    </div>
                  </div>
                  {recon.findings.length === 0 ? (
                    <EmptyState
                      title="All payments reconciled"
                      description="No discrepancies detected between payments and ledger transactions."
                    />
                  ) : (
                    <div className="divide-y divide-border rounded-md border border-border">
                      {recon.findings.slice(0, 20).map((f, idx) => (
                        <div key={`${f.anomaly_type}-${f.payment_id ?? idx}`} className="p-3 flex items-start justify-between gap-3 text-xs">
                          <div className="space-y-0.5">
                            <div className="font-medium">
                              {f.order_number ? `${f.order_number} · ` : ''}
                              {f.anomaly_type.replace(/_/g, ' ')}
                            </div>
                            <div className="text-muted-foreground">{f.message}</div>
                          </div>
                          <Badge variant={f.severity === 'high' ? 'destructive' : f.severity === 'medium' ? 'outline' : 'secondary'}>
                            {f.legacy_pre_ledger ? 'legacy' : f.severity}
                          </Badge>
                        </div>
                      ))}
                    </div>
                  )}
                </>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Financial transactions</CardTitle>
              <CardDescription>Append-only ledger of actual money movements ordered by occurred_at.</CardDescription>
            </CardHeader>
            <CardContent>
              {transactionsQuery.isLoading ? (
                <LoadingRows rows={4} />
              ) : transactions.length === 0 ? (
                <EmptyState
                  title="No ledger transactions yet"
                  description="Collections, refunds, reversals, fees, and adjustments appear here as immutable entries."
                />
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Occurred</TableHead>
                      <TableHead>Order</TableHead>
                      <TableHead>Type</TableHead>
                      <TableHead>Status</TableHead>
                      <TableHead className="text-right">Amount</TableHead>
                      <TableHead>Reason</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {transactions.map((tx) => (
                      <TableRow key={tx.id}>
                        <TableCell className="text-xs text-muted-foreground tabular-nums">
                          {formatDateTime(tx.occurred_at, store.time_zone)}
                        </TableCell>
                        <TableCell className="font-mono text-xs">{tx.order_number || tx.order_id.slice(0, 8)}</TableCell>
                        <TableCell className="text-xs capitalize">{tx.transaction_type}</TableCell>
                        <TableCell>
                          <Badge variant={tx.status === 'succeeded' ? 'success' : tx.status === 'failed' ? 'destructive' : 'outline'}>
                            {tx.status}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-right text-xs font-medium tabular-nums">
                          {tx.direction === 'outflow' ? '-' : '+'}
                          {formatMoney(tx.amount, tx.currency_code)}
                        </TableCell>
                        <TableCell className="text-xs text-muted-foreground max-w-[200px] truncate">
                          {tx.reason || '—'}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </>
      )}

      <Dialog open={Boolean(codTarget)} onOpenChange={(o) => !o && setCodTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Confirm Cash on Delivery collection</DialogTitle>
            <DialogDescription>
              Records collector identity and timestamp for {codTarget?.order_number} ({formatMoney(codTarget?.amount, codTarget?.currency_code ?? store.currency_code)}).
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-1.5">
            <Label htmlFor="cod-note">Collection note</Label>
            <Input id="cod-note" value={codNote} onChange={(e) => setCodNote(e.target.value)} placeholder="Collected by courier" />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCodTarget(null)}>Cancel</Button>
            <Button disabled={confirmCodMutation.isPending} onClick={() => confirmCodMutation.mutate()}>
              {confirmCodMutation.isPending ? 'Confirming…' : 'Confirm paid'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(refundTarget)} onOpenChange={(o) => !o && setRefundTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Record manual COD refund</DialogTitle>
            <DialogDescription>
              Records an explicit refund ledger event without simulating external gateway payouts.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <div className="space-y-1.5">
              <Label htmlFor="ref-amt">Amount ({refundTarget?.currency_code})</Label>
              <Input id="ref-amt" value={refundAmount} onChange={(e) => setRefundAmount(e.target.value)} className="tabular-nums" />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="ref-reason">Reason</Label>
              <Input id="ref-reason" value={refundReason} onChange={(e) => setRefundReason(e.target.value)} placeholder="Customer return" />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRefundTarget(null)}>Cancel</Button>
            <Button
              variant="destructive"
              disabled={refundMutation.isPending || !refundAmount.trim() || !refundReason.trim()}
              onClick={() => refundMutation.mutate()}
            >
              {refundMutation.isPending ? 'Recording…' : 'Record refund'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
