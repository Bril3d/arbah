import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Globe } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import type { ProductTranslation } from '@/lib/types';
import { LOCALE_META, type SupportedLocale } from '@/i18n/config';
import { useI18n } from '@/i18n';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { InlineBanner, LoadingRows } from '@/components/shared/ui-states';

export function ProductTranslationsCard({ productId }: { productId: string }) {
  const { store, canManage } = useStoreSession();
  const { t, dir } = useI18n();
  const qc = useQueryClient();

  const localeQuery = useQuery({
    queryKey: ['store', store.id, 'locale-settings'],
    queryFn: () => adminApi.getStoreLocaleSettings(store.id),
  });
  const trQuery = useQuery({
    queryKey: ['store', store.id, 'products', productId, 'translations'],
    queryFn: () => adminApi.getProductTranslations(store.id, productId),
  });

  const enabledLocales: SupportedLocale[] =
    localeQuery.data?.locale.enabled_locales ?? ['en', 'fr', 'ar'];
  const defaultLocale: SupportedLocale =
    localeQuery.data?.locale.default_locale ?? 'en';

  const [activeLocale, setActiveLocale] = useState<SupportedLocale>(defaultLocale);
  const [drafts, setDrafts] = useState<Record<string, ProductTranslation>>({});
  const [dirtyLocales, setDirtyLocales] = useState<Set<SupportedLocale>>(new Set());
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  useEffect(() => {
    if (trQuery.data?.translations) {
      setDrafts(trQuery.data.translations);
      setDirtyLocales(new Set());
    }
  }, [trQuery.data]);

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
      const patch: Record<string, ProductTranslation> = {};
      for (const loc of dirtyLocales) {
        patch[loc] = drafts[loc] ?? {};
      }
      return adminApi.updateProductTranslations(store.id, productId, patch);
    },
    onSuccess: (res) => {
      qc.setQueryData(['store', store.id, 'products', productId, 'translations'], res);
      setDrafts(res.translations ?? {});
      setDirtyLocales(new Set());
      setFeedback({ tone: 'success', msg: t('common.states.success') });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('common.errors.generic') }),
  });

  function updateField(loc: SupportedLocale, field: keyof ProductTranslation, value: string) {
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

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Globe className="h-4 w-4 text-primary shrink-0" />
          <span>{t('settings.store.productTranslationsTitle')}</span>
        </CardTitle>
        <CardDescription>
          {t('settings.store.productTranslationsDescription')}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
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
          <>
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
                  const hasContent = Boolean(
                    entry &&
                      (entry.name?.trim() ||
                        entry.description?.trim() ||
                        entry.short_description?.trim() ||
                        entry.seo_title?.trim() ||
                        entry.seo_description?.trim()),
                  );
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
                      <Label htmlFor={`prod-tr-name-${loc}`}>{t('commerce.catalog.products.columns.product')}</Label>
                      <Input
                        id={`prod-tr-name-${loc}`}
                        disabled={!canManage}
                        lang={loc}
                        dir={meta.dir}
                        value={entry.name ?? ''}
                        onChange={(e) => updateField(loc, 'name', e.target.value)}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor={`prod-tr-short-${loc}`}>{t('commerce.catalog.products.shortDescription')}</Label>
                      <Input
                        id={`prod-tr-short-${loc}`}
                        disabled={!canManage}
                        lang={loc}
                        dir={meta.dir}
                        value={entry.short_description ?? ''}
                        onChange={(e) => updateField(loc, 'short_description', e.target.value)}
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor={`prod-tr-desc-${loc}`}>{t('commerce.catalog.products.description')}</Label>
                      <Textarea
                        id={`prod-tr-desc-${loc}`}
                        disabled={!canManage}
                        lang={loc}
                        dir={meta.dir}
                        rows={4}
                        value={entry.description ?? ''}
                        onChange={(e) => updateField(loc, 'description', e.target.value)}
                      />
                    </div>
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                      <div className="space-y-1.5">
                        <Label htmlFor={`prod-tr-seotitle-${loc}`}>{t('commerce.catalog.products.seoTitle')}</Label>
                        <Input
                          id={`prod-tr-seotitle-${loc}`}
                          disabled={!canManage}
                          lang={loc}
                          dir={meta.dir}
                          value={entry.seo_title ?? ''}
                          onChange={(e) => updateField(loc, 'seo_title', e.target.value)}
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label htmlFor={`prod-tr-seodesc-${loc}`}>{t('commerce.catalog.products.seoDescription')}</Label>
                        <Input
                          id={`prod-tr-seodesc-${loc}`}
                          disabled={!canManage}
                          lang={loc}
                          dir={meta.dir}
                          value={entry.seo_description ?? ''}
                          onChange={(e) => updateField(loc, 'seo_description', e.target.value)}
                        />
                      </div>
                    </div>
                    <p className="text-xs text-muted-foreground">
                      {t('settings.store.fallbackHint')}
                    </p>
                  </TabsContent>
                );
              })}
            </Tabs>

            {canManage && (
              <Button
                type="button"
                disabled={saveMutation.isPending || dirtyLocales.size === 0}
                onClick={() => saveMutation.mutate()}
              >
                {saveMutation.isPending ? t('common.actions.saving') : t('common.actions.saveChanges')}
              </Button>
            )}
          </>
        )}
      </CardContent>
    </Card>
  );
}
