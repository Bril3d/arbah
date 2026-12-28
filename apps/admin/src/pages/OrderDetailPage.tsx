import { useState } from 'react';
import { Link, useParams } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { FulfillmentStatus, OrderStatus } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { ConfirmActionDialog, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';
import { OrderDeliveryCard } from '@/components/orders/OrderDeliveryCard';

const VALID_TRANSITIONS: Record<OrderStatus, OrderStatus[]> = {
  pending: ['confirmed', 'processing'],
  confirmed: ['processing', 'shipped'],
  processing: ['shipped'],
  shipped: ['delivered'],
  delivered: [],
  cancelled: [],
};

export function OrderDetailPage() {
  const { orderId } = useParams({ strict: false }) as { orderId: string };
  const { store, canManage } = useStoreSession();
  const qc = useQueryClient();

  const orderQuery = useQuery({
    queryKey: ['store', store.id, 'orders', orderId],
    queryFn: () => adminApi.getOrder(store.id, orderId),
  });

  const paymentsQuery = useQuery({
    queryKey: ['store', store.id, 'payments', { order_id: orderId }],
    queryFn: () => adminApi.listPayments(store.id, { order_id: orderId, limit: 10 }),
  });

  const [nextStatus, setNextStatus] = useState<string>('');
  const [nextFulfillment, setNextFulfillment] = useState<string>('');
  const [carrier, setCarrier] = useState('');
  const [tracking, setTracking] = useState('');
  const [reason, setReason] = useState('');
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [codNote, setCodNote] = useState('');
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const updateMutation = useMutation({
    mutationFn: () => {
      const payload: Record<string, unknown> = { reason };
      if (nextStatus) payload['order_status'] = nextStatus;
      if (nextFulfillment) payload['fulfillment_status'] = nextFulfillment;
      if (carrier.trim()) payload['shipping_carrier'] = carrier.trim();
      if (tracking.trim()) payload['tracking_number'] = tracking.trim();
      return adminApi.updateOrderStatus(store.id, orderId, payload);
    },
    onSuccess: async () => {
      setFeedback({ tone: 'success', msg: 'Order status and fulfillment details updated.' });
      setNextStatus('');
      setNextFulfillment('');
      setReason('');
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'orders'] });
    },
    onError: (err) => {
      setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : 'Update failed.' });
    },
  });

  const cancelMutation = useMutation({
    mutationFn: () => adminApi.cancelOrder(store.id, orderId, reason.trim()),
    onSuccess: async () => {
      setConfirmCancel(false);
      setReason('');
      setFeedback({ tone: 'success', msg: 'Order cancelled and inventory reservations released.' });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'orders'] });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'payments'] });
    },
    onError: (err) => {
      setConfirmCancel(false);
      setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : 'Cancellation failed.' });
    },
  });

  const codMutation = useMutation({
    mutationFn: (paymentId: string) => adminApi.confirmCOD(store.id, paymentId, codNote.trim()),
    onSuccess: async () => {
      setFeedback({ tone: 'success', msg: 'Cash on Delivery collection confirmed.' });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'orders'] });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'payments'] });
    },
    onError: (err) => {
      setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : 'COD confirmation failed.' });
    },
  });

  if (orderQuery.isLoading) return <LoadingRows rows={6} />;
  if (orderQuery.isError || !orderQuery.data?.order) {
    return (
      <InlineBanner
        tone="error"
        message={orderQuery.error instanceof Error ? orderQuery.error.message : 'Order not found.'}
      />
    );
  }

  const ord = orderQuery.data.order;
  const allowedNext = VALID_TRANSITIONS[ord.order_status] ?? [];
  const canCancel =
    canManage &&
    (ord.order_status === 'pending' || ord.order_status === 'confirmed' || ord.order_status === 'processing');
  const payments = paymentsQuery.data?.payments ?? [];
  const shippingAddr = ord.addresses?.find((a) => a.address_type === 'shipping');
  const billingAddr = ord.addresses?.find((a) => a.address_type === 'billing');

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-2 text-xs text-muted-foreground">
        <Link
          to="/stores/$storeId/orders"
          params={{ storeId: store.id }}
          className="inline-flex items-center gap-1 hover:text-foreground"
        >
          <ArrowLeft className="h-3.5 w-3.5" />
          <span>Back to orders</span>
        </Link>
      </div>

      <PageHeader
        title={ord.order_number}
        description={`Placed ${formatDateTime(ord.created_at, store.time_zone)} by ${ord.customer_name} (${ord.customer_email})`}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={ord.order_status === 'cancelled' ? 'destructive' : 'secondary'}>
              Order: {ord.order_status}
            </Badge>
            <Badge variant={ord.payment_status === 'paid' ? 'success' : 'outline'}>
              Payment: {ord.payment_status}
            </Badge>
            <Badge variant="outline">Fulfillment: {ord.fulfillment_status}</Badge>
            {canCancel && (
              <Button variant="destructive" size="sm" onClick={() => setConfirmCancel(true)}>
                Cancel order
              </Button>
            )}
          </div>
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}
      {ord.refund_required && (
        <InlineBanner
          tone="warning"
          title="Manual refund attention"
          message="This cancelled order has collected/paid funds requiring refund reconciliation in Payments."
        />
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        <div className="lg:col-span-8 space-y-6">
          <Card>
            <CardHeader>
              <CardTitle>Order items (immutable snapshot)</CardTitle>
              <CardDescription>Catalog edits after placement never alter this order record.</CardDescription>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Product</TableHead>
                    <TableHead className="text-end">Unit</TableHead>
                    <TableHead className="text-end">Qty</TableHead>
                    <TableHead className="text-end">Discount</TableHead>
                    <TableHead className="text-end">Tax</TableHead>
                    <TableHead className="text-end">Line subtotal</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(ord.items ?? []).map((item) => (
                    <TableRow key={item.id}>
                      <TableCell>
                        <div className="font-medium text-sm">{item.product_name}</div>
                        <div className="text-xs font-mono text-muted-foreground">
                          {item.sku}
                          {item.variant_description ? ` · ${item.variant_description}` : ''}
                        </div>
                      </TableCell>
                      <TableCell className="text-end tabular-nums text-xs">
                        {formatMoney(item.unit_price, item.currency_code)}
                      </TableCell>
                      <TableCell className="text-end tabular-nums text-xs">{item.quantity}</TableCell>
                      <TableCell className="text-end tabular-nums text-xs text-success">
                        {Number(item.discount_amount) > 0
                          ? `−${formatMoney(item.discount_amount, item.currency_code)}`
                          : '—'}
                      </TableCell>
                      <TableCell className="text-end tabular-nums text-xs">
                        {formatMoney(item.tax_amount, item.currency_code)} ({Number(item.tax_rate_percent).toFixed(2)}%)
                      </TableCell>
                      <TableCell className="text-end font-medium tabular-nums">
                        {formatMoney(item.line_subtotal, item.currency_code)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>

              <dl className="mt-4 pt-4 border-t border-border space-y-1.5 text-sm max-w-xs ms-auto tabular-nums">
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">Subtotal</dt>
                  <dd>{formatMoney(ord.subtotal, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">Discounts</dt>
                  <dd className="text-success">−{formatMoney(ord.discount_total, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">
                    Shipping{ord.shipping_method_name ? ` (${ord.shipping_method_name})` : ''}
                  </dt>
                  <dd>{formatMoney(ord.shipping_total, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">{ord.tax_inclusive ? 'Included tax' : 'Tax'}</dt>
                  <dd>{formatMoney(ord.tax_total, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between pt-2 border-t border-border font-semibold">
                  <dt>Grand total</dt>
                  <dd>{formatMoney(ord.grand_total, ord.currency_code)}</dd>
                </div>
              </dl>
            </CardContent>
          </Card>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            {shippingAddr && (
              <Card>
                <CardHeader>
                  <CardTitle>Shipping address</CardTitle>
                </CardHeader>
                <CardContent className="text-xs space-y-1 text-muted-foreground">
                  <div className="text-sm font-medium text-foreground">{shippingAddr.full_name}</div>
                  <div>{shippingAddr.line1}</div>
                  {shippingAddr.line2 && <div>{shippingAddr.line2}</div>}
                  <div>{[shippingAddr.city, shippingAddr.state_region, shippingAddr.postal_code].filter(Boolean).join(', ')}</div>
                  <div>{shippingAddr.country_code}</div>
                  {shippingAddr.phone && <div>{shippingAddr.phone}</div>}
                </CardContent>
              </Card>
            )}
            {billingAddr && (
              <Card>
                <CardHeader>
                  <CardTitle>Billing address</CardTitle>
                </CardHeader>
                <CardContent className="text-xs space-y-1 text-muted-foreground">
                  <div className="text-sm font-medium text-foreground">{billingAddr.full_name}</div>
                  <div>{billingAddr.line1}</div>
                  {billingAddr.line2 && <div>{billingAddr.line2}</div>}
                  <div>{[billingAddr.city, billingAddr.state_region, billingAddr.postal_code].filter(Boolean).join(', ')}</div>
                  <div>{billingAddr.country_code}</div>
                </CardContent>
              </Card>
            )}
          </div>

          <Card>
            <CardHeader>
              <CardTitle>Status timeline</CardTitle>
            </CardHeader>
            <CardContent>
              <ul className="space-y-3 text-sm">
                {(ord.history ?? []).map((ev) => (
                  <li key={ev.id} className="flex flex-wrap items-baseline justify-between gap-2 pb-2 border-b border-border last:border-b-0">
                    <div>
                      <span className="font-medium">{ev.event_type}</span>
                      <span className="text-xs text-muted-foreground ms-2">
                        → {ev.new_order_status}
                        {ev.new_fulfillment_status ? ` / ${ev.new_fulfillment_status}` : ''}
                      </span>
                      {ev.reason && <div className="text-xs text-muted-foreground">{ev.reason}</div>}
                    </div>
                    <span className="text-xs text-muted-foreground tabular-nums">
                      {formatDateTime(ev.created_at, store.time_zone)}
                    </span>
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
        </div>

        <div className="lg:col-span-4 space-y-6">
          <Card>
            <CardHeader>
              <CardTitle>Update fulfillment & status</CardTitle>
              <CardDescription>Changing order status does not mark payment as paid.</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="space-y-1.5">
                <Label>Next order status</Label>
                <Select value={nextStatus} onValueChange={setNextStatus} disabled={allowedNext.length === 0}>
                  <SelectTrigger aria-label="Next order status">
                    <SelectValue placeholder={allowedNext.length ? 'Keep current' : 'Terminal state'} />
                  </SelectTrigger>
                  <SelectContent>
                    {allowedNext.map((st) => (
                      <SelectItem key={st} value={st}>
                        {st}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-1.5">
                <Label>Fulfillment status</Label>
                <Select
                  value={nextFulfillment}
                  onValueChange={setNextFulfillment}
                  disabled={ord.order_status === 'cancelled'}
                >
                  <SelectTrigger aria-label="Fulfillment status">
                    <SelectValue placeholder={ord.fulfillment_status} />
                  </SelectTrigger>
                  <SelectContent>
                    {(['unfulfilled', 'partially_fulfilled', 'fulfilled'] as FulfillmentStatus[]).map((fs) => (
                      <SelectItem key={fs} value={fs}>
                        {fs}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="ord-carrier">Shipping carrier</Label>
                <Input
                  id="ord-carrier"
                  value={carrier}
                  onChange={(e) => setCarrier(e.target.value)}
                  placeholder={ord.shipping_carrier ?? 'e.g. UPS'}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="ord-tracking">Tracking number</Label>
                <Input
                  id="ord-tracking"
                  value={tracking}
                  onChange={(e) => setTracking(e.target.value)}
                  placeholder={ord.tracking_number ?? 'e.g. 1Z999AA1'}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="ord-reason">Audit note</Label>
                <Input
                  id="ord-reason"
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                  placeholder="Optional reason for audit log"
                />
              </div>

              <Button
                className="w-full"
                disabled={
                  updateMutation.isPending ||
                  (!nextStatus && !nextFulfillment && !carrier.trim() && !tracking.trim())
                }
                onClick={() => updateMutation.mutate()}
              >
                {updateMutation.isPending ? 'Saving…' : 'Save status update'}
              </Button>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Payments</CardTitle>
              <CardDescription>Confirm COD collection only when cash is physically collected.</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              {payments.length === 0 ? (
                <p className="text-xs text-muted-foreground">No payment records linked to this order.</p>
              ) : (
                payments.map((p) => (
                  <div key={p.id} className="rounded-md border border-border p-3 space-y-2.5 text-xs">
                    <div className="flex items-center justify-between">
                      <span className="font-medium uppercase">{p.payment_method} ({p.provider})</span>
                      <Badge variant={p.status === 'paid' ? 'success' : 'outline'}>{p.status}</Badge>
                    </div>
                    <div className="flex justify-between text-muted-foreground tabular-nums">
                      <span>Amount</span>
                      <span className="font-semibold text-foreground">{formatMoney(p.amount, p.currency_code)}</span>
                    </div>
                    {p.payment_method === 'cod' && p.status === 'pending' && ord.order_status !== 'cancelled' && (
                      <div className="space-y-2 pt-2 border-t border-border">
                        <Input
                          value={codNote}
                          onChange={(e) => setCodNote(e.target.value)}
                          placeholder="Collection note (optional)"
                          className="h-8 text-xs"
                        />
                        <Button
                          size="sm"
                          className="w-full"
                          disabled={codMutation.isPending}
                          onClick={() => codMutation.mutate(p.id)}
                        >
                          {codMutation.isPending ? 'Confirming…' : 'Confirm COD collection'}
                        </Button>
                      </div>
                    )}
                  </div>
                ))
              )}
            </CardContent>
          </Card>

          <OrderDeliveryCard
            order={ord}
            codAmountDue={
              payments.some((p) => p.payment_method === 'cod' && p.status !== 'failed' && p.status !== 'cancelled') &&
              ord.payment_status !== 'paid'
                ? ord.grand_total
                : '0.00'
            }
          />
        </div>
      </div>

      <ConfirmActionDialog
        open={confirmCancel}
        onOpenChange={setConfirmCancel}
        title={`Cancel ${ord.order_number}?`}
        description="This releases reserved inventory and any consumed coupon usage counters back to the store."
        confirmLabel="Confirm cancellation"
        busy={cancelMutation.isPending}
        onConfirm={() => cancelMutation.mutate()}
      />
    </div>
  );
}
