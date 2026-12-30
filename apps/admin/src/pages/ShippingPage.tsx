import React, { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Trash2 } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import type { ShippingMethod, ShippingZone } from '@/lib/types';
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

function splitCsvUpper(input: string): string[] {
  return input
    .split(',')
    .map((s) => s.trim().toUpperCase())
    .filter(Boolean);
}

function splitCsvRaw(input: string): string[] {
  return input
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
}

export function ShippingPage() {
  const { store, canManage } = useStoreSession();
  const { t, formatMoney } = useI18n();
  const qc = useQueryClient();

  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);
  const [missingPolicy, setMissingPolicy] = useState<'zero' | 'default' | 'reject'>('zero');
  const [defaultWeight, setDefaultWeight] = useState('0');

  // Zone dialog
  const [zoneOpen, setZoneOpen] = useState(false);
  const [editingZone, setEditingZone] = useState<ShippingZone | null>(null);
  const [deleteZoneTarget, setDeleteZoneTarget] = useState<ShippingZone | null>(null);
  const [zName, setZName] = useState('');
  const [zCountries, setZCountries] = useState('US');
  const [zRegions, setZRegions] = useState('');
  const [zPostals, setZPostals] = useState('');
  const [zPriority, setZPriority] = useState('0');
  const [zEnabled, setZEnabled] = useState(true);
  const [zoneError, setZoneError] = useState('');

  // Method dialog
  const [methodOpen, setMethodOpen] = useState(false);
  const [editingMethod, setEditingMethod] = useState<ShippingMethod | null>(null);
  const [deleteMethodTarget, setDeleteMethodTarget] = useState<ShippingMethod | null>(null);
  const [mZoneId, setMZoneId] = useState('');
  const [mName, setMName] = useState('');
  const [mDesc, setMDesc] = useState('');
  const [mType, setMType] = useState<'flat_rate' | 'free' | 'weight_based' | 'min_order_free'>('flat_rate');
  const [mPrice, setMPrice] = useState('0.00');
  const [mMinOrder, setMMinOrder] = useState('');
  const [mBaseWeight, setMBaseWeight] = useState('');
  const [mPerKg, setMPerKg] = useState('');
  const [mSortOrder, setMSortOrder] = useState('0');
  const [mEnabled, setMEnabled] = useState(true);
  const [methodError, setMethodError] = useState('');

  const settingsQuery = useQuery({
    queryKey: ['store', store.id, 'pricing-settings'],
    queryFn: () => adminApi.getPricingSettings(store.id),
  });
  const zonesQuery = useQuery({
    queryKey: ['store', store.id, 'shipping-zones'],
    queryFn: () => adminApi.listShippingZones(store.id),
  });
  const methodsQuery = useQuery({
    queryKey: ['store', store.id, 'shipping-methods'],
    queryFn: () => adminApi.listShippingMethods(store.id),
  });

  useEffect(() => {
    const s = settingsQuery.data?.settings;
    if (!s) return;
    setMissingPolicy(s.missing_weight_policy);
    setDefaultWeight(String(s.default_weight_grams));
  }, [settingsQuery.data]);

  const settingsMutation = useMutation({
    mutationFn: () =>
      adminApi.updatePricingSettings(store.id, {
        missing_weight_policy: missingPolicy,
        default_weight_grams: Number.parseInt(defaultWeight || '0', 10) || 0,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'pricing-settings'] });
      setFeedback({ tone: 'success', msg: t('commerce.marketing.shipping.policyUpdated') });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('common.errors.generic') }),
  });

  const saveZoneMutation = useMutation({
    mutationFn: ({ id, payload }: { id?: string; payload: Record<string, unknown> }) =>
      id ? adminApi.updateShippingZone(store.id, id, payload) : adminApi.createShippingZone(store.id, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'shipping-zones'] });
      setZoneOpen(false);
      setEditingZone(null);
      setFeedback({ tone: 'success', msg: t('commerce.marketing.shipping.zoneSaved') });
    },
    onError: (err) => setZoneError(err instanceof Error ? err.message : t('commerce.marketing.shipping.zoneSaveFailed')),
  });

  const deleteZoneMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteShippingZone(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'shipping-zones'] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'shipping-methods'] });
      setDeleteZoneTarget(null);
      setFeedback({ tone: 'success', msg: t('commerce.marketing.shipping.zoneDeleted') });
    },
    onError: (err) => {
      setDeleteZoneTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('common.errors.generic') });
    },
  });

  const saveMethodMutation = useMutation({
    mutationFn: ({ id, payload }: { id?: string; payload: Record<string, unknown> }) =>
      id ? adminApi.updateShippingMethod(store.id, id, payload) : adminApi.createShippingMethod(store.id, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'shipping-methods'] });
      setMethodOpen(false);
      setEditingMethod(null);
      setFeedback({ tone: 'success', msg: t('commerce.marketing.shipping.methodSaved') });
    },
    onError: (err) => setMethodError(err instanceof Error ? err.message : t('commerce.marketing.shipping.methodSaveFailed')),
  });

  const deleteMethodMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteShippingMethod(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'shipping-methods'] });
      setDeleteMethodTarget(null);
      setFeedback({ tone: 'success', msg: t('commerce.marketing.shipping.methodDeleted') });
    },
    onError: (err) => {
      setDeleteMethodTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('common.errors.generic') });
    },
  });

  const zones = zonesQuery.data?.zones ?? [];
  const methods = methodsQuery.data?.methods ?? [];

  function openNewZone() {
    setEditingZone(null);
    setZName('');
    setZCountries('US');
    setZRegions('');
    setZPostals('');
    setZPriority('0');
    setZEnabled(true);
    setZoneError('');
    setZoneOpen(true);
  }

  function openEditZone(z: ShippingZone) {
    setEditingZone(z);
    setZName(z.name);
    setZCountries((z.countries ?? []).join(', '));
    setZRegions((z.regions ?? []).join(', '));
    setZPostals((z.postal_patterns ?? []).join(', '));
    setZPriority(String(z.priority));
    setZEnabled(z.enabled);
    setZoneError('');
    setZoneOpen(true);
  }

  function handleZoneSubmit(e: React.FormEvent) {
    e.preventDefault();
    setZoneError('');
    const countries = splitCsvUpper(zCountries);
    if (!zName.trim() || countries.length === 0) {
      setZoneError(t('commerce.marketing.shipping.zoneRequired'));
      return;
    }
    saveZoneMutation.mutate({
      id: editingZone?.id,
      payload: {
        name: zName.trim(),
        countries,
        regions: splitCsvUpper(zRegions),
        postal_patterns: splitCsvRaw(zPostals),
        priority: Number.parseInt(zPriority || '0', 10) || 0,
        enabled: zEnabled,
      },
    });
  }

  function openNewMethod(defaultZoneId?: string) {
    setEditingMethod(null);
    setMZoneId(defaultZoneId || zones[0]?.id || '');
    setMName('');
    setMDesc('');
    setMType('flat_rate');
    setMPrice('10.00');
    setMMinOrder('');
    setMBaseWeight('');
    setMPerKg('');
    setMSortOrder('0');
    setMEnabled(true);
    setMethodError('');
    setMethodOpen(true);
  }

  function openEditMethod(m: ShippingMethod) {
    setEditingMethod(m);
    setMZoneId(m.zone_id);
    setMName(m.name);
    setMDesc(m.description ?? '');
    setMType(m.method_type);
    setMPrice(m.price);
    setMMinOrder(m.conditions?.min_order_amount ?? '');
    setMBaseWeight(m.conditions?.base_weight_grams != null ? String(m.conditions.base_weight_grams) : '');
    setMPerKg(m.conditions?.per_kg_price ?? '');
    setMSortOrder(String(m.sort_order));
    setMEnabled(m.enabled);
    setMethodError('');
    setMethodOpen(true);
  }

  function handleMethodSubmit(e: React.FormEvent) {
    e.preventDefault();
    setMethodError('');
    if (!mName.trim() || !mZoneId) {
      setMethodError(t('commerce.marketing.shipping.methodRequired'));
      return;
    }
    const baseConditions: Record<string, unknown> = editingMethod?.conditions
      ? { ...(editingMethod.conditions as Record<string, unknown>) }
      : {};
    if (mMinOrder.trim()) {
      baseConditions.min_order_amount = mMinOrder.trim();
    } else {
      delete baseConditions.min_order_amount;
    }
    if (mType === 'weight_based') {
      if (mBaseWeight.trim()) {
        baseConditions.base_weight_grams = Number.parseInt(mBaseWeight, 10);
      } else {
        delete baseConditions.base_weight_grams;
      }
      if (mPerKg.trim()) {
        baseConditions.per_kg_price = mPerKg.trim();
      } else {
        delete baseConditions.per_kg_price;
      }
    }
    const conditions = baseConditions;

    if (editingMethod) {
      saveMethodMutation.mutate({
        id: editingMethod.id,
        payload: {
          name: mName.trim(),
          description: mDesc.trim(),
          price: mType === 'free' ? '0.00' : mPrice.trim() || '0.00',
          conditions,
          sort_order: Number.parseInt(mSortOrder || '0', 10) || 0,
          enabled: mEnabled,
        },
      });
    } else {
      saveMethodMutation.mutate({
        payload: {
          zone_id: mZoneId,
          name: mName.trim(),
          description: mDesc.trim(),
          method_type: mType,
          price: mType === 'free' ? '0.00' : mPrice.trim() || '0.00',
          conditions,
          sort_order: Number.parseInt(mSortOrder || '0', 10) || 0,
          enabled: mEnabled,
        },
      });
    }
  }

  const zoneById = new Map(zones.map((z) => [z.id, z]));

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('commerce.marketing.shipping.title')}
        description={t('commerce.marketing.shipping.subtitleFull')}
        actions={
          canManage ? (
            <div className="flex gap-2">
              <Button size="sm" variant="outline" onClick={openNewZone}>
                <Plus className="h-4 w-4" />
                {t('commerce.marketing.shipping.addZone')}
              </Button>
              <Button size="sm" disabled={zones.length === 0} onClick={() => openNewMethod()}>
                <Plus className="h-4 w-4" />
                {t('commerce.marketing.shipping.addMethodShort')}
              </Button>
            </div>
          ) : undefined
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Card>
        <CardHeader>
          <CardTitle>{t('commerce.marketing.shipping.weightPolicyTitle')}</CardTitle>
          <CardDescription>{t('commerce.marketing.shipping.weightPolicyDesc')}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          {settingsQuery.isError && (
            <InlineBanner
              tone="error"
              message={
                settingsQuery.error instanceof Error
                  ? t('commerce.marketing.shipping.policyErrorMsg', { msg: settingsQuery.error.message })
                  : t('commerce.marketing.shipping.policyErrorGeneric')
              }
            />
          )}
          <div className="flex flex-col sm:flex-row gap-4 sm:items-end">
          <div className="space-y-1.5 sm:w-56">
            <Label htmlFor="missing-weight-policy">{t('commerce.marketing.shipping.missingWeightBehavior')}</Label>
            <Select
              disabled={!canManage || settingsQuery.isLoading || settingsQuery.isError}
              value={missingPolicy}
              onValueChange={(v) => setMissingPolicy(v as 'zero' | 'default' | 'reject')}
            >
              <SelectTrigger id="missing-weight-policy">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="zero">{t('commerce.marketing.shipping.policyZero')}</SelectItem>
                <SelectItem value="default">{t('commerce.marketing.shipping.policyDefault')}</SelectItem>
                <SelectItem value="reject">{t('commerce.marketing.shipping.policyReject')}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          {missingPolicy === 'default' && (
            <div className="space-y-1.5 sm:w-44">
              <Label htmlFor="default-weight-grams">{t('commerce.marketing.shipping.fallbackWeight')}</Label>
              <Input
                id="default-weight-grams"
                type="number"
                min={0}
                disabled={!canManage || settingsQuery.isLoading || settingsQuery.isError}
                value={defaultWeight}
                onChange={(e) => setDefaultWeight(e.target.value)}
              />
            </div>
          )}
          {canManage && (
            <Button
              size="sm"
              disabled={settingsMutation.isPending || settingsQuery.isLoading || settingsQuery.isError}
              onClick={() => settingsMutation.mutate()}
            >
              {settingsMutation.isPending ? t('common.actions.saving') : t('commerce.marketing.shipping.savePolicy')}
            </Button>
          )}
          </div>
        </CardContent>
      </Card>

      <div className="space-y-3">
        <h2 className="text-sm font-semibold">{t('commerce.marketing.shipping.zonesHeading')}</h2>
        {zonesQuery.isLoading ? (
          <LoadingRows rows={3} />
        ) : zonesQuery.isError ? (
          <InlineBanner tone="error" message={zonesQuery.error instanceof Error ? zonesQuery.error.message : t('commerce.marketing.shipping.zonesLoadFailed')} />
        ) : zones.length === 0 ? (
          <EmptyState
            title={t('commerce.marketing.shipping.noZonesTitle')}
            description={t('commerce.marketing.shipping.noZonesDesc')}
          />
        ) : (
          <Card>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('commerce.marketing.shipping.colZone')}</TableHead>
                  <TableHead>{t('commerce.marketing.shipping.colCountries')}</TableHead>
                  <TableHead>{t('commerce.marketing.shipping.colRegionsPostal')}</TableHead>
                  <TableHead>{t('commerce.marketing.shipping.colPriority')}</TableHead>
                  <TableHead>{t('commerce.marketing.shipping.colStatus')}</TableHead>
                  {canManage && <TableHead className="text-end">{t('commerce.marketing.shipping.colActions')}</TableHead>}
                </TableRow>
              </TableHeader>
              <TableBody>
                {zones.map((z) => (
                  <TableRow key={z.id}>
                    <TableCell className="font-medium">{z.name}</TableCell>
                    <TableCell className="font-mono text-xs" dir="ltr">{(z.countries ?? []).join(', ')}</TableCell>
                    <TableCell className="text-xs text-muted-foreground">
                      {[...(z.regions ?? []), ...(z.postal_patterns ?? [])].join(', ') || t('commerce.marketing.shipping.allRegions')}
                    </TableCell>
                    <TableCell className="tabular-nums text-xs">{z.priority}</TableCell>
                    <TableCell>
                      <Badge variant={z.enabled ? 'success' : 'outline'}>
                        {z.enabled ? t('common.states.enabled') : t('common.states.disabled')}
                      </Badge>
                    </TableCell>
                    {canManage && (
                      <TableCell className="text-end">
                        <div className="inline-flex items-center gap-1">
                          <Button size="sm" variant="ghost" onClick={() => openEditZone(z)}>
                            {t('common.actions.edit')}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            aria-label={`${t('common.actions.delete')} ${z.name}`}
                            onClick={() => setDeleteZoneTarget(z)}
                          >
                            <Trash2 className="h-3.5 w-3.5 text-destructive" />
                          </Button>
                        </div>
                      </TableCell>
                    )}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Card>
        )}
      </div>

      <div className="space-y-3">
        <h2 className="text-sm font-semibold">{t('commerce.marketing.shipping.methodsHeading')}</h2>
        {methodsQuery.isLoading ? (
          <LoadingRows rows={3} />
        ) : methodsQuery.isError ? (
          <InlineBanner
            tone="error"
            message={methodsQuery.error instanceof Error ? methodsQuery.error.message : t('commerce.marketing.shipping.methodsLoadFailed')}
          />
        ) : methods.length === 0 ? (
          <EmptyState
            title={t('commerce.marketing.shipping.noMethodsTitle')}
            description={t('commerce.marketing.shipping.noMethodsDesc')}
          />
        ) : (
          <Card>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('commerce.marketing.shipping.colMethod')}</TableHead>
                  <TableHead>{t('commerce.marketing.shipping.colZone')}</TableHead>
                  <TableHead>{t('commerce.marketing.shipping.colType')}</TableHead>
                  <TableHead className="text-end">{t('commerce.marketing.shipping.colBasePrice')}</TableHead>
                  <TableHead>{t('commerce.marketing.shipping.colStatus')}</TableHead>
                  {canManage && <TableHead className="text-end">{t('commerce.marketing.shipping.colActions')}</TableHead>}
                </TableRow>
              </TableHeader>
              <TableBody>
                {methods.map((m) => (
                  <TableRow key={m.id}>
                    <TableCell>
                      <div className="font-medium">{m.name}</div>
                      {m.description && <div className="text-xs text-muted-foreground">{m.description}</div>}
                    </TableCell>
                    <TableCell className="text-xs">{zoneById.get(m.zone_id)?.name ?? m.zone_id}</TableCell>
                    <TableCell className="text-xs font-mono" dir="ltr">{m.method_type}</TableCell>
                    <TableCell className="text-end tabular-nums">
                      {formatMoney(m.price, m.currency_code || store.currency_code)}
                    </TableCell>
                    <TableCell>
                      <Badge variant={m.enabled ? 'success' : 'outline'}>
                        {m.enabled ? t('common.states.enabled') : t('common.states.disabled')}
                      </Badge>
                    </TableCell>
                    {canManage && (
                      <TableCell className="text-end">
                        <div className="inline-flex items-center gap-1">
                          <Button size="sm" variant="ghost" onClick={() => openEditMethod(m)}>
                            {t('common.actions.edit')}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            aria-label={`${t('common.actions.delete')} ${m.name}`}
                            onClick={() => setDeleteMethodTarget(m)}
                          >
                            <Trash2 className="h-3.5 w-3.5 text-destructive" />
                          </Button>
                        </div>
                      </TableCell>
                    )}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Card>
        )}
      </div>

      <Dialog open={zoneOpen} onOpenChange={setZoneOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>
              {editingZone
                ? t('commerce.marketing.shipping.editTitle', { name: editingZone.name })
                : t('commerce.marketing.shipping.newZoneTitle')}
            </DialogTitle>
            <DialogDescription>{t('commerce.marketing.shipping.zoneDialogDesc')}</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleZoneSubmit} className="space-y-4">
            {zoneError && <InlineBanner tone="error" message={zoneError} />}
            <div className="space-y-1.5">
              <Label htmlFor="zone-name">{t('commerce.marketing.shipping.zoneName')}</Label>
              <Input id="zone-name" value={zName} onChange={(e) => setZName(e.target.value)} required />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="zone-countries">{t('commerce.marketing.shipping.isoCountriesLabel')}</Label>
              <Input
                id="zone-countries"
                dir="ltr"
                className="font-mono text-xs uppercase"
                value={zCountries}
                onChange={(e) => setZCountries(e.target.value)}
                placeholder="TN, FR"
                required
              />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="zone-regions">{t('commerce.marketing.shipping.regionsOptional')}</Label>
                <Input
                  id="zone-regions"
                  dir="ltr"
                  className="font-mono text-xs uppercase"
                  value={zRegions}
                  onChange={(e) => setZRegions(e.target.value)}
                  placeholder="TUN, SFX"
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="zone-postals">{t('commerce.marketing.shipping.postalPatterns')}</Label>
                <Input
                  id="zone-postals"
                  dir="ltr"
                  className="font-mono text-xs"
                  value={zPostals}
                  onChange={(e) => setZPostals(e.target.value)}
                  placeholder="100*, 3000"
                />
              </div>
            </div>
            <div className="flex items-center justify-between gap-4">
              <div className="space-y-1.5 w-28">
                <Label htmlFor="zone-prio">{t('commerce.marketing.shipping.priority')}</Label>
                <Input id="zone-prio" type="number" value={zPriority} onChange={(e) => setZPriority(e.target.value)} />
              </div>
              <label className="flex items-center gap-2 text-sm cursor-pointer pt-5">
                <Switch checked={zEnabled} onCheckedChange={setZEnabled} />
                {t('common.states.enabled')}
              </label>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setZoneOpen(false)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={saveZoneMutation.isPending}>
                {saveZoneMutation.isPending ? t('common.actions.saving') : t('commerce.marketing.shipping.saveZone')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={methodOpen} onOpenChange={setMethodOpen}>
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>
              {editingMethod
                ? t('commerce.marketing.shipping.editTitle', { name: editingMethod.name })
                : t('commerce.marketing.shipping.newMethodTitle')}
            </DialogTitle>
          </DialogHeader>
          <form onSubmit={handleMethodSubmit} className="space-y-4">
            {methodError && <InlineBanner tone="error" message={methodError} />}

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="m-zone">{t('commerce.marketing.shipping.colZone')}</Label>
                <Select disabled={Boolean(editingMethod)} value={mZoneId} onValueChange={setMZoneId}>
                  <SelectTrigger id="m-zone">
                    <SelectValue placeholder={t('commerce.marketing.shipping.selectZone')} />
                  </SelectTrigger>
                  <SelectContent>
                    {zones.map((z) => (
                      <SelectItem key={z.id} value={z.id}>
                        {z.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="m-type">{t('commerce.marketing.shipping.methodType')}</Label>
                <Select
                  disabled={Boolean(editingMethod)}
                  value={mType}
                  onValueChange={(v) => setMType(v as typeof mType)}
                >
                  <SelectTrigger id="m-type">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="flat_rate">{t('commerce.marketing.shipping.flatRate')}</SelectItem>
                    <SelectItem value="free">{t('commerce.marketing.shipping.freeShipping')}</SelectItem>
                    <SelectItem value="weight_based">{t('commerce.marketing.shipping.weightBased')}</SelectItem>
                    <SelectItem value="min_order_free">{t('commerce.marketing.shipping.minOrderFree')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="m-name">{t('commerce.marketing.shipping.methodName')}</Label>
                <Input id="m-name" value={mName} onChange={(e) => setMName(e.target.value)} required />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="m-price">{t('commerce.marketing.shipping.basePriceWithCurrency', { currency: store.currency_code })}</Label>
                <Input
                  id="m-price"
                  dir="ltr"
                  disabled={mType === 'free'}
                  value={mType === 'free' ? '0.00' : mPrice}
                  onChange={(e) => setMPrice(e.target.value)}
                />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="m-desc">{t('commerce.marketing.shipping.customerDescOptional')}</Label>
              <Input id="m-desc" value={mDesc} onChange={(e) => setMDesc(e.target.value)} />
            </div>

            {mType === 'min_order_free' && (
              <div className="space-y-1.5">
                <Label htmlFor="m-min-order">{t('commerce.marketing.shipping.freeAboveSubtotal', { currency: store.currency_code })}</Label>
                <Input
                  id="m-min-order"
                  dir="ltr"
                  value={mMinOrder}
                  onChange={(e) => setMMinOrder(e.target.value)}
                  placeholder="100.00"
                />
              </div>
            )}

            {mType === 'weight_based' && (
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label htmlFor="m-base-w">{t('commerce.marketing.shipping.includedBaseGrams')}</Label>
                  <Input
                    id="m-base-w"
                    type="number"
                    min={0}
                    value={mBaseWeight}
                    onChange={(e) => setMBaseWeight(e.target.value)}
                    placeholder="500"
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="m-per-kg">{t('commerce.marketing.shipping.pricePerExtraKg')}</Label>
                  <Input id="m-per-kg" dir="ltr" value={mPerKg} onChange={(e) => setMPerKg(e.target.value)} placeholder="4.50" />
                </div>
              </div>
            )}

            <div className="flex items-center justify-between">
              <div className="space-y-1.5 w-28">
                <Label htmlFor="m-sort">{t('commerce.marketing.shipping.sortOrder')}</Label>
                <Input id="m-sort" type="number" value={mSortOrder} onChange={(e) => setMSortOrder(e.target.value)} />
              </div>
              <label className="flex items-center gap-2 text-sm cursor-pointer pt-5">
                <Switch checked={mEnabled} onCheckedChange={setMEnabled} />
                {t('common.states.enabled')}
              </label>
            </div>

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setMethodOpen(false)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={saveMethodMutation.isPending}>
                {saveMethodMutation.isPending ? t('common.actions.saving') : t('commerce.marketing.shipping.saveMethod')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(deleteZoneTarget)}
        onOpenChange={(open) => !open && setDeleteZoneTarget(null)}
        title={t('commerce.marketing.shipping.deleteZoneTitle', { name: deleteZoneTarget?.name ?? '' })}
        description={t('commerce.marketing.shipping.deleteZoneDesc')}
        confirmLabel={t('commerce.marketing.shipping.deleteZoneBtn')}
        busy={deleteZoneMutation.isPending}
        onConfirm={() => deleteZoneTarget && deleteZoneMutation.mutate(deleteZoneTarget.id)}
      />

      <ConfirmActionDialog
        open={Boolean(deleteMethodTarget)}
        onOpenChange={(open) => !open && setDeleteMethodTarget(null)}
        title={t('commerce.marketing.shipping.deleteMethodTitle', { name: deleteMethodTarget?.name ?? '' })}
        description={t('commerce.marketing.shipping.deleteMethodDesc')}
        confirmLabel={t('commerce.marketing.shipping.deleteMethodBtn')}
        busy={deleteMethodMutation.isPending}
        onConfirm={() => deleteMethodTarget && deleteMethodMutation.mutate(deleteMethodTarget.id)}
      />
    </div>
  );
}
