import React, { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Archive, Globe, Image as ImageIcon, X } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { slugify } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import type { Category } from '@/lib/types';
import { CategoryTranslationsDialog } from '@/components/catalog/CategoryTranslationsDialog';
import { MediaPickerDialog } from '@/components/themes/MediaPickerDialog';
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
import { Textarea } from '@/components/ui/textarea';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

export function CategoriesPage() {
  const { store, canManage } = useStoreSession();
  const { t, dir } = useI18n();
  const qc = useQueryClient();

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<Category | null>(null);
  const [translateTarget, setTranslateTarget] = useState<Category | null>(null);
  const [archiveTarget, setArchiveTarget] = useState<Category | null>(null);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [parentId, setParentId] = useState('none');
  const [description, setDescription] = useState('');
  const [imageUrl, setImageUrl] = useState('');
  const [sortOrder, setSortOrder] = useState('0');
  const [isActive, setIsActive] = useState(true);
  const [formError, setFormError] = useState('');
  const [mediaPickerOpen, setMediaPickerOpen] = useState(false);

  const query = useQuery({
    queryKey: ['store', store.id, 'categories'],
    queryFn: () => adminApi.listCategories(store.id),
  });

  const saveMutation = useMutation({
    mutationFn: ({ id, payload }: { id?: string; payload: Record<string, unknown> }) =>
      id
        ? adminApi.updateCategory(store.id, id, payload)
        : adminApi.createCategory(store.id, payload as Parameters<typeof adminApi.createCategory>[1]),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'categories'] });
      setDialogOpen(false);
      setEditing(null);
      setFeedback({ tone: 'success', msg: t('commerce.catalog.categories.savedToast') });
    },
    onError: (err) => setFormError(localizeApiError(err, t, 'commerce.catalog.categories.saveFailed')),
  });

  const archiveMutation = useMutation({
    mutationFn: (id: string) => adminApi.archiveCategory(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'categories'] });
      setArchiveTarget(null);
      setFeedback({ tone: 'success', msg: t('commerce.catalog.categories.archivedToast') });
    },
    onError: (err) => {
      setArchiveTarget(null);
      setFeedback({ tone: 'error', msg: localizeApiError(err, t, 'commerce.catalog.categories.archiveFailed') });
    },
  });

  const categories = query.data?.categories ?? [];

  const categoryById = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);

  // Order top-level categories then nested children visually
  const ordered = useMemo(() => {
    const result: Array<{ category: Category; depth: number }> = [];
    const byParent = new Map<string, Category[]>();
    for (const cat of categories) {
      const key = cat.parent_id ?? 'root';
      const arr = byParent.get(key) ?? [];
      arr.push(cat);
      byParent.set(key, arr);
    }
    const visited = new Set<string>();
    function visit(key: string, depth: number) {
      const list = [...(byParent.get(key) ?? [])].sort((a, b) => a.sort_order - b.sort_order);
      for (const item of list) {
        if (visited.has(item.id)) continue;
        visited.add(item.id);
        result.push({ category: item, depth });
        visit(item.id, Math.min(depth + 1, 4));
      }
    }
    visit('root', 0);
    for (const cat of categories) {
      if (!visited.has(cat.id)) result.push({ category: cat, depth: 0 });
    }
    return result;
  }, [categories]);

  function openCreate() {
    setEditing(null);
    setName('');
    setSlug('');
    setSlugTouched(false);
    setParentId('none');
    setDescription('');
    setImageUrl('');
    setSortOrder('0');
    setIsActive(true);
    setFormError('');
    setDialogOpen(true);
  }

  function openEdit(cat: Category) {
    setEditing(cat);
    setName(cat.name);
    setSlug(cat.slug);
    setSlugTouched(true);
    setParentId(cat.parent_id ?? 'none');
    setDescription(cat.description ?? '');
    setImageUrl(cat.image_url ?? '');
    setSortOrder(String(cat.sort_order));
    setIsActive(cat.is_active);
    setFormError('');
    setDialogOpen(true);
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError('');
    if (!name.trim() || !slug.trim()) {
      setFormError(t('commerce.catalog.categories.nameSlugRequired'));
      return;
    }

    const sortNum = Number.parseInt(sortOrder || '0', 10) || 0;
    if (editing) {
      const payload: Record<string, unknown> = {
        name: name.trim(),
        slug: slug.trim(),
        description: description.trim(),
        sort_order: sortNum,
        is_active: isActive,
      };
      if (parentId === 'none') {
        payload.clear_parent = true;
      } else {
        payload.parent_id = parentId;
      }
      if (imageUrl.trim()) {
        payload.image_url = imageUrl.trim();
      } else {
        payload.clear_image = true;
      }
      saveMutation.mutate({ id: editing.id, payload });
    } else {
      const payload: Record<string, unknown> = {
        name: name.trim(),
        slug: slug.trim(),
        description: description.trim(),
        sort_order: sortNum,
        is_active: isActive,
      };
      if (parentId !== 'none') payload.parent_id = parentId;
      if (imageUrl.trim()) payload.image_url = imageUrl.trim();
      saveMutation.mutate({ payload });
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('commerce.catalog.categories.title')}
        description={t('commerce.catalog.categories.subtitleFull')}
        actions={
          canManage ? (
            <Button size="sm" onClick={openCreate}>
              <Plus className="h-4 w-4" />
              {t('commerce.catalog.categories.newCategory')}
            </Button>
          ) : undefined
        }
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      {query.isLoading ? (
        <LoadingRows rows={5} />
      ) : query.isError ? (
        <InlineBanner tone="error" message={localizeApiError(query.error, t, 'commerce.catalog.categories.loadFailed')} />
      ) : ordered.length === 0 ? (
        <EmptyState
          title={t('commerce.catalog.categories.emptyTitle')}
          description={t('commerce.catalog.categories.emptyDesc')}
          action={
            canManage ? (
              <Button size="sm" onClick={openCreate}>
                <Plus className="h-4 w-4" />
                {t('commerce.catalog.categories.createCategory')}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('commerce.catalog.categories.colCategory')}</TableHead>
                <TableHead>{t('commerce.catalog.categories.colParent')}</TableHead>
                <TableHead>{t('commerce.catalog.categories.colSlug')}</TableHead>
                <TableHead>{t('commerce.catalog.categories.colSort')}</TableHead>
                <TableHead>{t('commerce.catalog.categories.colStatus')}</TableHead>
                <TableHead className="text-end">{t('commerce.catalog.categories.colActions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {ordered.map(({ category, depth }) => (
                <TableRow key={category.id}>
                  <TableCell>
                    <div className="font-medium flex items-center gap-2.5" style={{ paddingInlineStart: `${depth * 18}px` }}>
                      {depth > 0 && <span className="text-muted-foreground">└</span>}
                      <div className="h-8 w-8 rounded border border-border bg-muted overflow-hidden shrink-0 flex items-center justify-center">
                        {category.image_url ? (
                          <img
                            src={category.image_url}
                            alt={category.name}
                            className="h-full w-full object-cover"
                            loading="lazy"
                          />
                        ) : (
                          <ImageIcon className="h-3.5 w-3.5 text-muted-foreground/60" />
                        )}
                      </div>
                      <span>{category.name}</span>
                    </div>
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {category.parent_id
                      ? categoryById.get(category.parent_id)?.name ?? t('commerce.catalog.categories.parentFallback')
                      : t('commerce.catalog.categories.topLevel')}
                  </TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">
                    <bdi dir="ltr">/{category.slug}</bdi>
                  </TableCell>
                  <TableCell className="tabular-nums text-xs">{category.sort_order}</TableCell>
                  <TableCell>
                    <Badge variant={category.is_active ? 'success' : 'outline'}>
                      {category.is_active ? t('common.states.active') : t('common.states.inactive')}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-end">
                    <div className="inline-flex items-center gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={t('settings.store.translateAction', { name: category.name })}
                        onClick={() => setTranslateTarget(category)}
                      >
                        <Globe className="h-3.5 w-3.5 text-muted-foreground" />
                      </Button>
                      {canManage && (
                        <>
                          <Button size="sm" variant="ghost" onClick={() => openEdit(category)}>
                            {t('common.actions.edit')}
                          </Button>
                          {category.is_active && (
                            <Button
                              size="sm"
                              variant="ghost"
                              aria-label={t('commerce.catalog.categories.archiveAria', { name: category.name })}
                              onClick={() => setArchiveTarget(category)}
                            >
                              <Archive className="h-3.5 w-3.5 text-muted-foreground" />
                            </Button>
                          )}
                        </>
                      )}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>
              {editing
                ? t('commerce.catalog.categories.editTitle', { name: editing.name })
                : t('commerce.catalog.categories.newCategory')}
            </DialogTitle>
            <DialogDescription>{t('commerce.catalog.categories.dialogDesc')}</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSubmit} className="space-y-4">
            {formError && <InlineBanner tone="error" message={formError} />}

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="cat-name">{t('commerce.catalog.categories.nameLabel')}</Label>
                <Input
                  id="cat-name"
                  required
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (!slugTouched) setSlug(slugify(e.target.value));
                  }}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="cat-slug">{t('commerce.catalog.categories.colSlug')}</Label>
                <Input
                  id="cat-slug"
                  dir="ltr"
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

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="cat-parent">{t('commerce.catalog.categories.parent')}</Label>
                <Select dir={dir} value={parentId} onValueChange={setParentId}>
                  <SelectTrigger id="cat-parent">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">{t('commerce.catalog.categories.noneTopLevel')}</SelectItem>
                    {categories
                      .filter((c) => c.id !== editing?.id)
                      .map((c) => (
                        <SelectItem key={c.id} value={c.id}>
                          {c.name}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="cat-sort">{t('commerce.catalog.categories.sortOrder')}</Label>
                <Input
                  id="cat-sort"
                  type="number"
                  dir="ltr"
                  value={sortOrder}
                  onChange={(e) => setSortOrder(e.target.value)}
                />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="cat-desc">{t('commerce.catalog.categories.descriptionLabel')}</Label>
              <Textarea
                id="cat-desc"
                rows={2}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="cat-img">{t('commerce.catalog.categories.imageOptional')}</Label>
              {imageUrl.trim() && (
                <div className="flex items-center gap-3 rounded-md border border-border bg-muted/30 p-2">
                  <div className="h-14 w-20 rounded border border-border bg-muted overflow-hidden shrink-0">
                    <img
                      src={imageUrl.trim()}
                      alt={name || t('commerce.catalog.categories.previewAlt')}
                      className="h-full w-full object-cover"
                    />
                  </div>
                  <div className="min-w-0 flex-1 text-xs text-muted-foreground truncate font-mono" dir="ltr">
                    {imageUrl.trim()}
                  </div>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    aria-label={t('commerce.catalog.categories.clearImageAria')}
                    onClick={() => setImageUrl('')}
                  >
                    <X className="h-3.5 w-3.5" />
                  </Button>
                </div>
              )}
              <div className="flex flex-col sm:flex-row gap-2">
                <Input
                  id="cat-img"
                  dir="ltr"
                  className="font-mono text-xs flex-1"
                  value={imageUrl}
                  onChange={(e) => setImageUrl(e.target.value)}
                  placeholder={t('commerce.catalog.categories.imagePlaceholder')}
                />
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="shrink-0"
                  onClick={() => setMediaPickerOpen(true)}
                >
                  <ImageIcon className="h-3.5 w-3.5" />
                  {imageUrl.trim() ? t('commerce.catalog.categories.replaceImage') : t('commerce.catalog.categories.chooseFromMedia')}
                </Button>
              </div>
            </div>

            <label className="flex items-center gap-2 text-sm cursor-pointer">
              <Switch checked={isActive} onCheckedChange={setIsActive} />
              {t('commerce.catalog.categories.visibleOnStorefront')}
            </label>

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={saveMutation.isPending}>
                {saveMutation.isPending ? t('common.actions.saving') : t('commerce.catalog.categories.saveCategory')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(archiveTarget)}
        onOpenChange={(open) => !open && setArchiveTarget(null)}
        title={t('commerce.catalog.categories.archiveConfirmTitle', { name: archiveTarget?.name ?? 'category' })}
        description={t('commerce.catalog.categories.archiveConfirmDesc')}
        confirmLabel={t('commerce.catalog.categories.archiveConfirmBtn')}
        busy={archiveMutation.isPending}
        onConfirm={() => archiveTarget && archiveMutation.mutate(archiveTarget.id)}
      />

      <MediaPickerDialog
        open={mediaPickerOpen}
        onOpenChange={setMediaPickerOpen}
        storeId={store.id}
        title={t('commerce.catalog.categories.pickerTitle')}
        description={t('commerce.catalog.categories.pickerDesc')}
        selectedUrl={imageUrl.trim() || null}
        onSelect={(asset) => {
          if (asset.url) setImageUrl(asset.url);
        }}
      />

      <CategoryTranslationsDialog
        category={translateTarget}
        open={Boolean(translateTarget)}
        onOpenChange={(open) => !open && setTranslateTarget(null)}
      />
    </div>
  );
}
