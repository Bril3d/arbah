import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ExternalLink, PackageCheck, Printer, RefreshCw, Search, XCircle } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
import type { Shipment } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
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
  if (status === 'delivery_failed' || status === 'creation_failed' || status === 'returned' || status === 'exception') return 'destructive';
  if (status === 'cancelled') return 'secondary';
  return 'outline';
}

export function ShipmentsPage() {
  const { store, canOperate } = useStoreSession();
  const { t, dir } = useI18n();
  const qc = useQueryClient();

  const [search, setSearch] = useState('');
  const [providerFilter, setProviderFilter] = useState('all');
  const [statusFilter, setStatusFilter] = useState('all');
  const [codFilter, setCodFilter] = useState('all');
  const [page, setPage] = useState(1);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [pickedIds, setPickedIds] = useState<string[]>([]);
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

  const pickupsQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'pickups'],
    queryFn: () => adminApi.listPickupBatches(store.id),
  });

  const detailQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'shipment', selectedId],
    queryFn: () => adminApi.getShipment(store.id, selectedId!),
    enabled: Boolean(selectedId),
  });

  const trackMutation = useMutation({
    mutationFn: (id: string) => adminApi.trackShipment(store.id, id),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: t('settings.delivery.trackingRefreshed') });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const cancelMutation = useMutation({
    mutationFn: (id: string) => adminApi.cancelShipment(store.id, id, 'Cancelled from shipments list'),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: t('settings.delivery.shipmentCancelled') });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const createPickupMutation = useMutation({
    mutationFn: (payload: { integration_id: string; shipment_ids: string[] }) =>
      adminApi.createPickupBatch(store.id, payload),
    onSuccess: () => {
      setPickedIds([]);
      setFeedback({ tone: 'success', msg: t('settings.delivery.pickupCreated') });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const printPickupMutation = useMutation({
    mutationFn: (pickupId: string) => adminApi.printPickupBatch(store.id, pickupId),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery', 'pickups'] });
      if (res.receipt_url) {
        window.open(res.receipt_url, '_blank', 'noreferrer');
      }
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const shipmentStatusLabel = (st: string) => {
    const key = `settings.delivery.shipmentStatus.${st}`;
    const v = t(key);
    return v === key ? st : v;
  };
  const codStatusLabel = (cs: string) => {
    const key = `settings.delivery.codStatus.${cs}`;
    const v = t(key);
    return v === key ? cs : v;
  };

  const providers = providersQuery.data?.providers ?? [];
  const providerById = new Map(providers.map((p) => [p.id, p]));
  const items = listQuery.data?.shipments ?? [];
  const pickups = pickupsQuery.data?.pickups ?? [];
  const meta = listQuery.data?.pagination;
  const selected: Shipment | undefined = detailQuery.data?.shipment;
  const selectedProvider = selected ? providerById.get(selected.provider_id) : undefined;

  const isEligibleForPickup = (sh: Shipment) =>
    sh.provider_id === 'first_delivery_group' &&
    !sh.pickup_batch_id &&
    Boolean(sh.tracking_number) &&
    ['pending', 'created', 'label_generated'].includes(sh.status);

  const togglePick = (id: string) =>
    setPickedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));

  const pickedShipments = items.filter((sh) => pickedIds.includes(sh.id));
  const pickedIntegrationId = pickedShipments[0]?.integration_id ?? '';
  const allSameIntegration = pickedShipments.every((sh) => sh.integration_id === pickedIntegrationId);

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('settings.delivery.shipmentsTitle')}
        description={t('settings.delivery.shipmentsSubtitle')}
        actions={
          <Button asChild size="sm" variant="outline">
            <Link to="/stores/$storeId/settings/delivery" params={{ storeId: store.id }}>
              {t('settings.delivery.title')}
            </Link>
          </Button>
        }
      />

      {feedback && (
        <InlineBanner
          tone={feedback.tone === 'error' ? 'error' : 'info'}
          title={feedback.tone === 'error' ? t('settings.delivery.actionFailed') : t('settings.delivery.updated')}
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
                placeholder={t('settings.delivery.searchPlaceholder')}
                className="ps-8 h-9 text-xs"
              />
            </div>
            <Select dir={dir} value={providerFilter} onValueChange={(v) => { setProviderFilter(v); setPage(1); }}>
              <SelectTrigger className="h-9 text-xs"><SelectValue placeholder={t('settings.delivery.colCarrier')} /></SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{t('settings.delivery.allCarriers')}</SelectItem>
                {providers.map((p) => (
                  <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select dir={dir} value={statusFilter} onValueChange={(v) => { setStatusFilter(v); setPage(1); }}>
              <SelectTrigger className="h-9 text-xs"><SelectValue placeholder={t('settings.delivery.colStatus')} /></SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{t('settings.delivery.allStatuses')}</SelectItem>
                {['pending', 'created', 'pending_pickup', 'picked_up', 'in_transit', 'out_for_delivery', 'delivered', 'delivery_failed', 'exchange', 'exception', 'unknown', 'returned', 'cancelled', 'creation_failed'].map((st) => (
                  <SelectItem key={st} value={st}>{shipmentStatusLabel(st)}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select dir={dir} value={codFilter} onValueChange={(v) => { setCodFilter(v); setPage(1); }}>
              <SelectTrigger className="h-9 text-xs"><SelectValue placeholder={t('settings.delivery.codState')} /></SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{t('settings.delivery.allCodStates')}</SelectItem>
                {['pending_collection', 'collected', 'discrepancy', 'remitted', 'manual_reconciliation_required'].map((cs) => (
                  <SelectItem key={cs} value={cs}>{codStatusLabel(cs)}</SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {canOperate && pickedIds.length > 0 && (
            <div className="flex items-center justify-between gap-2 rounded-md border border-border bg-muted/40 px-3 py-2 text-xs">
              <span>
                <bdi dir="ltr" className="font-mono font-semibold">{pickedIds.length}</bdi> {t('settings.delivery.selectedForPickup')}
              </span>
              <Button
                size="sm"
                disabled={!allSameIntegration || !pickedIntegrationId || createPickupMutation.isPending}
                onClick={() => createPickupMutation.mutate({ integration_id: pickedIntegrationId, shipment_ids: pickedIds })}
              >
                <PackageCheck className="h-3.5 w-3.5 me-1.5" />
                {t('settings.delivery.requestPickup')}
              </Button>
            </div>
          )}

          {listQuery.isLoading ? (
            <LoadingRows rows={4} />
          ) : items.length === 0 ? (
            <p className="text-xs text-muted-foreground py-6 text-center">{t('settings.delivery.noShipments')}</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  {canOperate && <TableHead className="w-8" />}
                  <TableHead>{t('settings.delivery.colOrder')}</TableHead>
                  <TableHead>{t('settings.delivery.colCarrier')}</TableHead>
                  <TableHead>{t('settings.delivery.colTracking')}</TableHead>
                  <TableHead>{t('settings.delivery.colStatus')}</TableHead>
                  <TableHead>{t('settings.delivery.colCod')}</TableHead>
                  <TableHead>{t('settings.delivery.colCreated')}</TableHead>
                  <TableHead className="text-end">{t('settings.delivery.colDetails')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((sh) => (
                  <TableRow key={sh.id}>
                    {canOperate && (
                      <TableCell>
                        {isEligibleForPickup(sh) && (
                          <input
                            type="checkbox"
                            aria-label={`Select ${sh.tracking_number || sh.id}`}
                            checked={pickedIds.includes(sh.id)}
                            onChange={() => togglePick(sh.id)}
                          />
                        )}
                      </TableCell>
                    )}
                    <TableCell>
                      <Link
                        to="/stores/$storeId/orders/$orderId"
                        params={{ storeId: store.id, orderId: sh.order_id }}
                        className="font-mono text-xs underline-offset-4 hover:underline"
                      >
                        <bdi dir="ltr">{sh.order_number || sh.order_id.slice(0, 8)}</bdi>
                      </Link>
                    </TableCell>
                    <TableCell className="text-xs">{sh.integration_name || sh.provider_id}</TableCell>
                    <TableCell className="font-mono text-xs">
                      <bdi dir="ltr">{sh.tracking_number || '—'}</bdi>
                    </TableCell>
                    <TableCell>
                      <Badge variant={shipmentBadgeVariant(sh.status)}>{shipmentStatusLabel(sh.status)}</Badge>
                    </TableCell>
                    <TableCell className="text-xs tabular-nums">
                      <div><bdi dir="ltr">{formatMoney(sh.cod_expected_amount, sh.currency_code)}</bdi></div>
                      <div className="text-[11px] text-muted-foreground">{codStatusLabel(sh.cod_status)}</div>
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">{formatDateTime(sh.created_at, store.time_zone)}</TableCell>
                    <TableCell className="text-end">
                      <Button size="sm" variant="ghost" onClick={() => setSelectedId(sh.id)}>{t('settings.delivery.viewBtn')}</Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}

          {meta && meta.total > meta.limit && (
            <div className="flex items-center justify-between pt-2 text-xs text-muted-foreground">
              <span>{meta.page} / {Math.ceil(meta.total / meta.limit)} ({meta.total})</span>
              <div className="flex gap-2">
                <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>{t('common.actions.previous')}</Button>
                <Button size="sm" variant="outline" disabled={page * meta.limit >= meta.total} onClick={() => setPage((p) => p + 1)}>{t('common.actions.next')}</Button>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t('settings.delivery.pickupsTitle')}</CardTitle>
          <CardDescription>{t('settings.delivery.pickupsDesc')}</CardDescription>
        </CardHeader>
        <CardContent>
          {pickups.length === 0 ? (
            <p className="text-xs text-muted-foreground">{t('settings.delivery.noPickups')}</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('settings.delivery.pickupColId')}</TableHead>
                  <TableHead>{t('settings.delivery.colCarrier')}</TableHead>
                  <TableHead>{t('settings.delivery.pickupColShipments')}</TableHead>
                  <TableHead>{t('settings.delivery.pickupColStatus')}</TableHead>
                  <TableHead>{t('settings.delivery.pickupColCreated')}</TableHead>
                  <TableHead className="text-end">{t('settings.delivery.colDetails')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {pickups.map((pk) => (
                  <TableRow key={pk.id}>
                    <TableCell className="font-mono text-xs"><bdi dir="ltr">{pk.provider_pickup_id || pk.id.slice(0, 8)}</bdi></TableCell>
                    <TableCell className="text-xs"><bdi dir="ltr">{pk.provider_id}</bdi></TableCell>
                    <TableCell className="text-xs tabular-nums"><bdi dir="ltr">{pk.shipment_count}</bdi></TableCell>
                    <TableCell><Badge variant="outline">{pk.status}</Badge></TableCell>
                    <TableCell className="text-xs text-muted-foreground">{formatDateTime(pk.created_at, store.time_zone)}</TableCell>
                    <TableCell className="text-end space-x-1">
                      {pk.receipt_url && (
                        <Button asChild size="sm" variant="outline">
                          <a href={pk.receipt_url} target="_blank" rel="noreferrer">
                            <ExternalLink className="h-3 w-3 me-1" /> {t('settings.delivery.openReceipt')}
                          </a>
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={printPickupMutation.isPending}
                        onClick={() => printPickupMutation.mutate(pk.id)}
                      >
                        <Printer className="h-3 w-3 me-1" /> {t('settings.delivery.printReceipt')}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <Dialog open={Boolean(selectedId)} onOpenChange={(o) => !o && setSelectedId(null)}>
        <DialogContent className="max-w-lg max-h-[85vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>
              {t('settings.delivery.shipmentsTitle')}{' '}
              <bdi dir="ltr" className="font-mono">{selected?.tracking_number || selected?.id.slice(0, 8)}</bdi>
            </DialogTitle>
            <DialogDescription>
              {t('settings.delivery.colOrder')}: <bdi dir="ltr" className="font-mono">{selected?.order_number}</bdi> · {selected?.integration_name || selected?.provider_id}
            </DialogDescription>
          </DialogHeader>
          {detailQuery.isLoading || !selected ? (
            <LoadingRows rows={3} />
          ) : (
            <div className="space-y-4 text-xs">
              {selected.needs_reconciliation && (
                <InlineBanner tone="error" title={t('settings.delivery.colStatus')} message={t('settings.delivery.needsReconciliation')} />
              )}
              <div className="grid grid-cols-2 gap-2 rounded-md border border-border p-3">
                <div><span className="text-muted-foreground">{t('settings.delivery.colStatus')}:</span> <Badge variant={shipmentBadgeVariant(selected.status)}>{shipmentStatusLabel(selected.status)}</Badge></div>
                <div>
                  <span className="text-muted-foreground">{t('settings.delivery.providerStatus')}:</span>{' '}
                  <bdi dir="ltr" className="font-mono">{selected.provider_status || '—'}</bdi>
                  {selected.provider_state_code !== undefined && selected.provider_state_code !== null && (
                    <span className="ms-1 text-muted-foreground">(<bdi dir="ltr">{selected.provider_state_code}</bdi>)</span>
                  )}
                </div>
                <div><span className="text-muted-foreground">{t('settings.delivery.expectedCod')}:</span> <bdi dir="ltr" className="tabular-nums font-medium">{formatMoney(selected.cod_expected_amount, selected.currency_code)}</bdi></div>
                <div><span className="text-muted-foreground">{t('settings.delivery.codState')}:</span> <span>{codStatusLabel(selected.cod_status)}</span></div>
                {selected.cod_collected_amount && <div><span className="text-muted-foreground">{t('settings.delivery.collected')}:</span> <bdi dir="ltr">{formatMoney(selected.cod_collected_amount, selected.currency_code)}</bdi></div>}
                {selected.cod_remitted_amount && <div><span className="text-muted-foreground">{t('settings.delivery.remitted')}:</span> <bdi dir="ltr">{formatMoney(selected.cod_remitted_amount, selected.currency_code)}</bdi></div>}
              </div>
              {selected.provider_id === 'first_delivery_group' && (
                <p className="text-[11px] text-muted-foreground">{t('settings.delivery.manualCodNote')}</p>
              )}
              {selected.last_error && <InlineBanner tone="error" title={t('settings.delivery.actionFailed')} message={selected.last_error} />}
              <div className="flex flex-wrap gap-2">
                {selected.label_url && (
                  <Button asChild size="sm" variant="outline">
                    <a href={selected.label_url} target="_blank" rel="noreferrer">
                      <ExternalLink className="h-3.5 w-3.5 me-1" /> {t('settings.delivery.openLabel')}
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
                      <RefreshCw className="h-3.5 w-3.5 me-1" /> {t('settings.delivery.refreshTracking')}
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
                      <XCircle className="h-3.5 w-3.5 me-1 text-destructive" /> {t('common.actions.cancel')}
                    </Button>
                  </>
                )}
              </div>
              <div className="space-y-2">
                <h4 className="font-semibold">{t('settings.delivery.eventHistory')}</h4>
                {(selected.events ?? []).length === 0 ? (
                  <p className="text-muted-foreground">{t('settings.delivery.noEvents')}</p>
                ) : (
                  <div className="space-y-2">
                    {(selected.events ?? []).map((ev) => (
                      <div key={ev.id} className="rounded border border-border p-2 space-y-0.5">
                        <div className="flex justify-between gap-2">
                          <span className="font-medium font-mono"><bdi dir="ltr">{ev.event_type}</bdi></span>
                          <span className="text-muted-foreground">{formatDateTime(ev.occurred_at, store.time_zone)}</span>
                        </div>
                        <div className="text-muted-foreground">
                          {ev.source} {ev.provider_status ? <>· <bdi dir="ltr">{ev.provider_status}</bdi></> : ''}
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
