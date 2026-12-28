import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ExternalLink, RefreshCw, Search, XCircle } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { Shipment } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';

function shipmentBadgeVariant(status: string): 'success' | 'destructive' | 'secondary' | 'outline' {
  if (status === 'delivered') return 'success';
  if (status === 'delivery_failed' || status === 'creation_failed' || status === 'returned') return 'destructive';
  if (status === 'cancelled') return 'secondary';
  return 'outline';
}

export function ShipmentsPage() {
  const { store, canOperate } = useStoreSession();
  const qc = useQueryClient();

  const [search, setSearch] = useState('');
  const [providerFilter, setProviderFilter] = useState('all');
  const [statusFilter, setStatusFilter] = useState('all');
  const [codFilter, setCodFilter] = useState('all');
  const [page, setPage] = useState(1);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const providersQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'providers'],
    queryFn: () => adminApi.listDeliveryProviders(store.id),
  });

  const listQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'shipments', search, providerFilter, statusFilter, codFilter, page],
    queryFn: () =>
      adminApi.listShipments(store.id, {
        q: search.trim() || undefined,
        provider_id: providerFilter !== 'all' ? providerFilter : undefined,
        status: statusFilter !== 'all' ? statusFilter : undefined,
        cod_status: codFilter !== 'all' ? codFilter : undefined,
        page,
        limit: 25,
      }),
  });

  const detailQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'shipment', selectedId],
    queryFn: () => adminApi.getShipment(store.id, selectedId!),
    enabled: Boolean(selectedId),
  });

  const trackMutation = useMutation({
    mutationFn: (id: string) => adminApi.trackShipment(store.id, id),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: 'Tracking refreshed.' });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const cancelMutation = useMutation({
    mutationFn: (id: string) => adminApi.cancelShipment(store.id, id, 'Cancelled from shipments list'),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: 'Shipment cancelled.' });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const providers = providersQuery.data?.providers ?? [];
  const providerById = new Map(providers.map((p) => [p.id, p]));
  const items = listQuery.data?.shipments ?? [];
  const meta = listQuery.data?.pagination;
  const selected: Shipment | undefined = detailQuery.data?.shipment;
  const selectedProvider = selected ? providerById.get(selected.provider_id) : undefined;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Shipments"
        description="Track carrier packages, COD collection lifecycle, shipping labels, and append-only delivery events."
        actions={
          <Button asChild size="sm" variant="outline">
            <Link to="/stores/$storeId/settings/delivery" params={{ storeId: store.id }}>
              Delivery companies
            </Link>
          </Button>
        }
      />

      {feedback && (
        <InlineBanner
          tone={feedback.tone === 'error' ? 'error' : 'info'}
          title={feedback.tone === 'error' ? 'Error' : 'Updated'}
          message={feedback.msg}
        />
      )}

      <Card>
        <CardContent className="pt-4 space-y-4">
          <div className="grid gap-3 md:grid-cols-4">
            <div className="relative">
              <Search className="h-3.5 w-3.5 text-muted-foreground absolute start-2.5 top-2.5" />
              <Input
                value={search}
                onChange={(e) => { setSearch(e.target.value); setPage(1); }}
                placeholder="Tracking # or order #"
                className="ps-8 h-9 text-xs"
              />
            </div>
            <Select value={providerFilter} onValueChange={(v) => { setProviderFilter(v); setPage(1); }}>
              <SelectTrigger className="h-9 text-xs"><SelectValue placeholder="Carrier" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All carriers</SelectItem>
                {providers.map((p) => (
                  <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select value={statusFilter} onValueChange={(v) => { setStatusFilter(v); setPage(1); }}>
              <SelectTrigger className="h-9 text-xs"><SelectValue placeholder="Status" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All statuses</SelectItem>
                <SelectItem value="created">Created</SelectItem>
                <SelectItem value="picked_up">Picked up</SelectItem>
                <SelectItem value="in_transit">In transit</SelectItem>
                <SelectItem value="out_for_delivery">Out for delivery</SelectItem>
                <SelectItem value="delivered">Delivered</SelectItem>
                <SelectItem value="delivery_failed">Delivery failed</SelectItem>
                <SelectItem value="returned">Returned</SelectItem>
                <SelectItem value="cancelled">Cancelled</SelectItem>
                <SelectItem value="creation_failed">Creation failed</SelectItem>
              </SelectContent>
            </Select>
            <Select value={codFilter} onValueChange={(v) => { setCodFilter(v); setPage(1); }}>
              <SelectTrigger className="h-9 text-xs"><SelectValue placeholder="COD Status" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All COD states</SelectItem>
                <SelectItem value="pending_collection">Pending collection</SelectItem>
                <SelectItem value="collected">Collected</SelectItem>
                <SelectItem value="discrepancy">Discrepancy</SelectItem>
                <SelectItem value="remitted">Remitted</SelectItem>
                <SelectItem value="manual_reconciliation_required">Manual reconciliation</SelectItem>
              </SelectContent>
            </Select>
          </div>

          {listQuery.isLoading ? (
            <LoadingRows rows={4} />
          ) : items.length === 0 ? (
            <p className="text-xs text-muted-foreground py-6 text-center">No shipments found for the selected filters.</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Order</TableHead>
                  <TableHead>Carrier</TableHead>
                  <TableHead>Tracking</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>COD</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead className="text-end">Details</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((sh) => (
                  <TableRow key={sh.id}>
                    <TableCell>
                      <Link
                        to="/stores/$storeId/orders/$orderId"
                        params={{ storeId: store.id, orderId: sh.order_id }}
                        className="font-mono text-xs underline-offset-4 hover:underline"
                        dir="ltr"
                      >
                        {sh.order_number || sh.order_id.slice(0, 8)}
                      </Link>
                    </TableCell>
                    <TableCell className="text-xs">{sh.integration_name || sh.provider_id}</TableCell>
                    <TableCell className="font-mono text-xs" dir="ltr">{sh.tracking_number || '—'}</TableCell>
                    <TableCell>
                      <Badge variant={shipmentBadgeVariant(sh.status)}>{sh.status}</Badge>
                    </TableCell>
                    <TableCell className="text-xs tabular-nums">
                      <div>{formatMoney(sh.cod_expected_amount, sh.currency_code)}</div>
                      <div className="text-[11px] text-muted-foreground">{sh.cod_status}</div>
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">{formatDateTime(sh.created_at, store.time_zone)}</TableCell>
                    <TableCell className="text-end">
                      <Button size="sm" variant="ghost" onClick={() => setSelectedId(sh.id)}>View</Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}

          {meta && meta.total > meta.limit && (
            <div className="flex items-center justify-between pt-2 text-xs text-muted-foreground">
              <span>Page {meta.page} of {Math.ceil(meta.total / meta.limit)} ({meta.total} total)</span>
              <div className="flex gap-2">
                <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>Previous</Button>
                <Button size="sm" variant="outline" disabled={page * meta.limit >= meta.total} onClick={() => setPage((p) => p + 1)}>Next</Button>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      <Dialog open={Boolean(selectedId)} onOpenChange={(o) => !o && setSelectedId(null)}>
        <DialogContent className="max-w-lg max-h-[85vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Shipment {selected?.tracking_number || selected?.id.slice(0, 8)}</DialogTitle>
            <DialogDescription>
              Order {selected?.order_number} · Carrier {selected?.integration_name || selected?.provider_id}
            </DialogDescription>
          </DialogHeader>
          {detailQuery.isLoading || !selected ? (
            <LoadingRows rows={3} />
          ) : (
            <div className="space-y-4 text-xs">
              <div className="grid grid-cols-2 gap-2 rounded-md border border-border p-3">
                <div><span className="text-muted-foreground">Status:</span> <Badge variant={shipmentBadgeVariant(selected.status)}>{selected.status}</Badge></div>
                <div><span className="text-muted-foreground">Carrier status:</span> <span className="font-mono">{selected.provider_status || '—'}</span></div>
                <div><span className="text-muted-foreground">Expected COD:</span> <span className="tabular-nums font-medium">{formatMoney(selected.cod_expected_amount, selected.currency_code)}</span></div>
                <div><span className="text-muted-foreground">COD state:</span> <span>{selected.cod_status}</span></div>
                {selected.cod_collected_amount && <div><span className="text-muted-foreground">Collected:</span> {formatMoney(selected.cod_collected_amount, selected.currency_code)}</div>}
                {selected.cod_remitted_amount && <div><span className="text-muted-foreground">Remitted:</span> {formatMoney(selected.cod_remitted_amount, selected.currency_code)}</div>}
              </div>
              {selected.last_error && <InlineBanner tone="error" title="Carrier error" message={selected.last_error} />}
              <div className="flex flex-wrap gap-2">
                {selected.label_url && (
                  <Button asChild size="sm" variant="outline">
                    <a href={selected.label_url} target="_blank" rel="noreferrer">
                      <ExternalLink className="h-3.5 w-3.5 me-1" /> Open label
                    </a>
                  </Button>
                )}
                {canOperate && (
                  <>
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={!selectedProvider?.capabilities.track_shipment || trackMutation.isPending}
                      onClick={() => trackMutation.mutate(selected.id)}
                    >
                      <RefreshCw className="h-3.5 w-3.5 me-1" /> Refresh tracking
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={
                        !selectedProvider?.capabilities.cancel_shipment ||
                        ['picked_up', 'in_transit', 'out_for_delivery', 'delivered', 'returned', 'cancelled'].includes(selected.status) ||
                        cancelMutation.isPending
                      }
                      onClick={() => cancelMutation.mutate(selected.id)}
                    >
                      <XCircle className="h-3.5 w-3.5 me-1 text-destructive" /> Cancel
                    </Button>
                  </>
                )}
              </div>
              <div className="space-y-2">
                <h4 className="font-semibold">Event History</h4>
                {(selected.events ?? []).length === 0 ? (
                  <p className="text-muted-foreground">No events recorded yet.</p>
                ) : (
                  <div className="space-y-2">
                    {(selected.events ?? []).map((ev) => (
                      <div key={ev.id} className="rounded border border-border p-2 space-y-0.5">
                        <div className="flex justify-between gap-2">
                          <span className="font-medium">{ev.event_type}</span>
                          <span className="text-muted-foreground">{formatDateTime(ev.occurred_at, store.time_zone)}</span>
                        </div>
                        <div className="text-muted-foreground">
                          {ev.source} {ev.provider_status ? `· provider: ${ev.provider_status}` : ''}
                        </div>
                        {ev.message && <div>{ev.message}</div>}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
