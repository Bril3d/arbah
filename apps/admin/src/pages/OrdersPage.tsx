import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { EmptyState, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';

export function OrdersPage() {
  const { store } = useStoreSession();
  const { t, formatMoney, formatDateTime, dir } = useI18n();
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const [orderStatus, setOrderStatus] = useState('all');
  const [paymentStatus, setPaymentStatus] = useState('all');

  const query = useQuery({
    queryKey: ['store', store.id, 'orders', { page, search, orderStatus, paymentStatus }],
    queryFn: () =>
      adminApi.listOrders(store.id, {
        page,
        limit: 20,
        q: search.trim() || undefined,
        order_status: orderStatus === 'all' ? undefined : orderStatus,
        payment_status: paymentStatus === 'all' ? undefined : paymentStatus,
      }),
  });

  const orders = query.data?.orders ?? [];
  const meta = query.data?.pagination ?? { page: 1, limit: 20, total: 0 };
  const totalPages = Math.max(1, Math.ceil(meta.total / Math.max(1, meta.limit)));

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('commerce.orders.title')}
        description={t('commerce.orders.subtitle')}
      />

      <Card>
        <CardContent className="pt-5 flex flex-col sm:flex-row gap-3">
          <Input
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            placeholder={t('commerce.orders.searchFullPlaceholder')}
            aria-label={t('commerce.orders.searchAria')}
            className="sm:max-w-xs"
          />

          <Select
            dir={dir}
            value={orderStatus}
            onValueChange={(v) => {
              setOrderStatus(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-44" aria-label={t('commerce.orders.columns.orderStatus')}>
              <SelectValue placeholder={t('commerce.orders.columns.orderStatus')} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t('common.states.all')}</SelectItem>
              <SelectItem value="pending">{t('commerce.orders.statuses.pending')}</SelectItem>
              <SelectItem value="confirmed">{t('commerce.orders.statuses.confirmed')}</SelectItem>
              <SelectItem value="processing">{t('commerce.orders.statuses.processing')}</SelectItem>
              <SelectItem value="shipped">{t('commerce.orders.statuses.shipped')}</SelectItem>
              <SelectItem value="delivered">{t('commerce.orders.statuses.delivered')}</SelectItem>
              <SelectItem value="cancelled">{t('commerce.orders.statuses.cancelled')}</SelectItem>
            </SelectContent>
          </Select>

          <Select
            dir={dir}
            value={paymentStatus}
            onValueChange={(v) => {
              setPaymentStatus(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-44" aria-label={t('commerce.orders.columns.paymentStatus')}>
              <SelectValue placeholder={t('commerce.orders.columns.paymentStatus')} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t('common.states.all')}</SelectItem>
              <SelectItem value="unpaid">{t('commerce.orders.statuses.unpaid')}</SelectItem>
              <SelectItem value="pending">{t('commerce.orders.statuses.pending')}</SelectItem>
              <SelectItem value="paid">{t('commerce.orders.statuses.paid')}</SelectItem>
              <SelectItem value="failed">{t('commerce.orders.statuses.failed')}</SelectItem>
              <SelectItem value="refunded">{t('commerce.orders.statuses.refunded')}</SelectItem>
            </SelectContent>
          </Select>
        </CardContent>
      </Card>

      {query.isLoading ? (
        <LoadingRows rows={6} />
      ) : query.isError ? (
        <InlineBanner tone="error" message={localizeApiError(query.error, t, 'commerce.orders.loadFailed')} />
      ) : orders.length === 0 ? (
        <EmptyState
          title={t('commerce.orders.noMatchingTitle')}
          description={t('commerce.orders.noMatchingDesc')}
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('commerce.orders.columns.order')}</TableHead>
                <TableHead>{t('commerce.orders.columns.customer')}</TableHead>
                <TableHead>{t('commerce.orders.columns.orderStatus')}</TableHead>
                <TableHead>{t('commerce.orders.columns.paymentStatus')}</TableHead>
                <TableHead>{t('commerce.orders.columns.fulfillmentStatus')}</TableHead>
                <TableHead className="text-end">{t('commerce.orders.columns.total')}</TableHead>
                <TableHead className="text-end">{t('commerce.orders.columns.date')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {orders.map((ord) => (
                <TableRow key={ord.id}>
                  <TableCell className="font-mono text-xs font-medium">
                    <Link
                      to="/stores/$storeId/orders/$orderId"
                      params={{ storeId: store.id, orderId: ord.id }}
                      className="text-primary hover:underline"
                    >
                      <bdi dir="ltr">{ord.order_number}</bdi>
                    </Link>
                  </TableCell>
                  <TableCell>
                    <div className="text-sm font-medium">{ord.customer_name}</div>
                    <div className="text-xs text-muted-foreground"><bdi dir="ltr">{ord.customer_email}</bdi></div>
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant={
                        ord.order_status === 'cancelled'
                          ? 'destructive'
                          : ord.order_status === 'delivered'
                            ? 'success'
                            : 'secondary'
                      }
                    >
                      {t(`commerce.orders.statuses.${ord.order_status}`) !== `commerce.orders.statuses.${ord.order_status}`
                        ? t(`commerce.orders.statuses.${ord.order_status}`)
                        : ord.order_status}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <Badge variant={ord.payment_status === 'paid' ? 'success' : 'outline'}>
                      {t(`commerce.orders.statuses.${ord.payment_status}`) !== `commerce.orders.statuses.${ord.payment_status}`
                        ? t(`commerce.orders.statuses.${ord.payment_status}`)
                        : ord.payment_status}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {t(`commerce.orders.statuses.${ord.fulfillment_status}`) !== `commerce.orders.statuses.${ord.fulfillment_status}`
                      ? t(`commerce.orders.statuses.${ord.fulfillment_status}`)
                      : ord.fulfillment_status}
                  </TableCell>
                  <TableCell className="text-end font-medium tabular-nums">
                    {formatMoney(ord.grand_total, ord.currency_code)}
                  </TableCell>
                  <TableCell className="text-end text-xs text-muted-foreground tabular-nums">
                    {formatDateTime(ord.created_at, store.time_zone)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>

          {totalPages > 1 && (
            <div className="flex items-center justify-between px-4 py-3 border-t border-border text-xs text-muted-foreground">
              <span className="tabular-nums">
                {t('common.states.pageOf', { page, totalPages, total: meta.total })}
              </span>
              <div className="flex gap-2">
                <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                  {t('common.actions.previous')}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => p + 1)}
                >
                  {t('common.actions.next')}
                </Button>
              </div>
            </div>
          )}
        </Card>
      )}
    </div>
  );
}
