import React, { useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Archive } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatMoney, slugify } from '@/lib/format';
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
    onError: (err) => setFormError(err instanceof Error ? err.message : 'Unable to create product.'),
  });

  const archiveMutation = useMutation({
    mutationFn: (id: string) => adminApi.archiveProduct(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setArchiveTarget(null);
      setFeedback({ tone: 'success', msg: 'Product archived and removed from public storefront.' });
    },
    onError: (err) => {
      setArchiveTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Unable to archive product.' });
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
      setFormError('Product name and slug are required.');
      return;
    }
    if (productType === 'simple' && (!sku.trim() || !price.trim())) {
      setFormError('Simple products require an SKU and price.');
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
        title="Products"
        description="Manage simple and variable catalog items, SKUs, pricing, and public visibility."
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
              New product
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
            placeholder="Search by name, SKU, or brand"
            aria-label="Search products"
            className="sm:max-w-xs"
          />

          <Select
            value={statusFilter}
            onValueChange={(v) => {
              setStatusFilter(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-44" aria-label="Filter product status">
              <SelectValue placeholder="All statuses" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All statuses</SelectItem>
              <SelectItem value="active">Active</SelectItem>
              <SelectItem value="draft">Draft</SelectItem>
              <SelectItem value="archived">Archived</SelectItem>
            </SelectContent>
          </Select>

          <Select
            value={categoryFilter}
            onValueChange={(v) => {
              setCategoryFilter(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="sm:w-52" aria-label="Filter by category">
              <SelectValue placeholder="All categories" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All categories</SelectItem>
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
          message={productsQuery.error instanceof Error ? productsQuery.error.message : 'Unable to load products.'}
        />
      ) : products.length === 0 ? (
        <EmptyState
          title="No products found"
          description={
            search || statusFilter !== 'all' || categoryFilter !== 'all'
              ? 'No catalog items match your active filters.'
              : 'Create your first simple or variable product to start selling on this storefront.'
          }
          action={
            canManage ? (
              <Button size="sm" onClick={() => setCreateOpen(true)}>
                <Plus className="h-4 w-4" />
                Create product
              </Button>
            ) : undefined
          }
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Product</TableHead>
                <TableHead>Type</TableHead>
                <TableHead>SKU</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className="text-end">Price</TableHead>
                {canManage && <TableHead className="text-end">Actions</TableHead>}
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
                    <div className="text-xs font-mono text-muted-foreground">/{product.slug}</div>
                  </TableCell>
                  <TableCell className="text-xs capitalize text-muted-foreground">{product.product_type}</TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">
                    {product.product_type === 'variable' ? 'Variant SKUs' : product.sku || '—'}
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
                      {product.status}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-end tabular-nums text-sm">
                    {product.product_type === 'variable'
                      ? 'Per variant'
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
                            Edit
                          </Link>
                        </Button>
                        {product.status !== 'archived' && (
                          <Button
                            size="sm"
                            variant="ghost"
                            aria-label={`Archive ${product.name}`}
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
                Page {page} of {totalPages} ({meta.total} products)
              </span>
              <div className="flex gap-2">
                <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                  Previous
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => p + 1)}
                >
                  Next
                </Button>
              </div>
            </div>
          )}
        </Card>
      )}

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-w-xl max-h-[90vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>New product</DialogTitle>
            <DialogDescription>
              Create a simple item with immediate pricing/stock, or a variable item and add option variants next.
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleCreateSubmit} className="space-y-4">
            {formError && <InlineBanner tone="error" message={formError} />}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1.5">
                <Label htmlFor="prod-name">Product name</Label>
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
                <Label htmlFor="prod-slug">URL slug</Label>
                <Input
                  id="prod-slug"
                  required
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
                <Label htmlFor="prod-type">Product type</Label>
                <Select value={productType} onValueChange={(v) => setProductType(v as 'simple' | 'variable')}>
                  <SelectTrigger id="prod-type">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="simple">Simple (single SKU)</SelectItem>
                    <SelectItem value="variable">Variable (size/color variants)</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="prod-status">Initial status</Label>
                <Select value={status} onValueChange={(v) => setStatus(v as 'draft' | 'active')}>
                  <SelectTrigger id="prod-status">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="draft">Draft (hidden)</SelectItem>
                    <SelectItem value="active">Active (public)</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            {productType === 'simple' && (
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 rounded-md border border-border bg-muted/40 p-3">
                <div className="space-y-1.5">
                  <Label htmlFor="prod-sku">SKU</Label>
                  <Input
                    id="prod-sku"
                    className="font-mono text-xs"
                    value={sku}
                    onChange={(e) => setSku(e.target.value)}
                    placeholder="TEE-BLK-01"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="prod-price">Price ({store.currency_code})</Label>
                  <Input
                    id="prod-price"
                    value={price}
                    onChange={(e) => setPrice(e.target.value)}
                    placeholder="29.00"
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="prod-stock">Initial stock</Label>
                  <Input
                    id="prod-stock"
                    type="number"
                    min={0}
                    value={initialStock}
                    onChange={(e) => setInitialStock(e.target.value)}
                  />
                </div>
                <div className="sm:col-span-3 space-y-1.5">
                  <Label htmlFor="prod-compare">Compare-at price (optional)</Label>
                  <Input
                    id="prod-compare"
                    value={compareAtPrice}
                    onChange={(e) => setCompareAtPrice(e.target.value)}
                    placeholder="39.00"
                  />
                </div>
              </div>
            )}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-1.5">
                <Label htmlFor="prod-brand">Brand (optional)</Label>
                <Input id="prod-brand" value={brand} onChange={(e) => setBrand(e.target.value)} />
              </div>
              <div className="space-y-1.5">
                <Label>Inventory defaults</Label>
                <div className="flex items-center gap-4 pt-1.5 text-xs">
                  <label className="flex items-center gap-2 cursor-pointer">
                    <Switch checked={trackInventory} onCheckedChange={setTrackInventory} />
                    Track stock
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer">
                    <Switch checked={allowNegative} onCheckedChange={setAllowNegative} />
                    Allow backorder
                  </label>
                </div>
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="prod-short">Short description</Label>
              <Textarea
                id="prod-short"
                rows={2}
                value={shortDescription}
                onChange={(e) => setShortDescription(e.target.value)}
              />
            </div>

            {categories.length > 0 && (
              <div className="space-y-1.5">
                <Label>Categories</Label>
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
                Cancel
              </Button>
              <Button type="submit" disabled={createMutation.isPending}>
                {createMutation.isPending ? 'Creating…' : 'Create product'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(archiveTarget)}
        onOpenChange={(open) => !open && setArchiveTarget(null)}
        title={`Archive ${archiveTarget?.name ?? 'product'}?`}
        description="Archived products remain in historical orders and management lists, but are immediately hidden from public storefront visitors."
        confirmLabel="Archive product"
        busy={archiveMutation.isPending}
        onConfirm={() => archiveTarget && archiveMutation.mutate(archiveTarget.id)}
      />
    </div>
  );
}
