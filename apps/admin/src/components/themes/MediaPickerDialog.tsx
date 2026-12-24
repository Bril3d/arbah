import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { Image as ImageIcon } from 'lucide-react';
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
  onSelect,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  storeId: string;
  onSelect: (asset: MediaAsset) => void;
}) {
  const query = useQuery({
    queryKey: ['store', storeId, 'media', { status: 'ready', picker: true }],
    queryFn: () => adminApi.listMedia(storeId, { status: 'ready', limit: 24 }),
    enabled: open,
  });

  const assets = (query.data?.media ?? []).filter((m) => m.upload_status === 'ready' && Boolean(m.url));

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>Choose from media library</DialogTitle>
          <DialogDescription>
            Select a verified ready asset from this store&apos;s media library.
          </DialogDescription>
        </DialogHeader>

        {query.isLoading ? (
          <LoadingRows rows={3} />
        ) : query.isError ? (
          <InlineBanner
            tone="error"
            message={query.error instanceof Error ? query.error.message : 'Unable to load media library.'}
          />
        ) : assets.length === 0 ? (
          <div className="rounded-md border border-dashed border-border p-6 text-center space-y-3">
            <ImageIcon className="h-6 w-6 mx-auto text-muted-foreground" />
            <div className="space-y-1">
              <p className="text-sm font-medium text-foreground">No ready media assets</p>
              <p className="text-xs text-muted-foreground">
                Upload images in the store Media Library before attaching them to theme sections.
              </p>
            </div>
            <Button asChild size="sm" variant="outline" onClick={() => onOpenChange(false)}>
              <Link to="/stores/$storeId/media" params={{ storeId }}>
                Open media library
              </Link>
            </Button>
          </div>
        ) : (
          <div className="grid grid-cols-2 sm:grid-cols-3 gap-3 max-h-[55vh] overflow-y-auto pr-1">
            {assets.map((asset) => (
              <button
                key={asset.id}
                type="button"
                onClick={() => {
                  onSelect(asset);
                  onOpenChange(false);
                }}
                className="group text-left rounded-md border border-border bg-card overflow-hidden hover:border-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring transition-colors cursor-pointer"
              >
                <div className="aspect-[4/3] bg-muted overflow-hidden">
                  <img
                    src={asset.url}
                    alt={asset.alt_text || asset.original_filename}
                    className="h-full w-full object-cover group-hover:scale-[1.02] transition-transform"
                    loading="lazy"
                  />
                </div>
                <div className="p-2 space-y-0.5">
                  <div className="text-xs font-medium truncate text-foreground">
                    {asset.original_filename}
                  </div>
                  <div className="text-[11px] text-muted-foreground truncate">
                    {asset.alt_text || 'No alt text'}
                  </div>
                </div>
              </button>
            ))}
          </div>
        )}

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
