import { useEffect, useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Plus } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useAuth } from '@/lib/auth-context';
import { slugify } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { rememberStore } from '@/lib/store-registry';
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
import { InlineBanner, PageHeader } from '@/components/shared/ui-states';

export function SettingsPage() {
  const { user } = useAuth();
  const { store, canManage, tenantStores } = useStoreSession();
  const qc = useQueryClient();
  const navigate = useNavigate();

  const [name, setName] = useState(store.name);
  const [slug, setSlug] = useState(store.slug);
  const [currency, setCurrency] = useState(store.currency_code);
  const [timeZone, setTimeZone] = useState(store.time_zone);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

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
      setFeedback({ tone: 'success', msg: 'Store configuration updated.' });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Update failed.' }),
  });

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
    onError: (err) => setNsError(err instanceof Error ? err.message : 'Unable to create store.'),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Store settings"
        description="Manage store profile, currency, time zone, and additional storefronts under this business tenant."
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
        <Card className="lg:col-span-7">
          <CardHeader>
            <CardTitle>Store profile</CardTitle>
            <CardDescription>
              Store ID: <span className="font-mono text-xs">{store.id}</span> · Tenant ID:{' '}
              <span className="font-mono text-xs">{store.tenant_id}</span>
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
                  <Label htmlFor="st-name">Store name</Label>
                  <Input
                    id="st-name"
                    disabled={!canManage}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="st-slug">Store slug</Label>
                  <Input
                    id="st-slug"
                    disabled={!canManage}
                    className="font-mono text-xs"
                    value={slug}
                    onChange={(e) => setSlug(slugify(e.target.value))}
                    required
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div className="space-y-1.5">
                  <Label htmlFor="st-curr">Currency (ISO-4217)</Label>
                  <Input
                    id="st-curr"
                    disabled={!canManage}
                    className="font-mono uppercase"
                    maxLength={3}
                    value={currency}
                    onChange={(e) => setCurrency(e.target.value.toUpperCase())}
                    required
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="st-tz">Time zone (IANA)</Label>
                  <Input
                    id="st-tz"
                    disabled={!canManage}
                    value={timeZone}
                    onChange={(e) => setTimeZone(e.target.value)}
                    required
                  />
                </div>
              </div>

              {canManage && (
                <Button type="submit" disabled={updateMutation.isPending}>
                  {updateMutation.isPending ? 'Saving…' : 'Save store settings'}
                </Button>
              )}
            </form>
          </CardContent>
        </Card>

        <div className="lg:col-span-5 space-y-6">
          <Card>
            <CardHeader className="flex flex-row items-center justify-between space-y-0">
              <div>
                <CardTitle>Tenant storefronts</CardTitle>
                <CardDescription>Stores owned by this business tenant.</CardDescription>
              </div>
              {canManage && (
                <Button size="sm" variant="outline" onClick={() => setNewStoreOpen(true)}>
                  <Plus className="h-4 w-4" />
                  Add store
                </Button>
              )}
            </CardHeader>
            <CardContent className="space-y-2">
              {tenantStores.length === 0 ? (
                <p className="text-xs text-muted-foreground">Current store is active.</p>
              ) : (
                tenantStores.map((ts) => (
                  <div
                    key={ts.id}
                    className="flex items-center justify-between rounded-md border border-border px-3 py-2 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="font-medium truncate">{ts.name}</div>
                      <div className="text-xs font-mono text-muted-foreground">
                        /{ts.slug} · {ts.currency_code}
                      </div>
                    </div>
                    {ts.id === store.id ? (
                      <Badge variant="default">Current</Badge>
                    ) : (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          void navigate({ to: '/stores/$storeId', params: { storeId: ts.id } })
                        }
                      >
                        Switch
                      </Button>
                    )}
                  </div>
                ))
              )}
            </CardContent>
          </Card>

          <InlineBanner
            tone="info"
            title="Storefront themes & branding"
            message="Customize your storefront theme, palette tokens, branding, and bounded page sections in the Theme Editor."
            action={
              <Button asChild size="sm" variant="outline">
                <Link to="/stores/$storeId/themes" params={{ storeId: store.id }}>
                  Open theme editor
                </Link>
              </Button>
            }
          />
        </div>
      </div>

      <Dialog open={newStoreOpen} onOpenChange={setNewStoreOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Create additional store</DialogTitle>
            <DialogDescription>
              Launch another storefront under the same tenant. You will be assigned as store owner.
            </DialogDescription>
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
              <Label htmlFor="ns-name">Store name</Label>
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
              <Label htmlFor="ns-slug">Store slug</Label>
              <Input
                id="ns-slug"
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
                <Label htmlFor="ns-curr">Currency</Label>
                <Input
                  id="ns-curr"
                  maxLength={3}
                  className="font-mono uppercase"
                  value={nsCurrency}
                  onChange={(e) => setNsCurrency(e.target.value.toUpperCase())}
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="ns-tz">Time zone</Label>
                <Input id="ns-tz" value={nsTimeZone} onChange={(e) => setNsTimeZone(e.target.value)} required />
              </div>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setNewStoreOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={createStoreMutation.isPending}>
                {createStoreMutation.isPending ? 'Creating…' : 'Create store'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
