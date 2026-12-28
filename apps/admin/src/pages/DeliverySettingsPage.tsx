import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  CheckCircle2,
  ExternalLink,
  KeyRound,
  Plug,
  Power,
  RefreshCw,
  ShieldAlert,
  Trash2,
  Truck,
  Unplug,
} from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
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

function capabilityTags(provider: DeliveryProviderInfo): string[] {
  const tags: string[] = [];
  const c = provider.capabilities;
  if (c.create_shipment) tags.push('create_shipment');
  if (c.get_label) tags.push('get_label');
  if (c.track_shipment) tags.push('track_shipment');
  if (c.cancel_shipment) tags.push('cancel_shipment');
  if (c.webhooks) tags.push('webhooks');
  if (c.cod_collection_tracking) tags.push('cod_collection');
  if (c.cod_remittance_tracking) tags.push('cod_remittance');
  return tags;
}

export function DeliverySettingsPage() {
  const { store, canManage } = useStoreSession();
  const { t } = useI18n();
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

  function renderStatusBadge(di: DeliveryIntegration) {
    if (!di.enabled && di.connection_status === 'disconnected') {
      return <Badge variant="secondary">{t('settings.delivery.statusDisconnected')}</Badge>;
    }
    if (!di.enabled) {
      return <Badge variant="secondary">{t('settings.delivery.statusDisabled')}</Badge>;
    }
    if (di.connection_status === 'connected') {
      return <Badge variant="success">{t('settings.delivery.statusConnected')}</Badge>;
    }
    if (di.connection_status === 'failed') {
      return <Badge variant="destructive">{t('settings.delivery.statusFailed')}</Badge>;
    }
    return <Badge variant="outline">{t('settings.delivery.statusNotTested')}</Badge>;
  }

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
      setFeedback({
        tone: 'success',
        msg: editing ? t('settings.delivery.integrationUpdated') : t('settings.delivery.integrationCreated'),
      });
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
        msg: res.result.ok
          ? t('settings.delivery.connectionVerified')
          : res.result.message || t('settings.delivery.connectionTestFailed'),
      });
      void invalidate();
    },
    onError: (err: Error) => setFeedback({ tone: 'error', msg: err.message }),
  });

  const refreshLocalitiesMutation = useMutation({
    mutationFn: ({ providerId, integrationId }: { providerId: string; integrationId: string }) =>
      adminApi.refreshDeliveryLocalities(store.id, providerId, integrationId),
    onSuccess: (res) => {
      setFeedback({
        tone: 'success',
        msg: `${t('settings.delivery.localitiesRefreshed')} (${res.synced_count})`,
      });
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
      setFeedback({ tone: 'success', msg: t('settings.delivery.disconnectedMsg') });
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
      setFeedback({ tone: 'success', msg: t('settings.delivery.deletedMsg') });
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
        title={t('settings.delivery.title')}
        description={t('settings.delivery.subtitle')}
        actions={
          <Button asChild size="sm" variant="outline">
            <Link to="/stores/$storeId/settings" params={{ storeId: store.id }}>
              {t('settings.delivery.backToSettings')}
            </Link>
          </Button>
        }
      />

      {feedback && (
        <InlineBanner
          tone={feedback.tone === 'error' ? 'error' : 'info'}
          title={feedback.tone === 'error' ? t('settings.delivery.actionFailed') : t('settings.delivery.updated')}
          message={feedback.msg}
        />
      )}

      {!canManage && (
        <InlineBanner
          tone="info"
          title={t('settings.delivery.readOnlyTitle')}
          message={t('settings.delivery.readOnlyDesc')}
        />
      )}

      <div className="space-y-3">
        <h2 className="text-sm font-semibold text-foreground">{t('settings.delivery.supportedTitle')}</h2>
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
                        {connected.some((c) => c.connection_status === 'connected')
                          ? t('settings.delivery.statusConnected')
                          : t('settings.delivery.statusNotConnected')}
                      </Badge>
                    ) : (
                      <Badge variant="secondary">{t('settings.delivery.integrationComingSoon')}</Badge>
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
                        <Badge key={cap} variant="outline" className="text-[11px] font-normal font-mono">
                          <bdi dir="ltr">{cap}</bdi>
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
                        {t('settings.delivery.carrierSite')} <ExternalLink className="h-3 w-3" />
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
                      {provider.implemented ? t('settings.delivery.connectAccount') : t('settings.delivery.comingSoon')}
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
          <CardTitle className="text-base">{t('settings.delivery.connectedTitle')}</CardTitle>
          <CardDescription>{t('settings.delivery.connectedDesc')}</CardDescription>
        </CardHeader>
        <CardContent>
          {integrations.length === 0 ? (
            <p className="text-xs text-muted-foreground">{t('settings.delivery.noAccounts')}</p>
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
                      <Badge variant="outline" className="font-mono text-[11px]">
                        <bdi dir="ltr">{di.provider_id}</bdi>
                      </Badge>
                      {renderStatusBadge(di)}
                    </div>
                    <div className="flex items-center gap-2 text-muted-foreground">
                      <KeyRound className="h-3.5 w-3.5" />
                      <span>{di.credentials_summary}</span>
                      {di.last_test_succeeded_at && (
                        <span>
                          · {t('settings.delivery.verifiedAt')} {formatDateTime(di.last_test_succeeded_at, store.time_zone)}
                        </span>
                      )}
                    </div>
                    {di.last_error && <p className="text-destructive text-[11px]">{di.last_error}</p>}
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
                        {t('settings.delivery.testBtn')}
                      </Button>
                      {di.provider_id === 'first_delivery_group' && di.credentials_configured && di.enabled && (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={refreshLocalitiesMutation.isPending}
                          onClick={() => refreshLocalitiesMutation.mutate({ providerId: di.provider_id, integrationId: di.id })}
                        >
                          <RefreshCw className="h-3.5 w-3.5 me-1" />
                          {t('settings.delivery.refreshLocalities')}
                        </Button>
                      )}
                      <Button size="sm" variant="outline" onClick={() => openEdit(di)}>
                        {t('settings.delivery.editBtn')}
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={!di.credentials_configured || toggleMutation.isPending}
                        onClick={() => toggleMutation.mutate({ id: di.id, enabled: !di.enabled })}
                      >
                        <Power className="h-3.5 w-3.5 me-1" />
                        {di.enabled ? t('settings.delivery.disableBtn') : t('settings.delivery.enableBtn')}
                      </Button>
                      {di.credentials_configured && (
                        <Button size="sm" variant="ghost" onClick={() => setDisconnectTarget(di)}>
                          <Unplug className="h-3.5 w-3.5 me-1" />
                          {t('settings.delivery.disconnectBtn')}
                        </Button>
                      )}
                      <Button size="sm" variant="ghost" onClick={() => setDeleteTarget(di)} aria-label={`${t('settings.delivery.deleteBtn')} ${di.name}`}>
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
            <DialogTitle>
              {editing ? t('settings.delivery.editDialogTitle') : t('settings.delivery.connectDialogTitle')}
            </DialogTitle>
            <DialogDescription>
              {editing ? t('settings.delivery.editDialogDesc') : t('settings.delivery.connectDialogDesc')}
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
            {formError && <InlineBanner tone="error" title={t('settings.delivery.actionFailed')} message={formError} />}
            <div className="space-y-1.5">
              <Label htmlFor="deliv-name">{t('settings.delivery.accountLabel')}</Label>
              <Input id="deliv-name" value={accountName} onChange={(e) => setAccountName(e.target.value)} required />
            </div>
            {(activeDialogProvider?.credential_fields ?? []).map((field) => (
              <div key={field.key} className="space-y-1.5">
                <Label htmlFor={`cred-${field.key}`}>{field.label}</Label>
                <Input
                  id={`cred-${field.key}`}
                  type={field.type === 'secret' ? 'password' : 'text'}
                  autoComplete="off"
                  dir="ltr"
                  value={credValues[field.key] ?? ''}
                  onChange={(e) => setCredValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
                  required={!editing && field.required}
                  placeholder={editing ? t('settings.delivery.keepCurrentPlaceholder') : undefined}
                />
                {field.description && <p className="text-[11px] text-muted-foreground">{field.description}</p>}
              </div>
            ))}
            {activeDialogProvider?.capabilities.webhooks && (
              <div className="space-y-1.5">
                <Label htmlFor="cred-wh">{t('settings.delivery.webhookSecretLabel')}</Label>
                <Input
                  id="cred-wh"
                  type="password"
                  autoComplete="off"
                  dir="ltr"
                  value={webhookSecret}
                  onChange={(e) => setWebhookSecret(e.target.value)}
                  placeholder={t('settings.delivery.webhookSecretPlaceholder')}
                />
              </div>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => { setConnectProvider(null); setEditing(null); }}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={saveMutation.isPending}>
                {saveMutation.isPending ? t('common.actions.saving') : t('settings.delivery.saveIntegration')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(disconnectTarget)}
        onOpenChange={(o) => !o && setDisconnectTarget(null)}
        title={t('settings.delivery.disconnectTitle')}
        description={t('settings.delivery.disconnectDesc')}
        confirmLabel={t('settings.delivery.disconnectBtn')}
        busy={disconnectMutation.isPending}
        onConfirm={() => disconnectTarget && disconnectMutation.mutate(disconnectTarget.id)}
      />

      <ConfirmActionDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(o) => !o && setDeleteTarget(null)}
        title={t('settings.delivery.deleteTitle')}
        description={t('settings.delivery.deleteDesc')}
        confirmLabel={t('settings.delivery.deleteBtn')}
        busy={deleteMutation.isPending}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </div>
  );
}
