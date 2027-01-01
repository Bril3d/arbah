import { useState } from 'react';
import { Link, useParams } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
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
  const { t, formatMoney, formatDateTime } = useI18n();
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
      setFeedback({ tone: 'success', msg: t('commerce.orders.detail.updatedToast') });
      setNextStatus('');
      setNextFulfillment('');
      setReason('');
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'orders'] });
    },
    onError: (err) => {
      setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : t('common.errors.generic') });
    },
  });

  const cancelMutation = useMutation({
    mutationFn: () => adminApi.cancelOrder(store.id, orderId, reason.trim()),
    onSuccess: async () => {
      setConfirmCancel(false);
      setReason('');
      setFeedback({ tone: 'success', msg: t('commerce.orders.detail.cancelledToast') });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'orders'] });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'payments'] });
    },
    onError: (err) => {
      setConfirmCancel(false);
      setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : t('commerce.orders.detail.cancelFailed') });
    },
  });

  const codMutation = useMutation({
    mutationFn: (paymentId: string) => adminApi.confirmCOD(store.id, paymentId, codNote.trim()),
    onSuccess: async () => {
      setFeedback({ tone: 'success', msg: t('commerce.orders.detail.codConfirmedToast') });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'orders'] });
      await qc.invalidateQueries({ queryKey: ['store', store.id, 'payments'] });
    },
    onError: (err) => {
      setFeedback({ tone: 'error', msg: err instanceof ApiError ? err.message : t('commerce.orders.detail.codConfirmFailed') });
    },
  });

  if (orderQuery.isLoading) return <LoadingRows rows={6} />;
  if (orderQuery.isError || !orderQuery.data?.order) {
    return (
      <InlineBanner
        tone="error"
        message={orderQuery.error instanceof Error ? orderQuery.error.message : t('commerce.orders.detail.notFound')}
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
          <ArrowLeft className="h-3.5 w-3.5 rtl-flip" />
          <span>{t('commerce.orders.detail.backToOrders')}</span>
        </Link>
      </div>

      <PageHeader
        title={ord.order_number}
        description={t('commerce.orders.detail.placedBy', {
          date: formatDateTime(ord.created_at, store.time_zone),
          name: ord.customer_name,
          email: ord.customer_email,
        })}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={ord.order_status === 'cancelled' ? 'destructive' : 'secondary'}>
              {t('commerce.orders.detail.orderBadge', { status: t(`commerce.orders.statuses.${ord.order_status}`) })}
            </Badge>
            <Badge variant={ord.payment_status === 'paid' ? 'success' : 'outline'}>
              {t('commerce.orders.detail.paymentBadge', { status: t(`commerce.orders.statuses.${ord.payment_status}`) })}
            </Badge>
            <Badge variant="outline">
              {t('commerce.orders.detail.fulfillmentBadge', { status: t(`commerce.orders.statuses.${ord.fulfillment_status}`) })}
            </Badge>
            {canCancel && (
              <Button variant="destructive" size="sm" onClick={() => setConfirmCancel(true)}>
                {t('commerce.orders.detail.cancelOrder')}
              </Button>
            )}
          </div>
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}
      {ord.refund_required && (
        <InlineBanner
          tone="warning"
          title={t('commerce.orders.detail.manualRefundTitle')}
          message={t('commerce.orders.detail.manualRefundDesc')}
        />
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        <div className="lg:col-span-8 space-y-6">
          <Card>
            <CardHeader>
              <CardTitle>{t('commerce.orders.detail.itemsTitle')}</CardTitle>
              <CardDescription>{t('commerce.orders.detail.itemsDesc')}</CardDescription>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('commerce.orders.detail.colProduct')}</TableHead>
                    <TableHead className="text-end">{t('commerce.orders.detail.colUnit')}</TableHead>
                    <TableHead className="text-end">{t('commerce.orders.detail.colQty')}</TableHead>
                    <TableHead className="text-end">{t('commerce.orders.detail.colDiscount')}</TableHead>
                    <TableHead className="text-end">{t('commerce.orders.detail.colTax')}</TableHead>
                    <TableHead className="text-end">{t('commerce.orders.detail.colLineSubtotal')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(ord.items ?? []).map((item) => (
                    <TableRow key={item.id}>
                      <TableCell>
                        <div className="font-medium text-sm">{item.product_name}</div>
                        <div className="text-xs font-mono text-muted-foreground">
                          <bdi dir="ltr">{item.sku}</bdi>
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
                  <dt className="text-muted-foreground">{t('commerce.orders.detail.subtotal')}</dt>
                  <dd>{formatMoney(ord.subtotal, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">{t('commerce.orders.detail.discount')}</dt>
                  <dd className="text-success">−{formatMoney(ord.discount_total, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">
                    {t('commerce.orders.detail.shipping')}{ord.shipping_method_name ? ` (${ord.shipping_method_name})` : ''}
                  </dt>
                  <dd>{formatMoney(ord.shipping_total, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">
                    {ord.tax_inclusive ? t('commerce.orders.detail.includedTax') : t('commerce.orders.detail.tax')}
                  </dt>
                  <dd>{formatMoney(ord.tax_total, ord.currency_code)}</dd>
                </div>
                <div className="flex justify-between pt-2 border-t border-border font-semibold">
                  <dt>{t('commerce.orders.detail.grandTotal')}</dt>
                  <dd>{formatMoney(ord.grand_total, ord.currency_code)}</dd>
                </div>
              </dl>
            </CardContent>
          </Card>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            {shippingAddr && (
              <Card>
                <CardHeader>
                  <CardTitle>{t('commerce.orders.detail.shippingAddress')}</CardTitle>
                </CardHeader>
                <CardContent className="text-xs space-y-1 text-muted-foreground">
                  <div className="text-sm font-medium text-foreground">{shippingAddr.full_name}</div>
                  <div>{shippingAddr.line1}</div>
                  {shippingAddr.line2 && <div>{shippingAddr.line2}</div>}
                  <div>{[shippingAddr.city, shippingAddr.state_region, shippingAddr.postal_code].filter(Boolean).join(', ')}</div>
                  <div>{shippingAddr.country_code}</div>
                  {shippingAddr.phone && <div dir="ltr" className="text-start">{shippingAddr.phone}</div>}
                </CardContent>
              </Card>
            )}
            {billingAddr && (
              <Card>
                <CardHeader>
                  <CardTitle>{t('commerce.orders.detail.billingAddress')}</CardTitle>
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
              <CardTitle>{t('commerce.orders.detail.timelineTitle')}</CardTitle>
            </CardHeader>
            <CardContent>
              <ul className="space-y-3 text-sm">
                {(ord.history ?? []).map((ev) => (
                  <li key={ev.id} className="flex flex-wrap items-baseline justify-between gap-2 pb-2 border-b border-border last:border-b-0">
                    <div>
                      <span className="font-medium">{ev.event_type}</span>
                      <span className="text-xs text-muted-foreground ms-2">
                        → {t(`commerce.orders.statuses.${ev.new_order_status}`)}
                        {ev.new_fulfillment_status ? ` / ${t(`commerce.orders.statuses.${ev.new_fulfillment_status}`)}` : ''}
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
              <CardTitle>{t('commerce.orders.detail.updateFulfillmentTitle')}</CardTitle>
              <CardDescription>{t('commerce.orders.detail.updateFulfillmentDesc')}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="space-y-1.5">
                <Label>{t('commerce.orders.detail.nextOrderStatus')}</Label>
                <Select value={nextStatus} onValueChange={setNextStatus} disabled={allowedNext.length === 0}>
                  <SelectTrigger aria-label={t('commerce.orders.detail.nextOrderStatus')}>
                    <SelectValue placeholder={allowedNext.length ? t('commerce.orders.detail.keepCurrent') : t('commerce.orders.detail.terminalState')} />
                  </SelectTrigger>
                  <SelectContent>
                    {allowedNext.map((st) => (
                      <SelectItem key={st} value={st}>
                        {t(`commerce.orders.statuses.${st}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-1.5">
                <Label>{t('commerce.orders.detail.fulfillmentStatus')}</Label>
                <Select
                  value={nextFulfillment}
                  onValueChange={setNextFulfillment}
                  disabled={ord.order_status === 'cancelled'}
                >
                  <SelectTrigger aria-label={t('commerce.orders.detail.fulfillmentStatus')}>
                    <SelectValue placeholder={t(`commerce.orders.statuses.${ord.fulfillment_status}`)} />
                  </SelectTrigger>
                  <SelectContent>
                    {(['unfulfilled', 'partially_fulfilled', 'fulfilled'] as FulfillmentStatus[]).map((fs) => (
                      <SelectItem key={fs} value={fs}>
                        {t(`commerce.orders.statuses.${fs}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="ord-carrier">{t('commerce.orders.detail.shippingCarrier')}</Label>
                <Input
                  id="ord-carrier"
                  value={carrier}
                  onChange={(e) => setCarrier(e.target.value)}
                  placeholder={ord.shipping_carrier ?? 'e.g. First Delivery Group'}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="ord-tracking">{t('commerce.orders.detail.trackingNumber')}</Label>
                <Input
                  id="ord-tracking"
                  dir="ltr"
                  value={tracking}
                  onChange={(e) => setTracking(e.target.value)}
                  placeholder={ord.tracking_number ?? 'e.g. FDG12345'}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="ord-reason">{t('commerce.orders.detail.auditNote')}</Label>
                <Input
                  id="ord-reason"
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                  placeholder={t('commerce.orders.detail.auditNotePlaceholder')}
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
                {updateMutation.isPending ? t('common.actions.saving') : t('commerce.orders.detail.saveStatusUpdate')}
              </Button>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>{t('commerce.orders.detail.paymentsTitle')}</CardTitle>
              <CardDescription>{t('commerce.orders.detail.paymentsDesc')}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              {payments.length === 0 ? (
                <p className="text-xs text-muted-foreground">{t('commerce.orders.detail.noPayments')}</p>
              ) : (
                payments.map((p) => (
                  <div key={p.id} className="rounded-md border border-border p-3 space-y-2.5 text-xs">
                    <div className="flex items-center justify-between">
                      <span className="font-medium uppercase">{p.payment_method} ({p.provider})</span>
                      <Badge variant={p.status === 'paid' ? 'success' : 'outline'}>
                        {t(`commerce.payments.statuses.${p.status}`)}
                      </Badge>
                    </div>
                    <div className="flex justify-between text-muted-foreground tabular-nums">
                      <span>{t('commerce.orders.detail.amountLabel')}</span>
                      <span className="font-semibold text-foreground">{formatMoney(p.amount, p.currency_code)}</span>
                    </div>
                    {p.payment_method === 'cod' && p.status === 'pending' && ord.order_status !== 'cancelled' && (
                      <div className="space-y-2 pt-2 border-t border-border">
                        <Input
                          value={codNote}
                          onChange={(e) => setCodNote(e.target.value)}
                          placeholder={t('commerce.orders.detail.codNotePlaceholder')}
                          className="h-8 text-xs"
                        />
                        <Button
                          size="sm"
                          className="w-full"
                          disabled={codMutation.isPending}
                          onClick={() => codMutation.mutate(p.id)}
                        >
                          {codMutation.isPending ? t('commerce.orders.detail.confirmingCod') : t('commerce.orders.detail.confirmCodBtn')}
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
        title={t('commerce.orders.detail.cancelConfirmTitle', { number: ord.order_number })}
        description={t('commerce.orders.detail.cancelConfirmDesc')}
        confirmLabel={t('commerce.orders.detail.confirmCancelBtn')}
        busy={cancelMutation.isPending}
        onConfirm={() => cancelMutation.mutate()}
      />
    </div>
  );
}
