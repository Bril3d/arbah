import React, { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowDown, ArrowLeft, ArrowUp, Image as ImageIcon, Plus, Archive, Star, Trash2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatBytes, formatMoney } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { MediaAsset, ProductMedia, ProductVariant } from '@/lib/types';
import { MediaPickerDialog } from '@/components/themes/MediaPickerDialog';
import { ProductTranslationsCard } from '@/components/catalog/ProductTranslationsCard';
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

export function ProductDetailPage({ productId }: { productId: string }) {
  const { store, canManage } = useStoreSession();
  const qc = useQueryClient();

  const productQuery = useQuery({
    queryKey: ['store', store.id, 'product', productId],
    queryFn: () => adminApi.getProduct(store.id, productId),
  });

  const categoriesQuery = useQuery({
    queryKey: ['store', store.id, 'categories'],
    queryFn: () => adminApi.listCategories(store.id),
  });

  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [status, setStatus] = useState<'draft' | 'active' | 'archived'>('draft');
  const [brand, setBrand] = useState('');
  const [shortDesc, setShortDesc] = useState('');
  const [description, setDescription] = useState('');
  const [sku, setSku] = useState('');
  const [price, setPrice] = useState('');
  const [compareAtPrice, setCompareAtPrice] = useState('');
  const [weightGrams, setWeightGrams] = useState('');
  const [seoTitle, setSeoTitle] = useState('');
  const [seoDescription, setSeoDescription] = useState('');
  const [categoryIds, setCategoryIds] = useState<string[]>([]);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  // Variant modal state
  const [variantDialogOpen, setVariantDialogOpen] = useState(false);
  const [editingVariant, setEditingVariant] = useState<ProductVariant | null>(null);
  const [archiveVariantTarget, setArchiveVariantTarget] = useState<ProductVariant | null>(null);
  const [vSku, setVSku] = useState('');
  const [vPrice, setVPrice] = useState('');
  const [vCompareAt, setVCompareAt] = useState('');
  const [vWeight, setVWeight] = useState('');
  const [vStatus, setVStatus] = useState<'active' | 'archived'>('active');
  const [vOptionsText, setVOptionsText] = useState('size=M\ncolor=Black');
  const [vInitialStock, setVInitialStock] = useState('0');
  const [vTrackInv, setVTrackInv] = useState(true);
  const [vAllowNeg, setVAllowNeg] = useState(false);
  const [variantError, setVariantError] = useState('');
  const [mediaPickerOpen, setMediaPickerOpen] = useState(false);

  const product = productQuery.data?.product;

  useEffect(() => {
    if (!product) return;
    setName(product.name);
    setSlug(product.slug);
    setStatus(product.status);
    setBrand(product.brand ?? '');
    setShortDesc(product.short_description ?? '');
    setDescription(product.description ?? '');
    setSku(product.sku ?? '');
    setPrice(product.price ?? '');
    setCompareAtPrice(product.compare_at_price ?? '');
    setWeightGrams(product.weight_grams != null ? String(product.weight_grams) : '');
    setSeoTitle(product.seo_title ?? '');
    setSeoDescription(product.seo_description ?? '');
    setCategoryIds((product.categories ?? []).map((c) => c.id));
  }, [product]);

  const saveMutation = useMutation({
    mutationFn: (payload: Record<string, unknown>) => adminApi.updateProduct(store.id, productId, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setFeedback({ tone: 'success', msg: 'Product changes saved.' });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Save failed.' }),
  });

  const variantSaveMutation = useMutation({
    mutationFn: ({ id, payload }: { id?: string; payload: Record<string, unknown> }) =>
      id
        ? adminApi.updateVariant(store.id, productId, id, payload)
        : adminApi.createVariant(store.id, productId, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      setVariantDialogOpen(false);
      setEditingVariant(null);
      setFeedback({ tone: 'success', msg: 'Variant saved.' });
    },
    onError: (err) => setVariantError(err instanceof Error ? err.message : 'Unable to save variant.'),
  });

  const archiveVariantMutation = useMutation({
    mutationFn: (variantId: string) => adminApi.archiveVariant(store.id, productId, variantId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      setArchiveVariantTarget(null);
      setFeedback({ tone: 'success', msg: 'Variant archived.' });
    },
    onError: (err) => {
      setArchiveVariantTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Unable to archive variant.' });
    },
  });

  const attachMediaMutation = useMutation({
    mutationFn: (mediaId: string) =>
      adminApi.attachProductMedia(store.id, productId, { media_id: mediaId }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setFeedback({ tone: 'success', msg: 'Image attached to product.' });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Unable to attach image.' }),
  });

  const updateProductMediaMutation = useMutation({
    mutationFn: ({ mediaId, payload }: { mediaId: string; payload: { position?: number; is_primary?: boolean } }) =>
      adminApi.updateProductMedia(store.id, productId, mediaId, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Unable to update product image.' }),
  });

  const detachMediaMutation = useMutation({
    mutationFn: (mediaId: string) => adminApi.detachProductMedia(store.id, productId, mediaId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setFeedback({ tone: 'success', msg: 'Image removed from product.' });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Unable to remove image.' }),
  });

  function moveProductImage(images: ProductMedia[], index: number, delta: -1 | 1) {
    const targetIdx = index + delta;
    if (targetIdx < 0 || targetIdx >= images.length) return;
    const currentImg = images[index];
    const swapImg = images[targetIdx];
    if (!currentImg || !swapImg) return;
    updateProductMediaMutation.mutate({ mediaId: currentImg.media_id, payload: { position: targetIdx } });
    updateProductMediaMutation.mutate({ mediaId: swapImg.media_id, payload: { position: index } });
  }

  function handleSaveProduct(e: React.FormEvent) {
    e.preventDefault();
    if (!product) return;
    setFeedback(null);

    const payload: Record<string, unknown> = {
      name: name.trim(),
      slug: slug.trim(),
      status,
      short_description: shortDesc.trim(),
      description: description.trim(),
      seo_title: seoTitle.trim(),
      seo_description: seoDescription.trim(),
      category_ids: categoryIds,
      replace_categories: true,
    };

    if (brand.trim()) {
      payload.brand = brand.trim();
    } else {
      payload.clear_brand = true;
    }

    if (weightGrams.trim()) {
      payload.weight_grams = Number.parseInt(weightGrams, 10);
    } else {
      payload.clear_weight = true;
    }

    if (product.product_type === 'simple') {
      payload.sku = sku.trim();
      payload.price = price.trim();
      if (compareAtPrice.trim()) {
        payload.compare_at_price = compareAtPrice.trim();
      } else {
        payload.clear_compare_at_price = true;
      }
    }

    saveMutation.mutate(payload);
  }

  function openNewVariant() {
    setEditingVariant(null);
    setVSku('');
    setVPrice('');
    setVCompareAt('');
    setVWeight('');
    setVStatus('active');
    setVOptionsText('size=M\ncolor=Black');
    setVInitialStock('0');
    setVTrackInv(true);
    setVAllowNeg(false);
    setVariantError('');
    setVariantDialogOpen(true);
  }

  function openEditVariant(v: ProductVariant) {
    setEditingVariant(v);
    setVSku(v.sku);
    setVPrice(v.price);
    setVCompareAt(v.compare_at_price ?? '');
    setVWeight(v.weight_grams != null ? String(v.weight_grams) : '');
    setVStatus(v.status);
    setVOptionsText(
      Object.entries(v.options ?? {})
        .map(([k, val]) => `${k}=${val}`)
        .join('\n'),
    );
    setVariantError('');
    setVariantDialogOpen(true);
  }

  function parseVariantOptions(text: string): Record<string, string> {
    const out: Record<string, string> = {};
    for (const rawLine of text.split(/\r?\n/)) {
      const line = rawLine.trim();
      if (!line) continue;
      const idx = line.indexOf('=');
      if (idx <= 0 || idx === line.length - 1) {
        throw new Error(`Invalid option line "${line}". Use key=value format.`);
      }
      const key = line.slice(0, idx).trim();
      const value = line.slice(idx + 1).trim();
      if (!key || !value) {
        throw new Error(`Option key and value must be non-empty in "${line}".`);
      }
      out[key] = value;
    }
    if (Object.keys(out).length === 0) {
      throw new Error('At least one option pair (e.g., size=M) is required.');
    }
    return out;
  }

  function handleSaveVariant(e: React.FormEvent) {
    e.preventDefault();
    setVariantError('');
    let options: Record<string, string>;
    try {
      options = parseVariantOptions(vOptionsText);
    } catch (err) {
      setVariantError(err instanceof Error ? err.message : 'Invalid variant options.');
      return;
    }

    if (!vSku.trim() || !vPrice.trim()) {
      setVariantError('Variant SKU and price are required.');
      return;
    }

    if (editingVariant) {
      const payload: Record<string, unknown> = {
        sku: vSku.trim(),
        price: vPrice.trim(),
        status: vStatus,
        options,
      };
      if (vCompareAt.trim()) {
        payload.compare_at_price = vCompareAt.trim();
      } else {
        payload.clear_compare_at_price = true;
      }
      if (vWeight.trim()) {
        payload.weight_grams = Number.parseInt(vWeight, 10);
      } else {
        payload.clear_weight = true;
      }
      variantSaveMutation.mutate({ id: editingVariant.id, payload });
    } else {
      const payload: Record<string, unknown> = {
        sku: vSku.trim(),
        price: vPrice.trim(),
        status: vStatus,
        options,
        initial_stock: Number.parseInt(vInitialStock || '0', 10) || 0,
        track_inventory: vTrackInv,
        allow_negative: vAllowNeg,
      };
      if (vCompareAt.trim()) payload.compare_at_price = vCompareAt.trim();
      if (vWeight.trim()) payload.weight_grams = Number.parseInt(vWeight, 10);
      variantSaveMutation.mutate({ payload });
    }
  }

  if (productQuery.isLoading) {
    return <LoadingRows rows={6} />;
  }

  if (productQuery.isError || !product) {
    return (
      <div className="space-y-4">
        <Button asChild variant="outline" size="sm">
          <Link to="/stores/$storeId/products" params={{ storeId: store.id }}>
            <ArrowLeft className="h-4 w-4" />
            Back to products
          </Link>
        </Button>
        <InlineBanner
          tone="error"
          message={productQuery.error instanceof Error ? productQuery.error.message : 'Product not found.'}
        />
      </div>
    );
  }

  const categories = categoriesQuery.data?.categories ?? [];
  const variants = product.variants ?? [];
  const productImages = product.images ?? [];

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-2">
        <Button asChild variant="ghost" size="sm">
          <Link to="/stores/$storeId/products" params={{ storeId: store.id }}>
            <ArrowLeft className="h-4 w-4" />
            Products
          </Link>
        </Button>
      </div>

      <PageHeader
        title={product.name}
        description={`${product.product_type === 'variable' ? 'Variable product' : 'Simple product'} · /${product.slug}`}
        actions={
          <div className="flex items-center gap-2">
            <Badge
              variant={
                product.status === 'active' ? 'success' : product.status === 'archived' ? 'outline' : 'warning'
              }
            >
              {product.status}
            </Badge>
            <Button asChild size="sm" variant="outline">
              <Link to="/stores/$storeId/inventory" params={{ storeId: store.id }}>
                Manage inventory
              </Link>
            </Button>
          </div>
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Tabs defaultValue="details">
        <TabsList>
          <TabsTrigger value="details">Details & SEO</TabsTrigger>
          {product.product_type === 'variable' && (
            <TabsTrigger value="variants">Variants ({variants.length})</TabsTrigger>
          )}
        </TabsList>

        <TabsContent value="details" className="space-y-6">
          <form onSubmit={handleSaveProduct} className="space-y-6">
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
              <div className="lg:col-span-2 space-y-6">
                <Card>
                  <CardHeader>
                    <CardTitle>Catalog details</CardTitle>
                    <CardDescription>Public storefront title, copy, and URL slug.</CardDescription>
                  </CardHeader>
                  <CardContent className="space-y-4">
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-name">Product name</Label>
                        <Input
                          id="edit-name"
                          disabled={!canManage}
                          value={name}
                          onChange={(e) => setName(e.target.value)}
                          required
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-slug">Slug</Label>
                        <Input
                          id="edit-slug"
                          disabled={!canManage}
                          className="font-mono text-xs"
                          value={slug}
                          onChange={(e) => setSlug(e.target.value)}
                          required
                        />
                      </div>
                    </div>

                    <div className="space-y-1.5">
                      <Label htmlFor="edit-short">Short description</Label>
                      <Textarea
                        id="edit-short"
                        rows={2}
                        disabled={!canManage}
                        value={shortDesc}
                        onChange={(e) => setShortDesc(e.target.value)}
                      />
                    </div>

                    <div className="space-y-1.5">
                      <Label htmlFor="edit-desc">Full description</Label>
                      <Textarea
                        id="edit-desc"
                        rows={5}
                        disabled={!canManage}
                        value={description}
                        onChange={(e) => setDescription(e.target.value)}
                      />
                    </div>
                  </CardContent>
                </Card>

                {product.product_type === 'simple' && (
                  <Card>
                    <CardHeader>
                      <CardTitle>Pricing & shipping weight</CardTitle>
                      <CardDescription>Simple product pricing uses store currency ({store.currency_code}).</CardDescription>
                    </CardHeader>
                    <CardContent className="grid grid-cols-1 sm:grid-cols-4 gap-4">
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-sku">SKU</Label>
                        <Input
                          id="edit-sku"
                          disabled={!canManage}
                          className="font-mono text-xs"
                          value={sku}
                          onChange={(e) => setSku(e.target.value)}
                          required
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-price">Price</Label>
                        <Input
                          id="edit-price"
                          disabled={!canManage}
                          value={price}
                          onChange={(e) => setPrice(e.target.value)}
                          required
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-compare">Compare-at</Label>
                        <Input
                          id="edit-compare"
                          disabled={!canManage}
                          value={compareAtPrice}
                          onChange={(e) => setCompareAtPrice(e.target.value)}
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-weight">Weight (grams)</Label>
                        <Input
                          id="edit-weight"
                          type="number"
                          min={0}
                          disabled={!canManage}
                          value={weightGrams}
                          onChange={(e) => setWeightGrams(e.target.value)}
                        />
                      </div>
                    </CardContent>
                  </Card>
                )}

                <Card>
                  <CardHeader>
                    <CardTitle>Search engine listing</CardTitle>
                  </CardHeader>
                  <CardContent className="space-y-4">
                    <div className="space-y-1.5">
                      <Label htmlFor="edit-seo-title">SEO title</Label>
                      <Input
                        id="edit-seo-title"
                        disabled={!canManage}
                        value={seoTitle}
                        onChange={(e) => setSeoTitle(e.target.value)}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor="edit-seo-desc">SEO meta description</Label>
                      <Textarea
                        id="edit-seo-desc"
                        rows={2}
                        disabled={!canManage}
                        value={seoDescription}
                        onChange={(e) => setSeoDescription(e.target.value)}
                      />
                    </div>
                  </CardContent>
                </Card>
              </div>

              <div className="space-y-6">
                <Card>
                  <CardHeader>
                    <CardTitle>Organization</CardTitle>
                  </CardHeader>
                  <CardContent className="space-y-4">
                    <div className="space-y-1.5">
                      <Label htmlFor="edit-status">Status</Label>
                      <Select
                        disabled={!canManage}
                        value={status}
                        onValueChange={(v) => setStatus(v as 'draft' | 'active' | 'archived')}
                      >
                        <SelectTrigger id="edit-status">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="draft">Draft</SelectItem>
                          <SelectItem value="active">Active</SelectItem>
                          <SelectItem value="archived">Archived</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>

                    <div className="space-y-1.5">
                      <Label htmlFor="edit-brand">Brand</Label>
                      <Input
                        id="edit-brand"
                        disabled={!canManage}
                        value={brand}
                        onChange={(e) => setBrand(e.target.value)}
                      />
                    </div>

                    {product.product_type === 'variable' && (
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-var-weight">Default weight (grams)</Label>
                        <Input
                          id="edit-var-weight"
                          type="number"
                          min={0}
                          disabled={!canManage}
                          value={weightGrams}
                          onChange={(e) => setWeightGrams(e.target.value)}
                        />
                      </div>
                    )}

                    <div className="space-y-2">
                      <Label>Categories</Label>
                      {categories.length === 0 ? (
                        <p className="text-xs text-muted-foreground">No categories configured yet.</p>
                      ) : (
                        <div className="flex flex-wrap gap-1.5">
                          {categories.map((c) => {
                            const selected = categoryIds.includes(c.id);
                            return (
                              <button
                                key={c.id}
                                type="button"
                                disabled={!canManage}
                                onClick={() =>
                                  setCategoryIds((prev) =>
                                    prev.includes(c.id) ? prev.filter((x) => x !== c.id) : [...prev, c.id],
                                  )
                                }
                                className={`px-2.5 py-1 rounded-sm border text-xs transition-colors ${
                                  selected
                                    ? 'bg-primary text-primary-foreground border-primary'
                                    : 'bg-card text-foreground border-border hover:bg-muted'
                                }`}
                              >
                                {c.name}
                              </button>
                            );
                          })}
                        </div>
                      )}
                    </div>
                  </CardContent>
                </Card>

                <Card>
                  <CardHeader className="flex flex-row items-start justify-between gap-2 space-y-0">
                    <div className="space-y-1">
                      <CardTitle>Product images</CardTitle>
                      <CardDescription>
                        Attach verified Media Library assets. The primary image appears on catalog cards.
                      </CardDescription>
                    </div>
                    {canManage && (
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled={attachMediaMutation.isPending}
                        onClick={() => setMediaPickerOpen(true)}
                      >
                        <ImageIcon className="h-3.5 w-3.5" />
                        Attach
                      </Button>
                    )}
                  </CardHeader>
                  <CardContent className="space-y-3">
                    {productImages.length === 0 ? (
                      <div className="rounded-md border border-dashed border-border p-5 text-center space-y-2">
                        <ImageIcon className="h-5 w-5 mx-auto text-muted-foreground" />
                        <p className="text-xs text-muted-foreground">
                          No images attached yet. Attach images from this store&apos;s Media Library.
                        </p>
                      </div>
                    ) : (
                      <ul className="space-y-2.5">
                        {productImages.map((img, idx) => (
                          <li
                            key={img.id}
                            className="rounded-md border border-border bg-card p-2 flex items-center gap-3"
                          >
                            <div className="h-14 w-14 shrink-0 rounded border border-border bg-muted overflow-hidden">
                              <img
                                src={img.url}
                                alt={img.alt_text || product.name}
                                className="h-full w-full object-cover"
                              />
                            </div>
                            <div className="min-w-0 flex-1 space-y-0.5">
                              <div className="flex items-center gap-1.5 flex-wrap">
                                {img.is_primary && (
                                  <Badge variant="success" className="text-[10px]">
                                    Primary
                                  </Badge>
                                )}
                                <span className="text-[11px] text-muted-foreground tabular-nums">
                                  {formatBytes(img.file_size_bytes)}
                                  {img.width && img.height ? ` · ${img.width}×${img.height}` : ''}
                                </span>
                              </div>
                              <p className="text-[11px] text-muted-foreground truncate">
                                {img.alt_text || 'No alt text'}
                              </p>
                              {canManage && (
                                <div className="flex items-center gap-1 pt-0.5">
                                  {!img.is_primary && (
                                    <Button
                                      type="button"
                                      size="sm"
                                      variant="ghost"
                                      className="h-6 px-1.5 text-[11px]"
                                      disabled={updateProductMediaMutation.isPending}
                                      onClick={() =>
                                        updateProductMediaMutation.mutate({
                                          mediaId: img.media_id,
                                          payload: { is_primary: true },
                                        })
                                      }
                                    >
                                      <Star className="h-3 w-3" />
                                      Primary
                                    </Button>
                                  )}
                                  <Button
                                    type="button"
                                    size="icon"
                                    variant="ghost"
                                    className="h-6 w-6"
                                    aria-label={`Move image ${idx + 1} up`}
                                    disabled={idx === 0 || updateProductMediaMutation.isPending}
                                    onClick={() => moveProductImage(productImages, idx, -1)}
                                  >
                                    <ArrowUp className="h-3 w-3" />
                                  </Button>
                                  <Button
                                    type="button"
                                    size="icon"
                                    variant="ghost"
                                    className="h-6 w-6"
                                    aria-label={`Move image ${idx + 1} down`}
                                    disabled={
                                      idx === productImages.length - 1 || updateProductMediaMutation.isPending
                                    }
                                    onClick={() => moveProductImage(productImages, idx, 1)}
                                  >
                                    <ArrowDown className="h-3 w-3" />
                                  </Button>
                                  <Button
                                    type="button"
                                    size="icon"
                                    variant="ghost"
                                    className="h-6 w-6"
                                    aria-label={`Remove image ${idx + 1}`}
                                    disabled={detachMediaMutation.isPending}
                                    onClick={() => detachMediaMutation.mutate(img.media_id)}
                                  >
                                    <Trash2 className="h-3 w-3 text-destructive" />
                                  </Button>
                                </div>
                              )}
                            </div>
                          </li>
                        ))}
                      </ul>
                    )}
                  </CardContent>
                </Card>

                {canManage && (
                  <Button type="submit" className="w-full" disabled={saveMutation.isPending}>
                    {saveMutation.isPending ? 'Saving changes…' : 'Save product'}
                  </Button>
                )}
              </div>
            </div>
          </form>
        </TabsContent>

        {product.product_type === 'variable' && (
          <TabsContent value="variants" className="space-y-4">
            <div className="flex items-center justify-between">
              <p className="text-sm text-muted-foreground">
                Each variant carries a store-unique SKU, exact decimal price, and unique option combination.
              </p>
              {canManage && (
                <Button size="sm" onClick={openNewVariant}>
                  <Plus className="h-4 w-4" />
                  Add variant
                </Button>
              )}
            </div>

            {variants.length === 0 ? (
              <EmptyState
                title="No variants yet"
                description="Variable products require at least one active variant before customers can select options."
                action={
                  canManage ? (
                    <Button size="sm" onClick={openNewVariant}>
                      <Plus className="h-4 w-4" />
                      Add first variant
                    </Button>
                  ) : undefined
                }
              />
            ) : (
              <Card>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>SKU</TableHead>
                      <TableHead>Options</TableHead>
                      <TableHead>Status</TableHead>
                      <TableHead className="text-end">Price</TableHead>
                      <TableHead className="text-end">Weight</TableHead>
                      {canManage && <TableHead className="text-end">Actions</TableHead>}
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {variants.map((variant) => (
                      <TableRow key={variant.id}>
                        <TableCell className="font-mono text-xs font-medium">{variant.sku}</TableCell>
                        <TableCell>
                          <div className="flex flex-wrap gap-1.5">
                            {Object.entries(variant.options ?? {}).map(([k, val]) => (
                              <Badge key={k} variant="outline" className="font-normal">
                                {k}: {val}
                              </Badge>
                            ))}
                          </div>
                        </TableCell>
                        <TableCell>
                          <Badge variant={variant.status === 'active' ? 'success' : 'outline'}>
                            {variant.status}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-end tabular-nums">
                          {formatMoney(variant.price, variant.currency_code || store.currency_code)}
                        </TableCell>
                        <TableCell className="text-end tabular-nums text-xs text-muted-foreground">
                          {variant.weight_grams != null ? `${variant.weight_grams}g` : '—'}
                        </TableCell>
                        {canManage && (
                          <TableCell className="text-end">
                            <div className="inline-flex items-center gap-1">
                              <Button size="sm" variant="ghost" onClick={() => openEditVariant(variant)}>
                                Edit
                              </Button>
                              {variant.status !== 'archived' && (
                                <Button
                                  size="sm"
                                  variant="ghost"
                                  aria-label={`Archive variant ${variant.sku}`}
                                  onClick={() => setArchiveVariantTarget(variant)}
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
              </Card>
            )}
          </TabsContent>
        )}
      </Tabs>

      <Dialog open={variantDialogOpen} onOpenChange={setVariantDialogOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{editingVariant ? `Edit ${editingVariant.sku}` : 'Add product variant'}</DialogTitle>
            <DialogDescription>Specify a unique SKU, price, and key=value option pairs.</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSaveVariant} className="space-y-4">
            {variantError && <InlineBanner tone="error" message={variantError} />}

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="var-sku">SKU</Label>
                <Input
                  id="var-sku"
                  className="font-mono text-xs"
                  value={vSku}
                  onChange={(e) => setVSku(e.target.value)}
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="var-status">Status</Label>
                <Select value={vStatus} onValueChange={(v) => setVStatus(v as 'active' | 'archived')}>
                  <SelectTrigger id="var-status">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="active">Active</SelectItem>
                    <SelectItem value="archived">Archived</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="var-price">Price</Label>
                <Input id="var-price" value={vPrice} onChange={(e) => setVPrice(e.target.value)} required />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="var-compare">Compare-at</Label>
                <Input id="var-compare" value={vCompareAt} onChange={(e) => setVCompareAt(e.target.value)} />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="var-weight">Weight (g)</Label>
                <Input
                  id="var-weight"
                  type="number"
                  min={0}
                  value={vWeight}
                  onChange={(e) => setVWeight(e.target.value)}
                />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="var-options">Options (one key=value per line)</Label>
              <Textarea
                id="var-options"
                rows={3}
                className="font-mono text-xs"
                value={vOptionsText}
                onChange={(e) => setVOptionsText(e.target.value)}
                required
              />
            </div>

            {!editingVariant && (
              <div className="rounded-md border border-border bg-muted/40 p-3 space-y-3">
                <div className="space-y-1.5">
                  <Label htmlFor="var-stock">Initial stock</Label>
                  <Input
                    id="var-stock"
                    type="number"
                    min={0}
                    value={vInitialStock}
                    onChange={(e) => setVInitialStock(e.target.value)}
                  />
                </div>
                <div className="flex items-center gap-4 text-xs">
                  <label className="flex items-center gap-2 cursor-pointer">
                    <Switch checked={vTrackInv} onCheckedChange={setVTrackInv} />
                    Track inventory
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer">
                    <Switch checked={vAllowNeg} onCheckedChange={setVAllowNeg} />
                    Allow backorder
                  </label>
                </div>
              </div>
            )}

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setVariantDialogOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={variantSaveMutation.isPending}>
                {variantSaveMutation.isPending ? 'Saving…' : editingVariant ? 'Save variant' : 'Add variant'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(archiveVariantTarget)}
        onOpenChange={(open) => !open && setArchiveVariantTarget(null)}
        title={`Archive variant ${archiveVariantTarget?.sku ?? ''}?`}
        description="Customers will no longer be able to purchase this variant on the storefront."
        confirmLabel="Archive variant"
        busy={archiveVariantMutation.isPending}
        onConfirm={() => archiveVariantTarget && archiveVariantMutation.mutate(archiveVariantTarget.id)}
      />

      <MediaPickerDialog
        open={mediaPickerOpen}
        onOpenChange={setMediaPickerOpen}
        storeId={store.id}
        title="Attach image to product"
        description="Choose a verified ready image from this store’s Media Library."
        disabledMediaIds={productImages.map((img) => img.media_id)}
        onSelect={(asset: MediaAsset) => attachMediaMutation.mutate(asset.id)}
      />

      <ProductTranslationsCard productId={productId} />
    </div>
  );
}
