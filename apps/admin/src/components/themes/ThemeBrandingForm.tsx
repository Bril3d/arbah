import { useState } from 'react';
import { Image as ImageIcon, X } from 'lucide-react';
import {
  PALETTE_PRESETS,
  evaluateContrastAgainstInk,
  getContrastRatio,
  isValidHexColor,
  type ValidationIssue,
} from '@/lib/theme-validation';
import type { GlobalSettings, ThemeMetadata, ThemeTokens } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { MediaPickerDialog } from './MediaPickerDialog';

const COLOR_FIELDS: Array<{ key: keyof ThemeTokens; label: string; hint: string }> = [
  { key: 'bg_canvas', label: 'Canvas background', hint: 'Page backdrop' },
  { key: 'bg_surface', label: 'Surface background', hint: 'Cards & panels' },
  { key: 'bg_muted', label: 'Muted surface', hint: 'Spec plates & chips' },
  { key: 'header_bg', label: 'Header background', hint: 'Top navigation bar' },
  { key: 'text_ink', label: 'Primary ink', hint: 'Headings & body text' },
  { key: 'text_muted', label: 'Muted ink', hint: 'Secondary labels' },
  { key: 'border_hairline', label: 'Border hairline', hint: 'Dividers & outlines' },
  { key: 'accent_primary', label: 'Primary accent', hint: 'Primary CTAs & highlights' },
  { key: 'accent_secondary', label: 'Secondary accent', hint: 'Secondary callouts' },
];

const FONT_LABELS: Record<string, string> = {
  moto_industrial: 'Moto Industrial (Space Grotesk + Inter)',
  moto_technical: 'Moto Technical (Inter + Tabular Sans)',
  pulse_condensed: 'Pulse Condensed (Barlow Condensed + Inter)',
  volt_geometric: 'Volt Geometric (Plus Jakarta Sans + Inter)',
  atelier_serif: 'Atelier Serif (Playfair Display + Plus Jakarta)',
  maison_sans: 'Maison Sans (DM Sans)',
  motion_athletic: 'Motion Athletic (Barlow Condensed + Inter)',
  editorial: 'Editorial (Serif Display + Sans)',
  modern: 'Modern Sans',
};

const RADIUS_LABELS: Record<string, string> = {
  flat: 'Flat (0px)',
  machined: 'Machined (2px–4px)',
  sharp: 'Sharp (0px–2px)',
  soft: 'Soft (8px–10px)',
  rounded: 'Rounded (12px–16px)',
};

function findIssue(issues: ValidationIssue[], pathPrefix: string): string | undefined {
  return issues.find((i) => i.path === pathPrefix)?.message;
}

