import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { EmptyState, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';

export function OverviewPage() {
  const { store, canManage } = useStoreSession();

  const ordersQuery = useQuery({
    queryKey: ['store', store.id, 'orders', { page: 1, limit: 10 }],
    queryFn: () => adminApi.listOrders(store.id, { page: 1, limit: 10 }),
  });

  const productsQuery = useQuery({
    queryKey: ['store', store.id, 'products', { page: 1, limit: 10 }],
    queryFn: () => adminApi.listProducts(store.id, { page: 1, limit: 10 }),
  });

  const paymentsQuery = useQuery({
    queryKey: ['store', store.id, 'payments', { page: 1, limit: 10 }],
    queryFn: () => adminApi.listPayments(store.id, { page: 1, limit: 10 }),
  });

  const orders = ordersQuery.data?.orders ?? [];
  const ordersTotal = ordersQuery.data?.pagination.total ?? 0;
  const productsTotal = productsQuery.data?.pagination.total ?? 0;
  const payments = paymentsQuery.data?.payments ?? [];

  const pendingOrdersCount = orders.filter((o) => o.order_status === 'pending').length;
  const pendingCODCount = payments.filter((p) => p.status === 'pending' && p.payment_method === 'cod').length;

  // Compute sum ONLY over actually fetched non-cancelled recent orders — never claim store-wide revenue.
  const recentOrderSampleSum = orders
    .filter((o) => o.order_status !== 'cancelled')
    .reduce((acc, o) => acc + Number(o.grand_total || 0), 0)
    .toFixed(2);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Overview"
        description={`Live operational snapshot for ${store.name}.`}
        actions={
          canManage ? (
            <Button asChild size="sm">
              <Link to="/stores/$storeId/products" params={{ storeId: store.id }}>
                Manage catalog
              </Link>
            </Button>
          ) : null
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <Card>
          <CardHeader>
            <CardDescription>Total orders</CardDescription>
            <CardTitle className="text-2xl font-semibold tabular-nums">
              {ordersQuery.isLoading ? '…' : ordersTotal}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-xs text-muted-foreground">
            {pendingOrdersCount} pending in latest 10
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Catalog products</CardDescription>
            <CardTitle className="text-2xl font-semibold tabular-nums">
              {productsQuery.isLoading ? '…' : productsTotal}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-xs text-muted-foreground">
            Includes draft, active & archived
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Recent 10 orders volume</CardDescription>
            <CardTitle className="text-2xl font-semibold tabular-nums">
              {ordersQuery.isLoading ? '…' : formatMoney(recentOrderSampleSum, store.currency_code)}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-xs text-muted-foreground">
            Excludes cancelled orders in page 1
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardDescription>Pending COD payments</CardDescription>
            <CardTitle className="text-2xl font-semibold tabular-nums">
              {paymentsQuery.isLoading ? '…' : pendingCODCount}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-xs text-muted-foreground">
            Requires staff collection confirmation
          </CardContent>
        </Card>
      </div>

      <InlineBanner
        tone="info"
        title="Backend analytics note"
        message="Dedicated store-wide revenue aggregation, time-series charts, and store-wide low-stock queries are not yet implemented in the Go API. Figures above reflect live paginated endpoints."
      />

      <Card>
        <CardHeader className="flex flex-row items-center justify-between">
          <div>
            <CardTitle>Recent orders</CardTitle>
            <CardDescription>Latest customer orders scoped to {store.name}</CardDescription>
          </div>
          <Button asChild variant="outline" size="sm">
            <Link to="/stores/$storeId/orders" params={{ storeId: store.id }}>
              All orders
            </Link>
          </Button>
        </CardHeader>
        <CardContent>
          {ordersQuery.isLoading ? (
            <LoadingRows rows={4} />
          ) : ordersQuery.isError ? (
            <InlineBanner tone="error" message="Unable to load recent orders." />
          ) : orders.length === 0 ? (
            <EmptyState
              title="No orders yet"
              description="Customer orders placed through the storefront will appear here with payment and fulfillment state."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Order</TableHead>
                  <TableHead>Customer</TableHead>
                  <TableHead>Order status</TableHead>
                  <TableHead>Payment</TableHead>
                  <TableHead>Fulfillment</TableHead>
                  <TableHead className="text-right">Total</TableHead>
                  <TableHead className="text-right">Placed</TableHead>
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
                      <Badge variant={ord.order_status === 'cancelled' ? 'destructive' : 'secondary'}>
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
          )}
        </CardContent>
      </Card>
    </div>
  );
}
