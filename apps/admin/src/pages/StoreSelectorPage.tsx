import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { ArrowRight, Building2, LogOut, Plus, RefreshCw, Store as StoreIcon } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { useAuth } from '@/lib/auth-context';
import { slugify } from '@/lib/format';
import { rememberStore } from '@/lib/store-registry';
import { useI18n } from '@/i18n';
import { LanguageSelector } from '@/components/shared/LanguageSelector';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { InlineBanner } from '@/components/shared/ui-states';

const onboardSchema = z.object({
  tenant_name: z.string().min(2, 'Business name is required').max(120),
  tenant_slug: z.string().min(2).max(80).regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/, 'Lowercase alphanumeric & hyphens'),
  store_name: z.string().min(2, 'Store name is required').max(120),
  store_slug: z.string().min(2).max(80).regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/, 'Lowercase alphanumeric & hyphens'),
  currency_code: z.string().length(3, '3-letter ISO currency (e.g. USD)').toUpperCase(),
  time_zone: z.string().min(1, 'Time zone is required'),
});

type OnboardValues = z.infer<typeof onboardSchema>;

export function StoreSelectorPage() {
  const { user, logout, isSigningOut } = useAuth();
  const { t, dir } = useI18n();
  const navigate = useNavigate();
  const qc = useQueryClient();

  const [activeTab, setActiveTab] = useState<'select' | 'create'>('select');
  const [storeIdInput, setStoreIdInput] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [verifyingId, setVerifyingId] = useState<string | null>(null);

  const storesQuery = useQuery({
    queryKey: ['auth', 'stores', user?.id],
    queryFn: () => adminApi.listMyStores(),
    enabled: Boolean(user),
    staleTime: 30_000,
  });

  const userStores = storesQuery.data?.stores ?? [];

  const onboardForm = useForm<OnboardValues>({
    resolver: zodResolver(onboardSchema),
    defaultValues: {
      tenant_name: '',
      tenant_slug: '',
      store_name: '',
      store_slug: '',
      currency_code: 'USD',
      time_zone: 'UTC',
    },
  });

  async function handleOpenStore(storeId: string) {
    const cleanId = storeId.trim();
    if (!cleanId) return;
    setErrorMsg(null);
    setVerifyingId(cleanId);
    try {
      const res = await adminApi.getStore(cleanId);
      if (user) {
        rememberStore(user.id, res.store);
      }
      await navigate({ to: '/stores/$storeId', params: { storeId: res.store.id } });
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.status === 403 || err.status === 404
            ? 'Access denied: your account does not have active membership for that store ID.'
            : err.message
          : 'Unable to verify store membership.',
      );
    } finally {
      setVerifyingId(null);
    }
  }

  async function handleOnboard(values: OnboardValues) {
    setErrorMsg(null);
    try {
      const res = await adminApi.onboardTenant(values);
      if (user) {
        rememberStore(user.id, res.store);
      }
      await qc.invalidateQueries({ queryKey: ['auth', 'stores'] });
      await navigate({ to: '/stores/$storeId', params: { storeId: res.store.id } });
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : 'Failed to create business and store.');
    }
  }

  async function handleSignOut() {
    if (isSigningOut) return;
    await logout();
  }

  return (
    <div dir={dir} className="min-h-screen bg-background">
      <header className="border-b border-border bg-card">
        <div className="max-w-5xl mx-auto px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
          <div className="flex items-center gap-2.5">
            <img
              src="/favicon.svg"
              alt=""
              width="28"
              height="28"
              className="h-7 w-7 shrink-0 rounded-md"
            />
            <span className="text-sm font-semibold">{t('common.brand.name')}</span>
          </div>
          <div className="flex items-center gap-2.5">
            <LanguageSelector compact />
            <span className="text-xs text-muted-foreground hidden sm:inline" dir="ltr">{user?.email}</span>
            <Button variant="outline" size="sm" disabled={isSigningOut} onClick={handleSignOut}>
              <LogOut className="h-3.5 w-3.5 rtl-flip" />
              <span>{isSigningOut ? t('common.actions.signingOut') : t('common.actions.signOut')}</span>
            </Button>
          </div>
        </div>
      </header>

      <main className="max-w-5xl mx-auto px-4 sm:px-6 py-8 sm:py-12 space-y-6">
        <div className="space-y-1">
          <h1 className="text-2xl font-semibold tracking-tight">{t('common.auth.selectStoreTitle')}</h1>
          <p className="text-sm text-muted-foreground">
            {t('common.auth.selectStoreSubtitle')}
          </p>
        </div>

        {errorMsg && <InlineBanner tone="error" message={errorMsg} />}

        <Tabs dir={dir} value={activeTab} onValueChange={(v) => setActiveTab(v as 'select' | 'create')} className="space-y-6">
          <TabsList>
            <TabsTrigger value="select">{t('common.auth.openStore')}</TabsTrigger>
            <TabsTrigger value="create">{t('common.auth.createTenantTitle')}</TabsTrigger>
          </TabsList>

          <TabsContent value="select" className="space-y-6">
            {storesQuery.isLoading ? (
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
                {[0, 1, 2].map((i) => (
                  <Card key={i} className="p-6 space-y-3 animate-pulse">
                    <div className="h-4 w-24 rounded bg-muted" />
                    <div className="h-5 w-40 rounded bg-muted" />
                    <div className="h-3 w-full rounded bg-muted" />
                    <div className="h-9 w-full rounded bg-muted mt-2" />
                  </Card>
                ))}
              </div>
            ) : storesQuery.isError ? (
              <Card className="max-w-xl">
                <CardHeader>
                  <CardTitle className="text-base">Could not load your stores</CardTitle>
                  <CardDescription>
                    {storesQuery.error instanceof ApiError
                      ? storesQuery.error.message
                      : 'An unexpected error occurred while loading your memberships.'}
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => void storesQuery.refetch()}
                  >
                    <RefreshCw className="h-3.5 w-3.5" />
                    <span>Retry</span>
                  </Button>
                </CardContent>
              </Card>
            ) : userStores.length > 0 ? (
              <div className="space-y-3">
                <div className="flex items-center justify-between">
                  <p className="text-xs font-medium text-muted-foreground">
                    Your stores ({userStores.length})
                  </p>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={storesQuery.isFetching}
                    onClick={() => void storesQuery.refetch()}
                  >
                    <RefreshCw className={storesQuery.isFetching ? 'h-3.5 w-3.5 animate-spin' : 'h-3.5 w-3.5'} />
                    <span>Refresh</span>
                  </Button>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
                  {userStores.map((st) => {
                    const suspended = st.status !== 'active' || st.tenant_status !== 'active';
                    return (
                      <Card key={st.id} className="flex flex-col justify-between">
                        <CardHeader>
                          <div className="flex items-center justify-between gap-2">
                            <StoreIcon className="h-4 w-4 text-primary shrink-0" />
                            <div className="flex items-center gap-1.5 flex-wrap justify-end">
                              <Badge variant="outline" className="capitalize">
                                {st.role}
                              </Badge>
                              <Badge variant="secondary">{st.currency_code}</Badge>
                              {suspended && <Badge variant="destructive">Suspended</Badge>}
                            </div>
                          </div>
                          <CardTitle className="pt-2 truncate">{st.name}</CardTitle>
                          <CardDescription className="truncate">
                            {st.tenant_name}
                          </CardDescription>
                          <p className="font-mono text-[11px] text-muted-foreground truncate pt-0.5">
                            {st.slug} · {st.time_zone}
                          </p>
                        </CardHeader>
                        <CardContent className="pt-2">
                          <Button
                            size="sm"
                            className="w-full"
                            disabled={verifyingId === st.id}
                            onClick={() => handleOpenStore(st.id)}
                          >
                            <span>{verifyingId === st.id ? t('common.states.loading') : t('common.auth.openStore')}</span>
                            <ArrowRight className="h-3.5 w-3.5 rtl-flip" />
                          </Button>
                        </CardContent>
                      </Card>
                    );
                  })}
                </div>
              </div>
            ) : (
              <Card className="max-w-xl">
                <CardHeader>
                  <CardTitle className="text-base">No stores assigned yet</CardTitle>
                  <CardDescription>
                    Your account does not belong to any stores yet. Create a new business storefront or ask a store owner to invite your email.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <Button size="sm" onClick={() => setActiveTab('create')}>
                    <Plus className="h-3.5 w-3.5" />
                    <span>Create business & store</span>
                  </Button>
                </CardContent>
              </Card>
            )}

            <Card className="max-w-xl">
              <CardHeader>
                <CardTitle className="text-base">Connect by Store ID</CardTitle>
                <CardDescription>
                  Optional: open a store directly by UUID if you have its identifier.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    void handleOpenStore(storeIdInput);
                  }}
                  className="flex flex-col sm:flex-row gap-2"
                >
                  <Input
                    value={storeIdInput}
                    onChange={(e) => setStoreIdInput(e.target.value)}
                    placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
                    aria-label="Store ID"
                    className="font-mono text-xs"
                  />
                  <Button type="submit" variant="outline" disabled={!storeIdInput.trim() || verifyingId !== null}>
                    {verifyingId ? 'Verifying…' : 'Open'}
                  </Button>
                </form>
              </CardContent>
            </Card>
          </TabsContent>

          <TabsContent value="create">
            <Card className="max-w-2xl">
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Building2 className="h-4 w-4 text-primary" />
                  <CardTitle>New business tenant & first storefront</CardTitle>
                </div>
                <CardDescription>
                  Atomically creates the tenant, initial store, and assigns your account as store owner.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <form onSubmit={onboardForm.handleSubmit(handleOnboard)} className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="ob-tname">Business name</Label>
                    <Input
                      id="ob-tname"
                      {...onboardForm.register('tenant_name', {
                        onChange: (e) => {
                          if (!onboardForm.getFieldState('tenant_slug').isDirty) {
                            onboardForm.setValue('tenant_slug', slugify(e.target.value));
                          }
                        },
                      })}
                    />
                    {onboardForm.formState.errors.tenant_name && (
                      <p className="text-xs text-destructive">{onboardForm.formState.errors.tenant_name.message}</p>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="ob-tslug">Business slug</Label>
                    <Input id="ob-tslug" className="font-mono text-xs" {...onboardForm.register('tenant_slug')} />
                    {onboardForm.formState.errors.tenant_slug && (
                      <p className="text-xs text-destructive">{onboardForm.formState.errors.tenant_slug.message}</p>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="ob-sname">Initial store name</Label>
                    <Input
                      id="ob-sname"
                      {...onboardForm.register('store_name', {
                        onChange: (e) => {
                          if (!onboardForm.getFieldState('store_slug').isDirty) {
                            onboardForm.setValue('store_slug', slugify(e.target.value));
                          }
                        },
                      })}
                    />
                    {onboardForm.formState.errors.store_name && (
                      <p className="text-xs text-destructive">{onboardForm.formState.errors.store_name.message}</p>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="ob-sslug">Store slug</Label>
                    <Input id="ob-sslug" className="font-mono text-xs" {...onboardForm.register('store_slug')} />
                    {onboardForm.formState.errors.store_slug && (
                      <p className="text-xs text-destructive">{onboardForm.formState.errors.store_slug.message}</p>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="ob-cur">Currency (3-letter ISO)</Label>
                    <Input id="ob-cur" maxLength={3} className="uppercase font-mono" {...onboardForm.register('currency_code')} />
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="ob-tz">Time zone (IANA)</Label>
                    <Input id="ob-tz" className="font-mono text-xs" {...onboardForm.register('time_zone')} />
                  </div>

                  <div className="sm:col-span-2 pt-2">
                    <Button type="submit" disabled={onboardForm.formState.isSubmitting}>
                      <Plus className="h-4 w-4" />
                      <span>{onboardForm.formState.isSubmitting ? 'Creating store…' : 'Create business & store'}</span>
                    </Button>
                  </div>
                </form>
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>
      </main>
    </div>
  );
}
