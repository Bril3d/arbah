import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Globe } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import type { Category, CategoryTranslation } from '@/lib/types';
import { LOCALE_META, type SupportedLocale } from '@/i18n/config';
import { useI18n } from '@/i18n';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { InlineBanner, LoadingRows } from '@/components/shared/ui-states';

export function CategoryTranslationsDialog({
  category,
  open,
  onOpenChange,
}: {
  category: Category | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { store, canManage } = useStoreSession();
  const { t, dir } = useI18n();
  const qc = useQueryClient();

  const localeQuery = useQuery({
    queryKey: ['store', store.id, 'locale-settings'],
    queryFn: () => adminApi.getStoreLocaleSettings(store.id),
    enabled: open,
  });

  const trQuery = useQuery({
    queryKey: ['store', store.id, 'categories', category?.id, 'translations'],
    queryFn: () => adminApi.getCategoryTranslations(store.id, category!.id),
    enabled: open && Boolean(category),
  });

  const enabledLocales: SupportedLocale[] =
    localeQuery.data?.locale.enabled_locales ?? ['en', 'fr', 'ar'];
  const defaultLocale: SupportedLocale =
    localeQuery.data?.locale.default_locale ?? 'en';

  const [activeLocale, setActiveLocale] = useState<SupportedLocale>(defaultLocale);
  const [drafts, setDrafts] = useState<Record<string, CategoryTranslation>>({});
  const [dirtyLocales, setDirtyLocales] = useState<Set<SupportedLocale>>(new Set());
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);
  const [confirmDiscardOpen, setConfirmDiscardOpen] = useState(false);

  useEffect(() => {
    if (!open) {
      setFeedback(null);
      setDirtyLocales(new Set());
      setConfirmDiscardOpen(false);
      return;
    }
    if (trQuery.data?.translations) {
      setDrafts(trQuery.data.translations);
      setDirtyLocales(new Set());
    }
  }, [open, trQuery.data]);

  useEffect(() => {
    if (!enabledLocales.includes(activeLocale) && enabledLocales[0]) {
      setActiveLocale(enabledLocales[0]);
    }
  }, [enabledLocales, activeLocale]);

  const saveMutation = useMutation({
    mutationFn: () => {
      if (dirtyLocales.size === 0) {
        return Promise.resolve({ translations: drafts });
      }
      // Send only modified locales so concurrent edits to other locales merge safely server-side.
      const patch: Record<string, CategoryTranslation> = {};
      for (const loc of dirtyLocales) {
        patch[loc] = drafts[loc] ?? { name: '', description: '' };
      }
      return adminApi.updateCategoryTranslations(store.id, category!.id, patch);
    },
    onSuccess: (res) => {
      qc.setQueryData(['store', store.id, 'categories', category?.id, 'translations'], res);
      setDrafts(res.translations ?? {});
      setDirtyLocales(new Set());
      setFeedback({ tone: 'success', msg: t('common.states.success') });
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'categories'] });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('common.errors.generic') }),
  });

  function updateField(loc: SupportedLocale, field: keyof CategoryTranslation, value: string) {
    setFeedback(null);
    setDirtyLocales((prev) => {
      const next = new Set(prev);
      next.add(loc);
      return next;
    });
    setDrafts((prev) => ({
      ...prev,
      [loc]: { ...(prev[loc] ?? {}), [field]: value },
    }));
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && dirtyLocales.size > 0 && !saveMutation.isPending) {
      setConfirmDiscardOpen(true);
      return;
    }
    onOpenChange(nextOpen);
  }

  return (
    <>
      <Dialog open={open} onOpenChange={handleOpenChange}>
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Globe className="h-4 w-4 text-primary shrink-0" />
              <span>
                {t('settings.store.categoryTranslationsTitle')} — {category?.name ?? ''}
              </span>
            </DialogTitle>
            <DialogDescription>
              {t('settings.store.categoryTranslationsDescription')}
            </DialogDescription>
          </DialogHeader>

          {!canManage && (
            <InlineBanner tone="info" message={t('settings.store.readOnlyHint')} />
          )}

          {trQuery.isLoading ? (
            <LoadingRows rows={3} />
          ) : trQuery.isError ? (
            <InlineBanner
              tone="error"
              message={trQuery.error instanceof Error ? trQuery.error.message : t('common.errors.loadFailed')}
            />
          ) : (
            <div className="space-y-4">
              {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}
              <Tabs
                dir={dir}
                value={activeLocale}
                onValueChange={(v) => setActiveLocale(v as SupportedLocale)}
                className="space-y-4"
              >
                <TabsList className="flex flex-wrap h-auto gap-1">
                  {enabledLocales.map((loc) => {
                    const meta = LOCALE_META[loc];
                    const entry = drafts[loc];
                    const isDirty = dirtyLocales.has(loc);
                    const hasContent = Boolean(entry && (entry.name?.trim() || entry.description?.trim()));
                    return (
                      <TabsTrigger key={loc} value={loc} className="gap-1.5">
                        <span lang={loc} dir={meta.dir}>
                          {meta.nativeName}
                        </span>
                        {loc === defaultLocale && (
                          <Badge variant="secondary" className="text-[10px] px-1.5 py-0">
                            {t('settings.store.defaultLocale')}
                          </Badge>
                        )}
                        {isDirty ? (
                          <Badge variant="outline" className="text-[10px] px-1.5 py-0 border-warning text-warning">
                            {t('settings.store.unsavedLocaleBadge')}
                          </Badge>
                        ) : !hasContent ? (
                          <span
                            className="h-1.5 w-1.5 rounded-full bg-warning"
                            title={t('settings.store.missingTranslation')}
                            aria-label={t('settings.store.missingTranslation')}
                          />
                        ) : null}
                      </TabsTrigger>
                    );
                  })}
                </TabsList>

                {enabledLocales.map((loc) => {
                  const meta = LOCALE_META[loc];
                  const entry = drafts[loc] ?? {};
                  return (
                    <TabsContent key={loc} value={loc} className="space-y-3" dir={meta.dir}>
                      <div className="space-y-1.5">
                        <Label htmlFor={`cat-tr-name-${loc}`}>{t('commerce.catalog.categories.name')}</Label>
                        <Input
                          id={`cat-tr-name-${loc}`}
                          disabled={!canManage}
                          lang={loc}
                          dir={meta.dir}
                          placeholder={category?.name ?? ''}
                          value={entry.name ?? ''}
                          onChange={(e) => updateField(loc, 'name', e.target.value)}
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor={`cat-tr-desc-${loc}`}>{t('commerce.catalog.products.description')}</Label>
                        <Textarea
                          id={`cat-tr-desc-${loc}`}
                          disabled={!canManage}
                          lang={loc}
                          dir={meta.dir}
                          rows={3}
                          placeholder={category?.description ?? ''}
                          value={entry.description ?? ''}
                          onChange={(e) => updateField(loc, 'description', e.target.value)}
                        />
                      </div>
                      <p className="text-xs text-muted-foreground">
                        {t('settings.store.fallbackHint')}
                      </p>
                    </TabsContent>
                  );
                })}
              </Tabs>
            </div>
          )}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => handleOpenChange(false)}>
              {t('common.actions.close')}
            </Button>
            {canManage && (
              <Button
                type="button"
                disabled={saveMutation.isPending || trQuery.isLoading || trQuery.isError || dirtyLocales.size === 0}
                onClick={() => saveMutation.mutate()}
              >
                {saveMutation.isPending ? t('common.actions.saving') : t('common.actions.saveChanges')}
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={confirmDiscardOpen} onOpenChange={setConfirmDiscardOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('settings.store.discardTitle')}</AlertDialogTitle>
            <AlertDialogDescription>{t('settings.store.discardBody')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('settings.store.keepEditing')}</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                setConfirmDiscardOpen(false);
                setDirtyLocales(new Set());
                onOpenChange(false);
              }}
            >
              {t('settings.store.discardAndClose')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
