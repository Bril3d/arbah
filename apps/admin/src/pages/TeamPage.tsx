import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { UserPlus, Trash2 } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import { useAuth } from '@/lib/auth-context';
import { useStoreSession } from '@/lib/store-context';
import type { StoreMember } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

export function TeamPage() {
  const { user } = useAuth();
  const { store, canManage, canOwn } = useStoreSession();
  const { t, formatDateTime } = useI18n();
  const qc = useQueryClient();

  const [email, setEmail] = useState('');
  const [role, setRole] = useState<'owner' | 'admin' | 'staff'>('staff');
  const [removeTarget, setRemoveTarget] = useState<StoreMember | null>(null);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const query = useQuery({
    queryKey: ['store', store.id, 'members'],
    queryFn: () => adminApi.listMembers(store.id),
    enabled: canManage,
  });

  const addMutation = useMutation({
    mutationFn: () => adminApi.addMember(store.id, { email: email.trim(), role }),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'members'] });
      setEmail('');
      setRole('staff');
      setFeedback({
        tone: 'success',
        msg: res.message || t('settings.team.inviteSent', { email: res.invitation.email, role: res.invitation.role }),
      });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.team.inviteFailed') }),
  });

  const roleMutation = useMutation({
    mutationFn: ({ userId, nextRole }: { userId: string; nextRole: string }) =>
      adminApi.updateMemberRole(store.id, userId, { role: nextRole }),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'members'] });
      setFeedback({ tone: 'success', msg: t('settings.team.roleUpdated', { email: res.member.email, role: t(`common.roles.${res.member.role}`) }) });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.team.roleUpdateFailed') }),
  });

  const removeMutation = useMutation({
    mutationFn: (userId: string) => adminApi.removeMember(store.id, userId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'members'] });
      setRemoveTarget(null);
      setFeedback({ tone: 'success', msg: t('settings.team.memberRemoved') });
    },
    onError: (err) => {
      setRemoveTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.team.removeFailed') });
    },
  });

  if (!canManage) {
    return (
      <div className="space-y-4">
        <PageHeader title={t('settings.team.title')} description={t('settings.team.noAccessDesc')} />
        <InlineBanner
          tone="error"
          message={t('settings.team.noAccessBanner')}
        />
      </div>
    );
  }

  const members = query.data?.members ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('settings.team.title')}
        description={t('settings.team.subtitleFull')}
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Card>
        <CardHeader>
          <CardTitle>{t('settings.team.inviteCardTitle')}</CardTitle>
          <CardDescription>
            {t('settings.team.inviteCardDesc')}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              setFeedback(null);
              if (!email.trim()) return;
              addMutation.mutate();
            }}
            className="flex flex-col sm:flex-row gap-3 sm:items-end"
          >
            <div className="flex-1 space-y-1.5">
              <Label htmlFor="member-email">{t('settings.team.userEmailLabel')}</Label>
              <Input
                id="member-email"
                type="email"
                dir="ltr"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder={t('settings.team.emailPlaceholder')}
                required
              />
            </div>
            <div className="sm:w-44 space-y-1.5">
              <Label htmlFor="member-role">{t('settings.team.role')}</Label>
              <Select value={role} onValueChange={(v) => setRole(v as typeof role)}>
                <SelectTrigger id="member-role">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="staff">{t('common.roles.staff')}</SelectItem>
                  <SelectItem value="admin">{t('common.roles.admin')}</SelectItem>
                  {canOwn && <SelectItem value="owner">{t('common.roles.owner')}</SelectItem>}
                </SelectContent>
              </Select>
            </div>
            <Button type="submit" disabled={addMutation.isPending}>
              <UserPlus className="h-4 w-4" />
              {addMutation.isPending ? t('settings.team.inviting') : t('settings.team.sendInvitation')}
            </Button>
          </form>
        </CardContent>
      </Card>

      {query.isLoading ? (
        <LoadingRows rows={4} />
      ) : query.isError ? (
        <InlineBanner tone="error" message={query.error instanceof Error ? query.error.message : t('settings.team.loadFailed')} />
      ) : members.length === 0 ? (
        <EmptyState title={t('settings.team.emptyTitle')} description={t('settings.team.emptyDesc')} />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('settings.team.colMember')}</TableHead>
                <TableHead>{t('settings.team.colRole')}</TableHead>
                <TableHead>{t('settings.team.colAdded')}</TableHead>
                <TableHead className="text-end">{t('settings.team.colActions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {members.map((member) => {
                const isSelf = member.user_id === user?.id;
                const lockedOwnerRow = member.role === 'owner' && !canOwn;
                return (
                  <TableRow key={member.id}>
                    <TableCell>
                      <div className="font-medium text-sm">
                        {member.name} {isSelf && <Badge variant="outline">{t('settings.team.youBadge')}</Badge>}
                      </div>
                      <div className="text-xs text-muted-foreground" dir="ltr">{member.email}</div>
                    </TableCell>
                    <TableCell>
                      {lockedOwnerRow ? (
                        <Badge variant="default">{t('common.roles.owner')}</Badge>
                      ) : (
                        <Select
                          value={member.role}
                          disabled={roleMutation.isPending}
                          onValueChange={(nextRole) => roleMutation.mutate({ userId: member.user_id, nextRole })}
                        >
                          <SelectTrigger className="w-32 h-8 text-xs" aria-label={`${t('settings.team.role')} ${member.email}`}>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="staff">{t('common.roles.staff')}</SelectItem>
                            <SelectItem value="admin">{t('common.roles.admin')}</SelectItem>
                            {canOwn && <SelectItem value="owner">{t('common.roles.owner')}</SelectItem>}
                          </SelectContent>
                        </Select>
                      )}
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">
                      {formatDateTime(member.created_at, store.time_zone)}
                    </TableCell>
                    <TableCell className="text-end">
                      {!lockedOwnerRow && (
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={`${t('common.actions.remove')} ${member.email}`}
                          onClick={() => setRemoveTarget(member)}
                        >
                          <Trash2 className="h-3.5 w-3.5 text-destructive" />
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{t('settings.team.matrixTitle')}</CardTitle>
          <CardDescription>{t('settings.team.matrixDesc')}</CardDescription>
        </CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-3 gap-4 text-xs">
          <div className="rounded-md border border-border p-3 space-y-1.5">
            <div className="font-semibold text-sm">{t('settings.team.ownerTitle')}</div>
            <p className="text-muted-foreground leading-relaxed">
              {t('settings.team.ownerDesc')}
            </p>
          </div>
          <div className="rounded-md border border-border p-3 space-y-1.5">
            <div className="font-semibold text-sm">{t('settings.team.adminTitle')}</div>
            <p className="text-muted-foreground leading-relaxed">
              {t('settings.team.adminDesc')}
            </p>
          </div>
          <div className="rounded-md border border-border p-3 space-y-1.5">
            <div className="font-semibold text-sm">{t('settings.team.staffTitle')}</div>
            <p className="text-muted-foreground leading-relaxed">
              {t('settings.team.staffDesc')}
            </p>
          </div>
        </CardContent>
      </Card>

      <ConfirmActionDialog
        open={Boolean(removeTarget)}
        onOpenChange={(open) => !open && setRemoveTarget(null)}
        title={t('settings.team.removeTitle', { email: removeTarget?.email ?? '' })}
        description={t('settings.team.removeDesc')}
        confirmLabel={t('settings.team.removeMemberBtn')}
        busy={removeMutation.isPending}
        onConfirm={() => removeTarget && removeMutation.mutate(removeTarget.user_id)}
      />
    </div>
  );
}
