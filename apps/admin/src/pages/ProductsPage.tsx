import React, { useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Archive } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import { slugify } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { Product } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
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
import { Textarea } from '@/components/ui/textarea';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

export function ProductsPage() {
  const { store, canManage } = useStoreSession();
  const { t, formatMoney } = useI18n();
  const navigate = useNavigate();
  const qc = useQueryClient();

  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('all');
  const [categoryFilter, setCategoryFilter] = useState('all');
  const [createOpen, setCreateOpen] = useState(false);
  const [archiveTarget, setArchiveTarget] = useState<Product | null>(null);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  // Create form state
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [productType, setProductType] = useState<'simple' | 'variable'>('simple');
  const [status, setStatus] = useState<'draft' | 'active'>('draft');
  const [sku, setSku] = useState('');
  const [price, setPrice] = useState('');
  const [compareAtPrice, setCompareAtPrice] = useState('');
  const [brand, setBrand] = useState('');
  const [shortDescription, setShortDescription] = useState('');
  const [initialStock, setInitialStock] = useState('0');
  const [trackInventory, setTrackInventory] = useState(true);
  const [allowNegative, setAllowNegative] = useState(false);
  const [selectedCategoryIds, setSelectedCategoryIds] = useState<string[]>([]);
  const [formError, setFormError] = useState('');

  const productsQuery = useQuery({
    queryKey: ['store', store.id, 'products', { page, search, statusFilter, categoryFilter }],
    queryFn: () =>
      adminApi.listProducts(store.id, {
        page,
        limit: 20,
        q: search.trim() || undefined,
        status: statusFilter === 'all' ? undefined : statusFilter,
        category: categoryFilter === 'all' ? undefined : categoryFilter,
      }),
  });

  const categoriesQuery = useQuery({
    queryKey: ['store', store.id, 'categories'],
    queryFn: () => adminApi.listCategories(store.id),
  });

  const createMutation = useMutation({
    mutationFn: (payload: Record<string, unknown>) => adminApi.createProduct(store.id, payload),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setCreateOpen(false);
      resetCreateForm();
      void navigate({
        to: '/stores/$storeId/products/$productId',
        params: { storeId: store.id, productId: res.product.id },
      });
    },
    onError: (err) => setFormError(err instanceof Error ? err.message : t('commerce.catalog.products.createFailed')),
  });

  const archiveMutation = useMutation({
    mutationFn: (id: string) => adminApi.archiveProduct(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setArchiveTarget(null);
      setFeedback({ tone: 'success', msg: t('commerce.catalog.products.archivedToast') });
    },
    onError: (err) => {
      setArchiveTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('commerce.catalog.products.archiveFailed') });
    },
  });

  function resetCreateForm() {
    setName('');
    setSlug('');
    setSlugTouched(false);
    setProductType('simple');
    setStatus('draft');
    setSku('');
    setPrice('');
    setCompareAtPrice('');
    setBrand('');
    setShortDescription('');
    setInitialStock('0');
    setTrackInventory(true);
    setAllowNegative(false);
    setSelectedCategoryIds([]);
    setFormError('');
  }

  function handleCreateSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError('');
    if (!name.trim() || !slug.trim()) {
      setFormError(t('commerce.catalog.products.nameSlugRequired'));
      return;
    }
    if (productType === 'simple' && (!sku.trim() || !price.trim())) {
      setFormError(t('commerce.catalog.products.simpleFieldsRequired'));
      return;
    }

    const payload: Record<string, unknown> = {
      name: name.trim(),
      slug: slug.trim(),
      product_type: productType,
      status,
      short_description: shortDescription.trim(),
      brand: brand.trim() ? brand.trim() : null,
      category_ids: selectedCategoryIds,
      track_inventory: trackInventory,
      allow_negative: allowNegative,
    };
    if (productType === 'simple') {
      payload.sku = sku.trim();
      payload.price = price.trim();
      if (compareAtPrice.trim()) {
        payload.compare_at_price = compareAtPrice.trim();
      }
      payload.initial_stock = Number.parseInt(initialStock || '0', 10) || 0;
    }
    createMutation.mutate(payload);
  }

  function toggleCategory(id: string) {
    setSelectedCategoryIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  }

  const products = productsQuery.data?.products ?? [];
  const categories = categoriesQuery.data?.categories ?? [];
  const meta = productsQuery.data?.pagination ?? { page: 1, limit: 20, total: 0 };
  const totalPages = Math.max(1, Math.ceil(meta.total / Math.max(1, meta.limit)));

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('commerce.catalog.products.title')}
        description={t('commerce.catalog.products.subtitleFull')}
        actions={
          canManage ? (
            <Button
              size="sm"
              onClick={() => {
                resetCreateForm();
                setCreateOpen(true);
              }}
            >
              <Plus className="h-4 w-4" />
              {t('commerce.catalog.products.newProduct')}
            </Button>
          ) : undefined
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Card>
        <CardContent className="pt-5 flex flex-col sm:flex-row gap-3">
          <Input
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            placeholder={t('commerce.catalog.products.searchFullPlaceholder')}
            aria-label={t('commerce.catalog.products.searchAria')}
            className="sm:max-w-xs"
          />

          <Select
            value={statusFilter}
            onValueChange={(v) => {
              setStatusFilter(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-44" aria-label={t('commerce.catalog.products.filterStatusAria')}>
              <SelectValue placeholder={t('commerce.catalog.products.allStatuses')} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t('commerce.catalog.products.allStatuses')}</SelectItem>
              <SelectItem value="active">{t('common.states.active')}</SelectItem>
              <SelectItem value="draft">{t('common.states.draft')}</SelectItem>
              <SelectItem value="archived">{t('common.states.archived')}</SelectItem>
            </SelectContent>
          </Select>

          <Select
            value={categoryFilter}
            onValueChange={(v) => {
              setCategoryFilter(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-52" aria-label={t('commerce.catalog.products.filterCategoryAria')}>
              <SelectValue placeholder={t('commerce.catalog.products.allCategories')} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t('commerce.catalog.products.allCategories')}</SelectItem>
              {categories.map((cat) => (
                <SelectItem key={cat.id} value={cat.slug}>
                  {cat.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </CardContent>
      </Card>

      {productsQuery.isLoading ? (
        <LoadingRows rows={6} />
      ) : productsQuery.isError ? (
        <InlineBanner
          tone="error"
          message={productsQuery.error instanceof Error ? productsQuery.error.message : t('commerce.catalog.products.loadFailed')}
        />
      ) : products.length === 0 ? (
        <EmptyState
          title={t('commerce.catalog.products.emptyFoundTitle')}
          description={
            search || statusFilter !== 'all' || categoryFilter !== 'all'
              ? t('commerce.catalog.products.emptyFiltered')
              : t('commerce.catalog.products.emptyDefault')
          }
          action={
            canManage ? (
              <Button size="sm" onClick={() => setCreateOpen(true)}>
                <Plus className="h-4 w-4" />
                {t('commerce.catalog.products.createProduct')}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('commerce.catalog.products.columns.product')}</TableHead>
                <TableHead>{t('commerce.catalog.products.columns.type')}</TableHead>
                <TableHead>{t('commerce.catalog.products.columns.sku')}</TableHead>
                <TableHead>{t('commerce.catalog.products.columns.status')}</TableHead>
                <TableHead className="text-end">{t('commerce.catalog.products.columns.price')}</TableHead>
                {canManage && <TableHead className="text-end">{t('commerce.payments.columns.actions')}</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {products.map((product) => (
                <TableRow key={product.id}>
                  <TableCell>
                    <Link
                      to="/stores/$storeId/products/$productId"
                      params={{ storeId: store.id, productId: product.id }}
                      className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                      {product.name}
                    </Link>
                    <div className="text-xs font-mono text-muted-foreground" dir="ltr">/{product.slug}</div>
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {t(`commerce.catalog.products.types.${product.product_type}`)}
                  </TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">
                    {product.product_type === 'variable' ? (
                      t('commerce.catalog.products.variantSkus')
                    ) : (
                      <bdi dir="ltr">{product.sku || '—'}</bdi>
                    )}
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant={
                        product.status === 'active'
                          ? 'success'
                          : product.status === 'archived'
                            ? 'outline'
                            : 'warning'
                      }
                    >
                      {t(`common.states.${product.status}`)}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-end tabular-nums text-sm">
                    {product.product_type === 'variable'
                      ? t('commerce.catalog.products.perVariant')
                      : formatMoney(product.price, product.currency_code || store.currency_code)}
                  </TableCell>
                  {canManage && (
                    <TableCell className="text-end">
                      <div className="inline-flex items-center gap-1.5">
                        <Button asChild size="sm" variant="ghost">
                          <Link
                            to="/stores/$storeId/products/$productId"
                            params={{ storeId: store.id, productId: product.id }}
                          >
                            {t('common.actions.edit')}
                          </Link>
                        </Button>
                        {product.status !== 'archived' && (
                          <Button
                            size="sm"
                            variant="ghost"
                            aria-label={`${t('commerce.catalog.products.archiveProduct')} ${product.name}`}
                            onClick={() => setArchiveTarget(product)}
                          >
                            <Archive className="h-3.5 w-3.5 text-muted-foreground" />
                          </Button>
                        )}
                      </div>
                    </TableCell>
                  )}
                </TableRow>
              ))}
            </TableBody>
          </Table>

          {totalPages > 1 && (
            <div className="flex items-center justify-between px-4 py-3 border-t border-border text-xs text-muted-foreground">
              <span className="tabular-nums">
                {t('commerce.catalog.products.pageCount', { page, totalPages, total: meta.total })}
              </span>
              <div className="flex gap-2">
                <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                  {t('common.actions.previous')}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => p + 1)}
                >
                  {t('common.actions.next')}
                </Button>
              </div>
            </div>
          )}
        </Card>
      )}

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-w-xl max-h-[90vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>{t('commerce.catalog.products.newProduct')}</DialogTitle>
            <DialogDescription>
              {t('commerce.catalog.products.createDialogDesc')}
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleCreateSubmit} className="space-y-4">
            {formError && <InlineBanner tone="error" message={formError} />}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1.5">
                <Label htmlFor="prod-name">{t('commerce.catalog.products.productName')}</Label>
                <Input
                  id="prod-name"
                  required
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (!slugTouched) setSlug(slugify(e.target.value));
                  }}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="prod-slug">{t('commerce.catalog.products.urlSlug')}</Label>
                <Input
                  id="prod-slug"
                  required
                  dir="ltr"
                  className="font-mono text-xs"
                  value={slug}
                  onChange={(e) => {
                    setSlugTouched(true);
                    setSlug(slugify(e.target.value));
                  }}
                />
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1.5">
                <Label htmlFor="prod-type">{t('commerce.catalog.products.productType')}</Label>
                <Select value={productType} onValueChange={(v) => setProductType(v as 'simple' | 'variable')}>
                  <SelectTrigger id="prod-type">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="simple">{t('commerce.catalog.products.simpleOption')}</SelectItem>
                    <SelectItem value="variable">{t('commerce.catalog.products.variableOption')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="prod-status">{t('commerce.catalog.products.initialStatus')}</Label>
                <Select value={status} onValueChange={(v) => setStatus(v as 'draft' | 'active')}>
                  <SelectTrigger id="prod-status">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="draft">{t('commerce.catalog.products.draftHidden')}</SelectItem>
                    <SelectItem value="active">{t('commerce.catalog.products.activePublic')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            {productType === 'simple' && (
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 rounded-md border border-border bg-muted/40 p-3">
                <div className="space-y-1.5">
                  <Label htmlFor="prod-sku">{t('commerce.catalog.products.columns.sku')}</Label>
                  <Input
                    id="prod-sku"
                    dir="ltr"
                    className="font-mono text-xs"
                    value={sku}
                    onChange={(e) => setSku(e.target.value)}
                    placeholder="TEE-BLK-01"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="prod-price">{t('commerce.catalog.products.priceWithCurrency', { currency: store.currency_code })}</Label>
                  <Input
                    id="prod-price"
                    dir="ltr"
                    value={price}
                    onChange={(e) => setPrice(e.target.value)}
                    placeholder="29.00"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="prod-stock">{t('commerce.catalog.products.initialStock')}</Label>
                  <Input
                    id="prod-stock"
                    type="number"
                    min={0}
                    value={initialStock}
                    onChange={(e) => setInitialStock(e.target.value)}
                  />
                </div>
                <div className="sm:col-span-3 space-y-1.5">
                  <Label htmlFor="prod-compare">{t('commerce.catalog.products.compareAtOptional')}</Label>
                  <Input
                    id="prod-compare"
                    dir="ltr"
                    value={compareAtPrice}
                    onChange={(e) => setCompareAtPrice(e.target.value)}
                    placeholder="39.00"
                  />
                </div>
              </div>
            )}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1.5">
                <Label htmlFor="prod-brand">{t('commerce.catalog.products.brandOptional')}</Label>
                <Input id="prod-brand" value={brand} onChange={(e) => setBrand(e.target.value)} />
              </div>
              <div className="space-y-1.5">
                <Label>{t('commerce.catalog.products.inventoryDefaults')}</Label>
                <div className="flex items-center gap-4 pt-1.5 text-xs">
                  <label className="flex items-center gap-2 cursor-pointer">
                    <Switch checked={trackInventory} onCheckedChange={setTrackInventory} />
                    {t('commerce.catalog.products.trackStock')}
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer">
                    <Switch checked={allowNegative} onCheckedChange={setAllowNegative} />
                    {t('commerce.catalog.products.allowBackorder')}
                  </label>
                </div>
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="prod-short">{t('commerce.catalog.products.shortDescription')}</Label>
              <Textarea
                id="prod-short"
                rows={2}
                value={shortDescription}
                onChange={(e) => setShortDescription(e.target.value)}
              />
            </div>

            {categories.length > 0 && (
              <div className="space-y-1.5">
                <Label>{t('commerce.catalog.products.categories')}</Label>
                <div className="flex flex-wrap gap-2">
                  {categories.map((cat) => {
                    const active = selectedCategoryIds.includes(cat.id);
                    return (
                      <button
                        key={cat.id}
                        type="button"
                        onClick={() => toggleCategory(cat.id)}
                        className={`px-2.5 py-1 rounded-sm border text-xs transition-colors ${
                          active
                            ? 'bg-primary text-primary-foreground border-primary'
                            : 'bg-card text-foreground border-border hover:bg-muted'
                        }`}
                      >
                        {cat.name}
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={createMutation.isPending}>
                {createMutation.isPending ? t('common.actions.creating') : t('commerce.catalog.products.createProduct')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(archiveTarget)}
        onOpenChange={(open) => !open && setArchiveTarget(null)}
        title={t('commerce.catalog.products.archiveConfirmTitle', { name: archiveTarget?.name ?? '' })}
        description={t('commerce.catalog.products.archiveConfirmDesc')}
        confirmLabel={t('commerce.catalog.products.archiveProduct')}
        busy={archiveMutation.isPending}
        onConfirm={() => archiveTarget && archiveMutation.mutate(archiveTarget.id)}
      />
    </div>
  );
}
