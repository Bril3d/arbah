import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { Check, Image as ImageIcon } from 'lucide-react';
import { useI18n } from '@/i18n';
import { adminApi } from '@/lib/admin-api';
import type { MediaAsset } from '@/lib/types';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { InlineBanner, LoadingRows } from '@/components/shared/ui-states';

export function MediaPickerDialog({
  open,
  onOpenChange,
  storeId,
  title,
  description,
  selectedUrl,
  disabledMediaIds,
  onSelect,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  storeId: string;
  title?: string;
  description?: string;
  selectedUrl?: string | null;
  disabledMediaIds?: string[];
  onSelect: (asset: MediaAsset) => void;
}) {
  const { t } = useI18n();
  const query = useQuery({
    queryKey: ['store', storeId, 'media', { status: 'ready', picker: true }],
    queryFn: () => adminApi.listMedia(storeId, { status: 'ready', limit: 48 }),
    enabled: open,
  });

  const disabledSet = new Set(disabledMediaIds ?? []);
  const assets = (query.data?.media ?? []).filter((m) => m.upload_status === 'ready' && Boolean(m.url));

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{title ?? t('settings.themes.mediaPickerTitle')}</DialogTitle>
          <DialogDescription>{description ?? t('settings.themes.mediaPickerDesc')}</DialogDescription>
        </DialogHeader>

        {query.isLoading ? (
          <LoadingRows rows={3} />
        ) : query.isError ? (
          <InlineBanner
            tone="error"
            message={query.error instanceof Error ? query.error.message : t('settings.themes.mediaPickerLoadFailed')}
          />
        ) : assets.length === 0 ? (
          <div className="rounded-md border border-dashed border-border p-6 text-center space-y-3">
            <ImageIcon className="h-6 w-6 mx-auto text-muted-foreground" />
            <div className="space-y-1">
              <p className="text-sm font-medium text-foreground">{t('settings.themes.mediaPickerEmptyTitle')}</p>
              <p className="text-xs text-muted-foreground">
                {t('settings.themes.mediaPickerEmptyDesc')}
              </p>
            </div>
            <Button asChild size="sm" variant="outline" onClick={() => onOpenChange(false)}>
              <Link to="/stores/$storeId/media" params={{ storeId }}>
                {t('settings.themes.openMediaLibrary')}
              </Link>
            </Button>
          </div>
        ) : (
          <div className="grid grid-cols-2 sm:grid-cols-3 gap-3 max-h-[55vh] overflow-y-auto pe-1">
            {assets.map((asset) => {
              const isSelected = Boolean(selectedUrl && asset.url === selectedUrl);
              const isDisabled = disabledSet.has(asset.id);
              return (
                <button
                  key={asset.id}
                  type="button"
                  disabled={isDisabled}
                  onClick={() => {
                    onSelect(asset);
                    onOpenChange(false);
                  }}
                  className={`group relative text-start rounded-md border bg-card overflow-hidden focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring transition-colors ${
                    isDisabled
                      ? 'opacity-50 cursor-not-allowed border-border'
                      : isSelected
                        ? 'border-primary ring-1 ring-primary cursor-pointer'
                        : 'border-border hover:border-primary cursor-pointer'
                  }`}
                >
                  <div className="aspect-[4/3] bg-muted overflow-hidden relative">
                    <img
                      src={asset.url}
                      alt={asset.alt_text || asset.original_filename}
                      className="h-full w-full object-cover group-hover:scale-[1.02] transition-transform"
                      loading="lazy"
                    />
                    {isSelected && (
                      <span className="absolute top-2 end-2 h-6 w-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center shadow">
                        <Check className="h-3.5 w-3.5" />
                      </span>
                    )}
                    {isDisabled && (
                      <span className="absolute inset-0 bg-background/50 flex items-center justify-center text-[11px] font-medium text-foreground">
                        {t('settings.themes.attachedBadge')}
                      </span>
                    )}
                  </div>
                  <div className="p-2 space-y-0.5">
                    <div className="text-xs font-medium truncate text-foreground" dir="ltr">
                      {asset.original_filename}
                    </div>
                    <div className="text-[11px] text-muted-foreground truncate">
                      {asset.alt_text || t('settings.themes.noAltText')}
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        )}

        <DialogFooter className="flex items-center justify-between sm:justify-between">
          <Button asChild size="sm" variant="ghost" onClick={() => onOpenChange(false)}>
            <Link to="/stores/$storeId/media" params={{ storeId }}>
              {t('settings.themes.manageMediaLibrary')}
            </Link>
          </Button>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.actions.close')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
