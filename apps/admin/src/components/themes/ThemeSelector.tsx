import { Check, Lock } from 'lucide-react';
import type { StoreThemeConfig, ThemeKey, ThemeMetadata } from '@/lib/types';
import { cn } from '@/lib/utils';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';

const THEME_PREVIEW_IMAGES: Record<ThemeKey, string> = {
  moto: '/images/themes/moto.webp',
  pulse: '/images/themes/pulse.webp',
  volt: '/images/themes/volt.webp',
  atelier: '/images/themes/atelier.webp',
  maison: '/images/themes/maison.webp',
  motion: '/images/themes/motion.webp',
};

function ThemePreviewImage({ themeKey, name }: { themeKey: ThemeKey; name: string }) {
  const src = THEME_PREVIEW_IMAGES[themeKey];
  return (
    <img
      src={src}
      alt={`${name} storefront preview`}
      width={960}
      height={528}
      loading="lazy"
      decoding="async"
      className="w-full h-full object-cover object-top transition-transform duration-300 group-hover:scale-[1.03]"
    />
  );
}

export function ThemeSelector({
  registry,
  configs,
  activeThemeKey,
  canManage,
  busy,
  onSwitchTheme,
}: {
  registry: ThemeMetadata[];
  configs: StoreThemeConfig[];
  activeThemeKey: ThemeKey;
  canManage: boolean;
  busy: boolean;
  onSwitchTheme: (themeKey: ThemeKey) => void;
}) {
  const configByKey = new Map(configs.map((c) => [c.theme_key, c]));

  return (
    <section aria-label="Theme selector" className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-foreground">Storefront themes</h2>
          <p className="text-xs text-muted-foreground">
            Switching themes preserves per-theme configurations non-destructively.
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
        {registry.map((meta) => {
          const cfg = configByKey.get(meta.key);
          const isActive = meta.key === activeThemeKey;
          const isPlanned = !meta.selectable || meta.status === 'planned';
          const isPublished = cfg?.published_revision != null && !cfg.has_unpublished_changes;
          const hasDraftChanges = Boolean(cfg?.has_unpublished_changes);

          return (
            <Card
              key={meta.key}
              className={cn(
                'group overflow-hidden flex flex-col transition-colors',
                isActive && 'border-primary ring-1 ring-primary/30',
                isPlanned && 'opacity-85',
              )}
            >
              <div className="aspect-[240/132] border-b border-border bg-muted overflow-hidden relative">
                <ThemePreviewImage themeKey={meta.key} name={meta.name} />
                <div className="absolute top-2 end-2 flex flex-wrap gap-1 justify-end">
                  <Badge variant="outline" className="bg-card/90 text-[10px] font-mono">
                    v{meta.version}
                  </Badge>
                </div>
              </div>

              <CardContent className="p-4 flex-1 flex flex-col justify-between gap-3">
                <div className="space-y-1.5">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-sm font-semibold text-foreground">{meta.name}</span>
                    {isActive && <Badge variant="default">Active</Badge>}
                    {isPlanned && <Badge variant="secondary">Planned</Badge>}
                    {!isPlanned && isPublished && <Badge variant="success">Published</Badge>}
                    {!isPlanned && hasDraftChanges && <Badge variant="warning">Draft</Badge>}
                  </div>
                  <p className="text-xs text-muted-foreground leading-relaxed">{meta.description}</p>
                </div>

                <div className="pt-1 flex items-center justify-between gap-2">
                  {isPlanned ? (
                    <Button type="button" size="sm" variant="outline" disabled className="w-full">
                      <Lock className="h-3.5 w-3.5" />
                      Coming soon
                    </Button>
                  ) : isActive ? (
                    <Button type="button" size="sm" variant="secondary" disabled className="w-full">
                      <Check className="h-3.5 w-3.5" />
                      Active theme
                    </Button>
                  ) : (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      className="w-full"
                      disabled={!canManage || busy}
                      onClick={() => onSwitchTheme(meta.key)}
                    >
                      Switch theme
                    </Button>
                  )}
                </div>
              </CardContent>
            </Card>
          );
        })}
      </div>
    </section>
  );
}
