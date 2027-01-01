import { useState } from 'react';
import { ArrowDown, ArrowUp, Pencil, Plus, Trash2 } from 'lucide-react';
import { useI18n } from '@/i18n';
import {
  DEFAULT_ALLOWED_SECTIONS,
  PAGE_SECTION_LIMITS,
  SECTION_CATALOG,
  createDefaultSection,
} from '@/lib/theme-validation';
import type {
  Category,
  PageKey,
  PageSection,
  PagesConfig,
  SectionType,
} from '@/lib/types';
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
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { ConfirmActionDialog, EmptyState } from '@/components/shared/ui-states';
import { SectionSettingsForm } from './SectionSettingsForm';

function getSectionHeadline(sec: PageSection): string {
  const s = sec.settings ?? {};
  const candidate = s.heading ?? s.title ?? '';
  return typeof candidate === 'string' && candidate.trim() ? candidate.trim() : sec.id;
}

export function ThemeSectionsEditor({
  pages,
  allowedSections,
  activePage,
  onActivePageChange,
  selectedSectionId,
  onSelectSectionId,
  storeId,
  categories,
  canManage,
  onChangePages,
}: {
  pages: PagesConfig;
  allowedSections: Record<PageKey, SectionType[]>;
  activePage: PageKey;
  onActivePageChange: (page: PageKey) => void;
  selectedSectionId: string | null;
  onSelectSectionId: (id: string | null) => void;
  storeId: string;
  categories: Category[];
  canManage: boolean;
  onChangePages: (next: PagesConfig) => void;
}) {
  const { t } = useI18n();
  const [addOpen, setAddOpen] = useState(false);
  const [removeTarget, setRemoveTarget] = useState<PageSection | null>(null);

  const currentSections =
    activePage === 'home'
      ? pages.home.sections
      : activePage === 'catalog'
        ? pages.catalog.sections
        : pages.product.sections;

  const maxSections = PAGE_SECTION_LIMITS[activePage];
  const allowedForPage = allowedSections[activePage] ?? DEFAULT_ALLOWED_SECTIONS[activePage];

  function updateSectionsForPage(page: PageKey, nextSections: PageSection[]) {
    if (page === 'home') {
      onChangePages({ ...pages, home: { ...pages.home, sections: nextSections } });
    } else if (page === 'catalog') {
      onChangePages({ ...pages, catalog: { ...pages.catalog, sections: nextSections } });
    } else {
      onChangePages({ ...pages, product: { ...pages.product, sections: nextSections } });
    }
  }

  function moveSection(index: number, delta: -1 | 1) {
    const targetIdx = index + delta;
    if (targetIdx < 0 || targetIdx >= currentSections.length) return;
    const next = [...currentSections];
    const [moved] = next.splice(index, 1);
    if (!moved) return;
    next.splice(targetIdx, 0, moved);
    updateSectionsForPage(activePage, next);
  }

  function toggleSection(id: string, enabled: boolean) {
    const next = currentSections.map((sec) => (sec.id === id ? { ...sec, enabled } : sec));
    updateSectionsForPage(activePage, next);
  }

  function addSection(type: SectionType) {
    if (currentSections.length >= maxSections) return;
    const created = createDefaultSection(
      type,
      currentSections.map((s) => s.id),
    );
    updateSectionsForPage(activePage, [...currentSections, created]);
    onSelectSectionId(created.id);
    setAddOpen(false);
  }

  function confirmRemove() {
    if (!removeTarget) return;
    const next = currentSections.filter((s) => s.id !== removeTarget.id);
    updateSectionsForPage(activePage, next);
    if (selectedSectionId === removeTarget.id) {
      onSelectSectionId(next[0]?.id ?? null);
    }
    setRemoveTarget(null);
  }

  const activeSection =
    currentSections.find((s) => s.id === selectedSectionId) ?? currentSections[0] ?? null;

  return (
    <div className="space-y-6">
      <Tabs
        value={activePage}
        onValueChange={(v) => {
          const nextPage = v as PageKey;
          onActivePageChange(nextPage);
          const nextList =
            nextPage === 'home'
              ? pages.home.sections
              : nextPage === 'catalog'
                ? pages.catalog.sections
                : pages.product.sections;
          onSelectSectionId(nextList[0]?.id ?? null);
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <TabsList aria-label={t('settings.themes.sections')}>
            <TabsTrigger value="home">{t('settings.themes.homePage')}</TabsTrigger>
            <TabsTrigger value="catalog">{t('settings.themes.catalogPage')}</TabsTrigger>
            <TabsTrigger value="product">{t('settings.themes.productPage')}</TabsTrigger>
          </TabsList>

          {canManage && (
            <Button
              type="button"
              size="sm"
              disabled={currentSections.length >= maxSections}
              onClick={() => setAddOpen(true)}
            >
              <Plus className="h-4 w-4" />
              {t('settings.themes.addSection')}
            </Button>
          )}
        </div>

        {/* Page-specific settings for Catalog and Product */}
        <TabsContent value="catalog" className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>{t('settings.themes.catalogSettingsTitle')}</CardTitle>
              <CardDescription>
                {t('settings.themes.catalogSettingsDesc')}
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="space-y-1.5 max-w-xs">
                <Label htmlFor="catalog-grid-cols">{t('settings.themes.desktopGridCols')}</Label>
                <Select
                  disabled={!canManage}
                  value={String(pages.catalog.settings.grid_columns)}
                  onValueChange={(v) =>
                    onChangePages({
                      ...pages,
                      catalog: {
                        ...pages.catalog,
                        settings: {
                          ...pages.catalog.settings,
                          grid_columns: v === '3' ? 3 : 4,
                        },
                      },
                    })
                  }
                >
                  <SelectTrigger id="catalog-grid-cols">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="3">{t('settings.themes.cols3')}</SelectItem>
                    <SelectItem value="4">{t('settings.themes.cols4')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 pt-1">
                <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                  <Label htmlFor="cat-show-sku" className="text-xs">
                    {t('settings.themes.showSkuOnCards')}
                  </Label>
                  <Switch
                    id="cat-show-sku"
                    disabled={!canManage}
                    checked={pages.catalog.settings.show_sku_on_cards}
                    onCheckedChange={(checked) =>
                      onChangePages({
                        ...pages,
                        catalog: {
                          ...pages.catalog,
                          settings: { ...pages.catalog.settings, show_sku_on_cards: checked },
                        },
                      })
                    }
                  />
                </div>

                <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                  <Label htmlFor="cat-show-stock" className="text-xs">
                    {t('settings.themes.showStockBadge')}
                  </Label>
                  <Switch
                    id="cat-show-stock"
                    disabled={!canManage}
                    checked={pages.catalog.settings.show_stock_badge}
                    onCheckedChange={(checked) =>
                      onChangePages({
                        ...pages,
                        catalog: {
                          ...pages.catalog,
                          settings: { ...pages.catalog.settings, show_stock_badge: checked },
                        },
                      })
                    }
                  />
                </div>

                <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                  <Label htmlFor="cat-show-pills" className="text-xs">
                    {t('settings.themes.showCategoryPills')}
                  </Label>
                  <Switch
                    id="cat-show-pills"
                    disabled={!canManage}
                    checked={pages.catalog.settings.show_category_pills}
                    onCheckedChange={(checked) =>
                      onChangePages({
                        ...pages,
                        catalog: {
                          ...pages.catalog,
                          settings: { ...pages.catalog.settings, show_category_pills: checked },
                        },
                      })
                    }
                  />
                </div>
              </div>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="product" className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>{t('settings.themes.productSettingsTitle')}</CardTitle>
              <CardDescription>
                {t('settings.themes.productSettingsDesc')}
              </CardDescription>
            </CardHeader>
            <CardContent className="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                <Label htmlFor="pdp-specs-table" className="text-xs">
                  {t('settings.themes.showSpecsTable')}
                </Label>
                <Switch
                  id="pdp-specs-table"
                  disabled={!canManage}
                  checked={pages.product.settings.show_specs_table}
                  onCheckedChange={(checked) =>
                    onChangePages({
                      ...pages,
                      product: {
                        ...pages.product,
                        settings: { ...pages.product.settings, show_specs_table: checked },
                      },
                    })
                  }
                />
              </div>

              <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                <Label htmlFor="pdp-show-weight" className="text-xs">
                  {t('settings.themes.showProductWeight')}
                </Label>
                <Switch
                  id="pdp-show-weight"
                  disabled={!canManage}
                  checked={pages.product.settings.show_weight}
                  onCheckedChange={(checked) =>
                    onChangePages({
                      ...pages,
                      product: {
                        ...pages.product,
                        settings: { ...pages.product.settings, show_weight: checked },
                      },
                    })
                  }
                />
              </div>

              <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                <Label htmlFor="pdp-compat-notice" className="text-xs">
                  {t('settings.themes.compatibilityNotice')}
                </Label>
                <Switch
                  id="pdp-compat-notice"
                  disabled={!canManage}
                  checked={pages.product.settings.show_compatibility_notice}
                  onCheckedChange={(checked) =>
                    onChangePages({
                      ...pages,
                      product: {
                        ...pages.product,
                        settings: { ...pages.product.settings, show_compatibility_notice: checked },
                      },
                    })
                  }
                />
              </div>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="home" />
      </Tabs>

      {/* Ordered Section List */}
      <Card>
        <CardHeader className="flex flex-row items-center justify-between space-y-0">
          <div>
            <CardTitle>{t('settings.themes.pageSectionsTitle', { page: t(`settings.themes.${activePage}Page`) })}</CardTitle>
            <CardDescription>
              {t('settings.themes.pageSectionsDesc', { used: currentSections.length, max: maxSections })}
            </CardDescription>
          </div>
        </CardHeader>
        <CardContent>
          {currentSections.length === 0 ? (
            <EmptyState
              title={t('settings.themes.noSectionsTitle', { page: t(`settings.themes.${activePage}Page`) })}
              description={
                activePage === 'home'
                  ? t('settings.themes.noSectionsHomeDesc')
                  : t('settings.themes.noSectionsOtherDesc', { page: t(`settings.themes.${activePage}Page`) })
              }
              action={
                canManage ? (
                  <Button type="button" size="sm" variant="outline" onClick={() => setAddOpen(true)}>
                    <Plus className="h-4 w-4" />
                    {t('settings.themes.addSection')}
                  </Button>
                ) : undefined
              }
            />
          ) : (
            <ul
              className="space-y-2"
              aria-label={t('settings.themes.sectionActions.orderedListAria', {
                page: t(`settings.themes.${activePage}PageLower`),
              })}
            >
              {currentSections.map((sec, idx) => {
                const isSelected = activeSection?.id === sec.id;
                const lKey = `settings.themes.sectionCatalog.${sec.type}.label`;
                const label = t(lKey) !== lKey ? t(lKey) : SECTION_CATALOG[sec.type]?.label ?? sec.type;
                const headline = getSectionHeadline(sec);
                return (
                  <li
                    key={sec.id}
                    className={`rounded-md border px-3 py-2.5 flex flex-col sm:flex-row sm:items-center justify-between gap-3 transition-colors ${
                      isSelected ? 'border-primary bg-primary/5' : 'border-border bg-card'
                    }`}
                  >
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-xs font-mono text-muted-foreground tabular-nums">
                          #{idx + 1}
                        </span>
                        <span className="text-sm font-medium text-foreground">{label}</span>
                        <Badge variant={sec.enabled ? 'success' : 'secondary'}>
                          {sec.enabled ? t('common.states.enabled') : t('settings.themes.hiddenBadge')}
                        </Badge>
                      </div>
                      <p className="text-xs text-muted-foreground truncate">
                        {headline} · <bdi dir="ltr" className="font-mono">{sec.id}</bdi>
                      </p>
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5 shrink-0">
                      <Switch
                        aria-label={t('settings.themes.sectionActions.toggleAria', { label, id: sec.id })}
                        disabled={!canManage}
                        checked={sec.enabled}
                        onCheckedChange={(checked) => toggleSection(sec.id, checked)}
                      />

                      <Button
                        type="button"
                        size="icon"
                        variant="outline"
                        aria-label={t('settings.themes.sectionActions.moveUpAria', { label, id: sec.id })}
                        disabled={!canManage || idx === 0}
                        onClick={() => moveSection(idx, -1)}
                      >
                        <ArrowUp className="h-3.5 w-3.5" />
                      </Button>

                      <Button
                        type="button"
                        size="icon"
                        variant="outline"
                        aria-label={t('settings.themes.sectionActions.moveDownAria', { label, id: sec.id })}
                        disabled={!canManage || idx === currentSections.length - 1}
                        onClick={() => moveSection(idx, 1)}
                      >
                        <ArrowDown className="h-3.5 w-3.5" />
                      </Button>

                      <Button
                        type="button"
                        size="sm"
                        variant={isSelected ? 'default' : 'outline'}
                        aria-label={t('settings.themes.sectionActions.editAria', { label, id: sec.id })}
                        onClick={() => onSelectSectionId(sec.id)}
                      >
                        <Pencil className="h-3.5 w-3.5" />
                        {canManage ? t('common.actions.edit') : t('common.actions.view')}
                      </Button>

                      {canManage && (
                        <Button
                          type="button"
                          size="icon"
                          variant="ghost"
                          aria-label={t('settings.themes.sectionActions.removeAria', { label, id: sec.id })}
                          onClick={() => setRemoveTarget(sec)}
                        >
                          <Trash2 className="h-3.5 w-3.5 text-destructive" />
                        </Button>
                      )}
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </CardContent>
      </Card>

      {/* Selected Section Settings Form */}
      {activeSection && (
        <SectionSettingsForm
          section={activeSection}
          storeId={storeId}
          categories={categories}
          canManage={canManage}
          onChange={(nextSettings) => {
            const next = currentSections.map((s) =>
              s.id === activeSection.id ? { ...s, settings: nextSettings } : s,
            );
            updateSectionsForPage(activePage, next);
          }}
        />
      )}

      {/* Add Section Dialog (strictly filtered to page allowlist) */}
      <Dialog open={addOpen} onOpenChange={setAddOpen}>
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>{t('settings.themes.addSectionTitle', { page: t(`settings.themes.${activePage}Page`) })}</DialogTitle>
            <DialogDescription>
              {t('settings.themes.addSectionDesc', { page: t(`settings.themes.${activePage}Page`) })}
            </DialogDescription>
          </DialogHeader>
          <div className="grid grid-cols-1 gap-2.5 max-h-[55vh] overflow-y-auto pe-1">
            {allowedForPage.map((secType) => {
              const info = SECTION_CATALOG[secType];
              const lKey = `settings.themes.sectionCatalog.${secType}.label`;
              const dKey = `settings.themes.sectionCatalog.${secType}.description`;
              return (
                <button
                  key={secType}
                  type="button"
                  onClick={() => addSection(secType)}
                  className="text-start rounded-md border border-border bg-card p-3 hover:border-primary hover:bg-accent/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring transition-colors cursor-pointer"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold text-foreground">
                      {t(lKey) !== lKey ? t(lKey) : info?.label ?? secType}
                    </span>
                    <bdi dir="ltr" className="text-[11px] font-mono text-muted-foreground">{secType}</bdi>
                  </div>
                  <p className="text-xs text-muted-foreground mt-1">
                    {t(dKey) !== dKey ? t(dKey) : info?.description}
                  </p>
                </button>
              );
            })}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setAddOpen(false)}>
              {t('common.actions.cancel')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(removeTarget)}
        onOpenChange={(open) => !open && setRemoveTarget(null)}
        title={t('settings.themes.removeSectionTitle', {
          name: removeTarget
            ? t(`settings.themes.sectionCatalog.${removeTarget.type}.label`) !==
              `settings.themes.sectionCatalog.${removeTarget.type}.label`
              ? t(`settings.themes.sectionCatalog.${removeTarget.type}.label`)
              : SECTION_CATALOG[removeTarget.type]?.label ?? removeTarget.type
            : 'section',
        })}
        description={t('settings.themes.removeSectionDesc')}
        confirmLabel={t('settings.themes.removeSection')}
        onConfirm={confirmRemove}
      />
    </div>
  );
}
