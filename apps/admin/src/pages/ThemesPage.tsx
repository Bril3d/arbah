import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useBlocker } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Check,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  Globe,
  Paintbrush,
  RefreshCw,
  RotateCcw,
  Save,
  UploadCloud,
} from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { useI18n } from '@/i18n';
import { useStoreSession } from '@/lib/store-context';
import {
  DEFAULT_ALLOWED_SECTIONS,
  buildPreviewOrigin,
  buildPreviewUrl,
  validateThemeConfig,
} from '@/lib/theme-validation';
import type {
  PageKey,
  PreviewSessionCreated,
  StoreThemeConfig,
  ThemeConfigDocument,
  ThemeKey,
} from '@/lib/types';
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import {
  ConfirmActionDialog,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';
import { ThemeBrandingForm } from '@/components/themes/ThemeBrandingForm';
import { ThemeLiveSummary } from '@/components/themes/ThemeLiveSummary';
import { ThemeSectionsEditor } from '@/components/themes/ThemeSectionsEditor';
import { ThemeSelector } from '@/components/themes/ThemeSelector';

function cloneDoc(doc: ThemeConfigDocument): ThemeConfigDocument {
  return JSON.parse(JSON.stringify(doc)) as ThemeConfigDocument;
}

const PUB_COPY = {
  en: {
    unpublishedTitle: 'Your store is unpublished',
    unpublishedDesc: 'Configure your storefront and preview it privately before making it public.',
    liveTitle: 'Your store is live',
    liveDesc: 'Public visitors can browse and order from this storefront.',
    unpublishedChanges: 'You have unpublished draft edits.',
    previewBtn: 'Preview store',
    publishBtn: 'Publish store',
    unpublishBtn: 'Unpublish',
    openStoreBtn: 'Open store',
    copyLinkBtn: 'Copy link',
    copiedBtn: 'Copied',
    unpublishConfirmTitle: 'Unpublish your storefront?',
    unpublishConfirmDesc: 'Public visitors will stop seeing your storefront until you publish again. Your draft, products, orders, and admin access are preserved.',
    unpublishConfirmLabel: 'Unpublish store',
    unpublishSuccess: 'Storefront unpublished. Public access is now disabled while your data and draft remain intact.',
    guardrailNoProducts: 'No active products yet — visitors will see an empty catalog until you add one.',
    guardrailNoPayments: 'No payment method enabled yet — enable Cash on Delivery so customers can complete orders.',
  },
  fr: {
    unpublishedTitle: 'Votre boutique est non publiée',
    unpublishedDesc: 'Configurez votre boutique et prévisualisez-la en privé avant de la rendre publique.',
    liveTitle: 'Votre boutique est en ligne',
    liveDesc: 'Les visiteurs peuvent parcourir votre boutique et passer commande.',
    unpublishedChanges: 'Vous avez des modifications brouillon non publiées.',
    previewBtn: 'Prévisualiser',
    publishBtn: 'Publier la boutique',
    unpublishBtn: 'Dépublier',
    openStoreBtn: 'Ouvrir la boutique',
    copyLinkBtn: 'Copier le lien',
    copiedBtn: 'Copié',
    unpublishConfirmTitle: 'Dépublier votre boutique ?',
    unpublishConfirmDesc: 'Les visiteurs ne verront plus votre boutique jusqu’à une nouvelle publication. Votre brouillon, vos produits, vos commandes et votre accès admin sont conservés.',
    unpublishConfirmLabel: 'Dépublier',
    unpublishSuccess: 'Boutique dépubliée. L’accès public est désactivé et toutes vos données restent conservées.',
    guardrailNoProducts: 'Aucun produit actif — les visiteurs verront un catalogue vide tant que vous n’en ajoutez pas.',
    guardrailNoPayments: 'Aucun mode de paiement activé — activez le paiement à la livraison (COD) pour recevoir des commandes.',
  },
  ar: {
    unpublishedTitle: 'متجرك غير منشور بعد',
    unpublishedDesc: 'اضبط مظهر متجرك وعاينه بشكل خاص قبل نشره للعملاء.',
    liveTitle: 'متجرك منشور ومتاح الآن',
    liveDesc: 'يمكن للزوار تصفح المتجر وإتمام الطلبات مباشرة.',
    unpublishedChanges: 'لديك تعديلات مسودة غير منشورة.',
    previewBtn: 'معاينة المتجر',
    publishBtn: 'نشر المتجر',
    unpublishBtn: 'إلغاء النشر',
    openStoreBtn: 'فتح المتجر',
    copyLinkBtn: 'نسخ الرابط',
    copiedBtn: 'تم النسخ',
    unpublishConfirmTitle: 'إلغاء نشر المتجر؟',
    unpublishConfirmDesc: 'لن يتمكن الزوار من رؤية المتجر حتى تعيد نشره. تبقى المسودة والمنتجات والطلبات ولوحة التحكم محفوظة بالكامل.',
    unpublishConfirmLabel: 'إلغاء النشر',
    unpublishSuccess: 'تم إلغاء نشر المتجر مع الاحتفاظ بجميع بياناتك ومسودتك.',
    guardrailNoProducts: 'لا توجد منتجات نشطة بعد — سيرى الزوار كتالوجًا فارغًا حتى تضيف منتجًا.',
    guardrailNoPayments: 'لم يتم تفعيل أي طريقة دفع بعد — فعّل الدفع عند الاستلام ليتمكن العملاء من إتمام الطلب.',
  },
} as const;

export function ThemesPage() {
  const { store, canManage } = useStoreSession();
  const { locale, dir } = useI18n();
  const pubCopy = PUB_COPY[locale] ?? PUB_COPY.en;
  const qc = useQueryClient();

  const [draft, setDraft] = useState<ThemeConfigDocument | null>(null);
  const [baseSnapshot, setBaseSnapshot] = useState<string>('');
  const [syncedRevision, setSyncedRevision] = useState<number | null>(null);
  const [syncedThemeKey, setSyncedThemeKey] = useState<ThemeKey | null>(null);

  const [editorTab, setEditorTab] = useState<'branding' | 'sections'>('branding');
  const [activePage, setActivePage] = useState<PageKey>('home');
  const [selectedSectionId, setSelectedSectionId] = useState<string | null>(null);

  const [conflictState, setConflictState] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{
    tone: 'success' | 'error' | 'info' | 'warning';
    title?: string;
    msg: string;
  } | null>(null);

  const [publishConfirmOpen, setPublishConfirmOpen] = useState(false);
  const [unpublishConfirmOpen, setUnpublishConfirmOpen] = useState(false);
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false);
  const [pendingSwitchKey, setPendingSwitchKey] = useState<ThemeKey | null>(null);
  const [dirtyPreviewPromptOpen, setDirtyPreviewPromptOpen] = useState(false);
  const [copiedStoreUrl, setCopiedStoreUrl] = useState(false);

  const [previewSession, setPreviewSession] = useState<PreviewSessionCreated | null>(null);
  const [previewZeroDomainsError, setPreviewZeroDomainsError] = useState(false);
  const [lastOpenedPreviewUrl, setLastOpenedPreviewUrl] = useState<string | null>(null);

  const themesQuery = useQuery({
    queryKey: ['store', store.id, 'themes'],
    queryFn: () => adminApi.getStoreThemes(store.id),
  });

  const categoriesQuery = useQuery({
    queryKey: ['store', store.id, 'categories'],
    queryFn: () => adminApi.listCategories(store.id),
  });

  const domainsQuery = useQuery({
    queryKey: ['store', store.id, 'domains'],
    queryFn: () => adminApi.listDomains(store.id),
    enabled: canManage,
  });

  const activeProductsProbe = useQuery({
    queryKey: ['store', store.id, 'products', { page: 1, limit: 1, status: 'active', probe: true }],
    queryFn: () => adminApi.listProducts(store.id, { page: 1, limit: 1, status: 'active' }),
    enabled: canManage,
    staleTime: 20_000,
  });

  const paymentMethodsProbe = useQuery({
    queryKey: ['store', store.id, 'payment-methods', 'probe'],
    queryFn: () => adminApi.listPaymentMethods(store.id),
    enabled: canManage,
    staleTime: 20_000,
  });

  const publishWarnings = useMemo(() => {
    const warnings: string[] = [];
    if (activeProductsProbe.isSuccess && (activeProductsProbe.data?.pagination?.total ?? 0) === 0) {
      warnings.push(pubCopy.guardrailNoProducts);
    }
    if (paymentMethodsProbe.isSuccess && !paymentMethodsProbe.data?.payment_methods?.some((pm) => pm.enabled)) {
      warnings.push(pubCopy.guardrailNoPayments);
    }
    return warnings;
  }, [activeProductsProbe.isSuccess, activeProductsProbe.data, paymentMethodsProbe.isSuccess, paymentMethodsProbe.data, pubCopy]);

  const overview = themesQuery.data;
  const activeThemeKey: ThemeKey = overview?.active_theme_key ?? 'moto';

  const activeConfig: StoreThemeConfig | undefined = useMemo(() => {
    if (!overview) return undefined;
    return (
      overview.configs.find((c) => c.theme_key === overview.active_theme_key) ??
      overview.configs[0]
    );
  }, [overview]);

  const activeMeta = useMemo(() => {
    if (!overview) return undefined;
    return (
      overview.registry.find((r) => r.key === activeThemeKey) ?? overview.registry[0]
    );
  }, [overview, activeThemeKey]);

  const isDirty = useMemo(() => {
    if (!draft || !baseSnapshot) return false;
    return JSON.stringify(draft) !== baseSnapshot;
  }, [draft, baseSnapshot]);

  // Initialize / resync local draft when active theme changes or clean server revision advances
  useEffect(() => {
    if (!activeConfig) return;
    const incomingJson = JSON.stringify(activeConfig.draft_config);
    const themeChanged = syncedThemeKey !== activeConfig.theme_key;
    const serverChangedWhileClean =
      !isDirty && syncedRevision !== activeConfig.revision;

    if (draft === null || themeChanged || serverChangedWhileClean) {
      setDraft(cloneDoc(activeConfig.draft_config));
      setBaseSnapshot(incomingJson);
      setSyncedRevision(activeConfig.revision);
      setSyncedThemeKey(activeConfig.theme_key);
      setSelectedSectionId(activeConfig.draft_config.pages.home.sections[0]?.id ?? null);
    }
  }, [activeConfig, draft, isDirty, syncedRevision, syncedThemeKey]);

  // Browser tab unload guard
  useEffect(() => {
    if (!isDirty) return;
    function handleBeforeUnload(e: BeforeUnloadEvent) {
      e.preventDefault();
      e.returnValue = '';
    }
    window.addEventListener('beforeunload', handleBeforeUnload);
    return () => window.removeEventListener('beforeunload', handleBeforeUnload);
  }, [isDirty]);

  const shouldBlockNavigation = useCallback(() => isDirty, [isDirty]);

  // In-app TanStack Router navigation guard
  const navBlocker = useBlocker({
    shouldBlockFn: shouldBlockNavigation,
    enableBeforeUnload: isDirty,
    disabled: !isDirty,
    withResolver: true,
  });

  const allowedSections = activeMeta?.allowed_sections ?? DEFAULT_ALLOWED_SECTIONS;

  const validationIssues = useMemo(() => {
    if (!draft) return [];
    return validateThemeConfig(draft, allowedSections);
  }, [draft, allowedSections]);

  const verifiedDomains = useMemo(() => {
    const list = domainsQuery.data?.domains;
    if (!Array.isArray(list)) return null;
    return list.filter((d) => d.verification_status === 'verified');
  }, [domainsQuery.data]);

  const hasConfirmedZeroDomains = verifiedDomains !== null && verifiedDomains.length === 0;

  function applyUpdatedThemeConfig(updated: StoreThemeConfig) {
    setDraft(cloneDoc(updated.draft_config));
    setBaseSnapshot(JSON.stringify(updated.draft_config));
    setSyncedRevision(updated.revision);
    setSyncedThemeKey(updated.theme_key);
    setConflictState(null);
  }

  function handleMutationError(err: unknown, fallbackMessage: string) {
    if (err instanceof ApiError && (err.status === 409 || err.code === 'revision_conflict')) {
      setConflictState(
        err.message ||
          'Another operator updated this theme configuration since you loaded it. Reload the latest version before saving.',
      );
      return;
    }
    setFeedback({
      tone: 'error',
      msg: err instanceof Error ? err.message : fallbackMessage,
    });
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!draft || !activeConfig) throw new Error('Theme draft is not loaded.');
      return adminApi.saveThemeDraft(store.id, activeConfig.theme_key, {
        expected_revision: activeConfig.revision,
        config: draft,
      });
    },
    onSuccess: (res) => {
      applyUpdatedThemeConfig(res.theme);
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'themes'] });
      setFeedback({
        tone: 'success',
        msg: `Draft saved (Rev #${res.theme.revision}).`,
      });
    },
    onError: (err) => handleMutationError(err, 'Unable to save theme draft.'),
  });

  const publishMutation = useMutation({
    mutationFn: async () => {
      if (!activeConfig) throw new Error('Theme config is not loaded.');
      return adminApi.publishTheme(store.id, activeConfig.theme_key, {
        expected_revision: activeConfig.revision,
        activate: true,
      });
    },
    onSuccess: (res) => {
      setPublishConfirmOpen(false);
      applyUpdatedThemeConfig(res.theme);
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'themes'] });
      setFeedback({
        tone: 'success',
        msg: `Theme published live at Rev #${res.theme.published_revision ?? res.theme.revision}.`,
      });
    },
    onError: (err) => {
      setPublishConfirmOpen(false);
      handleMutationError(err, 'Unable to publish theme.');
    },
  });

  const unpublishMutation = useMutation({
    mutationFn: async () => {
      if (!activeConfig) throw new Error('Theme config is not loaded.');
      return adminApi.unpublishTheme(store.id, activeConfig.theme_key, {
        expected_revision: activeConfig.revision,
      });
    },
    onSuccess: (res) => {
      setUnpublishConfirmOpen(false);
      applyUpdatedThemeConfig(res.theme);
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'themes'] });
      setFeedback({
        tone: 'info',
        msg: pubCopy.unpublishSuccess,
      });
    },
    onError: (err) => {
      setUnpublishConfirmOpen(false);
      handleMutationError(err, 'Unable to unpublish storefront.');
    },
  });

  const resetMutation = useMutation({
    mutationFn: async () => {
      if (!activeConfig) throw new Error('Theme config is not loaded.');
      return adminApi.resetThemeDraft(store.id, activeConfig.theme_key, {
        expected_revision: activeConfig.revision,
      });
    },
    onSuccess: (res) => {
      setResetConfirmOpen(false);
      applyUpdatedThemeConfig(res.theme);
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'themes'] });
      setFeedback({
        tone: 'success',
        msg: 'Draft reset to last published configuration.',
      });
    },
    onError: (err) => {
      setResetConfirmOpen(false);
      handleMutationError(err, 'Unable to reset theme draft.');
    },
  });

  const switchMutation = useMutation({
    mutationFn: async (nextKey: ThemeKey) => {
      if (!overview) throw new Error('Themes not loaded.');
      return adminApi.switchActiveTheme(store.id, {
        theme_key: nextKey,
        expected_selection_revision: overview.selection_revision,
      });
    },
    onSuccess: (res) => {
      setPendingSwitchKey(null);
      applyUpdatedThemeConfig(res.theme);
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'themes'] });
      setFeedback({
        tone: 'success',
        msg: `Switched active storefront theme to ${res.active_theme_key}.`,
      });
    },
    onError: (err) => {
      setPendingSwitchKey(null);
      handleMutationError(err, 'Unable to switch theme.');
    },
  });

  const previewMutation = useMutation({
    mutationFn: async (themeKey: ThemeKey) =>
      adminApi.createThemePreviewSession(store.id, themeKey),
    onSuccess: (res) => {
      setPreviewZeroDomainsError(false);
      if (res.preview_domains.length === 0) {
        setPreviewZeroDomainsError(true);
        return;
      }
      if (res.preview_domains.length === 1) {
        const domain = res.preview_domains[0]!;
        const url = buildPreviewUrl(domain, res.exchange_code);
        setLastOpenedPreviewUrl(url);
        window.open(url, '_blank', 'noopener,noreferrer');
        setFeedback({
          tone: 'info',
          title: 'Draft preview session created',
          msg: `Preview link opened for ${domain} (valid briefly for single-use entry).`,
        });
        return;
      }
      setPreviewSession(res);
    },
    onError: (err) =>
      setFeedback({
        tone: 'error',
        msg: err instanceof Error ? err.message : 'Unable to create preview session.',
      }),
  });

  async function handleReloadLatest() {
    setConflictState(null);
    setFeedback(null);
    const refreshed = await qc.fetchQuery({
      queryKey: ['store', store.id, 'themes'],
      queryFn: () => adminApi.getStoreThemes(store.id),
    });
    const nextCfg =
      refreshed.configs.find((c) => c.theme_key === refreshed.active_theme_key) ??
      refreshed.configs[0];
    if (nextCfg) {
      applyUpdatedThemeConfig(nextCfg);
      setFeedback({
        tone: 'info',
        msg: `Reloaded latest server draft (Rev #${nextCfg.revision}).`,
      });
    }
  }

  function handlePreviewClick() {
    if (!activeConfig) return;
    setFeedback(null);
    if (canManage && isDirty) {
      setDirtyPreviewPromptOpen(true);
      return;
    }
    previewMutation.mutate(activeConfig.theme_key);
  }

  async function handleSaveAndPreview() {
    if (!activeConfig) return;
    setDirtyPreviewPromptOpen(false);
    try {
      const saved = await saveMutation.mutateAsync();
      previewMutation.mutate(saved.theme.theme_key);
    } catch {
      // Save error is handled by saveMutation.onError
    }
  }

  function handleSwitchRequest(nextKey: ThemeKey) {
    if (!canManage) return;
    if (isDirty) {
      setPendingSwitchKey(nextKey);
      return;
    }
    switchMutation.mutate(nextKey);
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Storefront themes"
        description="Configure your active storefront theme, design tokens, branding, and bounded page sections."
        actions={
          activeConfig ? (
            <>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={
                  previewMutation.isPending ||
                  saveMutation.isPending ||
                  (canManage && hasConfirmedZeroDomains)
                }
                onClick={handlePreviewClick}
              >
                <Eye className="h-4 w-4" />
                {previewMutation.isPending ? 'Preparing preview…' : 'Preview draft'}
              </Button>

              {canManage && (
                <>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={resetMutation.isPending || (!isDirty && !activeConfig.has_unpublished_changes)}
                    onClick={() => setResetConfirmOpen(true)}
                  >
                    <RotateCcw className="h-4 w-4" />
                    Reset draft
                  </Button>

                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={!isDirty || validationIssues.length > 0 || saveMutation.isPending}
                    onClick={() => {
                      setFeedback(null);
                      saveMutation.mutate();
                    }}
                  >
                    <Save className="h-4 w-4" />
                    {saveMutation.isPending ? 'Saving…' : 'Save draft'}
                  </Button>

                  <Button
                    type="button"
                    size="sm"
                    disabled={
                      isDirty ||
                      validationIssues.length > 0 ||
                      publishMutation.isPending ||
                      saveMutation.isPending
                    }
                    onClick={() => {
                      setFeedback(null);
                      setPublishConfirmOpen(true);
                    }}
                  >
                    <UploadCloud className="h-4 w-4" />
                    {publishMutation.isPending ? 'Publishing…' : 'Publish'}
                  </Button>
                </>
              )}
            </>
          ) : undefined
        }
      />

      {activeConfig && (() => {
        const isLive = Boolean(activeConfig.published_revision && activeConfig.published_revision > 0);
        const primaryDomain = verifiedDomains?.find((d) => d.is_primary)?.domain ?? verifiedDomains?.[0]?.domain ?? null;
        const publicUrl = primaryDomain ? buildPreviewOrigin(primaryDomain) : null;
        return (
          <Card
            dir={dir}
            data-storefront-publication-card
            data-publication-state={isLive ? 'published' : 'unpublished'}
            className={isLive ? 'border-emerald-200 bg-emerald-50/40' : 'border-amber-200 bg-amber-50/40'}
          >
            <CardContent className="p-4 flex flex-col md:flex-row md:items-center justify-between gap-4">
              <div className="space-y-1 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <Globe className={`h-4 w-4 shrink-0 ${isLive ? 'text-emerald-700' : 'text-amber-700'}`} />
                  <h2 className="text-sm font-semibold text-foreground">
                    {isLive ? pubCopy.liveTitle : pubCopy.unpublishedTitle}
                  </h2>
                  <Badge variant={isLive ? 'success' : 'secondary'}>
                    {isLive ? 'Live' : 'Draft'}
                  </Badge>
                </div>
                <p className="text-xs text-muted-foreground">
                  {isLive ? pubCopy.liveDesc : pubCopy.unpublishedDesc}
                  {isLive && (isDirty || activeConfig.has_unpublished_changes) ? ` ${pubCopy.unpublishedChanges}` : ''}
                </p>
                {publicUrl && (
                  <p className="text-xs font-mono text-foreground/80 truncate" dir="ltr">
                    {publicUrl}
                  </p>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2 shrink-0">
                {isLive && publicUrl ? (
                  <>
                    <Button asChild size="sm" variant="default">
                      <a href={publicUrl} target="_blank" rel="noopener noreferrer" data-open-store-link>
                        <ExternalLink className="h-3.5 w-3.5" />
                        {pubCopy.openStoreBtn}
                      </a>
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        void navigator.clipboard?.writeText(publicUrl).then(() => {
                          setCopiedStoreUrl(true);
                          window.setTimeout(() => setCopiedStoreUrl(false), 1800);
                        });
                      }}
                    >
                      {copiedStoreUrl ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                      {copiedStoreUrl ? pubCopy.copiedBtn : pubCopy.copyLinkBtn}
                    </Button>
                    {canManage && (
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled={unpublishMutation.isPending}
                        onClick={() => {
                          setFeedback(null);
                          setUnpublishConfirmOpen(true);
                        }}
                      >
                        <EyeOff className="h-3.5 w-3.5" />
                        {pubCopy.unpublishBtn}
                      </Button>
                    )}
                  </>
                ) : (
                  <>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={previewMutation.isPending || saveMutation.isPending || (canManage && hasConfirmedZeroDomains)}
                      onClick={handlePreviewClick}
                    >
                      <Eye className="h-3.5 w-3.5" />
                      {pubCopy.previewBtn}
                    </Button>
                    {canManage && (
                      <Button
                        type="button"
                        size="sm"
                        disabled={isDirty || validationIssues.length > 0 || publishMutation.isPending || saveMutation.isPending}
                        onClick={() => {
                          setFeedback(null);
                          setPublishConfirmOpen(true);
                        }}
                      >
                        <UploadCloud className="h-3.5 w-3.5" />
                        {pubCopy.publishBtn}
                      </Button>
                    )}
                  </>
                )}
              </div>
            </CardContent>
          </Card>
        );
      })()}

      {!canManage && (
        <InlineBanner
          tone="info"
          title="Read-only theme access"
          message="Your staff role can inspect storefront theme settings and open a draft preview, while editing, saving, switching, and publishing require store management permission."
        />
      )}

      {conflictState && (
        <InlineBanner
          tone="warning"
          title="Revision conflict detected"
          message={conflictState}
          action={
            <Button type="button" size="sm" variant="outline" onClick={() => void handleReloadLatest()}>
              <RefreshCw className="h-3.5 w-3.5" />
              Reload latest
            </Button>
          }
        />
      )}

      {(hasConfirmedZeroDomains || previewZeroDomainsError) && (
        <InlineBanner
          tone="warning"
          title="No verified custom domain for live preview"
          message="Verify a custom domain to preview this draft on the live storefront. You can still inspect the in-app live schematic summary."
          action={
            canManage ? (
              <Button asChild size="sm" variant="outline">
                <Link to="/stores/$storeId/domains" params={{ storeId: store.id }}>
                  Manage domains
                </Link>
              </Button>
            ) : undefined
          }
        />
      )}

      {feedback && <InlineBanner tone={feedback.tone} title={feedback.title} message={feedback.msg} />}

      {lastOpenedPreviewUrl && (
        <InlineBanner
          tone="info"
          title="Live draft preview link"
          message="If your browser blocked the new tab, use this single-use preview link directly."
          action={
            <Button asChild size="sm" variant="outline">
              <a href={lastOpenedPreviewUrl} target="_blank" rel="noopener noreferrer">
                <ExternalLink className="h-3.5 w-3.5" />
                Open preview
              </a>
            </Button>
          }
        />
      )}

      {themesQuery.isLoading ? (
        <LoadingRows rows={6} />
      ) : themesQuery.isError || !overview || !activeConfig || !activeMeta || !draft ? (
        <InlineBanner
          tone="error"
          message={
            themesQuery.error instanceof Error
              ? themesQuery.error.message
              : 'Unable to load storefront themes.'
          }
        />
      ) : (
        <div className="space-y-8">
          <ThemeSelector
            registry={overview.registry}
            configs={overview.configs}
            activeThemeKey={overview.active_theme_key}
            canManage={canManage}
            busy={switchMutation.isPending}
            onSwitchTheme={handleSwitchRequest}
          />

          <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
            <div className="lg:col-span-8 space-y-4">
              <Tabs
                value={editorTab}
                onValueChange={(v) => setEditorTab(v as 'branding' | 'sections')}
              >
                <TabsList aria-label="Theme editor workspace">
                  <TabsTrigger value="branding">
                    <Paintbrush className="h-3.5 w-3.5 me-1.5" />
                    Branding & tokens
                  </TabsTrigger>
                  <TabsTrigger value="sections">Pages & sections</TabsTrigger>
                </TabsList>

                <TabsContent value="branding">
                  <ThemeBrandingForm
                    value={draft.global_settings}
                    themeMeta={activeMeta}
                    storeId={store.id}
                    canManage={canManage}
                    issues={validationIssues}
                    onChange={(nextGlobal) =>
                      setDraft((prev) =>
                        prev ? { ...prev, global_settings: nextGlobal } : prev,
                      )
                    }
                  />
                </TabsContent>

                <TabsContent value="sections">
                  <ThemeSectionsEditor
                    pages={draft.pages}
                    allowedSections={allowedSections}
                    activePage={activePage}
                    onActivePageChange={setActivePage}
                    selectedSectionId={selectedSectionId}
                    onSelectSectionId={setSelectedSectionId}
                    storeId={store.id}
                    categories={categoriesQuery.data?.categories ?? []}
                    canManage={canManage}
                    onChangePages={(nextPages) =>
                      setDraft((prev) => (prev ? { ...prev, pages: nextPages } : prev))
                    }
                  />
                </TabsContent>
              </Tabs>
            </div>

            <div className="lg:col-span-4">
              <ThemeLiveSummary
                themeMeta={activeMeta}
                serverTheme={activeConfig}
                draft={draft}
                activePage={activePage}
                isDirty={isDirty}
                issues={validationIssues}
              />
            </div>
          </div>
        </div>
      )}

      {/* Confirm Publish */}
      <ConfirmActionDialog
        open={publishConfirmOpen}
        onOpenChange={setPublishConfirmOpen}
        title={`Publish ${activeMeta?.name ?? 'theme'} to live storefront?`}
        description={
          publishWarnings.length > 0
            ? `This atomically promotes draft Rev #${activeConfig?.revision ?? 1} to the public storefront. Note: ${publishWarnings.join(' ')}`
            : `This atomically promotes draft Rev #${activeConfig?.revision ?? 1} to the public storefront for verified domains.`
        }
        confirmLabel="Publish live"
        confirmTone="default"
        busy={publishMutation.isPending}
        onConfirm={() => publishMutation.mutate()}
      />

      {/* Confirm Unpublish */}
      <ConfirmActionDialog
        open={unpublishConfirmOpen}
        onOpenChange={setUnpublishConfirmOpen}
        title={pubCopy.unpublishConfirmTitle}
        description={pubCopy.unpublishConfirmDesc}
        confirmLabel={pubCopy.unpublishConfirmLabel}
        confirmTone="destructive"
        busy={unpublishMutation.isPending}
        onConfirm={() => unpublishMutation.mutate()}
      />

      {/* Confirm Reset Draft */}
      <ConfirmActionDialog
        open={resetConfirmOpen}
        onOpenChange={setResetConfirmOpen}
        title="Reset draft to published version?"
        description="Unpublished draft edits will be overwritten with the currently published configuration (or theme defaults if never published)."
        confirmLabel="Reset draft"
        confirmTone="destructive"
        busy={resetMutation.isPending}
        onConfirm={() => resetMutation.mutate()}
      />

      {/* Confirm Switch Theme when unsaved edits exist */}
      <ConfirmActionDialog
        open={pendingSwitchKey !== null}
        onOpenChange={(open) => !open && setPendingSwitchKey(null)}
        title="Discard unsaved local edits and switch theme?"
        description="You have unsaved changes in your current editor session. Switching themes preserves saved server drafts, but discards unsubmitted local changes."
        confirmLabel="Discard & switch"
        confirmTone="destructive"
        busy={switchMutation.isPending}
        onConfirm={() => {
          if (pendingSwitchKey) switchMutation.mutate(pendingSwitchKey);
        }}
      />

      {/* Confirm Leaving Page when dirty */}
      <ConfirmActionDialog
        open={navBlocker.status === 'blocked'}
        onOpenChange={(open) => {
          if (!open && navBlocker.status === 'blocked') {
            navBlocker.reset();
          }
        }}
        title="Leave theme editor with unsaved changes?"
        description="Your recent edits have not been saved to the server draft yet."
        confirmLabel="Leave without saving"
        confirmTone="destructive"
        onConfirm={() => {
          if (navBlocker.status === 'blocked') {
            navBlocker.proceed();
          }
        }}
      />

      {/* Prompt Save before Preview when dirty */}
      <Dialog open={dirtyPreviewPromptOpen} onOpenChange={setDirtyPreviewPromptOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Unsaved draft edits</DialogTitle>
            <DialogDescription>
              The live storefront preview displays the server-saved draft. Save your current changes before previewing, or preview the last saved draft.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter className="flex-col sm:flex-row gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                setDirtyPreviewPromptOpen(false);
                if (activeConfig) previewMutation.mutate(activeConfig.theme_key);
              }}
            >
              Preview last saved
            </Button>
            <Button
              type="button"
              disabled={validationIssues.length > 0 || saveMutation.isPending}
              onClick={() => void handleSaveAndPreview()}
            >
              {saveMutation.isPending ? 'Saving…' : 'Save draft & preview'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Multi-Domain Preview Picker */}
      <Dialog open={previewSession !== null} onOpenChange={(open) => !open && setPreviewSession(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Choose storefront domain to preview</DialogTitle>
            <DialogDescription>
              Select one of this store&apos;s verified domains to open the authenticated draft preview.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            {previewSession?.preview_domains.map((domain) => {
              const url = buildPreviewUrl(domain, previewSession.exchange_code);
              return (
                <button
                  key={domain}
                  type="button"
                  onClick={() => {
                    setLastOpenedPreviewUrl(url);
                    window.open(url, '_blank', 'noopener,noreferrer');
                    setPreviewSession(null);
                  }}
                  className="w-full flex items-center justify-between gap-2 rounded-md border border-border bg-card px-3 py-2.5 text-start text-sm hover:border-primary hover:bg-accent/40 cursor-pointer"
                >
                  <span className="font-mono text-xs truncate">{domain}</span>
                  <ExternalLink className="h-4 w-4 text-muted-foreground shrink-0" />
                </button>
              );
            })}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setPreviewSession(null)}>
              Close
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
