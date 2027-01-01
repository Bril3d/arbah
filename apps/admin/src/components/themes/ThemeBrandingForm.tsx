import { useState } from 'react';
import { Image as ImageIcon, X } from 'lucide-react';
import { useI18n } from '@/i18n';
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

const COLOR_FIELD_KEYS: Array<keyof ThemeTokens> = [
  'bg_canvas',
  'bg_surface',
  'bg_muted',
  'header_bg',
  'text_ink',
  'text_muted',
  'border_hairline',
  'accent_primary',
  'accent_secondary',
];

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
  const { t, dir } = useI18n();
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
          <CardTitle>{t('settings.themes.identityTitle')}</CardTitle>
          <CardDescription>
            {t('settings.themes.identityDesc')}
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <Label htmlFor="theme-brand-name">{t('settings.themes.brandName')}</Label>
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
              <Label htmlFor="theme-tagline">{t('settings.themes.tagline')}</Label>
              <Input
                id="theme-tagline"
                disabled={!canManage}
                maxLength={160}
                value={branding.tagline}
                onChange={(e) => updateBranding({ tagline: e.target.value })}
                placeholder={t('settings.themes.taglinePlaceholder')}
              />
              {findIssue(issues, 'global_settings.branding.tagline') && (
                <p className="text-xs text-destructive">
                  {findIssue(issues, 'global_settings.branding.tagline')}
                </p>
              )}
            </div>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="theme-announcement">{t('settings.themes.announcement')}</Label>
            <Input
              id="theme-announcement"
              disabled={!canManage}
              maxLength={140}
              value={branding.announcement ?? ''}
              onChange={(e) =>
                updateBranding({ announcement: e.target.value ? e.target.value : null })
              }
              placeholder={t('settings.themes.announcementPlaceholder')}
            />
            {findIssue(issues, 'global_settings.branding.announcement') && (
              <p className="text-xs text-destructive">
                {findIssue(issues, 'global_settings.branding.announcement')}
              </p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="theme-logo-url">{t('settings.themes.logoUrl')}</Label>
            {branding.logo_url && (
              <div className="flex items-center gap-3 rounded-md border border-border bg-muted/30 p-2">
                <div className="h-12 w-24 rounded border border-border bg-background overflow-hidden shrink-0 flex items-center justify-center p-1">
                  <img
                    src={branding.logo_url}
                    alt={branding.brand_name || t('settings.themes.brandLogoAlt')}
                    className="max-h-full max-w-full object-contain"
                  />
                </div>
                <div className="min-w-0 flex-1 text-xs text-muted-foreground truncate font-mono" dir="ltr">
                  {branding.logo_url}
                </div>
              </div>
            )}
            <div className="flex flex-col sm:flex-row gap-2">
              <Input
                id="theme-logo-url"
                dir="ltr"
                disabled={!canManage}
                className="font-mono text-xs flex-1"
                value={branding.logo_url ?? ''}
                onChange={(e) =>
                  updateBranding({ logo_url: e.target.value ? e.target.value : null })
                }
                placeholder={t('settings.themes.logoPlaceholder')}
              />
              {canManage && (
                <div className="flex gap-2 shrink-0">
                  <Button type="button" variant="outline" size="sm" onClick={() => setMediaOpen(true)}>
                    <ImageIcon className="h-3.5 w-3.5" />
                    {branding.logo_url ? t('settings.themes.replaceImage') : t('settings.themes.chooseFromMedia')}
                  </Button>
                  {branding.logo_url && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      aria-label={t('settings.themes.clearLogoAria')}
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
          <CardTitle>{t('settings.themes.paletteCardTitle')}</CardTitle>
          <CardDescription>
            {t('settings.themes.paletteCardDesc')}
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div className="space-y-1.5">
              <Label htmlFor="palette-preset-select">{t('settings.themes.palettePresetLabel')}</Label>
              <Select
                dir={dir}
                disabled={!canManage}
                value={tokens.palette_preset}
                onValueChange={applyPreset}
              >
                <SelectTrigger id="palette-preset-select">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {PALETTE_PRESETS.map((preset) => {
                    const pKey = `settings.themes.palettes.${preset.key}`;
                    return (
                      <SelectItem key={preset.key} value={preset.key}>
                        {t(pKey) !== pKey ? t(pKey) : preset.label}
                      </SelectItem>
                    );
                  })}
                  <SelectItem value="custom">{t('settings.themes.customPreset')}</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="font-preset-select">{t('settings.themes.typographyPresetLabel')}</Label>
              <Select
                dir={dir}
                disabled={!canManage}
                value={tokens.font_preset}
                onValueChange={(v) => updateTokens({ font_preset: v })}
              >
                <SelectTrigger id="font-preset-select">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {themeMeta.font_presets.map((fp) => {
                    const fKey = `settings.themes.fonts.${fp}`;
                    return (
                      <SelectItem key={fp} value={fp}>
                        {t(fKey) !== fKey ? t(fKey) : fp}
                      </SelectItem>
                    );
                  })}
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="radius-preset-select">{t('settings.themes.cornerRadiusLabel')}</Label>
              <Select
                dir={dir}
                disabled={!canManage}
                value={tokens.radius_preset}
                onValueChange={(v) => updateTokens({ radius_preset: v })}
              >
                <SelectTrigger id="radius-preset-select">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {themeMeta.radius_presets.map((rp) => {
                    const rKey = `settings.themes.radii.${rp}`;
                    return (
                      <SelectItem key={rp} value={rp}>
                        {t(rKey) !== rKey ? t(rKey) : rp}
                      </SelectItem>
                    );
                  })}
                </SelectContent>
              </Select>
            </div>
          </div>

          {/* Live WCAG contrast indicators */}
          <div
            className="rounded-md border border-border bg-muted/40 p-3 flex flex-wrap items-center gap-3 text-xs"
            aria-label={t('settings.themes.wcagChecksAria')}
          >
            <span className="font-medium text-foreground">{t('settings.themes.wcagLabel')}</span>
            {accentContrast ? (
              <Badge variant={accentContrast.passesAA ? 'success' : 'warning'}>
                {t('settings.themes.wcagAccentVsInk', {
                  ratio: accentContrast.ratio.toFixed(2),
                  status: accentContrast.passesAA ? t('settings.themes.wcagPass') : t('settings.themes.wcagLow'),
                })}
              </Badge>
            ) : (
              <Badge variant="destructive">{t('settings.themes.wcagAccentInvalid')}</Badge>
            )}
            {headerContrast ? (
              <Badge variant={headerContrast.passesAA ? 'success' : 'warning'}>
                {t('settings.themes.wcagHeaderVsInk', {
                  ratio: headerContrast.ratio.toFixed(2),
                  status: headerContrast.passesAA ? t('settings.themes.wcagPass') : t('settings.themes.wcagLow'),
                })}
              </Badge>
            ) : (
              <Badge variant="destructive">{t('settings.themes.wcagHeaderInvalid')}</Badge>
            )}
            {bodyContrast !== null && (
              <Badge variant={bodyContrast >= 4.5 ? 'success' : 'warning'}>
                {t('settings.themes.wcagCanvasVsInk', {
                  ratio: bodyContrast.toFixed(2),
                  status: bodyContrast >= 4.5 ? t('settings.themes.wcagPass') : t('settings.themes.wcagLow'),
                })}
              </Badge>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-4">
            {COLOR_FIELD_KEYS.map((key) => {
              const label = t(`settings.themes.colorFields.${key}.label`);
              const hint = t(`settings.themes.colorFields.${key}.hint`);
              const rawVal = String(tokens[key] ?? '');
              const valid = isValidHexColor(rawVal);
              const errMsg = findIssue(issues, `global_settings.tokens.${key}`);
              return (
                <div key={key} className="space-y-1.5">
                  <Label htmlFor={`token-${key}`}>{label}</Label>
                  <div className="flex items-center gap-2">
                    <input
                      type="color"
                      aria-label={t('settings.themes.colorPickerAria', { label })}
                      disabled={!canManage}
                      value={valid ? rawVal : '#000000'}
                      onChange={(e) =>
                        updateTokens({
                          palette_preset: 'custom',
                          [key]: e.target.value.toUpperCase(),
                        })
                      }
                      className="h-9 w-10 shrink-0 rounded border border-input bg-card p-0.5 cursor-pointer disabled:opacity-50"
                    />
                    <Input
                      id={`token-${key}`}
                      dir="ltr"
                      disabled={!canManage}
                      className="font-mono text-xs uppercase"
                      maxLength={7}
                      value={rawVal}
                      onChange={(e) =>
                        updateTokens({
                          palette_preset: 'custom',
                          [key]: e.target.value,
                        })
                      }
                      placeholder="#14181F"
                    />
                  </div>
                  <p className="text-[11px] text-muted-foreground">{hint}</p>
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
            <CardTitle>{t('settings.themes.headerFooterTitle')}</CardTitle>
            <CardDescription>{t('settings.themes.headerFooterDesc')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex items-center justify-between gap-3">
              <div>
                <Label htmlFor="hdr-show-search">{t('settings.themes.showCatalogSearch')}</Label>
                <p className="text-xs text-muted-foreground">{t('settings.themes.showCatalogSearchDesc')}</p>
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
              <Label htmlFor="hdr-search-placeholder">{t('settings.themes.searchPlaceholderLabel')}</Label>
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
                <Label htmlFor="hdr-order-lookup">{t('settings.themes.showOrderLookup')}</Label>
                <p className="text-xs text-muted-foreground">{t('settings.themes.showOrderLookupDesc')}</p>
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
              <Label htmlFor="ftr-support-note">{t('settings.themes.footerSupportNote')}</Label>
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
                <Label htmlFor="ftr-store-meta">{t('settings.themes.showStoreMeta')}</Label>
                <p className="text-xs text-muted-foreground">{t('settings.themes.showStoreMetaDesc')}</p>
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
            <CardTitle>{t('settings.themes.defaultSeoTitle')}</CardTitle>
            <CardDescription>{t('settings.themes.defaultSeoDesc')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="seo-title">{t('settings.themes.seoTitleLabel')}</Label>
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
              <Label htmlFor="seo-description">{t('settings.themes.seoDescLabel')}</Label>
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
        title={t('settings.themes.chooseLogoTitle')}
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
