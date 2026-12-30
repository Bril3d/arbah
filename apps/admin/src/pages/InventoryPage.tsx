import React, { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { SlidersHorizontal } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import type { InventoryItem } from '@/lib/types';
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
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { EmptyState, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';

const LOW_STOCK_THRESHOLD = 5;

export function InventoryPage() {
  const { store, canManage, canOperate } = useStoreSession();
  const { t, formatDateTime } = useI18n();
  const qc = useQueryClient();

  const [search, setSearch] = useState('');
  const [selectedProductId, setSelectedProductId] = useState<string>('');
  const [adjustTarget, setAdjustTarget] = useState<InventoryItem | null>(null);
  const [delta, setDelta] = useState('0');
  const [reason, setReason] = useState('');
  const [adjustError, setAdjustError] = useState('');
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const productsQuery = useQuery({
    queryKey: ['store', store.id, 'inventory-products', search],
    queryFn: () => adminApi.listProducts(store.id, { page: 1, limit: 50, q: search.trim() || undefined }),
  });

  const products = productsQuery.data?.products ?? [];

  useEffect(() => {
    const first = products[0];
    if (!selectedProductId && first) {
      setSelectedProductId(first.id);
    }
  }, [products, selectedProductId]);

  const selectedProduct = products.find((p) => p.id === selectedProductId) ?? null;

  const invQuery = useQuery({
    queryKey: ['store', store.id, 'inventory', selectedProductId],
    queryFn: () => adminApi.getInventory(store.id, selectedProductId),
    enabled: Boolean(selectedProductId),
  });

  const movementsQuery = useQuery({
    queryKey: ['store', store.id, 'inventory-movements', selectedProductId],
    queryFn: () => adminApi.listInventoryMovements(store.id, selectedProductId, 1, 25),
    enabled: Boolean(selectedProductId),
  });

  const toggleConfigMutation = useMutation({
    mutationFn: (payload: { variant_id?: string | null; track_inventory?: boolean; allow_negative?: boolean }) =>
      adminApi.updateInventoryConfig(store.id, selectedProductId, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'inventory', selectedProductId] });
      setFeedback({ tone: 'success', msg: t('commerce.catalog.inventory.policyUpdated') });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: localizeApiError(err, t, 'commerce.catalog.inventory.updateFailed') }),
  });

  const adjustMutation = useMutation({
    mutationFn: (payload: { variant_id?: string | null; delta: number; reason: string }) =>
      adminApi.adjustInventory(store.id, selectedProductId, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'inventory', selectedProductId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'inventory-movements', selectedProductId] });
      setAdjustTarget(null);
      setFeedback({ tone: 'success', msg: t('commerce.catalog.inventory.adjustmentRecorded') });
    },
    onError: (err) => setAdjustError(localizeApiError(err, t, 'commerce.catalog.inventory.adjustmentFailed')),
  });

  function openAdjust(item: InventoryItem) {
    setAdjustTarget(item);
    setDelta('0');
    setReason('');
    setAdjustError('');
  }

  function handleAdjustSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!adjustTarget) return;
    setAdjustError('');
    const numDelta = Number.parseInt(delta, 10);
    if (!Number.isFinite(numDelta) || numDelta === 0) {
      setAdjustError(t('commerce.catalog.inventory.deltaInvalid'));
      return;
    }
    if (!reason.trim()) {
      setAdjustError(t('commerce.catalog.inventory.reasonRequired'));
      return;
    }
    adjustMutation.mutate({
      variant_id: adjustTarget.variant_id ?? undefined,
      delta: numDelta,
      reason: reason.trim(),
    });
  }

  const items = invQuery.data?.items ?? [];
  const movements = movementsQuery.data?.movements ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('commerce.catalog.inventory.title')}
        description={t('commerce.catalog.inventory.subtitle')}
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
        <Card className="lg:col-span-4">
          <CardHeader>
            <CardTitle>{t('commerce.catalog.inventory.catalogItems')}</CardTitle>
            <CardDescription>{t('commerce.catalog.inventory.catalogItemsDesc')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t('commerce.catalog.inventory.filterPlaceholder')}
              aria-label={t('commerce.catalog.inventory.filterAria')}
            />
            {productsQuery.isLoading ? (
              <LoadingRows rows={4} />
            ) : products.length === 0 ? (
              <p className="text-xs text-muted-foreground py-4">{t('commerce.catalog.inventory.noProductsFound')}</p>
            ) : (
              <div className="divide-y divide-border border border-border rounded-md max-h-[420px] overflow-y-auto">
                {products.map((p) => {
                  const active = p.id === selectedProductId;
                  return (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => setSelectedProductId(p.id)}
                      className={`w-full text-start px-3 py-2.5 text-sm transition-colors flex items-center justify-between gap-2 ${
                        active ? 'bg-primary text-primary-foreground font-medium' : 'hover:bg-muted'
                      }`}
                    >
                      <span className="truncate">{p.name}</span>
                      <span
                        className={`text-[11px] font-mono shrink-0 ${
                          active ? 'text-primary-foreground/80' : 'text-muted-foreground'
                        }`}
                      >
                        {t(`commerce.catalog.products.types.${p.product_type}`)}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}
          </CardContent>
        </Card>

        <div className="lg:col-span-8 space-y-6">
          {!selectedProductId ? (
            <EmptyState
              title={t('commerce.catalog.inventory.selectProductTitle')}
              description={t('commerce.catalog.inventory.selectProductDesc')}
            />
          ) : (
            <>
              <Card>
                <CardHeader>
                  <CardTitle>{selectedProduct?.name ?? t('commerce.catalog.inventory.stockLevelsTitle')}</CardTitle>
                  <CardDescription>{t('commerce.catalog.inventory.stockLevelsDesc')}</CardDescription>
                </CardHeader>
                <CardContent className="p-0">
                  {invQuery.isLoading ? (
                    <div className="p-4">
                      <LoadingRows rows={3} />
                    </div>
                  ) : invQuery.isError ? (
                    <div className="p-4">
                      <InlineBanner
                        tone="error"
                        message={localizeApiError(invQuery.error, t, 'commerce.catalog.inventory.loadFailed')}
                      />
                    </div>
                  ) : items.length === 0 ? (
                    <div className="p-6 text-sm text-muted-foreground">
                      {t('commerce.catalog.inventory.noRows')}
                    </div>
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{t('commerce.catalog.inventory.colSkuScope')}</TableHead>
                          <TableHead className="text-end">{t('commerce.catalog.inventory.onHand')}</TableHead>
                          <TableHead className="text-end">{t('commerce.catalog.inventory.reserved')}</TableHead>
                          <TableHead className="text-end">{t('commerce.catalog.inventory.available')}</TableHead>
                          <TableHead>{t('commerce.catalog.inventory.colTrack')}</TableHead>
                          <TableHead>{t('commerce.catalog.inventory.colBackorder')}</TableHead>
                          {canOperate && <TableHead className="text-end">{t('commerce.catalog.inventory.colAdjust')}</TableHead>}
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {items.map((item) => {
                          const low = item.track_inventory && item.available_quantity <= LOW_STOCK_THRESHOLD;
                          return (
                            <TableRow key={item.id}>
                              <TableCell className="font-mono text-xs">
                                <div>
                                  <bdi dir="ltr">
                                    {item.variant_sku || selectedProduct?.sku || t('commerce.catalog.inventory.simpleItem')}
                                  </bdi>
                                </div>
                                {low && (
                                  <Badge variant="warning" className="mt-1 font-sans">
                                    {t('commerce.catalog.inventory.lowStockBadge')}
                                  </Badge>
                                )}
                              </TableCell>
                              <TableCell className="text-end tabular-nums">{item.stock_quantity}</TableCell>
                              <TableCell className="text-end tabular-nums text-muted-foreground">
                                {item.reserved_quantity}
                              </TableCell>
                              <TableCell className="text-end tabular-nums font-semibold">
                                {item.available_quantity}
                              </TableCell>
                              <TableCell>
                                <Switch
                                  aria-label={t('commerce.catalog.inventory.trackAria', { name: item.variant_sku || 'item' })}
                                  disabled={!canManage || toggleConfigMutation.isPending}
                                  checked={item.track_inventory}
                                  onCheckedChange={(checked) =>
                                    toggleConfigMutation.mutate({
                                      variant_id: item.variant_id ?? undefined,
                                      track_inventory: checked,
                                    })
                                  }
                                />
                              </TableCell>
                              <TableCell>
                                <Switch
                                  aria-label={t('commerce.catalog.inventory.allowNegativeAria', { name: item.variant_sku || 'item' })}
                                  disabled={!canManage || toggleConfigMutation.isPending}
                                  checked={item.allow_negative}
                                  onCheckedChange={(checked) =>
                                    toggleConfigMutation.mutate({
                                      variant_id: item.variant_id ?? undefined,
                                      allow_negative: checked,
                                    })
                                  }
                                />
                              </TableCell>
                              {canOperate && (
                                <TableCell className="text-end">
                                  <Button size="sm" variant="outline" onClick={() => openAdjust(item)}>
                                    <SlidersHorizontal className="h-3.5 w-3.5" />
                                    {t('commerce.catalog.inventory.adjustBtn')}
                                  </Button>
                                </TableCell>
                              )}
                            </TableRow>
                          );
                        })}
                      </TableBody>
                    </Table>
                  )}
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle>{t('commerce.catalog.inventory.movementHistory')}</CardTitle>
                  <CardDescription>{t('commerce.catalog.inventory.movementsDesc')}</CardDescription>
                </CardHeader>
                <CardContent className="p-0">
                  {movementsQuery.isLoading ? (
                    <div className="p-4">
                      <LoadingRows rows={3} />
                    </div>
                  ) : movements.length === 0 ? (
                    <div className="p-6 text-sm text-muted-foreground">{t('commerce.catalog.inventory.noMovements')}</div>
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{t('commerce.catalog.inventory.colWhen')}</TableHead>
                          <TableHead>{t('commerce.catalog.inventory.colType')}</TableHead>
                          <TableHead className="text-end">{t('commerce.catalog.inventory.colDelta')}</TableHead>
                          <TableHead className="text-end">{t('commerce.catalog.inventory.colBeforeAfter')}</TableHead>
                          <TableHead>{t('commerce.catalog.inventory.reason')}</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {movements.map((mv) => (
                          <TableRow key={mv.id}>
                            <TableCell className="text-xs text-muted-foreground tabular-nums">
                              {formatDateTime(mv.created_at, store.time_zone)}
                            </TableCell>
                            <TableCell>
                              <Badge variant="outline">{mv.movement_type}</Badge>
                            </TableCell>
                            <TableCell
                              className={`text-end font-mono text-xs font-semibold tabular-nums ${
                                mv.delta > 0 ? 'text-success' : 'text-destructive'
                              }`}
                            >
                              <bdi dir="ltr">{mv.delta > 0 ? `+${mv.delta}` : mv.delta}</bdi>
                            </TableCell>
                            <TableCell className="text-end font-mono text-xs tabular-nums text-muted-foreground">
                              <bdi dir="ltr">{mv.quantity_before} → {mv.quantity_after}</bdi>
                            </TableCell>
                            <TableCell className="text-xs">{mv.reason || '—'}</TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  )}
                </CardContent>
              </Card>
            </>
          )}
        </div>
      </div>

      <Dialog open={Boolean(adjustTarget)} onOpenChange={(open) => !open && setAdjustTarget(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{t('commerce.catalog.inventory.adjustStock')}</DialogTitle>
            <DialogDescription>
              {t('commerce.catalog.inventory.dialogDesc', {
                name: adjustTarget?.variant_sku || selectedProduct?.name || '',
                stock: adjustTarget?.stock_quantity ?? 0,
              })}
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleAdjustSubmit} className="space-y-4">
            {adjustError && <InlineBanner tone="error" message={adjustError} />}
            <div className="space-y-1.5">
              <Label htmlFor="adj-delta">{t('commerce.catalog.inventory.deltaLabel')}</Label>
              <Input
                id="adj-delta"
                type="number"
                dir="ltr"
                value={delta}
                onChange={(e) => setDelta(e.target.value)}
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="adj-reason">{t('commerce.catalog.inventory.reason')}</Label>
              <Input
                id="adj-reason"
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                placeholder={t('commerce.catalog.inventory.reasonPlaceholder')}
                required
              />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setAdjustTarget(null)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={adjustMutation.isPending}>
                {adjustMutation.isPending ? t('common.actions.saving') : t('commerce.catalog.inventory.recordAdjustment')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
