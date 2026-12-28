import { useState } from 'react';
import { ArrowDown, ArrowUp, Pencil, Plus, Trash2 } from 'lucide-react';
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
          <TabsList aria-label="Storefront page selector">
            <TabsTrigger value="home">Home</TabsTrigger>
            <TabsTrigger value="catalog">Catalog</TabsTrigger>
            <TabsTrigger value="product">Product</TabsTrigger>
          </TabsList>

          {canManage && (
            <Button
              type="button"
              size="sm"
              disabled={currentSections.length >= maxSections}
              onClick={() => setAddOpen(true)}
            >
              <Plus className="h-4 w-4" />
              Add section
            </Button>
          )}
        </div>

        {/* Page-specific settings for Catalog and Product */}
        <TabsContent value="catalog" className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>Catalog listing settings</CardTitle>
              <CardDescription>
                Configure product card layout, SKU visibility, stock indicators, and category filter pills.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="space-y-1.5 max-w-xs">
                <Label htmlFor="catalog-grid-cols">Desktop grid columns</Label>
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
                    <SelectItem value="3">3 columns</SelectItem>
                    <SelectItem value="4">4 columns</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 pt-1">
                <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                  <Label htmlFor="cat-show-sku" className="text-xs">
                    Show SKU on cards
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
                    Show stock badge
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
                    Show category pills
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
              <CardTitle>Product detail settings</CardTitle>
              <CardDescription>
                Control verified technical specification rows and optional fitment contact guidance.
              </CardDescription>
            </CardHeader>
            <CardContent className="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2.5">
                <Label htmlFor="pdp-specs-table" className="text-xs">
                  Show specs table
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
                  Show product weight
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
                  Compatibility notice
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
            <CardTitle className="capitalize">{activePage} sections</CardTitle>
            <CardDescription>
              Use Move Up and Move Down to reorder sections ({currentSections.length} / {maxSections} used).
            </CardDescription>
          </div>
        </CardHeader>
        <CardContent>
          {currentSections.length === 0 ? (
            <EmptyState
              title={`No ${activePage} sections configured`}
              description={
                activePage === 'home'
                  ? 'Shoppers will see a clean minimal store search and catalog link until you add homepage sections.'
                  : `Add an allowlisted merchandising block to display on the ${activePage} page.`
              }
              action={
                canManage ? (
                  <Button type="button" size="sm" variant="outline" onClick={() => setAddOpen(true)}>
                    <Plus className="h-4 w-4" />
                    Add section
                  </Button>
                ) : undefined
              }
            />
          ) : (
            <ul className="space-y-2" aria-label={`${activePage} ordered sections`}>
              {currentSections.map((sec, idx) => {
                const isSelected = activeSection?.id === sec.id;
                const label = SECTION_CATALOG[sec.type]?.label ?? sec.type;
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
                          {sec.enabled ? 'Enabled' : 'Hidden'}
                        </Badge>
                      </div>
                      <p className="text-xs text-muted-foreground truncate">
                        {headline} · <span className="font-mono">{sec.id}</span>
                      </p>
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5 shrink-0">
                      <Switch
                        aria-label={`Toggle ${label} (${sec.id})`}
                        disabled={!canManage}
                        checked={sec.enabled}
                        onCheckedChange={(checked) => toggleSection(sec.id, checked)}
                      />

                      <Button
                        type="button"
                        size="icon"
                        variant="outline"
                        aria-label={`Move up ${label} (${sec.id})`}
                        disabled={!canManage || idx === 0}
                        onClick={() => moveSection(idx, -1)}
                      >
                        <ArrowUp className="h-3.5 w-3.5" />
                      </Button>

                      <Button
                        type="button"
                        size="icon"
                        variant="outline"
                        aria-label={`Move down ${label} (${sec.id})`}
                        disabled={!canManage || idx === currentSections.length - 1}
                        onClick={() => moveSection(idx, 1)}
                      >
                        <ArrowDown className="h-3.5 w-3.5" />
                      </Button>

                      <Button
                        type="button"
                        size="sm"
                        variant={isSelected ? 'default' : 'outline'}
                        aria-label={`Edit ${label} (${sec.id})`}
                        onClick={() => onSelectSectionId(sec.id)}
                      >
                        <Pencil className="h-3.5 w-3.5" />
                        {canManage ? 'Edit' : 'View'}
                      </Button>

                      {canManage && (
                        <Button
                          type="button"
                          size="icon"
                          variant="ghost"
                          aria-label={`Remove ${label} (${sec.id})`}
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
            <DialogTitle className="capitalize">Add section to {activePage}</DialogTitle>
            <DialogDescription>
              Select an allowlisted section type supported on the {activePage} page.
            </DialogDescription>
          </DialogHeader>
          <div className="grid grid-cols-1 gap-2.5 max-h-[55vh] overflow-y-auto pe-1">
            {allowedForPage.map((secType) => {
              const info = SECTION_CATALOG[secType];
              return (
                <button
                  key={secType}
                  type="button"
                  onClick={() => addSection(secType)}
                  className="text-start rounded-md border border-border bg-card p-3 hover:border-primary hover:bg-accent/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring transition-colors cursor-pointer"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold text-foreground">
                      {info?.label ?? secType}
                    </span>
                    <span className="text-[11px] font-mono text-muted-foreground">{secType}</span>
                  </div>
                  <p className="text-xs text-muted-foreground mt-1">{info?.description}</p>
                </button>
              );
            })}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setAddOpen(false)}>
              Cancel
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(removeTarget)}
        onOpenChange={(open) => !open && setRemoveTarget(null)}
        title={`Remove ${removeTarget ? SECTION_CATALOG[removeTarget.type]?.label ?? removeTarget.type : 'section'}?`}
        description="This removes the section from your draft configuration. Save draft to persist or reset draft later if needed."
        confirmLabel="Remove section"
        onConfirm={confirmRemove}
      />
    </div>
  );
}
