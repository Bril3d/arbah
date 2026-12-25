import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { EmptyState, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';

export function OrdersPage() {
  const { store } = useStoreSession();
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
        title="Orders"
        description="Search orders, verify independent payment vs. fulfillment states, and manage cancellations."
      />

      <Card>
        <CardContent className="pt-5 flex flex-col sm:flex-row gap-3">
          <Input
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            placeholder="Search by order number, customer name, or email"
            aria-label="Search orders"
            className="sm:max-w-xs"
          />

          <Select
            value={orderStatus}
            onValueChange={(v) => {
              setOrderStatus(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-44" aria-label="Filter order status">
              <SelectValue placeholder="Order status" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All order statuses</SelectItem>
              <SelectItem value="pending">Pending</SelectItem>
              <SelectItem value="confirmed">Confirmed</SelectItem>
              <SelectItem value="processing">Processing</SelectItem>
              <SelectItem value="shipped">Shipped</SelectItem>
              <SelectItem value="delivered">Delivered</SelectItem>
              <SelectItem value="cancelled">Cancelled</SelectItem>
            </SelectContent>
          </Select>

          <Select
            value={paymentStatus}
            onValueChange={(v) => {
              setPaymentStatus(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-44" aria-label="Filter payment status">
              <SelectValue placeholder="Payment status" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All payment statuses</SelectItem>
              <SelectItem value="unpaid">Unpaid</SelectItem>
              <SelectItem value="pending">Pending</SelectItem>
              <SelectItem value="paid">Paid</SelectItem>
              <SelectItem value="failed">Failed</SelectItem>
              <SelectItem value="refunded">Refunded</SelectItem>
            </SelectContent>
          </Select>
        </CardContent>
      </Card>

      {query.isLoading ? (
        <LoadingRows rows={6} />
      ) : query.isError ? (
        <InlineBanner tone="error" message={query.error instanceof Error ? query.error.message : 'Failed to load orders.'} />
      ) : orders.length === 0 ? (
        <EmptyState
          title="No matching orders"
          description="Try clearing search filters or wait for customers to complete checkout."
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Order</TableHead>
                <TableHead>Customer</TableHead>
                <TableHead>Order status</TableHead>
                <TableHead>Payment</TableHead>
                <TableHead>Fulfillment</TableHead>
                <TableHead className="text-right">Total</TableHead>
                <TableHead className="text-right">Date</TableHead>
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
                      {ord.order_number}
                    </Link>
                  </TableCell>
                  <TableCell>
                    <div className="text-sm font-medium">{ord.customer_name}</div>
                    <div className="text-xs text-muted-foreground">{ord.customer_email}</div>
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
                      {ord.order_status}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <Badge variant={ord.payment_status === 'paid' ? 'success' : 'outline'}>
                      {ord.payment_status}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">{ord.fulfillment_status}</TableCell>
                  <TableCell className="text-right font-medium tabular-nums">
                    {formatMoney(ord.grand_total, ord.currency_code)}
                  </TableCell>
                  <TableCell className="text-right text-xs text-muted-foreground tabular-nums">
                    {formatDateTime(ord.created_at, store.time_zone)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>

          {totalPages > 1 && (
            <div className="flex items-center justify-between px-4 py-3 border-t border-border text-xs text-muted-foreground">
              <span className="tabular-nums">
                Page {page} of {totalPages} ({meta.total} total)
              </span>
              <div className="flex gap-2">
                <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                  Previous
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => p + 1)}
                >
                  Next
                </Button>
              </div>
            </div>
          )}
        </Card>
      )}
    </div>
  );
}
