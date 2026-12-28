import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  CheckCircle2,
  ExternalLink,
  KeyRound,
  Plug,
  Power,
  ShieldAlert,
  Trash2,
  Truck,
  Unplug,
} from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { DeliveryIntegration, DeliveryProviderInfo } from '@/lib/types';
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
import { ConfirmActionDialog, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';

function statusBadge(di: DeliveryIntegration) {
  if (!di.enabled && di.connection_status === 'disconnected') {
    return <Badge variant="secondary">Disconnected</Badge>;
  }
  if (!di.enabled) {
    return <Badge variant="secondary">Disabled</Badge>;
  }
  if (di.connection_status === 'connected') {
    return <Badge variant="success">Connected</Badge>;
  }
  if (di.connection_status === 'failed') {
    return <Badge variant="destructive">Connection failed</Badge>;
  }
  return <Badge variant="outline">Not tested</Badge>;
}

function capabilityTags(provider: DeliveryProviderInfo): string[] {
  const tags: string[] = [];
  const c = provider.capabilities;
  if (c.create_shipment) tags.push('Create shipments');
  if (c.get_label) tags.push('Shipping labels');
  if (c.track_shipment) tags.push('Tracking');
  if (c.cancel_shipment) tags.push('Cancellation');
  if (c.webhooks) tags.push('Signed webhooks');
  if (c.cod_collection_tracking) tags.push('COD collection');
  if (c.cod_remittance_tracking) tags.push('COD remittance');
  return tags;
}

export function DeliverySettingsPage() {
  const { store, canManage } = useStoreSession();
  const qc = useQueryClient();

  const providersQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'providers'],
    queryFn: () => adminApi.listDeliveryProviders(store.id),
  });
  const integrationsQuery = useQuery({
    queryKey: ['store', store.id, 'delivery', 'integrations'],
    queryFn: () => adminApi.listDeliveryIntegrations(store.id),
  });

  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);
  const [connectProvider, setConnectProvider] = useState<DeliveryProviderInfo | null>(null);
  const [editing, setEditing] = useState<DeliveryIntegration | null>(null);
  const [accountName, setAccountName] = useState('');
  const [credValues, setCredValues] = useState<Record<string, string>>({});
  const [webhookSecret, setWebhookSecret] = useState('');
  const [formError, setFormError] = useState('');
  const [disconnectTarget, setDisconnectTarget] = useState<DeliveryIntegration | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<DeliveryIntegration | null>(null);

  const invalidate = () => qc.invalidateQueries({ queryKey: ['store', store.id, 'delivery', 'integrations'] });

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (editing) {
        const creds: Record<string, string> = {};
        Object.entries(credValues).forEach(([k, v]) => {
          if (v.trim()) creds[k] = v.trim();
        });
        return adminApi.updateDeliveryIntegration(store.id, editing.id, {
          name: accountName.trim(),
          ...(Object.keys(creds).length > 0 ? { credentials: creds } : {}),
          ...(webhookSecret.trim() ? { webhook_secret: webhookSecret.trim() } : {}),
        });
      }
      if (!connectProvider) throw new Error('No provider selected.');
      return adminApi.createDeliveryIntegration(store.id, {
        provider_id: connectProvider.id,
        name: accountName.trim(),
        credentials: credValues,
        ...(webhookSecret.trim() ? { webhook_secret: webhookSecret.trim() } : {}),
      });
    },
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: editing ? 'Integration updated.' : 'Carrier account connected. Run Test Connection to verify.' });
      setConnectProvider(null);
      setEditing(null);
      setCredValues({});
      setWebhookSecret('');
      setFormError('');
      void invalidate();
    },
    onError: (err: Error) => setFormError(err.message),
  });

  const testMutation = useMutation({
    mutationFn: (id: string) => adminApi.testDeliveryIntegration(store.id, id),
    onSuccess: (res) => {
      setFeedback({
        tone: res.result.ok ? 'success' : 'error',
        msg: res.result.ok ? 'Carrier connection verified.' : res.result.message || 'Connection test failed.',
      });
      void invalidate();
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const toggleMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      adminApi.updateDeliveryIntegration(store.id, id, { enabled }),
    onSuccess: () => void invalidate(),
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const disconnectMutation = useMutation({
    mutationFn: (id: string) => adminApi.disconnectDeliveryIntegration(store.id, id),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: 'Integration disconnected and stored credentials wiped.' });
      setDisconnectTarget(null);
      void invalidate();
    },
    onError: (err: Error) => {
      setFeedback({ tone: 'error', msg: err.message });
      setDisconnectTarget(null);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteDeliveryIntegration(store.id, id),
    onSuccess: () => {
      setFeedback({ tone: 'success', msg: 'Integration removed.' });
      setDeleteTarget(null);
      void invalidate();
    },
    onError: (err: Error) => {
      setFeedback({ tone: 'error', msg: err.message });
      setDeleteTarget(null);
    },
  });

  if (providersQuery.isLoading || integrationsQuery.isLoading) {
    return <LoadingRows rows={4} />;
  }

  const providers = providersQuery.data?.providers ?? [];
  const integrations = integrationsQuery.data?.integrations ?? [];
  const providerById = new Map(providers.map((p) => [p.id, p]));
  const activeDialogProvider = editing ? providerById.get(editing.provider_id) ?? null : connectProvider;

  function openConnect(provider: DeliveryProviderInfo) {
    setEditing(null);
    setConnectProvider(provider);
    setAccountName(provider.name);
    setCredValues({});
    setWebhookSecret('');
    setFormError('');
  }

  function openEdit(di: DeliveryIntegration) {
    setConnectProvider(null);
    setEditing(di);
    setAccountName(di.name);
    setCredValues({});
    setWebhookSecret('');
    setFormError('');
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Delivery Companies"
        description="Connect your own carrier accounts to create shipments, print labels, and track COD deliveries. Arbah never shares carrier credentials across merchants."
        actions={
          <Button asChild size="sm" variant="outline">
            <Link to="/stores/$storeId/settings" params={{ storeId: store.id }}>
              Back to settings
            </Link>
          </Button>
        }
      />

      {feedback && (
        <InlineBanner
          tone={feedback.tone === 'error' ? 'error' : 'info'}
          title={feedback.tone === 'error' ? 'Action failed' : 'Updated'}
          message={feedback.msg}
        />
      )}

      {!canManage && (
        <InlineBanner
          tone="info"
          title="Read-only access"
          message="Only store owners and admins can connect, rotate credentials, or disconnect carrier accounts."
        />
      )}

      <div className="space-y-3">
        <h2 className="text-sm font-semibold text-foreground">Supported Delivery Companies</h2>
        <div className="grid gap-4 md:grid-cols-2">
          {providers.map((provider) => {
            const connected = integrations.filter((i) => i.provider_id === provider.id);
            const caps = capabilityTags(provider);
            return (
              <Card key={provider.id} className="flex flex-col">
                <CardHeader>
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2.5">
                      <div className="flex h-9 w-9 items-center justify-center rounded-md border border-border bg-muted/50">
                        <Truck className="h-4 w-4 text-foreground" />
                      </div>
                      <div>
                        <CardTitle className="text-base">{provider.name}</CardTitle>
                        <CardDescription className="text-xs">{provider.country}</CardDescription>
                      </div>
                    </div>
                    {provider.implemented ? (
                      <Badge variant={connected.some((c) => c.connection_status === 'connected') ? 'success' : 'outline'}>
                        {connected.some((c) => c.connection_status === 'connected') ? 'Connected' : 'Not connected'}
                      </Badge>
                    ) : (
                      <Badge variant="secondary">Integration coming soon</Badge>
                    )}
                  </div>
                </CardHeader>
                <CardContent className="flex-1 space-y-3 text-xs">
                  <p className="text-muted-foreground">{provider.description}</p>
                  {provider.blocked_reason && (
                    <div className="rounded-md border border-amber-500/30 bg-amber-500/10 p-2.5 text-amber-900 dark:text-amber-200 flex items-start gap-2">
                      <ShieldAlert className="h-4 w-4 shrink-0 mt-0.5" />
                      <span>{provider.blocked_reason}</span>
                    </div>
                  )}
                  {caps.length > 0 && (
                    <div className="flex flex-wrap gap-1.5">
                      {caps.map((cap) => (
                        <Badge key={cap} variant="outline" className="text-[11px] font-normal">
                          {cap}
                        </Badge>
                      ))}
                    </div>
                  )}
                  {provider.credential_help && (
                    <p className="text-[11px] text-muted-foreground">{provider.credential_help}</p>
                  )}
                  <div className="flex items-center justify-between gap-2 pt-2 border-t border-border">
                    {provider.website_url ? (
                      <a
                        href={provider.website_url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
                      >
                        Carrier site <ExternalLink className="h-3 w-3" />
                      </a>
                    ) : (
                      <span />
                    )}
                    <Button
                      size="sm"
                      disabled={!provider.implemented || !canManage}
                      onClick={() => openConnect(provider)}
                    >
                      <Plug className="h-3.5 w-3.5 me-1.5" />
                      {provider.implemented ? 'Connect account' : 'Coming soon'}
                    </Button>
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Connected Store Accounts</CardTitle>
          <CardDescription>
            Each store manages its own encrypted carrier credentials. Secrets are never displayed after saving.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {integrations.length === 0 ? (
            <p className="text-xs text-muted-foreground">
              No carrier accounts connected yet. Once a carrier integration is available, connect your merchant account above.
            </p>
          ) : (
            <div className="space-y-3">
              {integrations.map((di) => (
                <div
                  key={di.id}
                  className="rounded-md border border-border p-3 flex flex-col gap-3 md:flex-row md:items-center md:justify-between"
                >
                  <div className="space-y-1 text-xs">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-semibold text-foreground">{di.name}</span>
                      <Badge variant="outline" className="font-mono text-[11px]" dir="ltr">
                        {di.provider_id}
                      </Badge>
                      {statusBadge(di)}
                    </div>
                    <div className="flex items-center gap-2 text-muted-foreground">
                      <KeyRound className="h-3.5 w-3.5" />
                      <span>{di.credentials_summary}</span>
                      {di.last_test_succeeded_at && (
                        <span>· Verified {formatDateTime(di.last_test_succeeded_at, store.time_zone)}</span>
                      )}
                    </div>
                    {di.last_error && (
                      <p className="text-destructive text-[11px]">{di.last_error}</p>
                    )}
                  </div>
                  {canManage && (
                    <div className="flex flex-wrap gap-1.5">
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!di.credentials_configured || testMutation.isPending}
                        onClick={() => testMutation.mutate(di.id)}
                      >
                        <CheckCircle2 className="h-3.5 w-3.5 me-1" />
                        Test
                      </Button>
                      <Button size="sm" variant="outline" onClick={() => openEdit(di)}>
                        Rotate / Edit
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={!di.credentials_configured || toggleMutation.isPending}
                        onClick={() => toggleMutation.mutate({ id: di.id, enabled: !di.enabled })}
                      >
                        <Power className="h-3.5 w-3.5 me-1" />
                        {di.enabled ? 'Disable' : 'Enable'}
                      </Button>
                      {di.credentials_configured && (
                        <Button size="sm" variant="ghost" onClick={() => setDisconnectTarget(di)}>
                          <Unplug className="h-3.5 w-3.5 me-1" />
                          Disconnect
                        </Button>
                      )}
                      <Button size="sm" variant="ghost" onClick={() => setDeleteTarget(di)} aria-label={`Delete ${di.name}`}>
                        <Trash2 className="h-3.5 w-3.5 text-destructive" />
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <Dialog
        open={Boolean(connectProvider || editing)}
        onOpenChange={(open) => {
          if (!open) {
            setConnectProvider(null);
            setEditing(null);
            setCredValues({});
            setWebhookSecret('');
            setFormError('');
          }
        }}
      >
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{editing ? `Edit ${editing.name}` : `Connect ${connectProvider?.name ?? ''}`}</DialogTitle>
            <DialogDescription>
              {editing
                ? 'Leave credential fields blank to keep existing encrypted credentials, or enter new values to rotate.'
                : 'Credentials are encrypted server-side with AES-256-GCM and never shown again.'}
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              setFormError('');
              saveMutation.mutate();
            }}
            className="space-y-3"
          >
            {formError && <InlineBanner tone="error" title="Error" message={formError} />}
            <div className="space-y-1.5">
              <Label htmlFor="deliv-name">Account label</Label>
              <Input
                id="deliv-name"
                value={accountName}
                onChange={(e) => setAccountName(e.target.value)}
                required
              />
            </div>
            {(activeDialogProvider?.credential_fields ?? []).map((field) => (
              <div key={field.key} className="space-y-1.5">
                <Label htmlFor={`cred-${field.key}`}>{field.label}</Label>
                <Input
                  id={`cred-${field.key}`}
                  type={field.type === 'secret' ? 'password' : 'text'}
                  autoComplete="off"
                  value={credValues[field.key] ?? ''}
                  onChange={(e) => setCredValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
                  required={!editing && field.required}
                  placeholder={editing ? 'Leave blank to keep current' : undefined}
                />
                {field.description && <p className="text-[11px] text-muted-foreground">{field.description}</p>}
              </div>
            ))}
            {activeDialogProvider?.capabilities.webhooks && (
              <div className="space-y-1.5">
                <Label htmlFor="cred-wh">Webhook signing secret (optional)</Label>
                <Input
                  id="cred-wh"
                  type="password"
                  autoComplete="off"
                  value={webhookSecret}
                  onChange={(e) => setWebhookSecret(e.target.value)}
                  placeholder="Min 16 characters"
                />
              </div>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => { setConnectProvider(null); setEditing(null); }}>
                Cancel
              </Button>
              <Button type="submit" disabled={saveMutation.isPending}>
                {saveMutation.isPending ? 'Saving…' : 'Save integration'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(disconnectTarget)}
        onOpenChange={(o) => !o && setDisconnectTarget(null)}
        title={`Disconnect ${disconnectTarget?.name ?? ''}?`}
        description="This immediately wipes the encrypted API credentials and disables the integration while preserving historical shipments."
        confirmLabel="Disconnect"
        busy={disconnectMutation.isPending}
        onConfirm={() => disconnectTarget && disconnectMutation.mutate(disconnectTarget.id)}
      />

      <ConfirmActionDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(o) => !o && setDeleteTarget(null)}
        title={`Delete ${deleteTarget?.name ?? ''}?`}
        description="Only integrations with no shipment history can be deleted. Disconnect accounts that have historical shipments."
        confirmLabel="Delete"
        busy={deleteMutation.isPending}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </div>
  );
}
