import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CheckCircle2, Copy, RefreshCw, Star, Trash2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import type { DomainChallenge, StoreDomain } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

export function DomainsPage() {
  const { store, canManage } = useStoreSession();
  const { t, formatDateTime } = useI18n();
  const qc = useQueryClient();

  const [newDomain, setNewDomain] = useState('');
  const [activeChallenge, setActiveChallenge] = useState<{ domain: string; challenge: DomainChallenge } | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<StoreDomain | null>(null);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const query = useQuery({
    queryKey: ['store', store.id, 'domains'],
    queryFn: () => adminApi.listDomains(store.id),
    enabled: canManage,
  });

  const registerMutation = useMutation({
    mutationFn: (domain: string) => adminApi.registerDomain(store.id, domain),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'domains'] });
      setNewDomain('');
      setActiveChallenge({ domain: res.domain.domain, challenge: res.challenge });
      setFeedback({ tone: 'success', msg: t('settings.domains.registeredToast', { domain: res.domain.domain }) });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: localizeApiError(err, t, 'settings.domains.registerFailed') }),
  });

  const verifyMutation = useMutation({
    mutationFn: (domainId: string) => adminApi.verifyDomain(store.id, domainId),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'domains'] });
      setActiveChallenge(null);
      setFeedback({ tone: 'success', msg: t('settings.domains.verifiedToast', { domain: res.domain.domain }) });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: localizeApiError(err, t, 'settings.domains.verifyFailed') }),
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, payload }: { id: string; payload: { is_primary?: boolean; regenerate_verification?: boolean } }) =>
      adminApi.updateDomain(store.id, id, payload),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'domains'] });
      if (res.challenge) {
        setActiveChallenge({ domain: res.domain.domain, challenge: res.challenge });
        setFeedback({ tone: 'success', msg: t('settings.domains.challengeRegenerated', { domain: res.domain.domain }) });
      } else {
        setFeedback({ tone: 'success', msg: t('settings.domains.setPrimaryToast', { domain: res.domain.domain }) });
      }
    },
    onError: (err) => setFeedback({ tone: 'error', msg: localizeApiError(err, t, 'settings.domains.updateFailed') }),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteDomain(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'domains'] });
      setDeleteTarget(null);
      setFeedback({ tone: 'success', msg: t('settings.domains.removedToast') });
    },
    onError: (err) => {
      setDeleteTarget(null);
      setFeedback({ tone: 'error', msg: localizeApiError(err, t, 'settings.domains.deleteFailed') });
    },
  });

  async function copyText(val: string) {
    try {
      await navigator.clipboard.writeText(val);
      setFeedback({ tone: 'success', msg: t('settings.domains.copiedTxt') });
    } catch {
      setFeedback({ tone: 'error', msg: t('settings.domains.clipboardUnavailable') });
    }
  }

  if (!canManage) {
    return (
      <div className="space-y-4">
        <PageHeader title={t('settings.domains.title')} description={t('settings.domains.subtitle')} />
        <InlineBanner tone="error" message={t('settings.domains.noAccessBanner')} />
      </div>
    );
  }

  const domains = query.data?.domains ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('settings.domains.title')}
        description={t('settings.domains.subtitle')}
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Card>
        <CardHeader>
          <CardTitle>{t('settings.domains.addDomain')}</CardTitle>
          <CardDescription>{t('settings.domains.addDomainDesc')}</CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              setFeedback(null);
              if (!newDomain.trim()) return;
              registerMutation.mutate(newDomain.trim());
            }}
            className="flex flex-col sm:flex-row gap-3 sm:items-end"
          >
            <div className="flex-1 space-y-1.5">
              <Label htmlFor="domain-hostname">{t('settings.domains.hostnameLabel')}</Label>
              <Input
                id="domain-hostname"
                dir="ltr"
                className="font-mono text-sm"
                value={newDomain}
                onChange={(e) => setNewDomain(e.target.value)}
                placeholder={t('settings.domains.domainPlaceholder')}
                required
              />
            </div>
            <Button type="submit" disabled={registerMutation.isPending}>
              {registerMutation.isPending ? t('settings.domains.registering') : t('settings.domains.registerDomain')}
            </Button>
          </form>
        </CardContent>
      </Card>

      {activeChallenge && (
        <Card className="border-primary/40 bg-primary/5">
          <CardHeader>
            <CardTitle>
              {t('settings.domains.challengeTitle', { domain: activeChallenge.domain })}
            </CardTitle>
            <CardDescription>
              {t('settings.domains.challengeDesc', {
                date: formatDateTime(activeChallenge.challenge.expires_at, store.time_zone),
              })}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3 text-xs font-mono">
            <div className="flex items-center justify-between gap-3 rounded border border-border bg-card px-3 py-2">
              <bdi dir="ltr" className="truncate">
                {t('settings.domains.hostNameLabel', { value: activeChallenge.challenge.txt_record_name })}
              </bdi>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => copyText(activeChallenge.challenge.txt_record_name)}
              >
                <Copy className="h-3.5 w-3.5" />
              </Button>
            </div>
            <div className="flex items-center justify-between gap-3 rounded border border-border bg-card px-3 py-2">
              <bdi dir="ltr" className="truncate">
                {t('settings.domains.txtValueLabel', { value: activeChallenge.challenge.txt_record_value })}
              </bdi>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => copyText(activeChallenge.challenge.txt_record_value)}
              >
                <Copy className="h-3.5 w-3.5" />
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      {query.isLoading ? (
        <LoadingRows rows={3} />
      ) : query.isError ? (
        <InlineBanner tone="error" message={localizeApiError(query.error, t, 'settings.domains.loadFailed')} />
      ) : domains.length === 0 ? (
        <EmptyState
          title={t('settings.domains.emptyTitle')}
          description={t('settings.domains.emptyDesc')}
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('settings.domains.colHostname')}</TableHead>
                <TableHead>{t('settings.domains.colVerification')}</TableHead>
                <TableHead>{t('settings.domains.colPrimary')}</TableHead>
                <TableHead>{t('settings.domains.colVerifiedAt')}</TableHead>
                <TableHead className="text-end">{t('settings.domains.colActions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {domains.map((dom) => (
                <TableRow key={dom.id}>
                  <TableCell className="font-mono text-xs font-medium">
                    <bdi dir="ltr">{dom.domain}</bdi>
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant={
                        dom.verification_status === 'verified'
                          ? 'success'
                          : dom.verification_status === 'failed'
                            ? 'destructive'
                            : 'warning'
                      }
                    >
                      {dom.verification_status === 'verified'
                        ? t('common.states.verified')
                        : dom.verification_status === 'failed'
                          ? t('common.states.failed')
                          : t('common.states.pending')}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    {dom.is_primary ? (
                      <Badge variant="default">{t('settings.domains.primaryBadge')}</Badge>
                    ) : (
                      <span className="text-xs text-muted-foreground">{t('settings.domains.secondaryBadge')}</span>
                    )}
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {dom.verified_at ? formatDateTime(dom.verified_at, store.time_zone) : t('settings.domains.pendingLabel')}
                  </TableCell>
                  <TableCell className="text-end">
                    <div className="inline-flex items-center gap-1.5">
                      {dom.verification_status !== 'verified' && (
                        <>
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={verifyMutation.isPending}
                            onClick={() => verifyMutation.mutate(dom.id)}
                          >
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            {t('settings.domains.verifyDns')}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            title={t('settings.domains.regenerateTitle')}
                            disabled={updateMutation.isPending}
                            onClick={() =>
                              updateMutation.mutate({ id: dom.id, payload: { regenerate_verification: true } })
                            }
                          >
                            <RefreshCw className="h-3.5 w-3.5" />
                          </Button>
                        </>
                      )}
                      {dom.verification_status === 'verified' && !dom.is_primary && (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={updateMutation.isPending}
                          onClick={() => updateMutation.mutate({ id: dom.id, payload: { is_primary: true } })}
                        >
                          <Star className="h-3.5 w-3.5" />
                          {t('settings.domains.makePrimary')}
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={t('settings.domains.deleteAria', { domain: dom.domain })}
                        onClick={() => setDeleteTarget(dom)}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-destructive" />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}

      <ConfirmActionDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t('settings.domains.removeTitle', { domain: deleteTarget?.domain ?? 'domain' })}
        description={t('settings.domains.removeDesc')}
        confirmLabel={t('settings.domains.removeDomainBtn')}
        busy={deleteMutation.isPending}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </div>
  );
}
