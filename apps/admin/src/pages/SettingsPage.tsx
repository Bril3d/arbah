import { useEffect, useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Globe, Plus } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useAuth } from '@/lib/auth-context';
import { slugify } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { rememberStore } from '@/lib/store-registry';
import type { StoreLocaleSettings } from '@/lib/types';
import { LOCALE_META, SUPPORTED_LOCALES, type SupportedLocale } from '@/i18n/config';
import { useI18n } from '@/i18n';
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
import { Switch } from '@/components/ui/switch';
import { InlineBanner, PageHeader } from '@/components/shared/ui-states';

export function SettingsPage() {
  const { user } = useAuth();
  const { store, canManage, tenantStores } = useStoreSession();
  const { t } = useI18n();
  const qc = useQueryClient();
  const navigate = useNavigate();

  const [name, setName] = useState(store.name);
  const [slug, setSlug] = useState(store.slug);
  const [currency, setCurrency] = useState(store.currency_code);
  const [timeZone, setTimeZone] = useState(store.time_zone);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  // Storefront locale settings state
  const localeQuery = useQuery({
    queryKey: ['store', store.id, 'locale-settings'],
    queryFn: () => adminApi.getStoreLocaleSettings(store.id),
  });
  const [defaultLocale, setDefaultLocale] = useState<SupportedLocale>('en');
  const [enabledLocales, setEnabledLocales] = useState<SupportedLocale[]>(['en', 'fr', 'ar']);
  const [showSwitcher, setShowSwitcher] = useState(true);
  const [localeFeedback, setLocaleFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  useEffect(() => {
    const data = localeQuery.data?.locale;
    if (!data) return;
    setDefaultLocale(data.default_locale);
    setEnabledLocales(data.enabled_locales);
    setShowSwitcher(data.show_language_switcher);
  }, [localeQuery.data]);

  // Additional store dialog
  const [newStoreOpen, setNewStoreOpen] = useState(false);
  const [nsName, setNsName] = useState('');
  const [nsSlug, setNsSlug] = useState('');
  const [nsSlugTouched, setNsSlugTouched] = useState(false);
  const [nsCurrency, setNsCurrency] = useState(store.currency_code);
  const [nsTimeZone, setNsTimeZone] = useState(store.time_zone);
  const [nsError, setNsError] = useState('');

  useEffect(() => {
    setName(store.name);
    setSlug(store.slug);
    setCurrency(store.currency_code);
    setTimeZone(store.time_zone);
  }, [store]);

  const updateMutation = useMutation({
    mutationFn: () =>
      adminApi.updateStore(store.id, {
        name: name.trim(),
        slug: slug.trim(),
        currency_code: currency.trim().toUpperCase(),
        time_zone: timeZone.trim(),
      }),
    onSuccess: (res) => {
      if (user) rememberStore(user.id, res.store);
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'detail'] });
      setFeedback({ tone: 'success', msg: t('settings.store.updated') });
    },
    onError: (err) =>
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.store.updateFailed') }),
  });

  const updateLocaleMutation = useMutation({
    mutationFn: (payload: StoreLocaleSettings) => adminApi.updateStoreLocaleSettings(store.id, payload),
    onSuccess: (res) => {
      qc.setQueryData(['store', store.id, 'locale-settings'], res);
      setLocaleFeedback({ tone: 'success', msg: t('settings.store.localesUpdated') });
    },
    onError: (err) =>
      setLocaleFeedback({
        tone: 'error',
        msg: err instanceof Error ? err.message : t('settings.store.updateFailed'),
      }),
  });

  function toggleEnabledLocale(loc: SupportedLocale) {
    setLocaleFeedback(null);
    setEnabledLocales((prev) => {
      if (prev.includes(loc)) {
        if (prev.length === 1) {
          setLocaleFeedback({ tone: 'error', msg: t('common.validation.minOneLocale') });
          return prev;
        }
        const next = prev.filter((item) => item !== loc);
        if (defaultLocale === loc && next[0]) {
          setDefaultLocale(next[0]);
        }
        return next;
      }
      return [...prev, loc];
    });
  }

  function handleSaveLocales(e: React.FormEvent) {
    e.preventDefault();
    setLocaleFeedback(null);
    if (enabledLocales.length === 0) {
      setLocaleFeedback({ tone: 'error', msg: t('common.validation.minOneLocale') });
      return;
    }
    if (!enabledLocales.includes(defaultLocale)) {
      setLocaleFeedback({ tone: 'error', msg: t('common.validation.defaultMustBeEnabled') });
      return;
    }
    updateLocaleMutation.mutate({
      default_locale: defaultLocale,
      enabled_locales: enabledLocales,
      show_language_switcher: showSwitcher,
    });
  }

  const createStoreMutation = useMutation({
    mutationFn: () =>
      adminApi.createStoreInTenant(store.tenant_id, {
        name: nsName.trim(),
        slug: nsSlug.trim(),
        currency_code: nsCurrency.trim().toUpperCase(),
        time_zone: nsTimeZone.trim(),
      }),
    onSuccess: (res) => {
      if (user) rememberStore(user.id, res.store);
      void qc.invalidateQueries({ queryKey: ['tenant', store.tenant_id, 'stores'] });
      setNewStoreOpen(false);
      void navigate({ to: '/stores/$storeId', params: { storeId: res.store.id } });
    },
    onError: (err) => setNsError(err instanceof Error ? err.message : t('settings.store.createStoreFailed')),
  });

  return (
    <div className="space-y-6">
      <PageHeader title={t('settings.store.title')} description={t('settings.store.description')} />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
        <div className="lg:col-span-7 space-y-6">
          <Card>
            <CardHeader>
              <CardTitle>{t('settings.store.profileTitle')}</CardTitle>
              <CardDescription>
                {t('settings.store.storeIdLabel')}: <span className="font-mono text-xs" dir="ltr">{store.id}</span> ·{' '}
                {t('settings.store.tenantIdLabel')}: <span className="font-mono text-xs" dir="ltr">{store.tenant_id}</span>
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  setFeedback(null);
                  updateMutation.mutate();
                }}
                className="space-y-4"
              >
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="st-name">{t('settings.store.storeName')}</Label>
                    <Input
                      id="st-name"
                      disabled={!canManage}
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      required
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="st-slug">{t('settings.store.storeSlug')}</Label>
                    <Input
                      id="st-slug"
                      disabled={!canManage}
                      dir="ltr"
                      className="font-mono text-xs"
                      value={slug}
                      onChange={(e) => setSlug(slugify(e.target.value))}
                      required
                    />
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="st-curr">{t('settings.store.currency')}</Label>
                    <Input
                      id="st-curr"
                      disabled={!canManage}
                      dir="ltr"
                      className="font-mono uppercase"
                      maxLength={3}
                      value={currency}
                      onChange={(e) => setCurrency(e.target.value.toUpperCase())}
                      required
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="st-tz">{t('settings.store.timeZone')}</Label>
                    <Input
                      id="st-tz"
                      disabled={!canManage}
                      dir="ltr"
                      value={timeZone}
                      onChange={(e) => setTimeZone(e.target.value)}
                      required
                    />
                  </div>
                </div>

                {canManage && (
                  <Button type="submit" disabled={updateMutation.isPending}>
                    {updateMutation.isPending ? t('common.actions.saving') : t('settings.store.saveButton')}
                  </Button>
                )}
              </form>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Globe className="h-4 w-4 text-primary shrink-0" />
                <span>{t('settings.store.localeTitle')}</span>
              </CardTitle>
              <CardDescription>{t('settings.store.localeDescription')}</CardDescription>
            </CardHeader>
            <CardContent>
              {localeQuery.isError && (
                <InlineBanner tone="error" message={t('settings.store.localesLoadFailed')} />
              )}
              {localeFeedback && <InlineBanner tone={localeFeedback.tone} message={localeFeedback.msg} />}
              <form onSubmit={handleSaveLocales} className="space-y-4 mt-2">
                <div className="space-y-2">
                  <Label>{t('settings.store.enabledLocales')}</Label>
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                    {SUPPORTED_LOCALES.map((loc) => {
                      const meta = LOCALE_META[loc];
                      const active = enabledLocales.includes(loc);
                      return (
                        <button
                          key={loc}
                          type="button"
                          disabled={!canManage}
                          onClick={() => toggleEnabledLocale(loc)}
                          aria-pressed={active}
                          className={`flex items-center justify-between gap-2 rounded-md border px-3 py-2 text-sm transition-colors cursor-pointer disabled:opacity-60 ${
                            active
                              ? 'border-primary bg-primary/5 text-foreground font-medium'
                              : 'border-border bg-background text-muted-foreground hover:bg-muted'
                          }`}
                        >
                          <span lang={loc} dir={meta.dir}>
                            {meta.nativeName}
                          </span>
                          <Badge variant={active ? 'default' : 'outline'} className="uppercase text-[10px]">
                            {loc}
                          </Badge>
                        </button>
                      );
                    })}
                  </div>
                </div>

                <div className="space-y-1.5 max-w-xs">
                  <Label htmlFor="st-default-locale">{t('settings.store.defaultLocale')}</Label>
                  <select
                    id="st-default-locale"
                    disabled={!canManage}
                    value={defaultLocale}
                    onChange={(e) => setDefaultLocale(e.target.value as SupportedLocale)}
                    className="h-9 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground"
                  >
                    {enabledLocales.map((loc) => (
                      <option key={loc} value={loc}>
                        {LOCALE_META[loc].nativeName} ({loc.toUpperCase()})
                      </option>
                    ))}
                  </select>
                </div>

                <div className="flex items-center justify-between gap-3 rounded-md border border-border px-3 py-2.5">
                  <Label htmlFor="st-show-switcher" className="text-sm font-normal cursor-pointer">
                    {t('settings.store.showSwitcher')}
                  </Label>
                  <Switch
                    id="st-show-switcher"
                    disabled={!canManage}
                    checked={showSwitcher}
                    onCheckedChange={setShowSwitcher}
                  />
                </div>

                {canManage && (
                  <Button type="submit" disabled={updateLocaleMutation.isPending || localeQuery.isLoading}>
                    {updateLocaleMutation.isPending ? t('common.actions.saving') : t('settings.store.saveLocales')}
                  </Button>
                )}
              </form>
            </CardContent>
          </Card>
        </div>

        <div className="lg:col-span-5 space-y-6">
          <Card>
            <CardHeader className="flex flex-row items-center justify-between space-y-0">
              <div>
                <CardTitle>{t('settings.store.tenantStorefronts')}</CardTitle>
                <CardDescription>{t('settings.store.tenantStorefrontsDesc')}</CardDescription>
              </div>
              {canManage && (
                <Button size="sm" variant="outline" onClick={() => setNewStoreOpen(true)}>
                  <Plus className="h-4 w-4" />
                  {t('settings.store.addStore')}
                </Button>
              )}
            </CardHeader>
            <CardContent className="space-y-2">
              {tenantStores.length === 0 ? (
                <p className="text-xs text-muted-foreground">{t('settings.store.currentActiveOnly')}</p>
              ) : (
                tenantStores.map((ts) => (
                  <div
                    key={ts.id}
                    className="flex items-center justify-between rounded-md border border-border px-3 py-2 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="font-medium truncate">{ts.name}</div>
                      <div className="text-xs font-mono text-muted-foreground" dir="ltr">
                        /{ts.slug} · {ts.currency_code}
                      </div>
                    </div>
                    {ts.id === store.id ? (
                      <Badge variant="default">{t('common.states.current')}</Badge>
                    ) : (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          void navigate({ to: '/stores/$storeId', params: { storeId: ts.id } })
                        }
                      >
                        {t('common.actions.switch')}
                      </Button>
                    )}
                  </div>
                ))
              )}
            </CardContent>
          </Card>

          <InlineBanner
            tone="info"
            title="Delivery Companies"
            message="Connect your own Tunisian carrier accounts (Navex, First Delivery Group) to create shipments, print labels, and track COD deliveries."
            action={
              <Button asChild size="sm" variant="outline">
                <Link to="/stores/$storeId/settings/delivery" params={{ storeId: store.id }}>
                  Manage carriers
                </Link>
              </Button>
            }
          />

          <InlineBanner
            tone="info"
            title={t('settings.store.themesBannerTitle')}
            message={t('settings.store.themesBannerMessage')}
            action={
              <Button asChild size="sm" variant="outline">
                <Link to="/stores/$storeId/themes" params={{ storeId: store.id }}>
                  {t('settings.store.openThemeEditor')}
                </Link>
              </Button>
            }
          />
        </div>
      </div>

      <Dialog open={newStoreOpen} onOpenChange={setNewStoreOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{t('settings.store.createAdditionalTitle')}</DialogTitle>
            <DialogDescription>{t('settings.store.createAdditionalDesc')}</DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              setNsError('');
              createStoreMutation.mutate();
            }}
            className="space-y-4"
          >
            {nsError && <InlineBanner tone="error" message={nsError} />}
            <div className="space-y-1.5">
              <Label htmlFor="ns-name">{t('settings.store.storeName')}</Label>
              <Input
                id="ns-name"
                value={nsName}
                onChange={(e) => {
                  setNsName(e.target.value);
                  if (!nsSlugTouched) setNsSlug(slugify(e.target.value));
                }}
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="ns-slug">{t('settings.store.storeSlug')}</Label>
              <Input
                id="ns-slug"
                dir="ltr"
                className="font-mono text-xs"
                value={nsSlug}
                onChange={(e) => {
                  setNsSlugTouched(true);
                  setNsSlug(slugify(e.target.value));
                }}
                required
              />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="ns-curr">{t('settings.store.currency')}</Label>
                <Input
                  id="ns-curr"
                  dir="ltr"
                  maxLength={3}
                  className="font-mono uppercase"
                  value={nsCurrency}
                  onChange={(e) => setNsCurrency(e.target.value.toUpperCase())}
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="ns-tz">{t('settings.store.timeZone')}</Label>
                <Input
                  id="ns-tz"
                  dir="ltr"
                  value={nsTimeZone}
                  onChange={(e) => setNsTimeZone(e.target.value)}
                  required
                />
              </div>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setNewStoreOpen(false)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={createStoreMutation.isPending}>
                {createStoreMutation.isPending ? t('common.actions.creating') : t('settings.store.createStoreButton')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
