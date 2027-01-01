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
import { localizeApiError } from '@/i18n/errors';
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

export function ThemesPage() {
  const { store, canManage } = useStoreSession();
  const { t, dir } = useI18n();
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
      warnings.push(t('settings.themes.page.guardrailNoProducts'));
    }
    if (paymentMethodsProbe.isSuccess && !paymentMethodsProbe.data?.payment_methods?.some((pm) => pm.enabled)) {
      warnings.push(t('settings.themes.page.guardrailNoPayments'));
    }
    return warnings;
  }, [activeProductsProbe.isSuccess, activeProductsProbe.data, paymentMethodsProbe.isSuccess, paymentMethodsProbe.data, t]);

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

  function handleMutationError(err: unknown, fallbackKey: string) {
    if (err instanceof ApiError && (err.status === 409 || err.code === 'revision_conflict')) {
      setConflictState(t('common.apiErrors.revision_conflict'));
      return;
    }
    setFeedback({
      tone: 'error',
      msg: localizeApiError(err, t, fallbackKey),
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
        msg: t('settings.themes.page.draftSaved', { rev: res.theme.revision }),
      });
    },
    onError: (err) => handleMutationError(err, 'settings.themes.page.saveFailed'),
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
        msg: t('settings.themes.page.publishedToast', {
          rev: res.theme.published_revision ?? res.theme.revision,
        }),
      });
    },
    onError: (err) => {
      setPublishConfirmOpen(false);
      handleMutationError(err, 'settings.themes.page.publishFailed');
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
        msg: t('settings.themes.page.unpublishSuccess'),
      });
    },
    onError: (err) => {
      setUnpublishConfirmOpen(false);
      handleMutationError(err, 'settings.themes.page.unpublishFailed');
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
        msg: t('settings.themes.page.resetToast'),
      });
    },
    onError: (err) => {
      setResetConfirmOpen(false);
      handleMutationError(err, 'settings.themes.page.resetFailed');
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
        msg: t('settings.themes.page.switchedToast', { key: res.active_theme_key }),
      });
    },
    onError: (err) => {
      setPendingSwitchKey(null);
      handleMutationError(err, 'settings.themes.page.switchFailed');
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
          title: t('settings.themes.page.previewSessionTitle'),
          msg: t('settings.themes.page.previewSessionDesc', { domain }),
        });
        return;
      }
      setPreviewSession(res);
    },
    onError: (err) =>
      setFeedback({
        tone: 'error',
        msg: localizeApiError(err, t, 'settings.themes.page.previewFailed'),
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
        msg: t('settings.themes.page.reloadedToast', { rev: nextCfg.revision }),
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
        title={t('settings.themes.page.title')}
        description={t('settings.themes.page.description')}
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
                {previewMutation.isPending ? t('settings.themes.page.preparingPreview') : t('settings.themes.previewDraft')}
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
                    {t('settings.themes.resetDraft')}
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
                    {saveMutation.isPending ? t('settings.themes.page.saving') : t('settings.themes.saveDraft')}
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
                    {publishMutation.isPending ? t('settings.themes.page.publishing') : t('settings.themes.page.publish')}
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
                    {isLive ? t('settings.themes.page.liveTitle') : t('settings.themes.page.unpublishedTitle')}
                  </h2>
                  <Badge variant={isLive ? 'success' : 'secondary'}>
                    {isLive ? t('settings.themes.page.liveBadge') : t('settings.themes.page.draftBadge')}
                  </Badge>
                </div>
                <p className="text-xs text-muted-foreground">
                  {isLive ? t('settings.themes.page.liveDesc') : t('settings.themes.page.unpublishedDesc')}
                  {isLive && (isDirty || activeConfig.has_unpublished_changes) ? ` ${t('settings.themes.page.unpublishedChanges')}` : ''}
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
                        {t('settings.themes.page.openStoreBtn')}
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
                      {copiedStoreUrl ? t('settings.themes.page.copiedBtn') : t('settings.themes.page.copyLinkBtn')}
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
                        {t('settings.themes.page.unpublishBtn')}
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
                      {t('settings.themes.page.previewBtn')}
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
                        {t('settings.themes.page.publishBtn')}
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
          title={t('settings.themes.page.readOnlyTitle')}
          message={t('settings.themes.page.readOnlyDesc')}
        />
      )}

      {conflictState && (
        <InlineBanner
          tone="warning"
          title={t('settings.themes.page.conflictTitle')}
          message={conflictState}
          action={
            <Button type="button" size="sm" variant="outline" onClick={() => void handleReloadLatest()}>
              <RefreshCw className="h-3.5 w-3.5" />
              {t('settings.themes.page.reloadLatest')}
            </Button>
          }
        />
      )}

      {(hasConfirmedZeroDomains || previewZeroDomainsError) && (
        <InlineBanner
          tone="warning"
          title={t('settings.themes.page.noDomainTitle')}
          message={t('settings.themes.page.noDomainDesc')}
          action={
            canManage ? (
              <Button asChild size="sm" variant="outline">
                <Link to="/stores/$storeId/domains" params={{ storeId: store.id }}>
                  {t('settings.themes.page.manageDomains')}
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
          title={t('settings.themes.page.previewLinkTitle')}
          message={t('settings.themes.page.previewLinkDesc')}
          action={
            <Button asChild size="sm" variant="outline">
              <a href={lastOpenedPreviewUrl} target="_blank" rel="noopener noreferrer">
                <ExternalLink className="h-3.5 w-3.5" />
                {t('settings.themes.page.openPreview')}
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
          message={localizeApiError(themesQuery.error, t, 'settings.themes.page.loadFailed')}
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
                dir={dir}
                value={editorTab}
                onValueChange={(v) => setEditorTab(v as 'branding' | 'sections')}
              >
                <TabsList aria-label={t('settings.themes.page.workspaceAria')}>
                  <TabsTrigger value="branding">
                    <Paintbrush className="h-3.5 w-3.5 me-1.5" />
                    {t('settings.themes.page.brandingTab')}
                  </TabsTrigger>
                  <TabsTrigger value="sections">{t('settings.themes.page.sectionsTab')}</TabsTrigger>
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
        title={t('settings.themes.page.publishConfirmTitle', { name: activeMeta?.name ?? 'theme' })}
        description={
          publishWarnings.length > 0
            ? t('settings.themes.page.publishConfirmDescWithWarnings', {
                rev: activeConfig?.revision ?? 1,
                warnings: publishWarnings.join(' '),
              })
            : t('settings.themes.page.publishConfirmDesc', { rev: activeConfig?.revision ?? 1 })
        }
        confirmLabel={t('settings.themes.publishLive')}
        confirmTone="default"
        busy={publishMutation.isPending}
        onConfirm={() => publishMutation.mutate()}
      />

      {/* Confirm Unpublish */}
      <ConfirmActionDialog
        open={unpublishConfirmOpen}
        onOpenChange={setUnpublishConfirmOpen}
        title={t('settings.themes.page.unpublishConfirmTitle')}
        description={t('settings.themes.page.unpublishConfirmDesc')}
        confirmLabel={t('settings.themes.page.unpublishConfirmLabel')}
        confirmTone="destructive"
        busy={unpublishMutation.isPending}
        onConfirm={() => unpublishMutation.mutate()}
      />

      {/* Confirm Reset Draft */}
      <ConfirmActionDialog
        open={resetConfirmOpen}
        onOpenChange={setResetConfirmOpen}
        title={t('settings.themes.page.resetConfirmTitle')}
        description={t('settings.themes.page.resetConfirmDesc')}
        confirmLabel={t('settings.themes.resetDraft')}
        confirmTone="destructive"
        busy={resetMutation.isPending}
        onConfirm={() => resetMutation.mutate()}
      />

      {/* Confirm Switch Theme when unsaved edits exist */}
      <ConfirmActionDialog
        open={pendingSwitchKey !== null}
        onOpenChange={(open) => !open && setPendingSwitchKey(null)}
        title={t('settings.themes.page.switchConfirmTitle')}
        description={t('settings.themes.page.switchConfirmDesc')}
        confirmLabel={t('settings.themes.page.discardAndSwitch')}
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
        title={t('settings.themes.page.leaveConfirmTitle')}
        description={t('settings.themes.page.leaveConfirmDesc')}
        confirmLabel={t('settings.themes.page.leaveWithoutSaving')}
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
            <DialogTitle>{t('settings.themes.page.dirtyPreviewTitle')}</DialogTitle>
            <DialogDescription>{t('settings.themes.page.dirtyPreviewDesc')}</DialogDescription>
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
              {t('settings.themes.page.previewLastSaved')}
            </Button>
            <Button
              type="button"
              disabled={validationIssues.length > 0 || saveMutation.isPending}
              onClick={() => void handleSaveAndPreview()}
            >
              {saveMutation.isPending ? t('settings.themes.page.saving') : t('settings.themes.page.saveAndPreview')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Multi-Domain Preview Picker */}
      <Dialog open={previewSession !== null} onOpenChange={(open) => !open && setPreviewSession(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{t('settings.themes.page.choosePreviewDomainTitle')}</DialogTitle>
            <DialogDescription>{t('settings.themes.page.choosePreviewDomainDesc')}</DialogDescription>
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
                  <bdi dir="ltr" className="font-mono text-xs truncate">{domain}</bdi>
                  <ExternalLink className="h-4 w-4 text-muted-foreground shrink-0" />
                </button>
              );
            })}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setPreviewSession(null)}>
              {t('common.actions.close')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
