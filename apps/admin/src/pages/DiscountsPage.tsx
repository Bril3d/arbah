import React, { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Trash2 } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import type { Discount } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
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

function toLocalDatetimeInput(iso?: string | null): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function DiscountsPage() {
  const { store, canManage } = useStoreSession();
  const { t, formatMoney, formatDateTime } = useI18n();
  const qc = useQueryClient();

  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<Discount | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Discount | null>(null);

  const [isAutomatic, setIsAutomatic] = useState(false);
  const [code, setCode] = useState('');
  const [description, setDescription] = useState('');
  const [discountType, setDiscountType] = useState<'percentage' | 'fixed_amount' | 'free_shipping'>('percentage');
  const [value, setValue] = useState('10');
  const [minOrder, setMinOrder] = useState('');
  const [maxDiscount, setMaxDiscount] = useState('');
  const [usageLimit, setUsageLimit] = useState('');
  const [perCustomerLimit, setPerCustomerLimit] = useState('');
  const [startsAt, setStartsAt] = useState('');
  const [expiresAt, setExpiresAt] = useState('');
  const [stackable, setStackable] = useState(false);
  const [isActive, setIsActive] = useState(true);
  const [eligibleCategoryIds, setEligibleCategoryIds] = useState<string[]>([]);
  const [formError, setFormError] = useState('');

  const discountsQuery = useQuery({
    queryKey: ['store', store.id, 'discounts'],
    queryFn: () => adminApi.listDiscounts(store.id),
  });
  const categoriesQuery = useQuery({
    queryKey: ['store', store.id, 'categories'],
    queryFn: () => adminApi.listCategories(store.id),
  });

  const saveMutation = useMutation({
    mutationFn: ({ id, payload }: { id?: string; payload: Record<string, unknown> }) =>
      id ? adminApi.updateDiscount(store.id, id, payload) : adminApi.createDiscount(store.id, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'discounts'] });
      setDialogOpen(false);
      setEditing(null);
      setFeedback({ tone: 'success', msg: t('commerce.marketing.discounts.savedToast') });
    },
    onError: (err) => setFormError(err instanceof Error ? err.message : t('commerce.marketing.discounts.saveFailed')),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteDiscount(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'discounts'] });
      setDeleteTarget(null);
      setFeedback({ tone: 'success', msg: t('commerce.marketing.discounts.deletedToast') });
    },
    onError: (err) => {
      setDeleteTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('commerce.marketing.discounts.deleteFailed') });
    },
  });

  function openCreate() {
    setEditing(null);
    setIsAutomatic(false);
    setCode('');
    setDescription('');
    setDiscountType('percentage');
    setValue('15');
    setMinOrder('');
    setMaxDiscount('');
    setUsageLimit('');
    setPerCustomerLimit('');
    setStartsAt('');
    setExpiresAt('');
    setStackable(false);
    setIsActive(true);
    setEligibleCategoryIds([]);
    setFormError('');
    setDialogOpen(true);
  }

  function openEdit(d: Discount) {
    setEditing(d);
    setIsAutomatic(d.is_automatic);
    setCode(d.code ?? '');
    setDescription(d.description);
    setDiscountType(d.discount_type);
    setValue(d.value);
    setMinOrder(d.min_order_amount ?? '');
    setMaxDiscount(d.max_discount_amount ?? '');
    setUsageLimit(d.usage_limit != null ? String(d.usage_limit) : '');
    setPerCustomerLimit(d.per_customer_limit != null ? String(d.per_customer_limit) : '');
    setStartsAt(toLocalDatetimeInput(d.starts_at));
    setExpiresAt(toLocalDatetimeInput(d.expires_at));
    setStackable(d.stackable);
    setIsActive(d.is_active);
    setEligibleCategoryIds(d.eligible_category_ids ?? []);
    setFormError('');
    setDialogOpen(true);
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError('');

    if (!editing && !isAutomatic && !code.trim()) {
      setFormError(t('commerce.marketing.discounts.codeRequired'));
      return;
    }

    if (editing) {
      const payload: Record<string, unknown> = {
        description: description.trim(),
        value: discountType === 'free_shipping' ? '0' : value.trim(),
        stackable,
        is_active: isActive,
        eligible_category_ids: eligibleCategoryIds,
      };
      if (minOrder.trim()) payload.min_order_amount = minOrder.trim();
      else payload.clear_min_order_amount = true;

      if (maxDiscount.trim()) payload.max_discount_amount = maxDiscount.trim();
      else payload.clear_max_discount_amount = true;

      if (usageLimit.trim()) payload.usage_limit = Number.parseInt(usageLimit, 10);
      else payload.clear_usage_limit = true;

      if (perCustomerLimit.trim()) payload.per_customer_limit = Number.parseInt(perCustomerLimit, 10);
      else payload.clear_per_customer_limit = true;

      if (startsAt) payload.starts_at = new Date(startsAt).toISOString();
      else payload.clear_starts_at = true;

      if (expiresAt) payload.expires_at = new Date(expiresAt).toISOString();
      else payload.clear_expires_at = true;

      saveMutation.mutate({ id: editing.id, payload });
    } else {
      const payload: Record<string, unknown> = {
        is_automatic: isAutomatic,
        code: isAutomatic ? null : code.trim().toUpperCase(),
        description: description.trim(),
        discount_type: discountType,
        value: discountType === 'free_shipping' ? '0' : value.trim(),
        stackable,
        is_active: isActive,
        eligible_category_ids: eligibleCategoryIds,
      };
      if (minOrder.trim()) payload.min_order_amount = minOrder.trim();
      if (maxDiscount.trim()) payload.max_discount_amount = maxDiscount.trim();
      if (usageLimit.trim()) payload.usage_limit = Number.parseInt(usageLimit, 10);
      if (perCustomerLimit.trim()) payload.per_customer_limit = Number.parseInt(perCustomerLimit, 10);
      if (startsAt) payload.starts_at = new Date(startsAt).toISOString();
      if (expiresAt) payload.expires_at = new Date(expiresAt).toISOString();

      saveMutation.mutate({ payload });
    }
  }

  const discounts = discountsQuery.data?.discounts ?? [];
  const categories = categoriesQuery.data?.categories ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('commerce.marketing.discounts.title')}
        description={t('commerce.marketing.discounts.subtitleFull')}
        actions={
          canManage ? (
            <Button size="sm" onClick={openCreate}>
              <Plus className="h-4 w-4" />
              {t('commerce.marketing.discounts.newDiscount')}
            </Button>
          ) : undefined
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      {discountsQuery.isLoading ? (
        <LoadingRows rows={4} />
      ) : discountsQuery.isError ? (
        <InlineBanner
          tone="error"
          message={discountsQuery.error instanceof Error ? discountsQuery.error.message : t('commerce.marketing.discounts.loadFailed')}
        />
      ) : discounts.length === 0 ? (
        <EmptyState
          title={t('commerce.marketing.discounts.emptyTitle')}
          description={t('commerce.marketing.discounts.emptyDesc')}
          action={
            canManage ? (
              <Button size="sm" onClick={openCreate}>
                <Plus className="h-4 w-4" />
                {t('commerce.marketing.discounts.createDiscount')}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('commerce.marketing.discounts.colCodeRule')}</TableHead>
                <TableHead>{t('commerce.marketing.discounts.colValue')}</TableHead>
                <TableHead>{t('commerce.marketing.discounts.colMinimum')}</TableHead>
                <TableHead>{t('commerce.marketing.discounts.colUsage')}</TableHead>
                <TableHead>{t('commerce.marketing.discounts.colWindow')}</TableHead>
                <TableHead>{t('commerce.marketing.discounts.colStatus')}</TableHead>
                {canManage && <TableHead className="text-end">{t('commerce.marketing.discounts.colActions')}</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {discounts.map((d) => {
                const expired = Boolean(d.expires_at && new Date(d.expires_at).getTime() < Date.now());
                return (
                  <TableRow key={d.id}>
                    <TableCell>
                      <div className="font-mono text-xs font-semibold">
                        {d.is_automatic ? t('commerce.marketing.discounts.automaticBadge') : <bdi dir="ltr">{d.code}</bdi>}
                      </div>
                      {d.description && <div className="text-xs text-muted-foreground">{d.description}</div>}
                    </TableCell>
                    <TableCell className="text-sm tabular-nums">
                      {d.discount_type === 'percentage'
                        ? `${d.value}%`
                        : d.discount_type === 'free_shipping'
                          ? t('commerce.marketing.discounts.freeShipping')
                          : formatMoney(d.value, d.currency_code || store.currency_code)}
                    </TableCell>
                    <TableCell className="text-xs tabular-nums text-muted-foreground">
                      {d.min_order_amount
                        ? formatMoney(d.min_order_amount, store.currency_code)
                        : t('commerce.marketing.discounts.noMinimum')}
                    </TableCell>
                    <TableCell className="text-xs tabular-nums">
                      {d.usage_count}
                      {d.usage_limit != null ? ` / ${d.usage_limit}` : ''}
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">
                      {d.expires_at
                        ? t('commerce.marketing.discounts.endsAtLabel', { date: formatDateTime(d.expires_at, store.time_zone) })
                        : t('commerce.marketing.discounts.noExpiry')}
                    </TableCell>
                    <TableCell>
                      <Badge variant={!d.is_active ? 'outline' : expired ? 'warning' : 'success'}>
                        {!d.is_active ? t('common.states.inactive') : expired ? t('commerce.marketing.discounts.expired') : t('common.states.active')}
                      </Badge>
                    </TableCell>
                    {canManage && (
                      <TableCell className="text-end">
                        <div className="inline-flex items-center gap-1">
                          <Button size="sm" variant="ghost" onClick={() => openEdit(d)}>
                            {t('common.actions.edit')}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            aria-label={`${t('common.actions.delete')} ${d.code ?? d.description}`}
                            onClick={() => setDeleteTarget(d)}
                          >
                            <Trash2 className="h-3.5 w-3.5 text-destructive" />
                          </Button>
                        </div>
                      </TableCell>
                    )}
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </Card>
      )}

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-lg max-h-[90vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>
              {editing
                ? t('commerce.marketing.discounts.editTitle', { name: editing.code ?? t('commerce.marketing.discounts.automaticFallback') })
                : t('commerce.marketing.discounts.newDiscount')}
            </DialogTitle>
            <DialogDescription>{t('commerce.marketing.discounts.dialogDesc')}</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSubmit} className="space-y-4">
            {formError && <InlineBanner tone="error" message={formError} />}

            <label className="flex items-center gap-2 text-sm cursor-pointer">
              <Switch disabled={Boolean(editing)} checked={isAutomatic} onCheckedChange={setIsAutomatic} />
              {t('commerce.marketing.discounts.automaticToggle')}
            </label>

            {!isAutomatic && (
              <div className="space-y-1.5">
                <Label htmlFor="disc-code">{t('commerce.marketing.discounts.promoCode')}</Label>
                <Input
                  id="disc-code"
                  dir="ltr"
                  disabled={Boolean(editing)}
                  className="font-mono uppercase"
                  value={code}
                  onChange={(e) => setCode(e.target.value.toUpperCase())}
                  placeholder="SPRING15"
                  required
                />
              </div>
            )}

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="disc-type">{t('commerce.marketing.discounts.discountType')}</Label>
                <Select
                  disabled={Boolean(editing)}
                  value={discountType}
                  onValueChange={(v) => setDiscountType(v as typeof discountType)}
                >
                  <SelectTrigger id="disc-type">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="percentage">{t('commerce.marketing.discounts.percentage')} (%)</SelectItem>
                    <SelectItem value="fixed_amount">{t('commerce.marketing.discounts.fixedAmount')} ({store.currency_code})</SelectItem>
                    <SelectItem value="free_shipping">{t('commerce.marketing.discounts.freeShipping')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="disc-value">{t('commerce.marketing.discounts.value')}</Label>
                <Input
                  id="disc-value"
                  dir="ltr"
                  disabled={discountType === 'free_shipping'}
                  value={discountType === 'free_shipping' ? '0' : value}
                  onChange={(e) => setValue(e.target.value)}
                />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="disc-desc">{t('commerce.catalog.products.description')}</Label>
              <Input
                id="disc-desc"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="15% off spring collection"
              />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="disc-min">{t('commerce.marketing.discounts.minOrderWithCurrency', { currency: store.currency_code })}</Label>
                <Input id="disc-min" dir="ltr" value={minOrder} onChange={(e) => setMinOrder(e.target.value)} />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="disc-cap">{t('commerce.marketing.discounts.maxDiscountCap')}</Label>
                <Input id="disc-cap" dir="ltr" value={maxDiscount} onChange={(e) => setMaxDiscount(e.target.value)} />
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="disc-limit">{t('commerce.marketing.discounts.totalUsageLimit')}</Label>
                <Input
                  id="disc-limit"
                  type="number"
                  min={1}
                  value={usageLimit}
                  onChange={(e) => setUsageLimit(e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="disc-per-cust">{t('commerce.marketing.discounts.perCustomerLimit')}</Label>
                <Input
                  id="disc-per-cust"
                  type="number"
                  min={1}
                  value={perCustomerLimit}
                  onChange={(e) => setPerCustomerLimit(e.target.value)}
                />
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="disc-start">{t('commerce.marketing.discounts.startsAtOptional')}</Label>
                <Input
                  id="disc-start"
                  type="datetime-local"
                  value={startsAt}
                  onChange={(e) => setStartsAt(e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="disc-end">{t('commerce.marketing.discounts.expiresAtOptional')}</Label>
                <Input
                  id="disc-end"
                  type="datetime-local"
                  value={expiresAt}
                  onChange={(e) => setExpiresAt(e.target.value)}
                />
              </div>
            </div>

            {categories.length > 0 && (
              <div className="space-y-1.5">
                <Label>{t('commerce.marketing.discounts.restrictCategories')}</Label>
                <div className="flex flex-wrap gap-1.5">
                  {categories.map((cat) => {
                    const active = eligibleCategoryIds.includes(cat.id);
                    return (
                      <button
                        key={cat.id}
                        type="button"
                        onClick={() =>
                          setEligibleCategoryIds((prev) =>
                            prev.includes(cat.id) ? prev.filter((x) => x !== cat.id) : [...prev, cat.id],
                          )
                        }
                        className={`px-2.5 py-1 rounded-sm border text-xs ${
                          active ? 'bg-primary text-primary-foreground border-primary' : 'bg-card border-border'
                        }`}
                      >
                        {cat.name}
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            <div className="flex gap-5 text-sm">
              <label className="flex items-center gap-2 cursor-pointer">
                <Switch checked={stackable} onCheckedChange={setStackable} />
                {t('commerce.marketing.discounts.stackable')}
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <Switch checked={isActive} onCheckedChange={setIsActive} />
                {t('common.states.active')}
              </label>
            </div>

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={saveMutation.isPending}>
                {saveMutation.isPending ? t('common.actions.saving') : t('commerce.marketing.discounts.saveDiscount')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t('commerce.marketing.discounts.deleteConfirmTitle', { name: deleteTarget?.code ?? deleteTarget?.description ?? '' })}
        description={t('commerce.marketing.discounts.deleteConfirmDesc')}
        confirmLabel={t('commerce.marketing.discounts.deleteDiscountBtn')}
        busy={deleteMutation.isPending}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </div>
  );
}
