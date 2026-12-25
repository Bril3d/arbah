import { AlertTriangle, CheckCircle2, Eye, Layers } from 'lucide-react';
import {
  SECTION_CATALOG,
  isValidHexColor,
  type ValidationIssue,
} from '@/lib/theme-validation';
import type { PageKey, StoreThemeConfig, ThemeConfigDocument, ThemeMetadata } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

function safeHex(val: string, fallback: string): string {
  return isValidHexColor(val) ? val : fallback;
}

export function ThemeLiveSummary({
  themeMeta,
  serverTheme,
  draft,
  activePage,
  isDirty,
  issues,
}: {
  themeMeta: ThemeMetadata;
  serverTheme: StoreThemeConfig;
  draft: ThemeConfigDocument;
  activePage: PageKey;
  isDirty: boolean;
  issues: ValidationIssue[];
}) {
  const { branding, tokens } = draft.global_settings;
  const sections =
    activePage === 'home'
      ? draft.pages.home.sections
      : activePage === 'catalog'
        ? draft.pages.catalog.sections
        : draft.pages.product.sections;
  const enabledSections = sections.filter((s) => s.enabled);

  const bgCanvas = safeHex(tokens.bg_canvas, '#F4F5F6');
  const bgSurface = safeHex(tokens.bg_surface, '#FFFFFF');
  const headerBg = safeHex(tokens.header_bg, '#14181F');
  const textInk = safeHex(tokens.text_ink, '#14181F');
  const textMuted = safeHex(tokens.text_muted, '#4A5568');
  const borderHairline = safeHex(tokens.border_hairline, '#D2D7DF');
  const accentPrimary = safeHex(tokens.accent_primary, '#C83E1D');
  const accentSecondary = safeHex(tokens.accent_secondary, '#1E3A5F');

  return (
    <div className="space-y-4 lg:sticky lg:top-20">
      <Card>
        <CardHeader className="pb-3">
          <div className="flex items-start justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-2">
                <span>{themeMeta.name}</span>
                <span className="font-mono text-xs text-muted-foreground">v{themeMeta.version}</span>
              </CardTitle>
              <CardDescription>Live configuration summary</CardDescription>
            </div>
            {serverTheme.has_unpublished_changes || isDirty ? (
              <Badge variant="warning">Unpublished changes</Badge>
            ) : serverTheme.published_revision != null ? (
              <Badge variant="success">Live synced</Badge>
            ) : (
              <Badge variant="secondary">Draft only</Badge>
            )}
          </div>
        </CardHeader>

        <CardContent className="space-y-4">
          {/* Revision Status */}
          <div className="grid grid-cols-2 gap-2 text-xs">
            <div className="rounded-md border border-border bg-muted/40 px-2.5 py-2">
              <div className="text-muted-foreground">Draft revision</div>
              <div className="font-mono font-semibold text-foreground tabular-nums">
                Rev #{serverTheme.revision}
              </div>
            </div>
            <div className="rounded-md border border-border bg-muted/40 px-2.5 py-2">
              <div className="text-muted-foreground">Published revision</div>
              <div className="font-mono font-semibold text-foreground tabular-nums">
                {serverTheme.published_revision != null ? `Rev #${serverTheme.published_revision}` : 'Not published'}
              </div>
            </div>
          </div>

          {isDirty && (
            <div className="rounded-md border border-warning/35 bg-warning/10 px-3 py-2 text-xs text-warning">
              Unsaved local edits are not yet stored on the server.
            </div>
          )}

          {/* Mini schematic preview using live tokens */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
                <Eye className="h-3.5 w-3.5" />
                Live schematic ({activePage})
              </span>
              <span className="font-mono text-[11px]">{tokens.radius_preset}</span>
            </div>

            <div
              className="rounded-md border overflow-hidden text-[11px]"
              style={{ backgroundColor: bgCanvas, borderColor: borderHairline }}
            >
              <div
                className="px-3 py-2 flex items-center justify-between gap-2"
                style={{ backgroundColor: headerBg, color: '#FFFFFF' }}
              >
                <span className="font-semibold truncate">
                  {branding.brand_name.trim() || 'Store Brand'}
                </span>
                <span
                  className="px-1.5 py-0.5 rounded-xs text-[10px] font-medium"
                  style={{ backgroundColor: accentPrimary, color: '#FFFFFF' }}
                >
                  Bag (0)
                </span>
              </div>

              {branding.announcement?.trim() && (
                <div
                  className="px-3 py-1 text-[10px] truncate border-b"
                  style={{
                    backgroundColor: accentSecondary,
                    color: '#FFFFFF',
                    borderColor: borderHairline,
                  }}
                >
                  {branding.announcement}
                </div>
              )}

              <div className="p-2.5 space-y-1.5">
                {enabledSections.length === 0 ? (
                  <div
                    className="rounded border border-dashed px-2.5 py-3 text-center"
                    style={{
                      backgroundColor: bgSurface,
                      borderColor: borderHairline,
                      color: textMuted,
                    }}
                  >
                    {activePage === 'home'
                      ? 'Fallback search & catalog landing panel'
                      : `No extra ${activePage} sections enabled`}
                  </div>
                ) : (
                  enabledSections.map((sec, idx) => (
                    <div
                      key={sec.id}
                      className="rounded border px-2.5 py-1.5 flex items-center justify-between gap-2"
                      style={{
                        backgroundColor: bgSurface,
                        borderColor: borderHairline,
                        color: textInk,
                      }}
                    >
                      <span className="truncate font-medium">
                        {idx + 1}. {SECTION_CATALOG[sec.type]?.label ?? sec.type}
                      </span>
                      <span className="font-mono text-[10px] shrink-0" style={{ color: textMuted }}>
                        {sec.id}
                      </span>
                    </div>
                  ))
                )}
              </div>
            </div>
          </div>

          {/* Swatches */}
          <div className="space-y-1.5">
            <div className="text-xs font-medium text-foreground">Palette swatches</div>
            <div className="grid grid-cols-5 gap-1.5">
              {[
                { label: 'Canvas', hex: bgCanvas },
                { label: 'Surface', hex: bgSurface },
                { label: 'Header', hex: headerBg },
                { label: 'Accent', hex: accentPrimary },
                { label: 'Secondary', hex: accentSecondary },
              ].map((swatch) => (
                <div key={swatch.label} className="space-y-1">
                  <div
                    className="h-6 rounded-sm border border-border"
                    style={{ backgroundColor: swatch.hex }}
                    title={`${swatch.label}: ${swatch.hex}`}
                  />
                  <div className="text-[10px] text-muted-foreground truncate">{swatch.label}</div>
                </div>
              ))}
            </div>
          </div>

          {/* Section counts */}
          <div className="flex items-center justify-between text-xs text-muted-foreground border-t border-border pt-3">
            <span className="inline-flex items-center gap-1.5">
              <Layers className="h-3.5 w-3.5" />
              Enabled on {activePage}
            </span>
            <span className="font-mono tabular-nums text-foreground">
              {enabledSections.length} / {sections.length}
            </span>
          </div>

          {/* Validation Summary */}
          <div className="border-t border-border pt-3 space-y-2">
            {issues.length === 0 ? (
              <div className="flex items-center gap-2 text-xs text-success">
                <CheckCircle2 className="h-4 w-4 shrink-0" />
                <span>Configuration passes client validation.</span>
              </div>
            ) : (
              <div className="space-y-1.5">
                <div className="flex items-center gap-2 text-xs font-medium text-destructive">
                  <AlertTriangle className="h-4 w-4 shrink-0" />
                  <span>
                    {issues.length} validation issue{issues.length === 1 ? '' : 's'}
                  </span>
                </div>
                <ul className="space-y-1 max-h-36 overflow-y-auto text-[11px] text-destructive">
                  {issues.map((issue, i) => (
                    <li key={`${issue.path}-${i}`} className="leading-snug">
                      • {issue.message}
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
