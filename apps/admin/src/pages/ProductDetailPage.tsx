import React, { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowDown, ArrowLeft, ArrowUp, Image as ImageIcon, Plus, Archive, Star, Trash2 } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import { formatBytes } from '@/lib/format';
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
  const { t, formatMoney } = useI18n();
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
      setFeedback({ tone: 'success', msg: t('commerce.catalog.products.detail.savedToast') });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('commerce.catalog.products.detail.saveFailed') }),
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
      setFeedback({ tone: 'success', msg: t('commerce.catalog.products.detail.variantSaved') });
    },
    onError: (err) => setVariantError(err instanceof Error ? err.message : t('commerce.catalog.products.detail.variantSaveFailed')),
  });

  const archiveVariantMutation = useMutation({
    mutationFn: (variantId: string) => adminApi.archiveVariant(store.id, productId, variantId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      setArchiveVariantTarget(null);
      setFeedback({ tone: 'success', msg: t('commerce.catalog.products.detail.variantArchived') });
    },
    onError: (err) => {
      setArchiveVariantTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('commerce.catalog.products.detail.variantArchiveFailed') });
    },
  });

  const attachMediaMutation = useMutation({
    mutationFn: (mediaId: string) =>
      adminApi.attachProductMedia(store.id, productId, { media_id: mediaId }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setFeedback({ tone: 'success', msg: t('commerce.catalog.products.detail.imageAttached') });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('commerce.catalog.products.detail.imageAttachFailed') }),
  });

  const updateProductMediaMutation = useMutation({
    mutationFn: ({ mediaId, payload }: { mediaId: string; payload: { position?: number; is_primary?: boolean } }) =>
      adminApi.updateProductMedia(store.id, productId, mediaId, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('commerce.catalog.products.detail.imageUpdateFailed') }),
  });

  const detachMediaMutation = useMutation({
    mutationFn: (mediaId: string) => adminApi.detachProductMedia(store.id, productId, mediaId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'product', productId] });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'products'] });
      setFeedback({ tone: 'success', msg: t('commerce.catalog.products.detail.imageRemoved') });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('commerce.catalog.products.detail.imageRemoveFailed') }),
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
      setVariantError(t('commerce.catalog.products.detail.variantFieldsRequired'));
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
            <ArrowLeft className="h-4 w-4 rtl-flip" />
            {t('commerce.catalog.products.detail.backToProducts')}
          </Link>
        </Button>
        <InlineBanner
          tone="error"
          message={productQuery.error instanceof Error ? productQuery.error.message : t('commerce.catalog.products.detail.notFound')}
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
            <ArrowLeft className="h-4 w-4 rtl-flip" />
            {t('commerce.catalog.products.title')}
          </Link>
        </Button>
      </div>

      <PageHeader
        title={product.name}
        description={`${product.product_type === 'variable' ? t('commerce.catalog.products.detail.variableProduct') : t('commerce.catalog.products.detail.simpleProduct')} · /${product.slug}`}
        actions={
          <div className="flex items-center gap-2">
            <Badge
              variant={
                product.status === 'active' ? 'success' : product.status === 'archived' ? 'outline' : 'warning'
              }
            >
              {t(`common.states.${product.status}`)}
            </Badge>
            <Button asChild size="sm" variant="outline">
              <Link to="/stores/$storeId/inventory" params={{ storeId: store.id }}>
                {t('commerce.catalog.products.detail.manageInventory')}
              </Link>
            </Button>
          </div>
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Tabs defaultValue="details">
        <TabsList>
          <TabsTrigger value="details">{t('commerce.catalog.products.detail.tabDetails')}</TabsTrigger>
          {product.product_type === 'variable' && (
            <TabsTrigger value="variants">
              {t('commerce.catalog.products.detail.tabVariants', { count: variants.length })}
            </TabsTrigger>
          )}
        </TabsList>

        <TabsContent value="details" className="space-y-6">
          <form onSubmit={handleSaveProduct} className="space-y-6">
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
              <div className="lg:col-span-2 space-y-6">
                <Card>
                  <CardHeader>
                    <CardTitle>{t('commerce.catalog.products.detail.catalogDetailsTitle')}</CardTitle>
                    <CardDescription>{t('commerce.catalog.products.detail.catalogDetailsDesc')}</CardDescription>
                  </CardHeader>
                  <CardContent className="space-y-4">
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-name">{t('commerce.catalog.products.productName')}</Label>
                        <Input
                          id="edit-name"
                          disabled={!canManage}
                          value={name}
                          onChange={(e) => setName(e.target.value)}
                          required
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-slug">{t('commerce.catalog.products.urlSlug')}</Label>
                        <Input
                          id="edit-slug"
                          dir="ltr"
                          disabled={!canManage}
                          className="font-mono text-xs"
                          value={slug}
                          onChange={(e) => setSlug(e.target.value)}
                          required
                        />
                      </div>
                    </div>

                    <div className="space-y-1.5">
                      <Label htmlFor="edit-short">{t('commerce.catalog.products.shortDescription')}</Label>
                      <Textarea
                        id="edit-short"
                        rows={2}
                        disabled={!canManage}
                        value={shortDesc}
                        onChange={(e) => setShortDesc(e.target.value)}
                      />
                    </div>

                    <div className="space-y-1.5">
                      <Label htmlFor="edit-desc">{t('commerce.catalog.products.detail.fullDescription')}</Label>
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
                      <CardTitle>{t('commerce.catalog.products.detail.pricingWeightTitle')}</CardTitle>
                      <CardDescription>
                        {t('commerce.catalog.products.detail.pricingWeightDesc', { currency: store.currency_code })}
                      </CardDescription>
                    </CardHeader>
                    <CardContent className="grid grid-cols-1 sm:grid-cols-4 gap-4">
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-sku">{t('commerce.catalog.products.columns.sku')}</Label>
                        <Input
                          id="edit-sku"
                          dir="ltr"
                          disabled={!canManage}
                          className="font-mono text-xs"
                          value={sku}
                          onChange={(e) => setSku(e.target.value)}
                          required
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-price">{t('commerce.catalog.products.columns.price')}</Label>
                        <Input
                          id="edit-price"
                          dir="ltr"
                          disabled={!canManage}
                          value={price}
                          onChange={(e) => setPrice(e.target.value)}
                          required
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-compare">{t('commerce.catalog.products.detail.compareAtShort')}</Label>
                        <Input
                          id="edit-compare"
                          dir="ltr"
                          disabled={!canManage}
                          value={compareAtPrice}
                          onChange={(e) => setCompareAtPrice(e.target.value)}
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-weight">{t('commerce.catalog.products.detail.weightGrams')}</Label>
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
                    <CardTitle>{t('commerce.catalog.products.seo')}</CardTitle>
                  </CardHeader>
                  <CardContent className="space-y-4">
                    <div className="space-y-1.5">
                      <Label htmlFor="edit-seo-title">{t('commerce.catalog.products.seoTitle')}</Label>
                      <Input
                        id="edit-seo-title"
                        disabled={!canManage}
                        value={seoTitle}
                        onChange={(e) => setSeoTitle(e.target.value)}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor="edit-seo-desc">{t('commerce.catalog.products.detail.seoMetaDesc')}</Label>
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
                    <CardTitle>{t('commerce.catalog.products.detail.organizationTitle')}</CardTitle>
                  </CardHeader>
                  <CardContent className="space-y-4">
                    <div className="space-y-1.5">
                      <Label htmlFor="edit-status">{t('commerce.catalog.products.columns.status')}</Label>
                      <Select
                        disabled={!canManage}
                        value={status}
                        onValueChange={(v) => setStatus(v as 'draft' | 'active' | 'archived')}
                      >
                        <SelectTrigger id="edit-status">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="draft">{t('common.states.draft')}</SelectItem>
                          <SelectItem value="active">{t('common.states.active')}</SelectItem>
                          <SelectItem value="archived">{t('common.states.archived')}</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>

                    <div className="space-y-1.5">
                      <Label htmlFor="edit-brand">{t('commerce.catalog.products.brand')}</Label>
                      <Input
                        id="edit-brand"
                        disabled={!canManage}
                        value={brand}
                        onChange={(e) => setBrand(e.target.value)}
                      />
                    </div>

                    {product.product_type === 'variable' && (
                      <div className="space-y-1.5">
                        <Label htmlFor="edit-var-weight">{t('commerce.catalog.products.detail.defaultWeight')}</Label>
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
                      <Label>{t('commerce.catalog.products.categories')}</Label>
                      {categories.length === 0 ? (
                        <p className="text-xs text-muted-foreground">{t('commerce.catalog.products.detail.noCategoriesConfigured')}</p>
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
                      <CardTitle>{t('commerce.catalog.products.detail.productImagesTitle')}</CardTitle>
                      <CardDescription>{t('commerce.catalog.products.detail.productImagesDesc')}</CardDescription>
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
                        {t('commerce.catalog.products.detail.attach')}
                      </Button>
                    )}
                  </CardHeader>
                  <CardContent className="space-y-3">
                    {productImages.length === 0 ? (
                      <div className="rounded-md border border-dashed border-border p-5 text-center space-y-2">
                        <ImageIcon className="h-5 w-5 mx-auto text-muted-foreground" />
                        <p className="text-xs text-muted-foreground">
                          {t('commerce.catalog.products.detail.noImagesAttached')}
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
                                    {t('commerce.catalog.products.detail.primary')}
                                  </Badge>
                                )}
                                <span className="text-[11px] text-muted-foreground tabular-nums">
                                  {formatBytes(img.file_size_bytes)}
                                  {img.width && img.height ? ` · ${img.width}×${img.height}` : ''}
                                </span>
                              </div>
                              <p className="text-[11px] text-muted-foreground truncate">
                                {img.alt_text || t('commerce.catalog.products.detail.noAltText')}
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
                                      {t('commerce.catalog.products.detail.primary')}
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
                    {saveMutation.isPending ? t('commerce.catalog.products.detail.savingChanges') : t('commerce.catalog.products.detail.saveProduct')}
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
                {t('commerce.catalog.products.detail.variantsIntro')}
              </p>
              {canManage && (
                <Button size="sm" onClick={openNewVariant}>
                  <Plus className="h-4 w-4" />
                  {t('commerce.catalog.products.detail.addVariant')}
                </Button>
              )}
            </div>

            {variants.length === 0 ? (
              <EmptyState
                title={t('commerce.catalog.products.detail.noVariantsTitle')}
                description={t('commerce.catalog.products.detail.noVariantsDesc')}
                action={
                  canManage ? (
                    <Button size="sm" onClick={openNewVariant}>
                      <Plus className="h-4 w-4" />
                      {t('commerce.catalog.products.detail.addFirstVariant')}
                    </Button>
                  ) : undefined
                }
              />
            ) : (
              <Card>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t('commerce.catalog.products.columns.sku')}</TableHead>
                      <TableHead>{t('commerce.catalog.products.detail.optionsCol')}</TableHead>
                      <TableHead>{t('commerce.catalog.products.columns.status')}</TableHead>
                      <TableHead className="text-end">{t('commerce.catalog.products.columns.price')}</TableHead>
                      <TableHead className="text-end">{t('commerce.catalog.products.detail.weightCol')}</TableHead>
                      {canManage && <TableHead className="text-end">{t('commerce.payments.columns.actions')}</TableHead>}
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {variants.map((variant) => (
                      <TableRow key={variant.id}>
                        <TableCell className="font-mono text-xs font-medium"><bdi dir="ltr">{variant.sku}</bdi></TableCell>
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
                            {t(`common.states.${variant.status}`)}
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
                                {t('common.actions.edit')}
                              </Button>
                              {variant.status !== 'archived' && (
                                <Button
                                  size="sm"
                                  variant="ghost"
                                  aria-label={`${t('commerce.catalog.products.detail.archiveVariantBtn')} ${variant.sku}`}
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
            <DialogTitle>
              {editingVariant
                ? t('commerce.catalog.products.detail.editVariantTitle', { sku: editingVariant.sku })
                : t('commerce.catalog.products.detail.addVariantTitle')}
            </DialogTitle>
            <DialogDescription>{t('commerce.catalog.products.detail.variantDialogDesc')}</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSaveVariant} className="space-y-4">
            {variantError && <InlineBanner tone="error" message={variantError} />}

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="var-sku">{t('commerce.catalog.products.columns.sku')}</Label>
                <Input
                  id="var-sku"
                  dir="ltr"
                  className="font-mono text-xs"
                  value={vSku}
                  onChange={(e) => setVSku(e.target.value)}
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="var-status">{t('commerce.catalog.products.columns.status')}</Label>
                <Select value={vStatus} onValueChange={(v) => setVStatus(v as 'active' | 'archived')}>
                  <SelectTrigger id="var-status">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="active">{t('common.states.active')}</SelectItem>
                    <SelectItem value="archived">{t('common.states.archived')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="var-price">{t('commerce.catalog.products.columns.price')}</Label>
                <Input id="var-price" dir="ltr" value={vPrice} onChange={(e) => setVPrice(e.target.value)} required />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="var-compare">{t('commerce.catalog.products.detail.compareAtShort')}</Label>
                <Input id="var-compare" dir="ltr" value={vCompareAt} onChange={(e) => setVCompareAt(e.target.value)} />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="var-weight">{t('commerce.catalog.products.detail.weightShort')}</Label>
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
              <Label htmlFor="var-options">{t('commerce.catalog.products.detail.optionsLabel')}</Label>
              <Textarea
                id="var-options"
                dir="ltr"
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
                  <Label htmlFor="var-stock">{t('commerce.catalog.products.initialStock')}</Label>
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
                    {t('commerce.catalog.products.detail.trackInventory')}
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer">
                    <Switch checked={vAllowNeg} onCheckedChange={setVAllowNeg} />
                    {t('commerce.catalog.products.allowBackorder')}
                  </label>
                </div>
              </div>
            )}

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setVariantDialogOpen(false)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={variantSaveMutation.isPending}>
                {variantSaveMutation.isPending
                  ? t('common.actions.saving')
                  : editingVariant
                    ? t('commerce.catalog.products.detail.saveVariant')
                    : t('commerce.catalog.products.detail.addVariant')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(archiveVariantTarget)}
        onOpenChange={(open) => !open && setArchiveVariantTarget(null)}
        title={t('commerce.catalog.products.detail.archiveVariantTitle', { sku: archiveVariantTarget?.sku ?? '' })}
        description={t('commerce.catalog.products.detail.archiveVariantDesc')}
        confirmLabel={t('commerce.catalog.products.detail.archiveVariantBtn')}
        busy={archiveVariantMutation.isPending}
        onConfirm={() => archiveVariantTarget && archiveVariantMutation.mutate(archiveVariantTarget.id)}
      />

      <MediaPickerDialog
        open={mediaPickerOpen}
        onOpenChange={setMediaPickerOpen}
        storeId={store.id}
        title={t('commerce.catalog.products.detail.attachPickerTitle')}
        description={t('commerce.catalog.products.detail.attachPickerDesc')}
        disabledMediaIds={productImages.map((img) => img.media_id)}
        onSelect={(asset: MediaAsset) => attachMediaMutation.mutate(asset.id)}
      />

      <ProductTranslationsCard productId={productId} />
    </div>
  );
}
