import { useEffect, useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { ArrowRight, Building2, Check, LogOut, Plus, RefreshCw, Store as StoreIcon } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { useAuth } from '@/lib/auth-context';
import { rememberStore } from '@/lib/store-registry';
import { useI18n } from '@/i18n';
import { EmailVerificationBanner } from '@/components/shared/EmailVerificationBanner';
import { LanguageSelector } from '@/components/shared/LanguageSelector';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { InlineBanner } from '@/components/shared/ui-states';

const BUSINESS_TYPES = [
  { id: 'fashion', label: 'Clothing & Fashion' },
  { id: 'electronics', label: 'Electronics' },
  { id: 'food_groceries', label: 'Food & Groceries' },
  { id: 'beauty_cosmetics', label: 'Beauty & Cosmetics' },
  { id: 'home_living', label: 'Home & Living' },
  { id: 'sports', label: 'Sports' },
  { id: 'accessories', label: 'Accessories' },
  { id: 'automotive', label: 'Automotive & Parts' },
  { id: 'health_wellness', label: 'Health & Wellness' },
  { id: 'gifts_handmade', label: 'Gifts & Handmade' },
  { id: 'other', label: 'Other' },
] as const;

const createStoreSchema = z.object({
  store_name: z.string().min(2, 'Store name must be at least 2 characters').max(120),
  business_type: z.string().min(1, 'Select a business category'),
  phone: z
    .string()
    .min(8, 'Enter a valid Tunisian (+216) phone number')
    .refine((v) => {
      const clean = v.replace(/[\s\-().]/g, '');
      return /^(\+216|00216|216)?[0-9]{8}$/.test(clean);
    }, 'Enter a valid 8-digit Tunisian phone number (+216)'),
  plan_id: z.enum(['starter', 'growth', 'pro', 'business']),
  billing_interval: z.enum(['monthly', 'annual']),
});

type CreateStoreValues = z.infer<typeof createStoreSchema>;

function formatDinars(millimes: number): string {
  return Math.round(millimes / 1000).toLocaleString('en-US');
}

export function StoreSelectorPage() {
  const { user, logout, isSigningOut } = useAuth();
  const { t, dir } = useI18n();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const search = useSearch({ strict: false }) as { tab?: 'select' | 'create' };

  const [activeTab, setActiveTab] = useState<'select' | 'create'>(search.tab === 'create' ? 'create' : 'select');
  const [storeIdInput, setStoreIdInput] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [verifyingId, setVerifyingId] = useState<string | null>(null);

  useEffect(() => {
    if (search.tab === 'create' || search.tab === 'select') {
      setActiveTab(search.tab);
    }
  }, [search.tab]);

  const storesQuery = useQuery({
    queryKey: ['auth', 'stores', user?.id],
    queryFn: () => adminApi.listMyStores(),
    enabled: Boolean(user),
    staleTime: 30_000,
  });

  const plansQuery = useQuery({
    queryKey: ['public', 'plans'],
    queryFn: () => adminApi.listPlans(),
    staleTime: 5 * 60_000,
  });

  const userStores = storesQuery.data?.stores ?? [];
  const plans = plansQuery.data?.plans ?? [
    { id: 'starter' as const, name: 'Starter', description: '', currency_code: 'TND', monthly_price_millimes: 29000, annual_price_millimes: 290000, sort_order: 1 },
    { id: 'growth' as const, name: 'Growth', description: '', currency_code: 'TND', monthly_price_millimes: 59000, annual_price_millimes: 590000, sort_order: 2 },
    { id: 'pro' as const, name: 'Pro', description: '', currency_code: 'TND', monthly_price_millimes: 99000, annual_price_millimes: 990000, sort_order: 3 },
    { id: 'business' as const, name: 'Business', description: '', currency_code: 'TND', monthly_price_millimes: 179000, annual_price_millimes: 1790000, sort_order: 4 },
  ];

  const form = useForm<CreateStoreValues>({
    resolver: zodResolver(createStoreSchema),
    defaultValues: {
      store_name: '',
      business_type: 'fashion',
      phone: '',
      plan_id: 'starter',
      billing_interval: 'monthly',
    },
  });

  const selectedPlan = form.watch('plan_id');
  const selectedBilling = form.watch('billing_interval');
  const selectedCategory = form.watch('business_type');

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

  async function handleCreateStore(values: CreateStoreValues) {
    setErrorMsg(null);
    try {
      const res = await adminApi.createAdditionalStore(values);
      if (user) {
        rememberStore(user.id, res.store);
      }
      await qc.invalidateQueries({ queryKey: ['auth', 'stores'] });
      await navigate({ to: '/stores/$storeId', params: { storeId: res.store.id } });
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : 'Failed to create store.');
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
        <EmailVerificationBanner />
        <div className="space-y-1">
          <h1 className="text-2xl font-semibold tracking-tight">{t('common.auth.selectStoreTitle')}</h1>
          <p className="text-sm text-muted-foreground">
            {t('common.auth.selectStoreSubtitle')}
          </p>
        </div>

        {errorMsg && <InlineBanner tone="error" message={errorMsg} />}

        <Tabs
          dir={dir}
          value={activeTab}
          onValueChange={(v) => {
            const next = v === 'create' ? 'create' : 'select';
            setActiveTab(next);
            void navigate({ to: '/stores', search: { tab: next }, replace: true });
          }}
          className="space-y-6"
        >
          <TabsList>
            <TabsTrigger value="select">{t('common.auth.openStore')}</TabsTrigger>
            <TabsTrigger value="create">Create another store</TabsTrigger>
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
                  <Button variant="outline" size="sm" onClick={() => void storesQuery.refetch()}>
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
                          <CardDescription className="truncate">{st.tenant_name}</CardDescription>
                          <p className="font-mono text-[11px] text-muted-foreground truncate pt-0.5" dir="ltr">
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
                    Your account does not belong to any stores yet. Create a new store or ask a store owner to invite your email.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <Button size="sm" onClick={() => setActiveTab('create')}>
                    <Plus className="h-3.5 w-3.5" />
                    <span>Create another store</span>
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
            <Card className="max-w-3xl">
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Building2 className="h-4 w-4 text-primary" />
                  <CardTitle>Create another store</CardTitle>
                </div>
                <CardDescription>
                  Signed in as <span className="font-medium text-foreground" dir="ltr">{user?.email}</span>. Creates a new isolated store and assigns your account as owner — no password re-entry needed. Defaults to TND / Africa/Tunis.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <form onSubmit={form.handleSubmit(handleCreateStore)} className="space-y-6">
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                    <div className="space-y-1.5">
                      <Label htmlFor="cs-sname">Store name</Label>
                      <Input
                        id="cs-sname"
                        placeholder="e.g. Atelier Noura"
                        {...form.register('store_name')}
                      />
                      {form.formState.errors.store_name && (
                        <p className="text-xs text-destructive">{form.formState.errors.store_name.message}</p>
                      )}
                    </div>

                    <div className="space-y-1.5">
                      <Label htmlFor="cs-phone">Contact phone (+216)</Label>
                      <Input
                        id="cs-phone"
                        dir="ltr"
                        inputMode="tel"
                        placeholder="+216 22 123 456"
                        {...form.register('phone')}
                      />
                      {form.formState.errors.phone && (
                        <p className="text-xs text-destructive">{form.formState.errors.phone.message}</p>
                      )}
                    </div>
                  </div>

                  {/* Business category tiles */}
                  <div className="space-y-2">
                    <Label>What will this store sell?</Label>
                    <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-2">
                      {BUSINESS_TYPES.map((cat) => {
                        const active = selectedCategory === cat.id;
                        return (
                          <button
                            key={cat.id}
                            type="button"
                            aria-pressed={active}
                            onClick={() => form.setValue('business_type', cat.id, { shouldValidate: true })}
                            className={`flex items-center justify-between gap-2 rounded-md border px-3 py-2 text-start text-xs font-medium transition-colors cursor-pointer ${
                              active
                                ? 'border-primary bg-primary/5 text-foreground ring-1 ring-primary'
                                : 'border-border bg-background text-muted-foreground hover:border-foreground/30 hover:text-foreground'
                            }`}
                          >
                            <span className="truncate">{cat.label}</span>
                            {active && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                          </button>
                        );
                      })}
                    </div>
                    {form.formState.errors.business_type && (
                      <p className="text-xs text-destructive">{form.formState.errors.business_type.message}</p>
                    )}
                  </div>

                  {/* Plan selection (starts pending_activation — never grants free paid entitlement) */}
                  <div className="space-y-3 pt-2 border-t border-border">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <Label>Select plan</Label>
                        <p className="text-xs text-muted-foreground">
                          New stores start with status <span className="font-mono">pending_activation</span> (no automatic charge).
                        </p>
                      </div>
                      <div className="inline-flex rounded-md border border-border bg-muted p-0.5 text-xs">
                        {(['monthly', 'annual'] as const).map((interval) => (
                          <button
                            key={interval}
                            type="button"
                            onClick={() => form.setValue('billing_interval', interval)}
                            className={`rounded px-3 py-1 font-medium capitalize transition-colors cursor-pointer ${
                              selectedBilling === interval
                                ? 'bg-background text-foreground shadow-xs'
                                : 'text-muted-foreground hover:text-foreground'
                            }`}
                          >
                            {interval === 'annual' ? 'Annual (save 2 mo)' : 'Monthly'}
                          </button>
                        ))}
                      </div>
                    </div>

                    <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
                      {plans.map((pl) => {
                        const active = selectedPlan === pl.id;
                        const millimes = selectedBilling === 'annual' ? pl.annual_price_millimes : pl.monthly_price_millimes;
                        return (
                          <button
                            key={pl.id}
                            type="button"
                            aria-pressed={active}
                            onClick={() => form.setValue('plan_id', pl.id)}
                            className={`rounded-lg border p-3 text-start transition-colors cursor-pointer ${
                              active
                                ? 'border-primary bg-primary/5 ring-1 ring-primary'
                                : 'border-border bg-background hover:border-foreground/30'
                            }`}
                          >
                            <div className="text-xs font-semibold text-foreground">{pl.name}</div>
                            <div className="mt-1 text-sm font-bold tabular-nums text-foreground" dir="ltr">
                              {formatDinars(millimes)} TND
                            </div>
                            <div className="text-[10px] text-muted-foreground">
                              {selectedBilling === 'annual' ? '/ year' : '/ month'}
                            </div>
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-3 pt-1">
                    <Button type="submit" disabled={form.formState.isSubmitting}>
                      <Plus className="h-4 w-4" />
                      <span>{form.formState.isSubmitting ? 'Creating store…' : 'Create store'}</span>
                    </Button>
                    <Button type="button" variant="outline" onClick={() => setActiveTab('select')}>
                      Cancel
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