export function ThemeBrandingForm({
  value,
  themeMeta,
  storeId,
  canManage,
  issues,
  onChange,
}: {
  value: GlobalSettings;
  themeMeta: ThemeMetadata;
  storeId: string;
  canManage: boolean;
  issues: ValidationIssue[];
  onChange: (next: GlobalSettings) => void;
}) {
  const [mediaOpen, setMediaOpen] = useState(false);

  const { branding, tokens, header, footer, seo } = value;

  function updateBranding(patch: Partial<typeof branding>) {
    onChange({ ...value, branding: { ...branding, ...patch } });
  }

  function updateTokens(patch: Partial<ThemeTokens>) {
    onChange({ ...value, tokens: { ...tokens, ...patch } });
  }

  function applyPreset(presetKey: string) {
    if (presetKey === 'custom') {
      updateTokens({ palette_preset: 'custom' });
      return;
    }
    const found = PALETTE_PRESETS.find((p) => p.key === presetKey);
    if (!found) return;
    updateTokens({
      palette_preset: found.key,
      ...found.tokens,
    });
  }

  const accentContrast = evaluateContrastAgainstInk(tokens.accent_primary, tokens.text_ink);
  const headerContrast = evaluateContrastAgainstInk(tokens.header_bg, tokens.text_ink);
  const bodyContrast =
    isValidHexColor(tokens.text_ink) && isValidHexColor(tokens.bg_canvas)
      ? getContrastRatio(tokens.text_ink, tokens.bg_canvas)
      : null;

  return (
    <div className="space-y-6">
      {/* Global Branding */}
      <Card>
        <CardHeader>
          <CardTitle>Storefront identity</CardTitle>
          <CardDescription>
            Store name, tagline, optional top announcement bar, and brand logo URL.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <Label htmlFor="theme-brand-name">Brand name</Label>
              <Input
                id="theme-brand-name"
                disabled={!canManage}
                maxLength={80}
                value={branding.brand_name}
                onChange={(e) => updateBranding({ brand_name: e.target.value })}
              />
              {findIssue(issues, 'global_settings.branding.brand_name') && (
                <p className="text-xs text-destructive">
                  {findIssue(issues, 'global_settings.branding.brand_name')}
                </p>
              )}
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="theme-tagline">Tagline</Label>
              <Input
                id="theme-tagline"
                disabled={!canManage}
                maxLength={160}
                value={branding.tagline}
                onChange={(e) => updateBranding({ tagline: e.target.value })}
                placeholder="OEM & track-tested components for street and dirt"
              />
              {findIssue(issues, 'global_settings.branding.tagline') && (
                <p className="text-xs text-destructive">
                  {findIssue(issues, 'global_settings.branding.tagline')}
                </p>
              )}
            </div>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="theme-announcement">Announcement bar (optional)</Label>
            <Input
              id="theme-announcement"
              disabled={!canManage}
              maxLength={140}
              value={branding.announcement ?? ''}
              onChange={(e) =>
                updateBranding({ announcement: e.target.value ? e.target.value : null })
              }
              placeholder="Same-day dispatch on in-stock brake & drive parts"
            />
            {findIssue(issues, 'global_settings.branding.announcement') && (
              <p className="text-xs text-destructive">
                {findIssue(issues, 'global_settings.branding.announcement')}
              </p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="theme-logo-url">Logo URL (optional)</Label>
            {branding.logo_url && (
              <div className="flex items-center gap-3 rounded-md border border-border bg-muted/30 p-2">
                <div className="h-12 w-24 rounded border border-border bg-background overflow-hidden shrink-0 flex items-center justify-center p-1">
                  <img
                    src={branding.logo_url}
                    alt={branding.brand_name || 'Brand logo preview'}
                    className="max-h-full max-w-full object-contain"
                  />
                </div>
                <div className="min-w-0 flex-1 text-xs text-muted-foreground truncate font-mono">
                  {branding.logo_url}
                </div>
              </div>
            )}
            <div className="flex flex-col sm:flex-row gap-2">
              <Input
                id="theme-logo-url"
                disabled={!canManage}
                className="font-mono text-xs flex-1"
                value={branding.logo_url ?? ''}
                onChange={(e) =>
                  updateBranding({ logo_url: e.target.value ? e.target.value : null })
                }
                placeholder="https://... or choose from Media Library"
              />
              {canManage && (
                <div className="flex gap-2 shrink-0">
                  <Button type="button" variant="outline" size="sm" onClick={() => setMediaOpen(true)}>
                    <ImageIcon className="h-3.5 w-3.5" />
                    {branding.logo_url ? 'Replace image' : 'Choose from media'}
                  </Button>
                  {branding.logo_url && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      aria-label="Clear logo URL"
                      onClick={() => updateBranding({ logo_url: null })}
                    >
                      <X className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
              )}
            </div>
            {findIssue(issues, 'global_settings.branding.logo_url') && (
              <p className="text-xs text-destructive">
                {findIssue(issues, 'global_settings.branding.logo_url')}
              </p>
            )}
          </div>
        </CardContent>
      </Card>

      {/* Palette & Design Tokens */}
      <Card>
        <CardHeader>
          <CardTitle>Palette & design tokens</CardTitle>
          <CardDescription>
            Choose a curated workshop preset or customize hex tokens with live WCAG contrast checks.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div className="space-y-1.5">
              <Label htmlFor="palette-preset-select">Palette preset</Label>
              <Select
                disabled={!canManage}
                value={tokens.palette_preset}
                onValueChange={applyPreset}
              >
                <SelectTrigger id="palette-preset-select">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {PALETTE_PRESETS.map((preset) => (
                    <SelectItem key={preset.key} value={preset.key}>
                      {preset.label}
                    </SelectItem>
                  ))}
                  <SelectItem value="custom">Custom</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="font-preset-select">Typography preset</Label>
              <Select
                disabled={!canManage}
                value={tokens.font_preset}
                onValueChange={(v) => updateTokens({ font_preset: v })}
              >
                <SelectTrigger id="font-preset-select">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {themeMeta.font_presets.map((fp) => (
                    <SelectItem key={fp} value={fp}>
                      {FONT_LABELS[fp] ?? fp}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="radius-preset-select">Corner radius</Label>
              <Select
                disabled={!canManage}
                value={tokens.radius_preset}
                onValueChange={(v) => updateTokens({ radius_preset: v })}
              >
                <SelectTrigger id="radius-preset-select">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {themeMeta.radius_presets.map((rp) => (
                    <SelectItem key={rp} value={rp}>
                      {RADIUS_LABELS[rp] ?? rp}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>

          {/* Live WCAG contrast indicators */}
          <div
            className="rounded-md border border-border bg-muted/40 p-3 flex flex-wrap items-center gap-3 text-xs"
            aria-label="WCAG contrast checks"
          >
            <span className="font-medium text-foreground">WCAG AA contrast:</span>
            {accentContrast ? (
              <Badge variant={accentContrast.passesAA ? 'success' : 'warning'}>
                Accent vs ink: {accentContrast.ratio.toFixed(2)}:1{' '}
                {accentContrast.passesAA ? 'Pass' : 'Low (< 4.5:1)'}
              </Badge>
            ) : (
              <Badge variant="destructive">Accent vs ink: Invalid hex</Badge>
            )}
            {headerContrast ? (
              <Badge variant={headerContrast.passesAA ? 'success' : 'warning'}>
                Header vs ink: {headerContrast.ratio.toFixed(2)}:1{' '}
                {headerContrast.passesAA ? 'Pass' : 'Low (< 4.5:1)'}
              </Badge>
            ) : (
              <Badge variant="destructive">Header vs ink: Invalid hex</Badge>
            )}
            {bodyContrast !== null && (
              <Badge variant={bodyContrast >= 4.5 ? 'success' : 'warning'}>
                Canvas vs ink: {bodyContrast.toFixed(2)}:1{' '}
                {bodyContrast >= 4.5 ? 'Pass' : 'Low (< 4.5:1)'}
              </Badge>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-4">
            {COLOR_FIELDS.map((field) => {
              const rawVal = String(tokens[field.key] ?? '');
              const valid = isValidHexColor(rawVal);
              const errMsg = findIssue(issues, `global_settings.tokens.${field.key}`);
              return (
                <div key={field.key} className="space-y-1.5">
                  <Label htmlFor={`token-${field.key}`}>{field.label}</Label>
                  <div className="flex items-center gap-2">
                    <input
                      type="color"
                      aria-label={`${field.label} color picker`}
                      disabled={!canManage}
                      value={valid ? rawVal : '#000000'}
                      onChange={(e) =>
                        updateTokens({
                          palette_preset: 'custom',
                          [field.key]: e.target.value.toUpperCase(),
                        })
                      }
                      className="h-9 w-10 shrink-0 rounded border border-input bg-card p-0.5 cursor-pointer disabled:opacity-50"
                    />
                    <Input
                      id={`token-${field.key}`}
                      disabled={!canManage}
                      className="font-mono text-xs uppercase"
                      maxLength={7}
                      value={rawVal}
                      onChange={(e) =>
                        updateTokens({
                          palette_preset: 'custom',
                          [field.key]: e.target.value,
                        })
                      }
                      placeholder="#14181F"
                    />
                  </div>
                  <p className="text-[11px] text-muted-foreground">{field.hint}</p>
                  {errMsg && <p className="text-xs text-destructive">{errMsg}</p>}
                </div>
              );
            })}
          </div>
        </CardContent>
      </Card>

      {/* Header, Footer & SEO */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <Card>
          <CardHeader>
            <CardTitle>Header & footer</CardTitle>
            <CardDescription>Navigation search bar, order lookup link, and support note.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex items-center justify-between gap-3">
              <div>
                <Label htmlFor="hdr-show-search">Show catalog search bar</Label>
                <p className="text-xs text-muted-foreground">Prominent SKU, brand, and product search in header.</p>
              </div>
              <Switch
                id="hdr-show-search"
                disabled={!canManage}
                checked={header.show_search}
                onCheckedChange={(checked) =>
                  onChange({ ...value, header: { ...header, show_search: checked } })
                }
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="hdr-search-placeholder">Search input placeholder</Label>
              <Input
                id="hdr-search-placeholder"
                disabled={!canManage}
                maxLength={80}
                value={header.search_placeholder}
                onChange={(e) =>
                  onChange({ ...value, header: { ...header, search_placeholder: e.target.value } })
                }
              />
            </div>

            <div className="flex items-center justify-between gap-3">
              <div>
                <Label htmlFor="hdr-order-lookup">Show track order link</Label>
                <p className="text-xs text-muted-foreground">Links shoppers to /orders/lookup.</p>
              </div>
              <Switch
                id="hdr-order-lookup"
                disabled={!canManage}
                checked={header.show_order_lookup}
                onCheckedChange={(checked) =>
                  onChange({ ...value, header: { ...header, show_order_lookup: checked } })
                }
              />
            </div>

            <div className="space-y-1.5 pt-2 border-t border-border">
              <Label htmlFor="ftr-support-note">Footer support note</Label>
              <Input
                id="ftr-support-note"
                disabled={!canManage}
                maxLength={200}
                value={footer.support_note}
                onChange={(e) =>
                  onChange({ ...value, footer: { ...footer, support_note: e.target.value } })
                }
              />
            </div>

            <div className="flex items-center justify-between gap-3">
              <div>
                <Label htmlFor="ftr-store-meta">Show store currency & time zone</Label>
                <p className="text-xs text-muted-foreground">Displays server-configured currency and time zone.</p>
              </div>
              <Switch
                id="ftr-store-meta"
                disabled={!canManage}
                checked={footer.show_store_meta}
                onCheckedChange={(checked) =>
                  onChange({ ...value, footer: { ...footer, show_store_meta: checked } })
                }
              />
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Default SEO metadata</CardTitle>
            <CardDescription>Used on the storefront homepage and fallback page titles.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="seo-title">SEO title</Label>
              <Input
                id="seo-title"
                disabled={!canManage}
                maxLength={90}
                value={seo.title}
                onChange={(e) => onChange({ ...value, seo: { ...seo, title: e.target.value } })}
              />
              {findIssue(issues, 'global_settings.seo.title') && (
                <p className="text-xs text-destructive">
                  {findIssue(issues, 'global_settings.seo.title')}
                </p>
              )}
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="seo-description">SEO meta description</Label>
              <Textarea
                id="seo-description"
                disabled={!canManage}
                maxLength={160}
                value={seo.description}
                onChange={(e) =>
                  onChange({ ...value, seo: { ...seo, description: e.target.value } })
                }
              />
              {findIssue(issues, 'global_settings.seo.description') && (
                <p className="text-xs text-destructive">
                  {findIssue(issues, 'global_settings.seo.description')}
                </p>
              )}
            </div>
          </CardContent>
        </Card>
      </div>

      <MediaPickerDialog
        open={mediaOpen}
        onOpenChange={setMediaOpen}
        storeId={storeId}
        title="Choose brand logo"
        selectedUrl={branding.logo_url}
        onSelect={(asset) => {
          if (asset.url) {
            updateBranding({ logo_url: asset.url });
          }
        }}
      />
    </div>
  );
}
