import React, { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { SlidersHorizontal } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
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
  const { t } = useI18n();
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
      setFeedback({ tone: 'success', msg: 'Inventory policy updated.' });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Update failed.' }),
  });

  const adjustMutation = useMutation({
    mutationFn: (payload: { variant_id?: string | null; delta: number; reason: string }) =>
      adminApi.adjustInventory(store.id, selectedProductId, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'inventory', selectedProductId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'inventory-movements', selectedProductId] });
      setAdjustTarget(null);
      setFeedback({ tone: 'success', msg: 'Stock adjustment recorded.' });
    },
    onError: (err) => setAdjustError(err instanceof Error ? err.message : 'Adjustment failed.'),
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
      setAdjustError('Enter a non-zero integer delta (positive to add, negative to deduct).');
      return;
    }
    if (!reason.trim()) {
      setAdjustError('A reason is required for the inventory audit trail.');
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
            <CardTitle>Catalog items</CardTitle>
            <CardDescription>Select a product to inspect stock and movements.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Filter products"
              aria-label="Filter products for inventory"
            />
            {productsQuery.isLoading ? (
              <LoadingRows rows={4} />
            ) : products.length === 0 ? (
              <p className="text-xs text-muted-foreground py-4">No products found.</p>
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
                        {p.product_type}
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
              title="Select a product"
              description="Choose a product on the left to adjust stock levels or inspect movement history."
            />
          ) : (
            <>
              <Card>
                <CardHeader>
                  <CardTitle>{selectedProduct?.name ?? 'Stock levels'}</CardTitle>
                  <CardDescription>
                    Available quantity equals stock minus active order reservations.
                  </CardDescription>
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
                        message={invQuery.error instanceof Error ? invQuery.error.message : 'Unable to load stock.'}
                      />
                    </div>
                  ) : items.length === 0 ? (
                    <div className="p-6 text-sm text-muted-foreground">
                      No inventory rows found. Add variants first for variable products.
                    </div>
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>SKU / Scope</TableHead>
                          <TableHead className="text-end">On hand</TableHead>
                          <TableHead className="text-end">Reserved</TableHead>
                          <TableHead className="text-end">Available</TableHead>
                          <TableHead>Track</TableHead>
                          <TableHead>Backorder</TableHead>
                          {canOperate && <TableHead className="text-end">Adjust</TableHead>}
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {items.map((item) => {
                          const low = item.track_inventory && item.available_quantity <= LOW_STOCK_THRESHOLD;
                          return (
                            <TableRow key={item.id}>
                              <TableCell className="font-mono text-xs">
                                <div>{item.variant_sku || selectedProduct?.sku || 'Simple item'}</div>
                                {low && (
                                  <Badge variant="warning" className="mt-1 font-sans">
                                    Low stock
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
                                  aria-label={`Track inventory for ${item.variant_sku || 'item'}`}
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
                                  aria-label={`Allow negative inventory for ${item.variant_sku || 'item'}`}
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
                                    Adjust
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
                  <CardTitle>Movement history</CardTitle>
                  <CardDescription>Immutable audit log of restocks, counts, reservations, and releases.</CardDescription>
                </CardHeader>
                <CardContent className="p-0">
                  {movementsQuery.isLoading ? (
                    <div className="p-4">
                      <LoadingRows rows={3} />
                    </div>
                  ) : movements.length === 0 ? (
                    <div className="p-6 text-sm text-muted-foreground">No inventory movements recorded yet.</div>
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>When</TableHead>
                          <TableHead>Type</TableHead>
                          <TableHead className="text-end">Delta</TableHead>
                          <TableHead className="text-end">Before → After</TableHead>
                          <TableHead>Reason</TableHead>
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
                              {mv.delta > 0 ? `+${mv.delta}` : mv.delta}
                            </TableCell>
                            <TableCell className="text-end font-mono text-xs tabular-nums text-muted-foreground">
                              {mv.quantity_before} → {mv.quantity_after}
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
            <DialogTitle>Adjust stock</DialogTitle>
            <DialogDescription>
              {adjustTarget?.variant_sku || selectedProduct?.name} — current stock: {adjustTarget?.stock_quantity ?? 0}
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleAdjustSubmit} className="space-y-4">
            {adjustError && <InlineBanner tone="error" message={adjustError} />}
            <div className="space-y-1.5">
              <Label htmlFor="adj-delta">Quantity delta (e.g. 20 or -5)</Label>
              <Input
                id="adj-delta"
                type="number"
                value={delta}
                onChange={(e) => setDelta(e.target.value)}
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="adj-reason">Reason</Label>
              <Input
                id="adj-reason"
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                placeholder="Supplier shipment #402 / Damaged count"
                required
              />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setAdjustTarget(null)}>
                Cancel
              </Button>
              <Button type="submit" disabled={adjustMutation.isPending}>
                {adjustMutation.isPending ? 'Saving…' : 'Record adjustment'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
