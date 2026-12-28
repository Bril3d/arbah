import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CheckCircle2, Copy, RefreshCw, Star, Trash2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { formatDateTime } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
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
  const { t } = useI18n();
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
      setFeedback({ tone: 'success', msg: `Registered ${res.domain.domain}. Publish the DNS TXT record to verify.` });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Registration failed.' }),
  });

  const verifyMutation = useMutation({
    mutationFn: (domainId: string) => adminApi.verifyDomain(store.id, domainId),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'domains'] });
      setActiveChallenge(null);
      setFeedback({ tone: 'success', msg: `${res.domain.domain} verified and active for storefront routing.` });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'DNS verification failed.' }),
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, payload }: { id: string; payload: { is_primary?: boolean; regenerate_verification?: boolean } }) =>
      adminApi.updateDomain(store.id, id, payload),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'domains'] });
      if (res.challenge) {
        setActiveChallenge({ domain: res.domain.domain, challenge: res.challenge });
        setFeedback({ tone: 'success', msg: `New DNS challenge generated for ${res.domain.domain}.` });
      } else {
        setFeedback({ tone: 'success', msg: `${res.domain.domain} set as primary domain.` });
      }
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Update failed.' }),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteDomain(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'domains'] });
      setDeleteTarget(null);
      setFeedback({ tone: 'success', msg: 'Domain removed.' });
    },
    onError: (err) => {
      setDeleteTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Delete failed.' });
    },
  });

  async function copyText(val: string) {
    try {
      await navigator.clipboard.writeText(val);
      setFeedback({ tone: 'success', msg: 'Copied TXT record value to clipboard.' });
    } catch {
      setFeedback({ tone: 'error', msg: 'Clipboard access unavailable.' });
    }
  }

  if (!canManage) {
    return (
      <div className="space-y-4">
        <PageHeader title={t('settings.domains.title')} description={t('settings.domains.subtitle')} />
        <InlineBanner tone="error" message="You do not have store management permission to view or edit custom domains." />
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
          <CardTitle>Add domain</CardTitle>
          <CardDescription>
            Domains are globally unique across all tenants and require TXT verification before routing customer traffic.
          </CardDescription>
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
              <Label htmlFor="domain-hostname">Hostname</Label>
              <Input
                id="domain-hostname"
                className="font-mono text-sm"
                value={newDomain}
                onChange={(e) => setNewDomain(e.target.value)}
                placeholder="shop.example.com"
                required
              />
            </div>
            <Button type="submit" disabled={registerMutation.isPending}>
              {registerMutation.isPending ? 'Registering…' : 'Register domain'}
            </Button>
          </form>
        </CardContent>
      </Card>

      {activeChallenge && (
        <Card className="border-primary/40 bg-primary/5">
          <CardHeader>
            <CardTitle>DNS verification challenge — {activeChallenge.domain}</CardTitle>
            <CardDescription>
              Create this TXT record in your DNS provider, then click Verify DNS below. Expires{' '}
              {formatDateTime(activeChallenge.challenge.expires_at, store.time_zone)}.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3 text-xs font-mono">
            <div className="flex items-center justify-between gap-3 rounded border border-border bg-card px-3 py-2">
              <span className="truncate">Host / Name: {activeChallenge.challenge.txt_record_name}</span>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => copyText(activeChallenge.challenge.txt_record_name)}
              >
                <Copy className="h-3.5 w-3.5" />
              </Button>
            </div>
            <div className="flex items-center justify-between gap-3 rounded border border-border bg-card px-3 py-2">
              <span className="truncate">TXT Value: {activeChallenge.challenge.txt_record_value}</span>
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
        <InlineBanner tone="error" message={query.error instanceof Error ? query.error.message : 'Unable to load domains.'} />
      ) : domains.length === 0 ? (
        <EmptyState
          title="No domains connected"
          description="Register a hostname above to obtain your DNS TXT verification record."
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Hostname</TableHead>
                <TableHead>Verification</TableHead>
                <TableHead>Primary</TableHead>
                <TableHead>Verified at</TableHead>
                <TableHead className="text-end">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {domains.map((dom) => (
                <TableRow key={dom.id}>
                  <TableCell className="font-mono text-xs font-medium">{dom.domain}</TableCell>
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
                      {dom.verification_status}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    {dom.is_primary ? (
                      <Badge variant="default">Primary</Badge>
                    ) : (
                      <span className="text-xs text-muted-foreground">Secondary</span>
                    )}
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {dom.verified_at ? formatDateTime(dom.verified_at, store.time_zone) : 'Pending'}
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
                            Verify DNS
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            title="Regenerate DNS challenge"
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
                          Make primary
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Delete domain ${dom.domain}`}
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
        title={`Remove ${deleteTarget?.domain ?? 'domain'}?`}
        description="Traffic hitting this hostname will immediately stop resolving to your storefront."
        confirmLabel="Remove domain"
        busy={deleteMutation.isPending}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </div>
  );
}
