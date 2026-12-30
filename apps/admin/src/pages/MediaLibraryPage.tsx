import React, { useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Copy, Loader2, RefreshCw, RotateCcw, Trash2, Upload } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import { formatBytes } from '@/lib/format';
import { useStoreSession } from '@/lib/store-context';
import type { MediaAsset } from '@/lib/types';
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

const ALLOWED_MIME_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp', 'image/gif']);
const MAX_UPLOAD_BYTES = 10 * 1024 * 1024;
const TERMINAL_JOB_STATES = new Set(['failed', 'dead_letter', 'cancelled', 'missing']);

export function getEffectiveMediaStatus(asset: MediaAsset): 'pending' | 'processing' | 'ready' | 'failed' {
  if (
    asset.upload_status === 'processing' &&
    asset.processing_job_status &&
    TERMINAL_JOB_STATES.has(asset.processing_job_status)
  ) {
    return 'failed';
  }
  return asset.upload_status;
}

function canRetryAsset(asset: MediaAsset): boolean {
  const effective = getEffectiveMediaStatus(asset);
  if (effective !== 'failed') return false;
  return Boolean(asset.processing_error || (asset.processing_job_status && TERMINAL_JOB_STATES.has(asset.processing_job_status)));
}

export function MediaLibraryPage() {
  const { store, canManage } = useStoreSession();
  const { t, formatDateTime } = useI18n();
  const qc = useQueryClient();
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const [statusFilter, setStatusFilter] = useState('all');
  const [page, setPage] = useState(1);
  const [uploading, setUploading] = useState(false);
  const [uploadAlt, setUploadAlt] = useState('');
  const [editTarget, setEditTarget] = useState<MediaAsset | null>(null);
  const [editAlt, setEditAlt] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<MediaAsset | null>(null);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const query = useQuery({
    queryKey: ['store', store.id, 'media', { statusFilter, page }],
    queryFn: () =>
      adminApi.listMedia(store.id, {
        status: statusFilter === 'all' ? undefined : statusFilter,
        page,
        limit: 24,
      }),
    refetchInterval: (q) =>
      q.state.data?.media?.some((m) => getEffectiveMediaStatus(m) === 'processing') ? 2500 : false,
  });

  const retryMutation = useMutation({
    mutationFn: (id: string) => adminApi.retryMedia(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'media'] });
      setFeedback({ tone: 'success', msg: t('settings.media.requeuedToast') });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.media.retryFailed') }),
  });

  const altMutation = useMutation({
    mutationFn: ({ id, alt }: { id: string; alt: string }) => adminApi.updateMedia(store.id, id, alt),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'media'] });
      setEditTarget(null);
      setFeedback({ tone: 'success', msg: t('settings.media.altUpdated') });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.media.updateFailed') }),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteMedia(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'media'] });
      setDeleteTarget(null);
      setFeedback({ tone: 'success', msg: t('settings.media.deletedToast') });
    },
    onError: (err) => {
      setDeleteTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.media.deleteFailed') });
    },
  });

  async function handleFileSelect(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    setFeedback(null);

    if (!ALLOWED_MIME_TYPES.has(file.type)) {
      setFeedback({
        tone: 'error',
        msg: t('settings.media.unsupportedType'),
      });
      e.target.value = '';
      return;
    }
    if (file.size <= 0 || file.size > MAX_UPLOAD_BYTES) {
      setFeedback({ tone: 'error', msg: t('settings.media.invalidSize') });
      e.target.value = '';
      return;
    }

    setUploading(true);
    try {
      const authRes = await adminApi.authorizeUpload(store.id, {
        filename: file.name,
        mime_type: file.type,
        file_size_bytes: file.size,
        alt_text: uploadAlt.trim() || undefined,
      });

      const putHeaders: Record<string, string> = { ...(authRes.upload.headers ?? {}) };
      if (!putHeaders['Content-Type']) {
        putHeaders['Content-Type'] = file.type;
      }

      const uploadResp = await fetch(authRes.upload.url, {
        method: authRes.upload.method || 'PUT',
        headers: putHeaders,
        body: file,
      });

      if (!uploadResp.ok) {
        throw new Error(t('settings.media.uploadFailedStatus', { status: uploadResp.status }));
      }

      const completed = await adminApi.completeUpload(store.id, authRes.media.id);
      setUploadAlt('');
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'media'] });
      if (completed.media.upload_status === 'processing') {
        setFeedback({
          tone: 'success',
          msg: t('settings.media.uploadedQueued', { name: file.name }),
        });
      } else {
        setFeedback({ tone: 'success', msg: t('settings.media.uploadedVerified', { name: file.name }) });
      }
    } catch (err) {
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : t('settings.media.uploadFailed') });
    } finally {
      setUploading(false);
      e.target.value = '';
    }
  }

  async function copyUrl(url?: string) {
    if (!url) return;
    try {
      await navigator.clipboard.writeText(url);
      setFeedback({ tone: 'success', msg: t('settings.media.urlCopied') });
    } catch {
      setFeedback({ tone: 'error', msg: t('settings.media.clipboardUnavailable') });
    }
  }

  function localizedProcessingMsg(asset: MediaAsset): string {
    return asset.processing_job_status === 'pending'
      ? t('settings.media.queuedMsg')
      : t('settings.media.optimizingMsg');
  }

  function localizedFailureMsg(asset: MediaAsset): string {
    if (asset.processing_error) return asset.processing_error;
    if (asset.processing_job_status === 'missing') return t('settings.media.jobMissing');
    if (asset.processing_job_status === 'dead_letter') return t('settings.media.jobDeadLetter');
    if (asset.processing_job_status === 'cancelled') return t('settings.media.jobCancelled');
    if (asset.processing_job_status === 'failed') return t('settings.media.jobFailed');
    return t('settings.media.genericFailed');
  }

  function statusLabel(status: 'pending' | 'processing' | 'ready' | 'failed'): string {
    if (status === 'ready') return t('settings.media.statusReady');
    if (status === 'processing') return t('settings.media.statusProcessing');
    if (status === 'failed') return t('settings.media.statusFailed');
    return t('settings.media.statusPending');
  }

  const assets = query.data?.media ?? [];
  const meta = query.data?.pagination ?? { page: 1, limit: 24, total: 0 };
  const totalPages = Math.max(1, Math.ceil(meta.total / Math.max(1, meta.limit)));

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('settings.media.title')}
        description={t('settings.media.subtitleFull')}
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      {canManage && (
        <Card>
          <CardHeader>
            <CardTitle>{t('settings.media.uploadCardTitle')}</CardTitle>
            <CardDescription>{t('settings.media.uploadCardDesc')}</CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col sm:flex-row gap-3 items-stretch sm:items-end">
            <div className="flex-1 space-y-1.5">
              <Label htmlFor="media-alt-upload">{t('settings.media.defaultAltLabel')}</Label>
              <Input
                id="media-alt-upload"
                value={uploadAlt}
                onChange={(e) => setUploadAlt(e.target.value)}
                placeholder={t('settings.media.defaultAltPlaceholder')}
              />
            </div>
            <div>
              <input
                ref={fileInputRef}
                type="file"
                accept="image/jpeg,image/png,image/webp,image/gif"
                className="hidden"
                onChange={handleFileSelect}
              />
              <Button
                type="button"
                disabled={uploading}
                onClick={() => fileInputRef.current?.click()}
              >
                <Upload className="h-4 w-4" />
                {uploading ? t('settings.media.uploading') : t('settings.media.chooseImage')}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Select
            value={statusFilter}
            onValueChange={(v) => {
              setStatusFilter(v);
              setPage(1);
            }}
          >
            <SelectTrigger className="w-44" aria-label={t('settings.media.filterAria')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t('settings.media.allStates')}</SelectItem>
              <SelectItem value="ready">{t('settings.media.statusReady')}</SelectItem>
              <SelectItem value="processing">{t('settings.media.statusProcessing')}</SelectItem>
              <SelectItem value="pending">{t('settings.media.statusPending')}</SelectItem>
              <SelectItem value="failed">{t('settings.media.statusFailed')}</SelectItem>
            </SelectContent>
          </Select>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            <RefreshCw className={`h-3.5 w-3.5 me-1 ${query.isFetching ? 'animate-spin' : ''}`} />
            {t('common.actions.refresh')}
          </Button>
        </div>
        <span className="text-xs text-muted-foreground tabular-nums">
          {t('settings.media.assetsCount', { count: meta.total })}
        </span>
      </div>

      {query.isLoading ? (
        <LoadingRows rows={4} />
      ) : query.isError ? (
        <InlineBanner tone="error" message={query.error instanceof Error ? query.error.message : t('settings.media.loadFailed')} />
      ) : assets.length === 0 ? (
        <EmptyState
          title={t('settings.media.emptyTitle')}
          description={t('settings.media.emptyDesc')}
        />
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          {assets.map((asset) => {
            const effectiveStatus = getEffectiveMediaStatus(asset);
            const showRetry = canManage && canRetryAsset(asset);
            const failureMsg = effectiveStatus === 'failed' ? localizedFailureMsg(asset) : '';
            return (
              <Card key={asset.id} className="overflow-hidden flex flex-col">
                <div className="aspect-[4/3] bg-muted border-b border-border flex items-center justify-center overflow-hidden">
                  {effectiveStatus === 'ready' && asset.url ? (
                    <img
                      src={asset.url}
                      alt={asset.alt_text || asset.original_filename}
                      className="h-full w-full object-cover"
                      loading="lazy"
                    />
                  ) : effectiveStatus === 'processing' ? (
                    <div className="flex flex-col items-center gap-1.5 text-muted-foreground">
                      <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />
                      <span className="text-[11px] font-mono">
                        {asset.processing_job_status === 'pending'
                          ? t('settings.media.queuedBadge')
                          : t('settings.media.optimizingBadge')}
                      </span>
                    </div>
                  ) : effectiveStatus === 'failed' ? (
                    <span className="text-xs text-destructive font-mono">{t('settings.media.statusFailed')}</span>
                  ) : (
                    <span className="text-xs text-muted-foreground font-mono">{t('settings.media.statusPending')}</span>
                  )}
                </div>
                <CardContent className="p-3.5 flex-1 flex flex-col justify-between gap-3">
                  <div className="space-y-1">
                    <div className="flex items-start justify-between gap-2">
                      <p className="text-xs font-medium truncate" title={asset.original_filename} dir="ltr">
                        {asset.original_filename}
                      </p>
                      <Badge
                        variant={
                          effectiveStatus === 'ready'
                            ? 'success'
                            : effectiveStatus === 'failed'
                              ? 'destructive'
                              : 'warning'
                        }
                      >
                        {statusLabel(effectiveStatus)}
                      </Badge>
                    </div>
                    <p className="text-[11px] text-muted-foreground tabular-nums">
                      {formatBytes(asset.file_size_bytes)}
                      {asset.width && asset.height ? ` · ${asset.width}×${asset.height}` : ''}
                    </p>
                    {effectiveStatus === 'ready' && (
                      <p className="text-[11px] text-muted-foreground tabular-nums">
                        {asset.variants && asset.variants.length > 0
                          ? asset.variants.length === 1
                            ? t('settings.media.variantSingle', {
                                size: formatBytes(asset.variants.reduce((sum, v) => sum + v.file_size_bytes, 0)),
                              })
                            : t('settings.media.variantsCount', {
                                count: asset.variants.length,
                                size: formatBytes(asset.variants.reduce((sum, v) => sum + v.file_size_bytes, 0)),
                              })
                          : t('settings.media.originalOnly')}
                      </p>
                    )}
                    {effectiveStatus === 'pending' && (
                      <p className="text-[11px] text-muted-foreground">
                        {t('settings.media.awaitingVerification')}
                      </p>
                    )}
                    {effectiveStatus === 'processing' && (
                      <p className="text-[11px] text-muted-foreground">
                        {localizedProcessingMsg(asset)}
                      </p>
                    )}
                    {effectiveStatus === 'failed' && (
                      <p className="text-[11px] text-destructive" title={failureMsg}>
                        {failureMsg}
                      </p>
                    )}
                    <p className="text-[11px] text-muted-foreground truncate">
                      {t('settings.media.altPrefix', { value: asset.alt_text || t('settings.media.noneSet') })}
                    </p>
                    <p className="text-[11px] text-muted-foreground">
                      {formatDateTime(asset.created_at, store.time_zone)}
                    </p>
                  </div>

                  <div className="flex items-center justify-between gap-1 pt-2 border-t border-border">
                    <div className="flex gap-1">
                      {asset.url && (
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={`${t('settings.media.copyUrl')} ${asset.original_filename}`}
                          onClick={() => copyUrl(asset.url)}
                        >
                          <Copy className="h-3.5 w-3.5" />
                        </Button>
                      )}
                      {showRetry && (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={retryMutation.isPending}
                          aria-label={t('settings.media.retryProcessingAria', { name: asset.original_filename })}
                          onClick={() => retryMutation.mutate(asset.id)}
                        >
                          <RotateCcw className="h-3.5 w-3.5 me-1" />
                          {t('common.actions.retry')}
                        </Button>
                      )}
                      {canManage && (
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            setEditTarget(asset);
                            setEditAlt(asset.alt_text ?? '');
                          }}
                        >
                          {t('settings.media.altTextBtn')}
                        </Button>
                      )}
                    </div>
                    {canManage && (
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`${t('common.actions.delete')} ${asset.original_filename}`}
                        onClick={() => setDeleteTarget(asset)}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-destructive" />
                      </Button>
                    )}
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      {totalPages > 1 && (
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span className="tabular-nums">
            {t('settings.media.pageOf', { page, totalPages })}
          </span>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
              {t('common.actions.previous')}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={page >= totalPages}
              onClick={() => setPage((p) => p + 1)}
            >
              {t('common.actions.next')}
            </Button>
          </div>
        </div>
      )}

      <Dialog open={Boolean(editTarget)} onOpenChange={(open) => !open && setEditTarget(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{t('settings.media.editAltTitle')}</DialogTitle>
            <DialogDescription dir="ltr">{editTarget?.original_filename}</DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (editTarget) altMutation.mutate({ id: editTarget.id, alt: editAlt.trim() });
            }}
            className="space-y-4"
          >
            <div className="space-y-1.5">
              <Label htmlFor="edit-media-alt">{t('settings.media.altTextField')}</Label>
              <Input id="edit-media-alt" value={editAlt} onChange={(e) => setEditAlt(e.target.value)} />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setEditTarget(null)}>
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" disabled={altMutation.isPending}>
                {altMutation.isPending ? t('common.actions.saving') : t('settings.media.saveAltText')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t('settings.media.deleteTitle', { name: deleteTarget?.original_filename ?? '' })}
        description={t('settings.media.deleteDesc')}
        confirmLabel={t('settings.media.deleteAssetBtn')}
        busy={deleteMutation.isPending}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </div>
  );
}
