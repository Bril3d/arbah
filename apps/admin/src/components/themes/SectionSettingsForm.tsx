import { useState } from 'react';
import { Image as ImageIcon, Plus, Trash2, X } from 'lucide-react';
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
  const [mediaTarget, setMediaTarget] = useState<'image_url' | null>(null);
  const s = section.settings ?? {};
  const issues = validateSectionSettings(section);

  function setField(key: string, val: unknown) {
    onChange({ ...s, [key]: val });
  }

  const meta = SECTION_CATALOG[section.type];

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          Edit {meta?.label ?? section.type}{' '}
          <span className="font-mono text-xs font-normal text-muted-foreground">({section.id})</span>
        </CardTitle>
        <CardDescription>{meta?.description}</CardDescription>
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
              <Label htmlFor={`sec-${section.id}-heading`}>Heading</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-subheading`}>Subheading</Label>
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
                <Label htmlFor={`sec-${section.id}-p-label`}>Primary CTA label</Label>
                <Input
                  id={`sec-${section.id}-p-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.primary_cta_label ?? '')}
                  onChange={(e) => setField('primary_cta_label', e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-p-href`}>Primary CTA path</Label>
                <Input
                  id={`sec-${section.id}-p-href`}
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
                <Label htmlFor={`sec-${section.id}-s-label`}>Secondary CTA label (optional)</Label>
                <Input
                  id={`sec-${section.id}-s-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.secondary_cta_label ?? '')}
                  onChange={(e) => setField('secondary_cta_label', e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-s-href`}>Secondary CTA path (optional)</Label>
                <Input
                  id={`sec-${section.id}-s-href`}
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
              <Label htmlFor={`sec-${section.id}-img`}>Hero image (optional)</Label>
              {typeof s.image_url === 'string' && s.image_url.trim() && (
                <div className="flex items-center gap-3 rounded-md border border-border bg-muted/30 p-2">
                  <div className="h-14 w-24 rounded border border-border bg-muted overflow-hidden shrink-0">
                    <img
                      src={s.image_url}
                      alt={String(s.image_alt || 'Hero image preview')}
                      className="h-full w-full object-cover"
                    />
                  </div>
                  <div className="min-w-0 flex-1 text-xs text-muted-foreground truncate font-mono">
                    {s.image_url}
                  </div>
                </div>
              )}
              <div className="flex flex-col sm:flex-row gap-2">
                <Input
                  id={`sec-${section.id}-img`}
                  disabled={!canManage}
                  className="font-mono text-xs flex-1"
                  value={typeof s.image_url === 'string' ? s.image_url : ''}
                  onChange={(e) => setField('image_url', e.target.value ? e.target.value : null)}
                  placeholder="https://... or choose from Media Library"
                />
                {canManage && (
                  <div className="flex gap-2 shrink-0">
                    <Button type="button" variant="outline" size="sm" onClick={() => setMediaTarget('image_url')}>
                      <ImageIcon className="h-3.5 w-3.5" />
                      {s.image_url ? 'Replace image' : 'Media'}
                    </Button>
                    {Boolean(s.image_url) && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label="Clear hero image"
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
              <Label htmlFor={`sec-${section.id}-alt`}>Hero image alt text</Label>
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
                <Label htmlFor={`sec-${section.id}-search`}>Show inline hero search bar</Label>
                <p className="text-xs text-muted-foreground">Allows direct SKU or keyword lookup inside the hero.</p>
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
                <Label>Highlight chips (max 4)</Label>
                {canManage && ((Array.isArray(s.highlights) ? s.highlights.length : 0) < 4) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.highlights) ? (s.highlights as string[]) : [];
                      setField('highlights', [...prev, 'Verified stock']);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    Add highlight
                  </Button>
                )}
              </div>
              {(Array.isArray(s.highlights) ? (s.highlights as string[]) : []).map((h, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <Input
                    aria-label={`Highlight ${idx + 1}`}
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
                      aria-label={`Remove highlight ${idx + 1}`}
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
              <Label htmlFor={`sec-${section.id}-heading`}>Heading</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-subheading`}>Subheading</Label>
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
                <Label htmlFor={`sec-${section.id}-max-items`}>Max categories (3–12)</Label>
                <Input
                  id={`sec-${section.id}-max-items`}
                  type="number"
                  min={3}
                  max={12}
                  disabled={!canManage}
                  value={Number(s.max_items ?? 6)}
                  onChange={(e) => setField('max_items', Number.parseInt(e.target.value || '6', 10))}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-layout`}>Layout</Label>
                <Select
                  disabled={!canManage}
                  value={String(s.layout ?? 'grid')}
                  onValueChange={(v) => setField('layout', v)}
                >
                  <SelectTrigger id={`sec-${section.id}-layout`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="grid">Grid</SelectItem>
                    <SelectItem value="rail">Horizontal rail</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </>
        )}

        {section.type === 'featured_products' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>Heading</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-subheading`}>Subheading</Label>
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
                <Label htmlFor={`sec-${section.id}-filter`}>Product source</Label>
                <Select
                  disabled={!canManage}
                  value={String(s.filter ?? 'newest')}
                  onValueChange={(v) => setField('filter', v)}
                >
                  <SelectTrigger id={`sec-${section.id}-filter`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="newest">Newest active products</SelectItem>
                    <SelectItem value="category">Specific category</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              {String(s.filter ?? 'newest') === 'category' && (
                <div className="space-y-1.5">
                  <Label htmlFor={`sec-${section.id}-cat`}>Category</Label>
                  {categories.length > 0 ? (
                    <Select
                      disabled={!canManage}
                      value={String(s.category_slug ?? '')}
                      onValueChange={(v) => setField('category_slug', v)}
                    >
                      <SelectTrigger id={`sec-${section.id}-cat`}>
                        <SelectValue placeholder="Choose category…" />
                      </SelectTrigger>
                      <SelectContent>
                        {categories.map((cat) => (
                          <SelectItem key={cat.id} value={cat.slug}>
                            {cat.name} ({cat.slug})
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : (
                    <Input
                      id={`sec-${section.id}-cat`}
                      disabled={!canManage}
                      className="font-mono text-xs"
                      value={String(s.category_slug ?? '')}
                      onChange={(e) => setField('category_slug', e.target.value)}
                      placeholder="category-slug"
                    />
                  )}
                </div>
              )}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-limit`}>Max products (2–12)</Label>
                <Input
                  id={`sec-${section.id}-limit`}
                  type="number"
                  min={2}
                  max={12}
                  disabled={!canManage}
                  value={Number(s.limit ?? 8)}
                  onChange={(e) => setField('limit', Number.parseInt(e.target.value || '8', 10))}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-cols`}>Desktop columns</Label>
                <Select
                  disabled={!canManage}
                  value={String(s.columns ?? 4)}
                  onValueChange={(v) => setField('columns', Number.parseInt(v, 10))}
                >
                  <SelectTrigger id={`sec-${section.id}-cols`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="3">3 columns</SelectItem>
                    <SelectItem value="4">4 columns</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </>
        )}

        {section.type === 'feature_strip' && (
          <>
            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-heading`}>Heading (optional)</Label>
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
                <Label>Feature items (2–4)</Label>
                {canManage && ((Array.isArray(s.items) ? s.items.length : 0) < 4) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.items) ? (s.items as FeatureStripItem[]) : [];
                      setField('items', [
                        ...prev,
                        { title: 'Fast dispatch', description: 'Orders ship from verified stock.', icon: 'truck' },
                      ]);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    Add item
                  </Button>
                )}
              </div>

              {(Array.isArray(s.items) ? (s.items as FeatureStripItem[]) : []).map((item, idx) => (
                <div key={idx} className="rounded-md border border-border p-3 space-y-2.5 bg-muted/25">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-foreground">Item #{idx + 1}</span>
                    {canManage && (s.items as FeatureStripItem[]).length > 2 && (
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label={`Remove feature item ${idx + 1}`}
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
                      aria-label={`Feature ${idx + 1} title`}
                      disabled={!canManage}
                      maxLength={60}
                      placeholder="Title"
                      value={item.title ?? ''}
                      onChange={(e) => {
                        const next = [...(s.items as FeatureStripItem[])];
                        next[idx] = { ...item, title: e.target.value };
                        setField('items', next);
                      }}
                    />
                    <Select
                      disabled={!canManage}
                      value={item.icon ?? 'wrench'}
                      onValueChange={(v) => {
                        const next = [...(s.items as FeatureStripItem[])];
                        next[idx] = { ...item, icon: v as FeatureStripIcon };
                        setField('items', next);
                      }}
                    >
                      <SelectTrigger aria-label={`Feature ${idx + 1} icon`}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="wrench">Wrench</SelectItem>
                        <SelectItem value="shield">Shield</SelectItem>
                        <SelectItem value="truck">Truck</SelectItem>
                        <SelectItem value="gauge">Gauge</SelectItem>
                        <SelectItem value="check">Check</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <Input
                    aria-label={`Feature ${idx + 1} description`}
                    disabled={!canManage}
                    maxLength={160}
                    placeholder="Short factual description"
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
                <Label htmlFor={`sec-${section.id}-label`}>Label (optional)</Label>
                <Input
                  id={`sec-${section.id}-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.label ?? '')}
                  onChange={(e) => setField('label', e.target.value)}
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-tone`}>Surface tone</Label>
                <Select
                  disabled={!canManage}
                  value={String(s.tone ?? 'dark')}
                  onValueChange={(v) => setField('tone', v)}
                >
                  <SelectTrigger id={`sec-${section.id}-tone`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="dark">Dark paddock</SelectItem>
                    <SelectItem value="accent">Primary accent</SelectItem>
                    <SelectItem value="surface">Light surface</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-title`}>Title</Label>
              <Input
                id={`sec-${section.id}-title`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.title ?? '')}
                onChange={(e) => setField('title', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-desc`}>Description</Label>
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
                <Label htmlFor={`sec-${section.id}-cta-label`}>CTA label</Label>
                <Input
                  id={`sec-${section.id}-cta-label`}
                  disabled={!canManage}
                  maxLength={40}
                  value={String(s.cta_label ?? '')}
                  onChange={(e) => setField('cta_label', e.target.value)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor={`sec-${section.id}-cta-href`}>CTA internal path</Label>
                <Input
                  id={`sec-${section.id}-cta-href`}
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
              <Label htmlFor={`sec-${section.id}-heading`}>Heading</Label>
              <Input
                id={`sec-${section.id}-heading`}
                disabled={!canManage}
                maxLength={120}
                value={String(s.heading ?? '')}
                onChange={(e) => setField('heading', e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor={`sec-${section.id}-body`}>Story body (plain text)</Label>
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
              <Label htmlFor={`sec-${section.id}-img`}>Story image (optional)</Label>
              {typeof s.image_url === 'string' && s.image_url.trim() && (
                <div className="flex items-center gap-3 rounded-md border border-border bg-muted/30 p-2">
                  <div className="h-14 w-24 rounded border border-border bg-muted overflow-hidden shrink-0">
                    <img
                      src={s.image_url}
                      alt={String(s.image_alt || 'Brand story image preview')}
                      className="h-full w-full object-cover"
                    />
                  </div>
                  <div className="min-w-0 flex-1 text-xs text-muted-foreground truncate font-mono">
                    {s.image_url}
                  </div>
                </div>
              )}
              <div className="flex flex-col sm:flex-row gap-2">
                <Input
                  id={`sec-${section.id}-img`}
                  disabled={!canManage}
                  className="font-mono text-xs flex-1"
                  value={typeof s.image_url === 'string' ? s.image_url : ''}
                  onChange={(e) => setField('image_url', e.target.value ? e.target.value : null)}
                  placeholder="https://... or choose from Media Library"
                />
                {canManage && (
                  <div className="flex gap-2 shrink-0">
                    <Button type="button" variant="outline" size="sm" onClick={() => setMediaTarget('image_url')}>
                      <ImageIcon className="h-3.5 w-3.5" />
                      {s.image_url ? 'Replace image' : 'Media'}
                    </Button>
                    {Boolean(s.image_url) && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label="Clear story image"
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
              <Label htmlFor={`sec-${section.id}-alt`}>Image alt text</Label>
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
                <Label>Callouts (0–3)</Label>
                {canManage && ((Array.isArray(s.callouts) ? s.callouts.length : 0) < 3) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.callouts) ? (s.callouts as BrandStoryCallout[]) : [];
                      setField('callouts', [...prev, { label: 'Support', value: 'Mon–Sat' }]);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    Add callout
                  </Button>
                )}
              </div>
              {(Array.isArray(s.callouts) ? (s.callouts as BrandStoryCallout[]) : []).map((c, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <Input
                    aria-label={`Callout ${idx + 1} label`}
                    disabled={!canManage}
                    maxLength={40}
                    placeholder="Label"
                    value={c.label ?? ''}
                    onChange={(e) => {
                      const next = [...(s.callouts as BrandStoryCallout[])];
                      next[idx] = { ...c, label: e.target.value };
                      setField('callouts', next);
                    }}
                  />
                  <Input
                    aria-label={`Callout ${idx + 1} value`}
                    disabled={!canManage}
                    maxLength={60}
                    placeholder="Value"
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
                      aria-label={`Remove callout ${idx + 1}`}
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
              <Label htmlFor={`sec-${section.id}-heading`}>Heading</Label>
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
                <Label>Questions & notices (1–6)</Label>
                {canManage && ((Array.isArray(s.items) ? s.items.length : 0) < 6) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const prev = Array.isArray(s.items) ? (s.items as FAQItem[]) : [];
                      setField('items', [
                        ...prev,
                        { question: 'Shipping policy', answer: 'Shipping rates are calculated at checkout.' },
                      ]);
                    }}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    Add FAQ
                  </Button>
                )}
              </div>

              {(Array.isArray(s.items) ? (s.items as FAQItem[]) : []).map((item, idx) => (
                <div key={idx} className="rounded-md border border-border p-3 space-y-2 bg-muted/25">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-medium text-foreground">Entry #{idx + 1}</span>
                    {canManage && (s.items as FAQItem[]).length > 1 && (
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label={`Remove FAQ ${idx + 1}`}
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
                    aria-label={`FAQ ${idx + 1} question`}
                    disabled={!canManage}
                    maxLength={120}
                    placeholder="Question"
                    value={item.question ?? ''}
                    onChange={(e) => {
                      const next = [...(s.items as FAQItem[])];
                      next[idx] = { ...item, question: e.target.value };
                      setField('items', next);
                    }}
                  />
                  <Textarea
                    aria-label={`FAQ ${idx + 1} answer`}
                    disabled={!canManage}
                    maxLength={400}
                    rows={2}
                    placeholder="Answer"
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
        title={section.type === 'hero_showcase' ? 'Choose hero image' : 'Choose story image'}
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
