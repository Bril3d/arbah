import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { UserPlus, Trash2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useAuth } from '@/lib/auth-context';
import { formatDateTime } from '@/lib/format';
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
        msg: res.message || `Invitation created for ${res.invitation.email} (${res.invitation.role}).`,
      });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Unable to send invitation.' }),
  });

  const roleMutation = useMutation({
    mutationFn: ({ userId, nextRole }: { userId: string; nextRole: string }) =>
      adminApi.updateMemberRole(store.id, userId, { role: nextRole }),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'members'] });
      setFeedback({ tone: 'success', msg: `Updated ${res.member.email} to ${res.member.role}.` });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Role update rejected.' }),
  });

  const removeMutation = useMutation({
    mutationFn: (userId: string) => adminApi.removeMember(store.id, userId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'members'] });
      setRemoveTarget(null);
      setFeedback({ tone: 'success', msg: 'Member removed from store.' });
    },
    onError: (err) => {
      setRemoveTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Unable to remove member.' });
    },
  });

  if (!canManage) {
    return (
      <div className="space-y-4">
        <PageHeader title="Team & permissions" description="Store owners and admins manage memberships." />
        <InlineBanner
          tone="error"
          message="Your current role does not have store management permission to inspect or edit team memberships."
        />
      </div>
    );
  }

  const members = query.data?.members ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Team & permissions"
        description="Assign existing platform accounts to this store. Last-owner protection and owner-only promotions are enforced server-side."
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Card>
        <CardHeader>
          <CardTitle>Invite team member</CardTitle>
          <CardDescription>
            Invitations are pending until the recipient accepts using an account with the matching email address.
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
              <Label htmlFor="member-email">User email</Label>
              <Input
                id="member-email"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="teammate@company.com"
                required
              />
            </div>
            <div className="sm:w-44 space-y-1.5">
              <Label htmlFor="member-role">Role</Label>
              <Select value={role} onValueChange={(v) => setRole(v as typeof role)}>
                <SelectTrigger id="member-role">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="staff">Staff</SelectItem>
                  <SelectItem value="admin">Admin</SelectItem>
                  {canOwn && <SelectItem value="owner">Owner</SelectItem>}
                </SelectContent>
              </Select>
            </div>
            <Button type="submit" disabled={addMutation.isPending}>
              <UserPlus className="h-4 w-4" />
              {addMutation.isPending ? 'Inviting…' : 'Send invitation'}
            </Button>
          </form>
        </CardContent>
      </Card>

      {query.isLoading ? (
        <LoadingRows rows={4} />
      ) : query.isError ? (
        <InlineBanner tone="error" message={query.error instanceof Error ? query.error.message : 'Unable to load members.'} />
      ) : members.length === 0 ? (
        <EmptyState title="No team members listed" description="Add teammates above to grant role-based store access." />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Member</TableHead>
                <TableHead>Role</TableHead>
                <TableHead>Added</TableHead>
                <TableHead className="text-end">Actions</TableHead>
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
                        {member.name} {isSelf && <Badge variant="outline">You</Badge>}
                      </div>
                      <div className="text-xs text-muted-foreground">{member.email}</div>
                    </TableCell>
                    <TableCell>
                      {lockedOwnerRow ? (
                        <Badge variant="default">owner</Badge>
                      ) : (
                        <Select
                          value={member.role}
                          disabled={roleMutation.isPending}
                          onValueChange={(nextRole) => roleMutation.mutate({ userId: member.user_id, nextRole })}
                        >
                          <SelectTrigger className="w-32 h-8 text-xs" aria-label={`Role for ${member.email}`}>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="staff">staff</SelectItem>
                            <SelectItem value="admin">admin</SelectItem>
                            {canOwn && <SelectItem value="owner">owner</SelectItem>}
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
                          aria-label={`Remove ${member.email}`}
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
          <CardTitle>Role permissions matrix</CardTitle>
          <CardDescription>Authoritative RBAC enforced by the Go API and PostgreSQL RLS.</CardDescription>
        </CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-3 gap-4 text-xs">
          <div className="rounded-md border border-border p-3 space-y-1.5">
            <div className="font-semibold text-sm">Owner</div>
            <p className="text-muted-foreground leading-relaxed">
              Full store administration, ownership transfer/promotion, team management, domains, catalog, shipping, taxes, discounts, and COD refunds.
            </p>
          </div>
          <div className="rounded-md border border-border p-3 space-y-1.5">
            <div className="font-semibold text-sm">Admin</div>
            <p className="text-muted-foreground leading-relaxed">
              Manage products, categories, media, shipping, taxes, discounts, domains, and add/remove non-owner members. Cannot promote or demote owners.
            </p>
          </div>
          <div className="rounded-md border border-border p-3 space-y-1.5">
            <div className="font-semibold text-sm">Staff</div>
            <p className="text-muted-foreground leading-relaxed">
              Read catalog and operational data, adjust stock counts, fulfill/cancel orders, and confirm COD cash collection. Cannot modify store settings, domains, or team.
            </p>
          </div>
        </CardContent>
      </Card>

      <ConfirmActionDialog
        open={Boolean(removeTarget)}
        onOpenChange={(open) => !open && setRemoveTarget(null)}
        title={`Remove ${removeTarget?.email ?? 'member'}?`}
        description="They will lose all admin access to this store immediately. Removing the last owner is blocked by the server."
        confirmLabel="Remove member"
        busy={removeMutation.isPending}
        onConfirm={() => removeTarget && removeMutation.mutate(removeTarget.user_id)}
      />
    </div>
  );
}
