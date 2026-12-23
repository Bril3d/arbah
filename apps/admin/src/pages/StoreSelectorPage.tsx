import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { useNavigate } from '@tanstack/react-router';
import { ArrowRight, Building2, LogOut, Plus, Store as StoreIcon, Trash2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { useAuth } from '@/lib/auth-context';
import { slugify } from '@/lib/format';
import { forgetStore, loadKnownStores, rememberStore, type KnownStoreRef } from '@/lib/store-registry';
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
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  const [knownStores, setKnownStores] = useState<KnownStoreRef[]>(() =>
    user ? loadKnownStores(user.id) : [],
  );
  const [storeIdInput, setStoreIdInput] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [verifyingId, setVerifyingId] = useState<string | null>(null);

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
        setKnownStores(rememberStore(user.id, res.store));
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
        setKnownStores(rememberStore(user.id, res.store));
      }
      await navigate({ to: '/stores/$storeId', params: { storeId: res.store.id } });
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : 'Failed to create business and store.');
    }
  }

  async function handleSignOut() {
    await logout();
    await navigate({ to: '/login' });
  }

  return (
    <div className="min-h-screen bg-background">
      <header className="border-b border-border bg-card">
        <div className="max-w-5xl mx-auto px-4 sm:px-6 h-14 flex items-center justify-between gap-4">
          <div className="flex items-center gap-2.5">
            <div className="h-7 w-7 rounded-md bg-primary text-primary-foreground flex items-center justify-center text-xs font-bold">
              A
            </div>
            <span className="text-sm font-semibold">Arbah</span>
          </div>
          <div className="flex items-center gap-3">
            <span className="text-xs text-muted-foreground hidden sm:inline">{user?.email}</span>
            <Button variant="outline" size="sm" onClick={handleSignOut}>
              <LogOut className="h-3.5 w-3.5" />
              <span>Sign out</span>
            </Button>
          </div>
        </div>
      </header>

      <main className="max-w-5xl mx-auto px-4 sm:px-6 py-8 sm:py-12 space-y-6">
        <div className="space-y-1">
          <h1 className="text-2xl font-semibold tracking-tight">Select or create a store</h1>
          <p className="text-sm text-muted-foreground">
            Every workspace verifies your store membership server-side via your session cookie.
          </p>
        </div>

        {errorMsg && <InlineBanner tone="error" message={errorMsg} />}

        <InlineBanner
          tone="info"
          title="Backend membership discovery note"
          message="The API does not yet expose a global GET /auth/stores list across tenants. Stores you create here appear automatically; to open an existing store you were invited to, enter its Store ID below (verified server-side)."
        />

        <Tabs defaultValue={knownStores.length > 0 ? 'select' : 'create'} className="space-y-6">
          <TabsList>
            <TabsTrigger value="select">Open store</TabsTrigger>
            <TabsTrigger value="create">Create business & store</TabsTrigger>
          </TabsList>

          <TabsContent value="select" className="space-y-6">
            {knownStores.length > 0 && (
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
                {knownStores.map((st) => (
                  <Card key={st.id} className="flex flex-col justify-between">
                    <CardHeader>
                      <div className="flex items-center justify-between gap-2">
                        <StoreIcon className="h-4 w-4 text-primary" />
                        <Badge variant="secondary">{st.currency_code}</Badge>
                      </div>
                      <CardTitle className="pt-2">{st.name}</CardTitle>
                      <CardDescription className="font-mono text-[11px] truncate">
                        {st.id}
                      </CardDescription>
                    </CardHeader>
                    <CardContent className="flex items-center gap-2 pt-2">
                      <Button
                        size="sm"
                        className="flex-1"
                        disabled={verifyingId === st.id}
                        onClick={() => handleOpenStore(st.id)}
                      >
                        <span>{verifyingId === st.id ? 'Checking…' : 'Open'}</span>
                        <ArrowRight className="h-3.5 w-3.5" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Remove ${st.name} from quick list`}
                        onClick={() => {
                          if (user) setKnownStores(forgetStore(user.id, st.id));
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-muted-foreground" />
                      </Button>
                    </CardContent>
                  </Card>
                ))}
              </div>
            )}

            <Card className="max-w-xl">
              <CardHeader>
                <CardTitle>Connect by Store ID</CardTitle>
                <CardDescription>
                  Paste a store UUID you belong to as owner, admin, or staff.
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
                  <Button type="submit" disabled={!storeIdInput.trim() || verifyingId !== null}>
                    {verifyingId ? 'Verifying…' : 'Open store'}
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
