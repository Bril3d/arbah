import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ExternalLink, RefreshCw, Truck, XCircle } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { Order } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { InlineBanner } from '@/components/shared/ui-states';

interface OrderDeliveryCardProps {
  order: Order;
  codAmountDue: string;
}

export function OrderDeliveryCard({ order, codAmountDue }: OrderDeliveryCardProps) {
  const { store, canOperate } = useStoreSession();
  const qc = useQueryClient();

  const [integrationId, setIntegrationId] = useState('');
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const providersQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'providers'],
    queryFn: () => adminApi.listDeliveryProviders(store.id),
  });
  const integrationsQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'integrations'],
    queryFn: () => adminApi.listDeliveryIntegrations(store.id),
  });
  const shipmentsQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'shipments', 'order', order.id],
    queryFn: () => adminApi.listShipments(store.id, { order_id: order.id, limit: 20 }),
  });

  const providers = providersQuery.data?.providers ?? [];
  const providerById = new Map(providers.map((p) => [p.id, p]));
  const availableAccounts = (integrationsQuery.data?.integrations ?? []).filter(
    (i) => i.enabled && i.credentials_configured && providerById.get(i.provider_id)?.implemented,
  );
  const shipments = shipmentsQuery.data?.shipments ?? [];

  const createMutation = useMutation({
    mutationFn: () =>
      adminApi.createOrderShipment(store.id, order.id, {
        integration_id: integrationId,
        idempotency_key: `order:${order.id}:integration:${integrationId}`,
      }),
    onSuccess: () => {
      setConfirmOpen(false);
      setFeedback({ tone: 'success', msg: 'Shipment created with carrier.' });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'orders', order.id] });
    },
    onError: (err: Error) => {
      setConfirmOpen(false);
      setFeedback({ tone: 'error', msg: err.message });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
  });

  const trackMutation = useMutation({
    mutationFn: (id: string) => adminApi.trackShipment(store.id, id),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: 'Shipment tracking refreshed.' });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const cancelMutation = useMutation({
    mutationFn: (id: string) => adminApi.cancelShipment(store.id, id, 'Cancelled from order page'),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: 'Shipment cancelled.' });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const eligible = order.order_status !== 'cancelled' && order.order_status !== 'delivered';
  const selectedAccount = availableAccounts.find((a) => a.id === integrationId);

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Truck className="h-4 w-4" />
          Delivery & Carrier Shipments
        </CardTitle>
        <CardDescription>
          Send this order to a connected carrier account. COD amounts are computed server-side.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3 text-xs">
        {feedback && (
          <InlineBanner
            tone={feedback.tone === 'error' ? 'error' : 'info'}
            title={feedback.tone === 'error' ? 'Carrier error' : 'Updated'}
            message={feedback.msg}
          />
        )}

        {shipments.length > 0 && (
          <div className="space-y-2">
            {shipments.map((sh) => {
              const prov = providerById.get(sh.provider_id);
              return (
                <div key={sh.id} className="rounded-md border border-border p-2.5 space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-medium">{sh.integration_name || sh.provider_id}</span>
                    <Badge variant={sh.status === 'delivered' ? 'success' : 'outline'}>{sh.status}</Badge>
                  </div>
                  <div className="text-muted-foreground space-y-0.5">
                    <div>Tracking: <span className="font-mono text-foreground" dir="ltr">{sh.tracking_number || '—'}</span></div>
                    <div>COD: <span className="tabular-nums">{formatMoney(sh.cod_expected_amount, sh.currency_code)}</span> ({sh.cod_status})</div>
                    <div>Created: {formatDateTime(sh.created_at, store.time_zone)}</div>
                  </div>
                  {sh.last_error && <p className="text-destructive">{sh.last_error}</p>}
                  <div className="flex flex-wrap gap-1.5">
                    {sh.label_url && (
                      <Button asChild size="sm" variant="outline">
                        <a href={sh.label_url} target="_blank" rel="noreferrer">
                          <ExternalLink className="h-3 w-3 me-1" /> Label
                        </a>
                      </Button>
                    )}
                    {canOperate && (
                      <>
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={!prov?.capabilities.track_shipment || trackMutation.isPending}
                          onClick={() => trackMutation.mutate(sh.id)}
                        >
                          <RefreshCw className="h-3 w-3 me-1" /> Track
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={
                            !prov?.capabilities.cancel_shipment ||
                            ['picked_up', 'in_transit', 'out_for_delivery', 'delivered', 'returned', 'cancelled'].includes(sh.status) ||
                            cancelMutation.isPending
                          }
                          onClick={() => cancelMutation.mutate(sh.id)}
                        >
                          <XCircle className="h-3 w-3 me-1 text-destructive" /> Cancel
                        </Button>
                      </>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {canOperate && eligible && (
          availableAccounts.length === 0 ? (
            <div className="rounded-md border border-dashed border-border p-3 space-y-2 text-muted-foreground">
              <p>No operational carrier account is connected for this store.</p>
              <Button asChild size="sm" variant="outline">
                <Link to="/stores/$storeId/settings/delivery" params={{ storeId: store.id }}>
                  Manage delivery companies
                </Link>
              </Button>
            </div>
          ) : (
            <div className="space-y-2 pt-2 border-t border-border">
              <Select value={integrationId} onValueChange={setIntegrationId}>
                <SelectTrigger className="h-9 text-xs" aria-label="Select carrier account">
                  <SelectValue placeholder="Select carrier account" />
                </SelectTrigger>
                <SelectContent>
                  {availableAccounts.map((acc) => (
                    <SelectItem key={acc.id} value={acc.id}>{acc.name} ({acc.provider_id})</SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                className="w-full"
                size="sm"
                disabled={!integrationId || createMutation.isPending}
                onClick={() => setConfirmOpen(true)}
              >
                {createMutation.isPending ? 'Creating shipment…' : 'Create shipment'}
              </Button>
            </div>
          )
        )}
      </CardContent>

      <Dialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Create shipment for {order.order_number}?</DialogTitle>
            <DialogDescription>
              Review recipient details before submitting to {selectedAccount?.name ?? 'carrier'}.
            </DialogDescription>
          </DialogHeader>
          <div className="rounded-md border border-border p-3 space-y-1 text-xs">
            <div><span className="text-muted-foreground">Recipient:</span> {order.customer_name}</div>
            <div><span className="text-muted-foreground">Phone:</span> <span dir="ltr">{order.customer_phone || 'Missing'}</span></div>
            <div><span className="text-muted-foreground">Address:</span> {(() => { const a = order.addresses?.find((x) => x.address_type === 'shipping'); return a ? `${a.line1}, ${a.city}` : 'Missing'; })()}</div>
            <div><span className="text-muted-foreground">Shipping fee:</span> {formatMoney(order.shipping_total, order.currency_code)}</div>
            <div><span className="text-muted-foreground">Expected COD:</span> <span className="font-semibold tabular-nums">{formatMoney(codAmountDue, order.currency_code)}</span></div>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setConfirmOpen(false)}>Cancel</Button>
            <Button type="button" disabled={createMutation.isPending} onClick={() => createMutation.mutate()}>
              {createMutation.isPending ? 'Submitting…' : 'Confirm shipment creation'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  );
}
