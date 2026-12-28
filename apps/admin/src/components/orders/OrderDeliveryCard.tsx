import { useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ExternalLink, RefreshCw, Truck, XCircle } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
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
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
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
  const { store, canOperate, canManage } = useStoreSession();
  const { t, dir } = useI18n();
  const qc = useQueryClient();

  const [integrationId, setIntegrationId] = useState('');
  const [governorate, setGovernorate] = useState('all');
  const [localitySearch, setLocalitySearch] = useState('');
  const [localityId, setLocalityId] = useState('');
  const [secondaryPhone, setSecondaryPhone] = useState('');
  const [isFragile, setIsFragile] = useState(false);
  const [allowOpenPackage, setAllowOpenPackage] = useState(false);
  const [exchangeCount, setExchangeCount] = useState(0);
  const [packageNotes, setPackageNotes] = useState('');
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
  const selectedAccount = availableAccounts.find((a) => a.id === integrationId);
  const isFDG = selectedAccount?.provider_id === 'first_delivery_group';
  const shipments = shipmentsQuery.data?.shipments ?? [];

  const localitiesQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'localities', 'first_delivery_group', localitySearch],
    queryFn: () =>
      adminApi.listDeliveryLocalities(store.id, 'first_delivery_group', {
        q: localitySearch.trim() || undefined,
        limit: 500,
      }),
    enabled: isFDG,
  });

  const allLocalities = localitiesQuery.data?.localities ?? [];
  const governorates = useMemo(() => {
    const s = new Set<string>();
    allLocalities.forEach((l) => {
      if (l.governorate_name) s.add(l.governorate_name);
    });
    return Array.from(s).sort((a, b) => a.localeCompare(b));
  }, [allLocalities]);
  const filteredLocalities = useMemo(
    () =>
      governorate === 'all'
        ? allLocalities
        : allLocalities.filter((l) => l.governorate_name === governorate),
    [allLocalities, governorate],
  );

  const refreshLocalitiesMutation = useMutation({
    mutationFn: () => adminApi.refreshDeliveryLocalities(store.id, 'first_delivery_group', integrationId || undefined),
    onSuccess: (res) => {
      setFeedback({ tone: 'success', msg: `${t('settings.delivery.localitiesRefreshed')} (${res.synced_count})` });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery', 'localities'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const createMutation = useMutation({
    mutationFn: () =>
      adminApi.createOrderShipment(store.id, order.id, {
        integration_id: integrationId,
        ...(isFDG && localityId ? { locality_id: Number(localityId) } : {}),
        ...(isFDG && secondaryPhone.trim() ? { secondary_phone: secondaryPhone.trim() } : {}),
        ...(isFDG ? { is_fragile: isFragile, allow_open_package: allowOpenPackage, exchange_count: exchangeCount } : {}),
        ...(isFDG && packageNotes.trim() ? { package_notes: packageNotes.trim() } : {}),
      }),
    onSuccess: () => {
      setConfirmOpen(false);
      setFeedback({ tone: 'success', msg: t('settings.delivery.shipmentCreated') });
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
      setFeedback({ tone: 'success', msg: t('settings.delivery.trackingRefreshed') });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const cancelMutation = useMutation({
    mutationFn: (id: string) => adminApi.cancelShipment(store.id, id, 'Cancelled from order page'),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: t('settings.delivery.shipmentCancelled') });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery'] });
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

  const eligible = order.order_status !== 'cancelled' && order.order_status !== 'delivered';
  const shippingAddr = order.addresses?.find((x) => x.address_type === 'shipping');
  const canSubmit = Boolean(integrationId) && (!isFDG || Boolean(localityId));

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Truck className="h-4 w-4" />
          {t('settings.delivery.orderCardTitle')}
        </CardTitle>
        <CardDescription>{t('settings.delivery.orderCardDesc')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3 text-xs">
        {feedback && (
          <InlineBanner
            tone={feedback.tone === 'error' ? 'error' : 'info'}
            title={feedback.tone === 'error' ? t('settings.delivery.actionFailed') : t('settings.delivery.updated')}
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
                    <Badge variant={sh.status === 'delivered' ? 'success' : 'outline'}>
                      {shipmentStatusLabel(sh.status)}
                    </Badge>
                  </div>
                  {sh.needs_reconciliation && (
                    <p className="text-amber-700 dark:text-amber-300">{t('settings.delivery.needsReconciliation')}</p>
                  )}
                  <div className="text-muted-foreground space-y-0.5">
                    <div>
                      {t('settings.delivery.colTracking')}:{' '}
                      <bdi dir="ltr" className="font-mono text-foreground">{sh.tracking_number || '—'}</bdi>
                    </div>
                    {sh.provider_state_code !== undefined && sh.provider_state_code !== null && (
                      <div>
                        {t('settings.delivery.stateCodeLabel')}:{' '}
                        <bdi dir="ltr" className="font-mono text-foreground">{sh.provider_state_code}</bdi>
                      </div>
                    )}
                    <div>
                      {t('settings.delivery.colCod')}:{' '}
                      <bdi dir="ltr" className="tabular-nums">{formatMoney(sh.cod_expected_amount, sh.currency_code)}</bdi>{' '}
                      ({codStatusLabel(sh.cod_status)})
                    </div>
                    <div>{t('settings.delivery.colCreated')}: {formatDateTime(sh.created_at, store.time_zone)}</div>
                  </div>
                  {sh.last_error && <p className="text-destructive">{sh.last_error}</p>}
                  <div className="flex flex-wrap gap-1.5">
                    {sh.label_url && (
                      <Button asChild size="sm" variant="outline">
                        <a href={sh.label_url} target="_blank" rel="noreferrer">
                          <ExternalLink className="h-3 w-3 me-1" /> {t('settings.delivery.openLabel')}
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
                          <RefreshCw className="h-3 w-3 me-1" /> {t('settings.delivery.refreshTracking')}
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
                          <XCircle className="h-3 w-3 me-1 text-destructive" /> {t('common.actions.cancel')}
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
              <p>{t('settings.delivery.noOperationalCarrier')}</p>
              <Button asChild size="sm" variant="outline">
                <Link to="/stores/$storeId/settings/delivery" params={{ storeId: store.id }}>
                  {t('settings.delivery.manageCarriers')}
                </Link>
              </Button>
            </div>
          ) : (
            <div className="space-y-2.5 pt-2 border-t border-border">
              <Select dir={dir} value={integrationId} onValueChange={setIntegrationId}>
                <SelectTrigger className="h-9 text-xs" aria-label={t('settings.delivery.selectCarrierAccount')}>
                  <SelectValue placeholder={t('settings.delivery.selectCarrierAccount')} />
                </SelectTrigger>
                <SelectContent>
                  {availableAccounts.map((acc) => (
                    <SelectItem key={acc.id} value={acc.id}>{acc.name} ({acc.provider_id})</SelectItem>
                  ))}
                </SelectContent>
              </Select>

              {isFDG && (
                <div className="rounded-md border border-border p-2.5 space-y-2 bg-muted/30">
                  <div className="flex items-center justify-between gap-2">
                    <Label className="text-xs font-medium">{t('settings.delivery.localityLabel')}</Label>
                    {canManage && (
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        className="h-7 px-2 text-[11px]"
                        disabled={refreshLocalitiesMutation.isPending}
                        onClick={() => refreshLocalitiesMutation.mutate()}
                      >
                        <RefreshCw className="h-3 w-3 me-1" />
                        {t('settings.delivery.refreshLocalities')}
                      </Button>
                    )}
                  </div>
                  <Input
                    value={localitySearch}
                    onChange={(e) => setLocalitySearch(e.target.value)}
                    placeholder={t('settings.delivery.localityPlaceholder')}
                    className="h-8 text-xs"
                  />
                  <div className="grid grid-cols-1 gap-2">
                    <Select dir={dir} value={governorate} onValueChange={setGovernorate}>
                      <SelectTrigger className="h-8 text-xs" aria-label={t('settings.delivery.governorateLabel')}>
                        <SelectValue placeholder={t('settings.delivery.allGovernorates')} />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="all">{t('settings.delivery.allGovernorates')}</SelectItem>
                        {governorates.map((g) => (
                          <SelectItem key={g} value={g}>{g}</SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <Select dir={dir} value={localityId} onValueChange={setLocalityId}>
                      <SelectTrigger className="h-8 text-xs" aria-label={t('settings.delivery.localityLabel')}>
                        <SelectValue placeholder={t('settings.delivery.localityLabel')} />
                      </SelectTrigger>
                      <SelectContent>
                        {filteredLocalities.map((loc) => (
                          <SelectItem key={loc.locality_id} value={String(loc.locality_id)}>
                            {loc.locality_name} — {loc.delegation_name} ({loc.governorate_name})
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  {!localityId && (
                    <p className="text-[11px] text-amber-700 dark:text-amber-300">{t('settings.delivery.localityRequired')}</p>
                  )}

                  <div className="grid grid-cols-2 gap-2 pt-1">
                    <label className="flex items-center gap-1.5 text-[11px] cursor-pointer">
                      <input type="checkbox" checked={isFragile} onChange={(e) => setIsFragile(e.target.checked)} />
                      {t('settings.delivery.isFragileLabel')}
                    </label>
                    <label className="flex items-center gap-1.5 text-[11px] cursor-pointer">
                      <input type="checkbox" checked={allowOpenPackage} onChange={(e) => setAllowOpenPackage(e.target.checked)} />
                      {t('settings.delivery.allowOpenLabel')}
                    </label>
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    <div className="space-y-1">
                      <Label htmlFor="fdg-exch" className="text-[11px]">{t('settings.delivery.exchangeCountLabel')}</Label>
                      <Input
                        id="fdg-exch"
                        type="number"
                        min={0}
                        max={20}
                        dir="ltr"
                        className="h-8 text-xs"
                        value={exchangeCount}
                        onChange={(e) => setExchangeCount(Math.max(0, Math.min(20, Number(e.target.value) || 0)))}
                      />
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="fdg-tel2" className="text-[11px]">{t('settings.delivery.secondaryPhoneLabel')}</Label>
                      <Input
                        id="fdg-tel2"
                        dir="ltr"
                        className="h-8 text-xs"
                        value={secondaryPhone}
                        onChange={(e) => setSecondaryPhone(e.target.value)}
                      />
                    </div>
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="fdg-notes" className="text-[11px]">{t('settings.delivery.packageNotesLabel')}</Label>
                    <Input
                      id="fdg-notes"
                      className="h-8 text-xs"
                      maxLength={500}
                      value={packageNotes}
                      onChange={(e) => setPackageNotes(e.target.value)}
                    />
                  </div>
                  <p className="text-[11px] text-muted-foreground">{t('settings.delivery.prixIncludesShippingNote')}</p>
                  <p className="text-[11px] text-muted-foreground">{t('settings.delivery.manualCodNote')}</p>
                </div>
              )}

              <Button
                className="w-full"
                size="sm"
                disabled={!canSubmit || createMutation.isPending}
                onClick={() => setConfirmOpen(true)}
              >
                {createMutation.isPending ? t('settings.delivery.creatingShipment') : t('settings.delivery.createShipment')}
              </Button>
            </div>
          )
        )}
      </CardContent>

      <Dialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>
              {t('settings.delivery.confirmShipmentTitle')}{' '}
              <bdi dir="ltr" className="font-mono">{order.order_number}</bdi>
            </DialogTitle>
            <DialogDescription>{t('settings.delivery.confirmShipmentDesc')}</DialogDescription>
          </DialogHeader>
          <div className="rounded-md border border-border p-3 space-y-1 text-xs">
            <div><span className="text-muted-foreground">{t('settings.delivery.recipient')}:</span> {order.customer_name}</div>
            <div><span className="text-muted-foreground">{t('settings.delivery.phone')}:</span> <bdi dir="ltr">{order.customer_phone || t('settings.delivery.missingValue')}</bdi></div>
            <div><span className="text-muted-foreground">{t('settings.delivery.address')}:</span> {shippingAddr ? `${shippingAddr.line1}, ${shippingAddr.city}` : t('settings.delivery.missingValue')}</div>
            {isFDG && localityId && (
              <div><span className="text-muted-foreground">{t('settings.delivery.localityLabel')}:</span> <bdi dir="ltr" className="font-mono">{localityId}</bdi></div>
            )}
            <div><span className="text-muted-foreground">{t('settings.delivery.shippingFee')}:</span> <bdi dir="ltr">{formatMoney(order.shipping_total, order.currency_code)}</bdi></div>
            <div><span className="text-muted-foreground">{t('settings.delivery.estimatedCod')}:</span> <bdi dir="ltr" className="font-semibold tabular-nums">{formatMoney(codAmountDue, order.currency_code)}</bdi></div>
            {isFDG && <p className="text-[11px] text-muted-foreground pt-1">{t('settings.delivery.prixIncludesShippingNote')}</p>}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setConfirmOpen(false)}>{t('common.actions.cancel')}</Button>
            <Button type="button" disabled={createMutation.isPending} onClick={() => createMutation.mutate()}>
              {createMutation.isPending ? t('settings.delivery.creatingShipment') : t('settings.delivery.confirmShipmentBtn')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  );
}
