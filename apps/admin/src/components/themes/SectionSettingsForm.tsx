import { useState } from 'react';
import { Image as ImageIcon, Plus, Trash2, X } from 'lucide-react';
import { useI18n } from '@/i18n';
import { SECTION_CATALOG, validateSectionSettings } from '@/lib/theme-validation';
import type {
  BrandStoryCallout,
  Category,
  FAQItem,
  FeatureStripIcon,
  FeatureStripItem,
  PageSection,
} from '@/lib/types';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { MediaPickerDialog } from './MediaPickerDialog';

export function SectionSettingsForm({
  section,
  storeId,
  categories,
  canManage,
  onChange,
}: {
  section: PageSection;
  storeId: string;
  categories: Category[];
  canManage: boolean;
  onChange: (nextSettings: Record<string, unknown>) => void;
}) {
  const { t, dir } = useI18n();
  const [mediaTarget, setMediaTarget] = useState<'image_url' | null>(null);
  const s = section.settings ?? {};
  const issues = validateSectionSettings(section);

  function setField(key: string, val: unknown) {
    onChange({ ...s, [key]: val });
  }

  const labelKey = `settings.themes.sectionCatalog.${section.type}.label`;
  const descKey = `settings.themes.sectionCatalog.${section.type}.description`;
  const localizedLabel = t(labelKey) !== labelKey ? t(labelKey) : SECTION_CATALOG[section.type]?.label ?? section.type;
  const localizedDesc = t(descKey) !== descKey ? t(descKey) : SECTION_CATALOG[section.type]?.description;

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          {t('settings.themes.editor.editTitle', { name: localizedLabel })}{' '}
          <span className="font-mono text-xs font-normal text-muted-foreground">
            (<bdi dir="ltr">{section.id}</bdi>)
          </span>
        </CardTitle>
        <CardDescription>{localizedDesc}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {issues.length > 0 && (
          <div className="rounded-md border border-destructive/35 bg-destructive/8 p-3 space-y-1">
            {issues.map((iss, idx) => (
              <p key={`${iss.path}-${idx}`} className="text-xs text-destructive">
                {iss.message}
              </p>
            ))}
          </div>
        )}

        {section.type === 'hero_showcase' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>{t('settings.themes.editor.heading')}</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-subheading`}>{t('settings.themes.editor.subheading')}</Label>
              <Textarea
                id={`sec-${section.id}-subheading`}
                disabled={!canManage}
                maxLength={280}
                value={String(s.subheading ?? '')}
                onChange={(e) => setField('subheading', e.target.value)}
              />
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-p-label`}>{t('settings.themes.editor.primaryCtaLabel')}</Label>
                <Input
                  id={`sec-${section.id}-p-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.primary_cta_label ?? '')}
                  onChange={(e) => setField('primary_cta_label', e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-p-href`}>{t('settings.themes.editor.primaryCtaPath')}</Label>
                <Input
                  id={`sec-${section.id}-p-href`}
                  dir="ltr"
                  disabled={!canManage}
                  className="font-mono text-xs"
                  maxLength={200}
                  value={String(s.primary_cta_href ?? '')}
                  onChange={(e) => setField('primary_cta_href', e.target.value)}
                  placeholder="/products"
                />
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-s-label`}>{t('settings.themes.editor.secondaryCtaLabel')}</Label>
                <Input
                  id={`sec-${section.id}-s-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.secondary_cta_label ?? '')}
                  onChange={(e) => setField('secondary_cta_label', e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-s-href`}>{t('settings.themes.editor.secondaryCtaPath')}</Label>
                <Input
                  id={`sec-${section.id}-s-href`}
                  dir="ltr"
                  disabled={!canManage}
                  className="font-mono text-xs"
                  maxLength={200}
                  value={String(s.secondary_cta_href ?? '')}
                  onChange={(e) => setField('secondary_cta_href', e.target.value)}
                  placeholder="/orders/lookup"
                />
              </div>
            </div>

            <div className="space-y-2">
              <Label htmlFor={`sec-${section.id}-img`}>{t('settings.themes.editor.heroImageOptional')}</Label>
              {typeof s.image_url === 'string' && s.image_url.trim() && (
                <div className="flex items-center gap-3 rounded-md border border-border bg-muted/30 p-2">
                  <div className="h-14 w-24 rounded border border-border bg-muted overflow-hidden shrink-0">
                    <img
                      src={s.image_url}
                      alt={String(s.image_alt || t('settings.themes.editor.heroImagePreviewAlt'))}
                      className="h-full w-full object-cover"
                    />
                  </div>
                  <div className="min-w-0 flex-1 text-xs text-muted-foreground truncate font-mono" dir="ltr">
                    {s.image_url}
                  </div>
                </div>
              )}
              <div className="flex flex-col sm:flex-row gap-2">
                <Input
                  id={`sec-${section.id}-img`}
                  dir="ltr"
                  disabled={!canManage}
                  className="font-mono text-xs flex-1"
                  value={typeof s.image_url === 'string' ? s.image_url : ''}
                  onChange={(e) => setField('image_url', e.target.value ? e.target.value : null)}
                  placeholder={t('settings.themes.editor.imagePlaceholder')}
                />
                {canManage && (
                  <div className="flex gap-2 shrink-0">
                    <Button type="button" variant="outline" size="sm" onClick={() => setMediaTarget('image_url')}>
                      <ImageIcon className="h-3.5 w-3.5" />
                      {s.image_url ? t('settings.themes.editor.replaceImage') : t('settings.themes.editor.mediaBtn')}
                    </Button>
                    {Boolean(s.image_url) && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label={t('settings.themes.editor.clearHeroImageAria')}
                        onClick={() => setField('image_url', null)}
                      >
                        <X className="h-3.5 w-3.5" />
                      </Button>
                    )}
                  </div>
                )}
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-alt`}>{t('settings.themes.editor.heroImageAlt')}</Label>
              <Input
                id={`sec-${section.id}-alt`}
                disabled={!canManage}
                maxLength={160}
                value={String(s.image_alt ?? '')}
                onChange={(e) => setField('image_alt', e.target.value)}
              />
            </div>

            <div className="flex items-center justify-between gap-3">
              <div>
                <Label htmlFor={`sec-${section.id}-search`}>{t('settings.themes.editor.showInlineSearch')}</Label>
                <p className="text-xs text-muted-foreground">{t('settings.themes.editor.showInlineSearchHint')}</p>
              </div>
              <Switch
                id={`sec-${section.id}-search`}
                disabled={!canManage}
                checked={Boolean(s.show_search_bar)}
                onCheckedChange={(checked) => setField('show_search_bar', checked)}
              />
            </div>

            <div className="space-y-2 pt-2 border-t border-border">
              <div className="flex items-center justify-between">
                <Label>{t('settings.themes.editor.highlightsLabel')}</Label>
                {canManage && ((Array.isArray(s.highlights) ? s.highlights.length : 0) < 4) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.highlights) ? (s.highlights as string[]) : [];
                      setField('highlights', [...prev, t('settings.themes.editor.defaultHighlight')]);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {t('settings.themes.editor.addHighlight')}
                  </Button>
                )}
              </div>
              {(Array.isArray(s.highlights) ? (s.highlights as string[]) : []).map((h, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <Input
                    aria-label={t('settings.themes.editor.highlightAria', { index: idx + 1 })}
                    disabled={!canManage}
                    maxLength={60}
                    value={h}
                    onChange={(e) => {
                      const next = [...(s.highlights as string[])];
                      next[idx] = e.target.value;
                      setField('highlights', next);
                    }}
                  />
                  {canManage && (
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('settings.themes.editor.removeHighlightAria', { index: idx + 1 })}
                      onClick={() => {
                        const next = (s.highlights as string[]).filter((_, i) => i !== idx);
                        setField('highlights', next);
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5 text-destructive" />
                    </Button>
                  )}
                </div>
              ))}
            </div>
          </>
        )}

        {section.type === 'category_grid' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>{t('settings.themes.editor.heading')}</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-subheading`}>{t('settings.themes.editor.subheading')}</Label>
              <Input
                id={`sec-${section.id}-subheading`}
                disabled={!canManage}
                maxLength={280}
                value={String(s.subheading ?? '')}
                onChange={(e) => setField('subheading', e.target.value)}
              />
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-max-items`}>{t('settings.themes.editor.maxCategories')}</Label>
                <Input
                  id={`sec-${section.id}-max-items`}
                  type="number"
                  dir="ltr"
                  min={3}
                  max={12}
                  disabled={!canManage}
                  value={Number(s.max_items ?? 6)}
                  onChange={(e) => setField('max_items', Number.parseInt(e.target.value || '6', 10))}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-layout`}>{t('settings.themes.editor.layout')}</Label>
                <Select
                  dir={dir}
                  disabled={!canManage}
                  value={String(s.layout ?? 'grid')}
                  onValueChange={(v) => setField('layout', v)}
                >
                  <SelectTrigger id={`sec-${section.id}-layout`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="grid">{t('settings.themes.editor.layoutGrid')}</SelectItem>
                    <SelectItem value="rail">{t('settings.themes.editor.layoutRail')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </>
        )}

        {section.type === 'featured_products' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>{t('settings.themes.editor.heading')}</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-subheading`}>{t('settings.themes.editor.subheading')}</Label>
              <Input
                id={`sec-${section.id}-subheading`}
                disabled={!canManage}
                maxLength={280}
                value={String(s.subheading ?? '')}
                onChange={(e) => setField('subheading', e.target.value)}
              />
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-filter`}>{t('settings.themes.editor.productSource')}</Label>
                <Select
                  dir={dir}
                  disabled={!canManage}
                  value={String(s.filter ?? 'newest')}
                  onValueChange={(v) => setField('filter', v)}
                >
                  <SelectTrigger id={`sec-${section.id}-filter`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="newest">{t('settings.themes.editor.sourceNewest')}</SelectItem>
                    <SelectItem value="category">{t('settings.themes.editor.sourceCategory')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              {String(s.filter ?? 'newest') === 'category' && (
                <div className="space-y-1.5">
                  <Label htmlFor={`sec-${section.id}-cat`}>{t('settings.themes.editor.category')}</Label>
                  {categories.length > 0 ? (
                    <Select
                      dir={dir}
                      disabled={!canManage}
                      value={String(s.category_slug ?? '')}
                      onValueChange={(v) => setField('category_slug', v)}
                    >
                      <SelectTrigger id={`sec-${section.id}-cat`}>
                        <SelectValue placeholder={t('settings.themes.editor.chooseCategory')} />
                      </SelectTrigger>
                      <SelectContent>
                        {categories.map((cat) => (
                          <SelectItem key={cat.id} value={cat.slug}>
                            {cat.name} (<bdi dir="ltr">{cat.slug}</bdi>)
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : (
                    <Input
                      id={`sec-${section.id}-cat`}
                      dir="ltr"
                      disabled={!canManage}
                      className="font-mono text-xs"
                      value={String(s.category_slug ?? '')}
                      onChange={(e) => setField('category_slug', e.target.value)}
                      placeholder={t('settings.themes.editor.categorySlugPlaceholder')}
                    />
                  )}
                </div>
              )}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-limit`}>{t('settings.themes.editor.maxProducts')}</Label>
                <Input
                  id={`sec-${section.id}-limit`}
                  type="number"
                  dir="ltr"
                  min={2}
                  max={12}
                  disabled={!canManage}
                  value={Number(s.limit ?? 8)}
                  onChange={(e) => setField('limit', Number.parseInt(e.target.value || '8', 10))}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-cols`}>{t('settings.themes.editor.desktopColumns')}</Label>
                <Select
                  dir={dir}
                  disabled={!canManage}
                  value={String(s.columns ?? 4)}
                  onValueChange={(v) => setField('columns', Number.parseInt(v, 10))}
                >
                  <SelectTrigger id={`sec-${section.id}-cols`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="3">{t('settings.themes.editor.cols3')}</SelectItem>
                    <SelectItem value="4">{t('settings.themes.editor.cols4')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </>
        )}

        {section.type === 'feature_strip' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>{t('settings.themes.editor.headingOptional')}</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-3 pt-2 border-t border-border">
              <div className="flex items-center justify-between">
                <Label>{t('settings.themes.editor.featureItems')}</Label>
                {canManage && ((Array.isArray(s.items) ? s.items.length : 0) < 4) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.items) ? (s.items as FeatureStripItem[]) : [];
                      setField('items', [
                        ...prev,
                        {
                          title: t('settings.themes.editor.defaultFeatureTitle'),
                          description: t('settings.themes.editor.defaultFeatureDesc'),
                          icon: 'truck',
                        },
                      ]);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {t('settings.themes.editor.addItem')}
                  </Button>
                )}
              </div>

              {(Array.isArray(s.items) ? (s.items as FeatureStripItem[]) : []).map((item, idx) => (
                <div key={idx} className="rounded-md border border-border p-3 space-y-2.5 bg-muted/25">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-foreground">
                      {t('settings.themes.editor.itemNumber', { index: idx + 1 })}
                    </span>
                    {canManage && (s.items as FeatureStripItem[]).length > 2 && (
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label={t('settings.themes.editor.removeFeatureAria', { index: idx + 1 })}
                        onClick={() => {
                          const next = (s.items as FeatureStripItem[]).filter((_, i) => i !== idx);
                          setField('items', next);
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-destructive" />
                      </Button>
                    )}
                  </div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                    <Input
                      aria-label={t('settings.themes.editor.featureTitleAria', { index: idx + 1 })}
                      disabled={!canManage}
                      maxLength={60}
                      placeholder={t('settings.themes.editor.titlePlaceholder')}
                      value={item.title ?? ''}
                      onChange={(e) => {
                        const next = [...(s.items as FeatureStripItem[])];
                        next[idx] = { ...item, title: e.target.value };
                        setField('items', next);
                      }}
                    />
                    <Select
                      dir={dir}
                      disabled={!canManage}
                      value={item.icon ?? 'wrench'}
                      onValueChange={(v) => {
                        const next = [...(s.items as FeatureStripItem[])];
                        next[idx] = { ...item, icon: v as FeatureStripIcon };
                        setField('items', next);
                      }}
                    >
                      <SelectTrigger aria-label={t('settings.themes.editor.featureIconAria', { index: idx + 1 })}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="wrench">{t('settings.themes.editor.icons.wrench')}</SelectItem>
                        <SelectItem value="shield">{t('settings.themes.editor.icons.shield')}</SelectItem>
                        <SelectItem value="truck">{t('settings.themes.editor.icons.truck')}</SelectItem>
                        <SelectItem value="gauge">{t('settings.themes.editor.icons.gauge')}</SelectItem>
                        <SelectItem value="check">{t('settings.themes.editor.icons.check')}</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <Input
                    aria-label={t('settings.themes.editor.featureDescAria', { index: idx + 1 })}
                    disabled={!canManage}
                    maxLength={160}
                    placeholder={t('settings.themes.editor.shortDescPlaceholder')}
                    value={item.description ?? ''}
                    onChange={(e) => {
                      const next = [...(s.items as FeatureStripItem[])];
                      next[idx] = { ...item, description: e.target.value };
                      setField('items', next);
                    }}
                  />
                </div>
              ))}
            </div>
          </>
        )}

        {section.type === 'promo_banner' && (
          <>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-label`}>{t('settings.themes.editor.labelOptional')}</Label>
                <Input
                  id={`sec-${section.id}-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.label ?? '')}
                  onChange={(e) => setField('label', e.target.value)}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-tone`}>{t('settings.themes.editor.surfaceTone')}</Label>
                <Select
                  dir={dir}
                  disabled={!canManage}
                  value={String(s.tone ?? 'dark')}
                  onValueChange={(v) => setField('tone', v)}
                >
                  <SelectTrigger id={`sec-${section.id}-tone`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="dark">{t('settings.themes.editor.toneDark')}</SelectItem>
                    <SelectItem value="accent">{t('settings.themes.editor.toneAccent')}</SelectItem>
                    <SelectItem value="surface">{t('settings.themes.editor.toneSurface')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-title`}>{t('settings.themes.editor.title')}</Label>
              <Input
                id={`sec-${section.id}-title`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.title ?? '')}
                onChange={(e) => setField('title', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-desc`}>{t('settings.themes.editor.description')}</Label>
              <Textarea
                id={`sec-${section.id}-desc`}
                disabled={!canManage}
                maxLength={280}
                value={String(s.description ?? '')}
                onChange={(e) => setField('description', e.target.value)}
              />
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-cta-label`}>{t('settings.themes.editor.ctaLabel')}</Label>
                <Input
                  id={`sec-${section.id}-cta-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.cta_label ?? '')}
                  onChange={(e) => setField('cta_label', e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-cta-href`}>{t('settings.themes.editor.ctaInternalPath')}</Label>
                <Input
                  id={`sec-${section.id}-cta-href`}
                  dir="ltr"
                  disabled={!canManage}
                  className="font-mono text-xs"
                  maxLength={200}
                  value={String(s.cta_href ?? '')}
                  onChange={(e) => setField('cta_href', e.target.value)}
                  placeholder="/products"
                />
              </div>
            </div>
          </>
        )}

        {section.type === 'brand_story' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>{t('settings.themes.editor.heading')}</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-body`}>{t('settings.themes.editor.storyBody')}</Label>
              <Textarea
                id={`sec-${section.id}-body`}
                disabled={!canManage}
                maxLength={1200}
                rows={4}
                value={String(s.body ?? '')}
                onChange={(e) => setField('body', e.target.value)}
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor={`sec-${section.id}-img`}>{t('settings.themes.editor.storyImageOptional')}</Label>
              {typeof s.image_url === 'string' && s.image_url.trim() && (
                <div className="flex items-center gap-3 rounded-md border border-border bg-muted/30 p-2">
                  <div className="h-14 w-24 rounded border border-border bg-muted overflow-hidden shrink-0">
                    <img
                      src={s.image_url}
                      alt={String(s.image_alt || t('settings.themes.editor.storyImagePreviewAlt'))}
                      className="h-full w-full object-cover"
                    />
                  </div>
                  <div className="min-w-0 flex-1 text-xs text-muted-foreground truncate font-mono" dir="ltr">
                    {s.image_url}
                  </div>
                </div>
              )}
              <div className="flex flex-col sm:flex-row gap-2">
                <Input
                  id={`sec-${section.id}-img`}
                  dir="ltr"
                  disabled={!canManage}
                  className="font-mono text-xs flex-1"
                  value={typeof s.image_url === 'string' ? s.image_url : ''}
                  onChange={(e) => setField('image_url', e.target.value ? e.target.value : null)}
                  placeholder={t('settings.themes.editor.imagePlaceholder')}
                />
                {canManage && (
                  <div className="flex gap-2 shrink-0">
                    <Button type="button" variant="outline" size="sm" onClick={() => setMediaTarget('image_url')}>
                      <ImageIcon className="h-3.5 w-3.5" />
                      {s.image_url ? t('settings.themes.editor.replaceImage') : t('settings.themes.editor.mediaBtn')}
                    </Button>
                    {Boolean(s.image_url) && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label={t('settings.themes.editor.clearStoryImageAria')}
                        onClick={() => setField('image_url', null)}
                      >
                        <X className="h-3.5 w-3.5" />
                      </Button>
                    )}
                  </div>
                )}
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-alt`}>{t('settings.themes.editor.imageAltText')}</Label>
              <Input
                id={`sec-${section.id}-alt`}
                disabled={!canManage}
                maxLength={160}
                value={String(s.image_alt ?? '')}
                onChange={(e) => setField('image_alt', e.target.value)}
              />
            </div>

            <div className="space-y-2 pt-2 border-t border-border">
              <div className="flex items-center justify-between">
                <Label>{t('settings.themes.editor.calloutsLabel')}</Label>
                {canManage && ((Array.isArray(s.callouts) ? s.callouts.length : 0) < 3) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.callouts) ? (s.callouts as BrandStoryCallout[]) : [];
                      setField('callouts', [
                        ...prev,
                        {
                          label: t('settings.themes.editor.defaultCalloutLabel'),
                          value: t('settings.themes.editor.defaultCalloutValue'),
                        },
                      ]);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {t('settings.themes.editor.addCallout')}
                  </Button>
                )}
              </div>
              {(Array.isArray(s.callouts) ? (s.callouts as BrandStoryCallout[]) : []).map((c, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <Input
                    aria-label={t('settings.themes.editor.calloutLabelAria', { index: idx + 1 })}
                    disabled={!canManage}
                    maxLength={40}
                    placeholder={t('settings.themes.editor.labelPlaceholder')}
                    value={c.label ?? ''}
                    onChange={(e) => {
                      const next = [...(s.callouts as BrandStoryCallout[])];
                      next[idx] = { ...c, label: e.target.value };
                      setField('callouts', next);
                    }}
                  />
                  <Input
                    aria-label={t('settings.themes.editor.calloutValueAria', { index: idx + 1 })}
                    disabled={!canManage}
                    maxLength={60}
                    placeholder={t('settings.themes.editor.valuePlaceholder')}
                    value={c.value ?? ''}
                    onChange={(e) => {
                      const next = [...(s.callouts as BrandStoryCallout[])];
                      next[idx] = { ...c, value: e.target.value };
                      setField('callouts', next);
                    }}
                  />
                  {canManage && (
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('settings.themes.editor.removeCalloutAria', { index: idx + 1 })}
                      onClick={() => {
                        const next = (s.callouts as BrandStoryCallout[]).filter((_, i) => i !== idx);
                        setField('callouts', next);
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5 text-destructive" />
                    </Button>
                  )}
                </div>
              ))}
            </div>
          </>
        )}

        {section.type === 'faq_or_notices' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>{t('settings.themes.editor.heading')}</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-3 pt-2 border-t border-border">
              <div className="flex items-center justify-between">
                <Label>{t('settings.themes.editor.faqItemsLabel')}</Label>
                {canManage && ((Array.isArray(s.items) ? s.items.length : 0) < 6) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.items) ? (s.items as FAQItem[]) : [];
                      setField('items', [
                        ...prev,
                        {
                          question: t('settings.themes.editor.defaultFaqQ'),
                          answer: t('settings.themes.editor.defaultFaqA'),
                        },
                      ]);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {t('settings.themes.editor.addFaq')}
                  </Button>
                )}
              </div>

              {(Array.isArray(s.items) ? (s.items as FAQItem[]) : []).map((item, idx) => (
                <div key={idx} className="rounded-md border border-border p-3 space-y-2 bg-muted/25">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-foreground">
                      {t('settings.themes.editor.entryNumber', { index: idx + 1 })}
                    </span>
                    {canManage && (s.items as FAQItem[]).length > 1 && (
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label={t('settings.themes.editor.removeFaqAria', { index: idx + 1 })}
                        onClick={() => {
                          const next = (s.items as FAQItem[]).filter((_, i) => i !== idx);
                          setField('items', next);
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-destructive" />
                      </Button>
                    )}
                  </div>
                  <Input
                    aria-label={t('settings.themes.editor.faqQuestionAria', { index: idx + 1 })}
                    disabled={!canManage}
                    maxLength={120}
                    placeholder={t('settings.themes.editor.questionPlaceholder')}
                    value={item.question ?? ''}
                    onChange={(e) => {
                      const next = [...(s.items as FAQItem[])];
                      next[idx] = { ...item, question: e.target.value };
                      setField('items', next);
                    }}
                  />
                  <Textarea
                    aria-label={t('settings.themes.editor.faqAnswerAria', { index: idx + 1 })}
                    disabled={!canManage}
                    maxLength={400}
                    rows={2}
                    placeholder={t('settings.themes.editor.answerPlaceholder')}
                    value={item.answer ?? ''}
                    onChange={(e) => {
                      const next = [...(s.items as FAQItem[])];
                      next[idx] = { ...item, answer: e.target.value };
                      setField('items', next);
                    }}
                  />
                </div>
              ))}
            </div>
          </>
        )}
      </CardContent>

      <MediaPickerDialog
        open={mediaTarget !== null}
        onOpenChange={(open) => !open && setMediaTarget(null)}
        storeId={storeId}
        title={
          section.type === 'hero_showcase'
            ? t('settings.themes.editor.chooseHeroImageTitle')
            : t('settings.themes.editor.chooseStoryImageTitle')
        }
        selectedUrl={typeof s.image_url === 'string' ? s.image_url : null}
        onSelect={(asset) => {
          if (mediaTarget && asset.url) {
            onChange({
              ...s,
              [mediaTarget]: asset.url,
              image_alt: s.image_alt || asset.alt_text || '',
            });
          }
        }}
      />
    </Card>
  );
}
