import { Check, Lock } from 'lucide-react';
import type { StoreThemeConfig, ThemeKey, ThemeMetadata } from '@/lib/types';
import { cn } from '@/lib/utils';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';

function ThemeSchematicSvg({ themeKey }: { themeKey: ThemeKey }) {
  if (themeKey === 'moto') {
    return (
      <svg
        viewBox="0 0 240 132"
        className="w-full h-full"
        role="img"
        aria-label="Moto Flagship layout schematic"
      >
        <rect width="240" height="132" fill="#F4F5F6" />
        {/* Dark Pitwall Header */}
        <rect width="240" height="22" fill="#14181F" />
        <rect x="10" y="7" width="38" height="8" rx="1" fill="#FFFFFF" />
        <rect x="64" y="6" width="88" height="10" rx="1.5" fill="#2A323F" />
        <rect x="196" y="7" width="34" height="8" rx="1" fill="#C83E1D" />
        {/* Split Hero */}
        <rect x="10" y="30" width="128" height="44" rx="2" fill="#FFFFFF" stroke="#D2D7DF" strokeWidth="1" />
        <rect x="18" y="38" width="92" height="7" rx="1" fill="#14181F" />
        <rect x="18" y="49" width="76" height="4" rx="1" fill="#4A5568" />
        <rect x="18" y="59" width="38" height="9" rx="1.5" fill="#C83E1D" />
        <rect x="60" y="59" width="32" height="9" rx="1.5" fill="#E8EBEE" />
        <rect x="144" y="30" width="86" height="44" rx="2" fill="#E8EBEE" stroke="#D2D7DF" strokeWidth="1" />
        <line x1="154" y1="62" x2="220" y2="42" stroke="#1E3A5F" strokeWidth="2" />
        <circle cx="164" cy="59" r="6" fill="none" stroke="#14181F" strokeWidth="1.5" />
        <circle cx="210" cy="49" r="6" fill="none" stroke="#14181F" strokeWidth="1.5" />
        {/* Machined 3-col product grid */}
        <rect x="10" y="82" width="69" height="40" rx="2" fill="#FFFFFF" stroke="#D2D7DF" strokeWidth="1" />
        <rect x="15" y="86" width="59" height="18" rx="1" fill="#E8EBEE" />
        <rect x="15" y="108" width="42" height="4" rx="1" fill="#14181F" />
        <rect x="15" y="114" width="22" height="4" rx="1" fill="#C83E1D" />

        <rect x="85" y="82" width="69" height="40" rx="2" fill="#FFFFFF" stroke="#D2D7DF" strokeWidth="1" />
        <rect x="90" y="86" width="59" height="18" rx="1" fill="#E8EBEE" />
        <rect x="90" y="108" width="42" height="4" rx="1" fill="#14181F" />
        <rect x="90" y="114" width="22" height="4" rx="1" fill="#C83E1D" />

        <rect x="160" y="82" width="70" height="40" rx="2" fill="#FFFFFF" stroke="#D2D7DF" strokeWidth="1" />
        <rect x="165" y="86" width="60" height="18" rx="1" fill="#E8EBEE" />
        <rect x="165" y="108" width="42" height="4" rx="1" fill="#14181F" />
        <rect x="165" y="114" width="22" height="4" rx="1" fill="#C83E1D" />
      </svg>
    );
  }

  if (themeKey === 'pulse') {
    return (
      <svg
        viewBox="0 0 240 132"
        className="w-full h-full"
        role="img"
        aria-label="Pulse Streetwear layout schematic"
      >
        <rect width="240" height="132" fill="#FFFFFF" />
        {/* Black bar + acid lime announcement */}
        <rect width="240" height="7" fill="#000000" />
        <rect x="76" y="2.5" width="88" height="2" fill="#D4F500" />
        <rect y="7" width="240" height="15" fill="#000000" />
        <rect x="10" y="11" width="32" height="7" fill="#FFFFFF" />
        <rect x="218" y="10" width="12" height="8" fill="#D4F500" />
        {/* Split Hero */}
        <rect x="0" y="22" width="112" height="46" fill="#000000" />
        <rect x="10" y="28" width="28" height="5" fill="#D4F500" />
        <rect x="10" y="37" width="76" height="8" fill="#FFFFFF" />
        <rect x="10" y="47" width="58" height="6" fill="#FFFFFF" />
        <rect x="10" y="57" width="44" height="6" fill="#D4F500" />
        <rect x="112" y="22" width="128" height="46" fill="#D4D4D8" />
        <circle cx="204" cy="40" r="10" fill="#FFFFFF" fillOpacity="0.85" />
        {/* Drop bar */}
        <rect x="10" y="73" width="66" height="16" fill="#000000" />
        <rect x="16" y="79" width="40" height="4" fill="#D4F500" />
        <rect x="82" y="73" width="148" height="16" fill="#D4F500" />
        <rect x="184" y="77" width="38" height="8" fill="#000000" />
        {/* 5-col portrait collections */}
        <rect x="10" y="95" width="41" height="31" fill="#18181B" />
        <rect x="55" y="95" width="41" height="31" fill="#27272A" />
        <rect x="100" y="95" width="41" height="31" fill="#3F3F46" />
        <rect x="145" y="95" width="41" height="31" fill="#27272A" />
        <rect x="190" y="95" width="40" height="31" fill="#18181B" />
      </svg>
    );
  }

  if (themeKey === 'atelier') {
    return (
      <svg
        viewBox="0 0 240 132"
        className="w-full h-full"
        role="img"
        aria-label="Atelier layout schematic"
      >
        <rect width="240" height="132" fill="#FAF8F4" />
        <rect width="240" height="18" fill="#FFFFFF" />
        <line x1="0" y1="18" x2="240" y2="18" stroke="#E5E0D8" strokeWidth="1" />
        <rect x="96" y="6" width="48" height="6" rx="1" fill="#1C1917" />
        {/* Editorial Hero */}
        <rect x="14" y="26" width="212" height="42" rx="4" fill="#EFECE6" />
        <rect x="74" y="39" width="92" height="7" rx="1" fill="#1C1917" />
        <rect x="94" y="51" width="52" height="8" rx="4" fill="#1C1917" />
        {/* Tall portrait cards */}
        <rect x="14" y="76" width="48" height="48" rx="3" fill="#FFFFFF" stroke="#E5E0D8" />
        <rect x="69" y="76" width="48" height="48" rx="3" fill="#FFFFFF" stroke="#E5E0D8" />
        <rect x="124" y="76" width="48" height="48" rx="3" fill="#FFFFFF" stroke="#E5E0D8" />
        <rect x="179" y="76" width="47" height="48" rx="3" fill="#FFFFFF" stroke="#E5E0D8" />
      </svg>
    );
  }

  return (
    <svg
      viewBox="0 0 240 132"
      className="w-full h-full"
      role="img"
      aria-label="Maison layout schematic"
    >
      <rect width="240" height="132" fill="#F2EFEA" />
      <rect width="240" height="18" fill="#F2EFEA" />
      <line x1="0" y1="18" x2="240" y2="18" stroke="#D9D3C7" strokeWidth="1" />
      <rect x="14" y="6" width="42" height="6" rx="1" fill="#292524" />
      {/* Asymmetric architectural showcase */}
      <rect x="14" y="26" width="136" height="50" rx="2" fill="#E3DDD2" />
      <rect x="158" y="26" width="68" height="50" rx="2" fill="#FFFFFF" stroke="#D9D3C7" />
      <rect x="166" y="36" width="44" height="6" rx="1" fill="#292524" />
      <rect x="166" y="47" width="52" height="4" rx="1" fill="#78716C" />
      <rect x="166" y="58" width="32" height="8" rx="2" fill="#57534E" />
      <rect x="14" y="84" width="102" height="38" rx="2" fill="#FFFFFF" stroke="#D9D3C7" />
      <rect x="124" y="84" width="102" height="38" rx="2" fill="#FFFFFF" stroke="#D9D3C7" />
    </svg>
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
                'overflow-hidden flex flex-col transition-colors',
                isActive && 'border-primary ring-1 ring-primary/30',
                isPlanned && 'opacity-85',
              )}
            >
              <div className="aspect-[240/132] border-b border-border bg-muted overflow-hidden relative">
                <ThemeSchematicSvg themeKey={meta.key} />
                <div className="absolute top-2 right-2 flex flex-wrap gap-1 justify-end">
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
