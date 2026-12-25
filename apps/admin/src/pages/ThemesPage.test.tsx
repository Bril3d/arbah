import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createMemoryHistory } from '@tanstack/react-router';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

if (typeof Element !== 'undefined') {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.setPointerCapture) {
    Element.prototype.setPointerCapture = () => {};
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
}
import { AuthProvider } from '@/lib/auth-context';
import { clearMemoryCsrf } from '@/lib/api-client';
import type { StoreThemeConfig, StoreThemesOverview, ThemeConfigDocument } from '@/lib/types';
import { createAdminRouter } from '@/router';

function jsonRes(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const sampleStore = {
  id: 'store-1',
  tenant_id: 'tenant-1',
  name: 'Apex Moto Supply',
  slug: 'apex-moto',
  status: 'active',
  currency_code: 'USD',
  time_zone: 'UTC',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const ownerUser = {
  id: 'user-owner',
  email: 'owner@apexmoto.test',
  name: 'Alex Rider',
};

function makeDefaultMotoDoc(): ThemeConfigDocument {
  return {
    global_settings: {
      branding: {
        brand_name: 'Apex Moto Supply',
        tagline: 'OEM & track-tested components',
        logo_url: null,
        announcement: 'Same-day dispatch on brake kits',
      },
      tokens: {
        palette_preset: 'paddock_light',
        bg_canvas: '#F4F5F6',
        bg_surface: '#FFFFFF',
        bg_muted: '#E8EBEE',
        header_bg: '#14181F',
        text_ink: '#14181F',
        text_muted: '#4A5568',
        border_hairline: '#D2D7DF',
        accent_primary: '#C83E1D',
        accent_secondary: '#1E3A5F',
        font_preset: 'moto_industrial',
        radius_preset: 'machined',
      },
      header: {
        show_search: true,
        search_placeholder: 'Search parts, SKUs, bikes, or brands',
        show_order_lookup: true,
      },
      footer: {
        support_note: 'Workshop support Mon–Sat',
        show_store_meta: true,
      },
      seo: {
        title: 'Apex Moto Supply',
        description: 'Motorcycle parts and accessories',
      },
    },
    pages: {
      home: {
        sections: [
          {
            id: 'hero-main',
            type: 'hero_showcase',
            enabled: true,
            settings: {
              heading: 'Precision machines and parts',
              subheading: 'Verified inventory for road and track.',
              primary_cta_label: 'Shop catalog',
              primary_cta_href: '/products',
              secondary_cta_label: 'Track order',
              secondary_cta_href: '/orders/lookup',
              image_url: null,
              image_alt: '',
              show_search_bar: true,
              highlights: ['Live inventory counts'],
            },
          },
          {
            id: 'featured-main',
            type: 'featured_products',
            enabled: true,
            settings: {
              heading: 'Featured stock',
              subheading: 'Ready to ship today',
              filter: 'newest',
              category_slug: '',
              limit: 8,
              columns: 4,
            },
          },
        ],
      },
      catalog: {
        sections: [],
        settings: {
          grid_columns: 4,
          show_sku_on_cards: true,
          show_stock_badge: true,
          show_category_pills: true,
        },
      },
      product: {
        sections: [],
        settings: {
          show_specs_table: true,
          show_weight: true,
          show_compatibility_notice: false,
        },
      },
    },
  };
}

function makeThemesOverview(overrides?: Partial<StoreThemesOverview>): StoreThemesOverview {
  const doc = makeDefaultMotoDoc();
  const motoConfig: StoreThemeConfig = {
    theme_key: 'moto',
    theme_version: '1.0.0',
    draft_config: doc,
    published_config: doc,
    revision: 1,
    published_revision: 1,
    has_unpublished_changes: false,
    published_at: '2026-12-24T10:00:00Z',
    updated_at: '2026-12-24T10:00:00Z',
    active: true,
  };

  return {
    active_theme_key: 'moto',
    selection_revision: 1,
    registry: [
      {
        key: 'moto',
        name: 'Moto Flagship',
        version: '1.0.0',
        description: 'Dealerships, scooters, spare parts & riding gear.',
        status: 'implemented',
        selectable: true,
        font_presets: ['moto_industrial', 'moto_technical'],
        radius_presets: ['machined', 'sharp'],
        allowed_sections: {
          home: [
            'hero_showcase',
            'category_grid',
            'featured_products',
            'feature_strip',
            'promo_banner',
            'brand_story',
            'faq_or_notices',
          ],
          catalog: ['promo_banner', 'feature_strip', 'faq_or_notices'],
          product: ['feature_strip', 'faq_or_notices', 'promo_banner'],
        },
      },
      {
        key: 'atelier',
        name: 'Atelier',
        version: '1.0.0',
        description: 'Editorial apparel & studio goods.',
        status: 'planned',
        selectable: false,
        font_presets: ['editorial'],
        radius_presets: ['soft'],
        allowed_sections: {
          home: ['hero_showcase', 'category_grid', 'featured_products'],
          catalog: ['promo_banner'],
          product: ['faq_or_notices'],
        },
      },
      {
        key: 'maison',
        name: 'Maison',
        version: '1.0.0',
        description: 'Architectural furniture & homeware.',
        status: 'planned',
        selectable: false,
        font_presets: ['editorial'],
        radius_presets: ['soft'],
        allowed_sections: {
          home: ['hero_showcase', 'category_grid', 'featured_products'],
          catalog: ['promo_banner'],
          product: ['faq_or_notices'],
        },
      },
    ],
    configs: [motoConfig],
    ...overrides,
  };
}

function renderThemesRoute() {
  const router = createAdminRouter(
    createMemoryHistory({ initialEntries: [`/stores/${sampleStore.id}/themes`] }),
  );
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  const view = render(
    <QueryClientProvider client={qc}>
      <AuthProvider>
        <RouterProvider router={router} />
      </AuthProvider>
    </QueryClientProvider>,
  );

  return { router, qc, ...view };
}

describe('ThemesPage — Merchant Admin Theme Editor', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    clearMemoryCsrf();
    window.localStorage.clear();
    window.sessionStorage.clear();
  });

  it('displays registered themes, blocks planned themes, and supports non-destructive theme switching', async () => {
    const overview = makeThemesOverview();
    // Make atelier selectable in this test to verify switching flow while keeping maison planned
    overview.registry[1]!.selectable = true;
    overview.registry[1]!.status = 'implemented';
    const atelierDoc = makeDefaultMotoDoc();
    atelierDoc.global_settings.branding.brand_name = 'Atelier Studio';
    overview.configs.push({
      theme_key: 'atelier',
      theme_version: '1.0.0',
      draft_config: atelierDoc,
      published_config: null,
      revision: 1,
      published_revision: null,
      has_unpublished_changes: true,
      published_at: null,
      updated_at: '2026-12-24T10:00:00Z',
      active: false,
    });

    let switched = false;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-1' });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith(`/stores/${sampleStore.id}/domains`)) {
        return jsonRes({
          domains: [
            {
              id: 'd1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              domain: 'apex.localhost',
              verification_status: 'verified',
              is_primary: true,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/categories')) return jsonRes({ categories: [] });
      if (url.endsWith(`/stores/${sampleStore.id}/themes/switch`) && init?.method === 'POST') {
        switched = true;
        return jsonRes({
          active_theme_key: 'atelier',
          selection_revision: 2,
          theme: { ...overview.configs[1]!, active: true },
        });
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) {
        if (switched) {
          return jsonRes({
            ...overview,
            active_theme_key: 'atelier',
            selection_revision: 2,
            configs: overview.configs.map((c) => ({
              ...c,
              active: c.theme_key === 'atelier',
            })),
          });
        }
        return jsonRes(overview);
      }
      return jsonRes({});
    });

    renderThemesRoute();

    await screen.findByLabelText('Brand name');
    expect(screen.getAllByText('Moto Flagship').length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText('Maison')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /coming soon/i })).toBeDisabled();

    fireEvent.click(screen.getByRole('button', { name: /switch theme/i }));

    await screen.findByText(/switched active storefront theme to atelier/i);
    expect(screen.getByLabelText('Brand name')).toHaveValue('Atelier Studio');
  });

  it('validates invalid hex colors and unsafe URLs before allowing draft save', async () => {
    const overview = makeThemesOverview();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith(`/stores/${sampleStore.id}/domains`)) return jsonRes({ domains: [] });
      if (url.includes('/categories')) return jsonRes({ categories: [] });
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) return jsonRes(overview);
      return jsonRes({});
    });

    renderThemesRoute();
    await screen.findByLabelText('Brand name');

    // Invalid hex color
    const accentInput = screen.getByLabelText('Primary accent');
    fireEvent.change(accentInput, { target: { value: 'not-a-hex' } });

    await screen.findAllByText(/primary accent must be a valid 6-digit hex color/i);
    expect(screen.getByRole('button', { name: /save draft/i })).toBeDisabled();

    // Fix hex and test unsafe javascript: URL
    fireEvent.change(accentInput, { target: { value: '#C83E1D' } });
    const logoInput = screen.getByLabelText(/logo url/i);
    fireEvent.change(logoInput, { target: { value: 'javascript:alert(1)' } });

    await screen.findAllByText(/logo url must be a valid https:\/\/ or http:\/\/ url/i);
    expect(screen.getByRole('button', { name: /save draft/i })).toBeDisabled();

    // WCAG badge renders
    expect(screen.getByLabelText('WCAG contrast checks')).toHaveTextContent(/Accent vs ink:/i);
  });

  it('supports section add, reorder, toggle, and confirmed remove on Home', async () => {
    const overview = makeThemesOverview();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith(`/stores/${sampleStore.id}/domains`)) return jsonRes({ domains: [] });
      if (url.includes('/categories')) return jsonRes({ categories: [] });
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) return jsonRes(overview);
      return jsonRes({});
    });

    const user = userEvent.setup();
    renderThemesRoute();
    await screen.findByLabelText('Brand name');

    await user.click(screen.getByRole('tab', { name: /pages & sections/i }));
    const list = await screen.findByLabelText('home ordered sections');
    expect(within(list).getAllByRole('listitem')).toHaveLength(2);

    // Move hero down
    fireEvent.click(screen.getByRole('button', { name: /move down hero showcase \(hero-main\)/i }));
    const reorderedItems = within(list).getAllByRole('listitem');
    expect(reorderedItems[0]).toHaveTextContent('Featured products');
    expect(reorderedItems[1]).toHaveTextContent('Hero showcase');

    // Toggle featured products off
    fireEvent.click(screen.getByRole('switch', { name: /toggle featured products \(featured-main\)/i }));
    expect(reorderedItems[0]).toHaveTextContent('Hidden');

    // Add section on Home -> allowlist contains all 7 including hero_showcase
    fireEvent.click(screen.getByRole('button', { name: /add section/i }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Brand story')).toBeInTheDocument();
    fireEvent.click(within(dialog).getByText('Promotional banner'));

    await waitFor(() => {
      expect(within(screen.getByLabelText('home ordered sections')).getAllByRole('listitem')).toHaveLength(3);
    });

    // Remove newly added promo banner (confirmed)
    fireEvent.click(screen.getByRole('button', { name: /remove promotional banner \(promo-banner-1\)/i }));
    const confirmDialog = await screen.findByRole('alertdialog');
    fireEvent.click(within(confirmDialog).getByRole('button', { name: /remove section/i }));

    await waitFor(() => {
      expect(within(screen.getByLabelText('home ordered sections')).getAllByRole('listitem')).toHaveLength(2);
    });
  });

  it('populates category picker for featured_products and filters Catalog section allowlist', async () => {
    const overview = makeThemesOverview();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith(`/stores/${sampleStore.id}/domains`)) return jsonRes({ domains: [] });
      if (url.includes('/categories')) {
        return jsonRes({
          categories: [
            {
              id: 'cat-1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              name: 'Brake Pads',
              slug: 'brake-pads',
              description: '',
              sort_order: 1,
              is_active: true,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) return jsonRes(overview);
      return jsonRes({});
    });

    const user = userEvent.setup();
    renderThemesRoute();
    await screen.findByLabelText('Brand name');

    await user.click(screen.getByRole('tab', { name: /pages & sections/i }));
    await screen.findByLabelText('home ordered sections');

    // Edit featured_products -> switch source to category and verify category picker
    fireEvent.click(screen.getByRole('button', { name: /edit featured products \(featured-main\)/i }));
    await user.click(screen.getByLabelText('Product source'));
    await user.click(await screen.findByRole('option', { name: /specific category/i }));
    await user.click(screen.getByLabelText('Category'));
    expect(await screen.findByRole('option', { name: /brake pads \(brake-pads\)/i })).toBeInTheDocument();
    await user.click(screen.getByRole('option', { name: /brake pads \(brake-pads\)/i }));

    // Switch to Catalog tab -> Add section dialog ONLY shows catalog allowlisted types
    await user.click(screen.getByRole('tab', { name: 'Catalog' }));
    fireEvent.click(screen.getAllByRole('button', { name: /add section/i })[0]!);
    const catalogDialog = await screen.findByRole('dialog');
    expect(within(catalogDialog).getByText('Promotional banner')).toBeInTheDocument();
    expect(within(catalogDialog).getByText('Workshop feature strip')).toBeInTheDocument();
    expect(within(catalogDialog).getByText('FAQ & notices')).toBeInTheDocument();
    expect(within(catalogDialog).queryByText('Hero showcase')).not.toBeInTheDocument();
    expect(within(catalogDialog).queryByText('Featured products')).not.toBeInTheDocument();
  });

  it('saves draft, recovers from 409 revision_conflict, and publishes live', async () => {
    let overview = makeThemesOverview();
    let conflictOnce = true;

    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-1' });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith(`/stores/${sampleStore.id}/domains`)) {
        return jsonRes({
          domains: [
            {
              id: 'd1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              domain: 'apex.localhost',
              verification_status: 'verified',
              is_primary: true,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/categories')) return jsonRes({ categories: [] });
      if (url.endsWith(`/stores/${sampleStore.id}/themes/moto/draft`) && init?.method === 'PUT') {
        const body = JSON.parse(String(init.body)) as { expected_revision: number; config: ThemeConfigDocument };
        if (conflictOnce) {
          conflictOnce = false;
          const serverDoc = makeDefaultMotoDoc();
          serverDoc.global_settings.branding.brand_name = 'Server Newer Brand';
          overview = {
            ...overview,
            configs: [
              {
                ...overview.configs[0]!,
                revision: 2,
                draft_config: serverDoc,
                has_unpublished_changes: true,
              },
            ],
          };
          return jsonRes(
            { error: { code: 'revision_conflict', message: 'Draft revision conflict detected.' } },
            409,
          );
        }
        expect(body.expected_revision).toBe(2);
        const updatedConfig: StoreThemeConfig = {
          ...overview.configs[0]!,
          revision: 3,
          draft_config: body.config,
          has_unpublished_changes: true,
        };
        overview = { ...overview, configs: [updatedConfig] };
        return jsonRes({ theme: updatedConfig });
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes/moto/publish`) && init?.method === 'POST') {
        const updatedConfig: StoreThemeConfig = {
          ...overview.configs[0]!,
          revision: 4,
          published_revision: 4,
          published_config: overview.configs[0]!.draft_config,
          has_unpublished_changes: false,
          published_at: '2026-12-24T12:00:00Z',
        };
        overview = { ...overview, configs: [updatedConfig] };
        return jsonRes({ theme: updatedConfig, active_theme_key: 'moto' });
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) return jsonRes(overview);
      return jsonRes({});
    });

    renderThemesRoute();
    const brandInput = await screen.findByLabelText('Brand name');

    fireEvent.change(brandInput, { target: { value: 'Apex Paddock' } });
    fireEvent.click(screen.getByRole('button', { name: /save draft/i }));

    // 409 conflict banner & Reload latest
    await screen.findByText('Revision conflict detected');
    fireEvent.click(screen.getByRole('button', { name: /reload latest/i }));

    await screen.findByText(/reloaded latest server draft \(rev #2\)/i);
    expect(screen.getByLabelText('Brand name')).toHaveValue('Server Newer Brand');

    // Edit again and save cleanly at Rev #2 -> Rev #3
    fireEvent.change(screen.getByLabelText('Brand name'), { target: { value: 'Apex Paddock Final' } });
    fireEvent.click(screen.getByRole('button', { name: /save draft/i }));
    await screen.findByText('Draft saved (Rev #3).');

    // Publish
    fireEvent.click(screen.getByRole('button', { name: /^publish$/i }));
    const confirmDialog = await screen.findByRole('alertdialog');
    fireEvent.click(within(confirmDialog).getByRole('button', { name: /publish live/i }));

    await screen.findByText('Theme published live at Rev #4.');
    expect(fetchMock.mock.calls.some(([u]) => String(u).endsWith('/themes/moto/publish'))).toBe(true);
  });

  it('enforces staff RBAC (mutations disabled, preview draft enabled) and opens preview URL', async () => {
    const overview = makeThemesOverview();
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-1' });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({ error: { code: 'forbidden', message: 'staff only' } }, 403);
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.includes('/categories')) return jsonRes({ categories: [] });
      if (url.endsWith(`/stores/${sampleStore.id}/themes/moto/preview-sessions`) && init?.method === 'POST') {
        return jsonRes(
          {
            exchange_code: 'code-xyz',
            expires_at: '2026-12-24T12:15:00Z',
            preview_domains: ['apex.localhost'],
          },
          201,
        );
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) return jsonRes(overview);
      return jsonRes({});
    });

    renderThemesRoute();
    await screen.findByText('Read-only theme access');
    await screen.findByLabelText('Brand name');

    expect(screen.getByLabelText('Brand name')).toBeDisabled();
    expect(screen.queryByRole('button', { name: /save draft/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^publish$/i })).not.toBeInTheDocument();

    const previewBtn = screen.getByRole('button', { name: /preview draft/i });
    expect(previewBtn).toBeEnabled();
    fireEvent.click(previewBtn);

    await waitFor(() => {
      expect(openSpy).toHaveBeenCalledWith(
        'http://apex.localhost:4321/preview/enter?code=code-xyz',
        '_blank',
        'noopener,noreferrer',
      );
    });
  });

  it('handles 0 verified domains for preview and guards unsaved navigation', async () => {
    const overview = makeThemesOverview();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith(`/stores/${sampleStore.id}/domains`)) return jsonRes({ domains: [] });
      if (url.includes('/categories')) return jsonRes({ categories: [] });
      if (url.includes('/products')) {
        return jsonRes({ products: [], pagination: { page: 1, limit: 20, total: 0 } });
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) return jsonRes(overview);
      return jsonRes({});
    });

    const { router } = renderThemesRoute();
    await screen.findByText('No verified custom domain for live preview');
    expect(screen.getByRole('link', { name: /manage domains/i })).toHaveAttribute(
      'href',
      `/stores/${sampleStore.id}/domains`,
    );
    expect(screen.getByRole('button', { name: /preview draft/i })).toBeDisabled();

    // Dirty state triggers beforeunload & router blocker
    fireEvent.change(screen.getByLabelText('Brand name'), { target: { value: 'Unsaved Name' } });

    const unloadEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(unloadEvent);
    expect(unloadEvent.defaultPrevented).toBe(true);

    // Attempt navigating to Products via sidebar
    fireEvent.click(screen.getByRole('link', { name: 'Products' }));
    const leaveDialog = await screen.findByRole('alertdialog');
    expect(within(leaveDialog).getByText(/leave theme editor with unsaved changes/i)).toBeInTheDocument();

    fireEvent.click(within(leaveDialog).getByRole('button', { name: /leave without saving/i }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/stores/${sampleStore.id}/products`);
    });
  });

  it('shows multi-domain preview picker and supports reset draft confirmation', async () => {
    let overview = makeThemesOverview();
    overview.configs[0]!.has_unpublished_changes = true;
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: true, user: ownerUser });
      if (url.endsWith('/auth/csrf')) return jsonRes({ csrf_token: 'csrf-1' });
      if (url.endsWith(`/stores/${sampleStore.id}`)) return jsonRes({ store: sampleStore });
      if (url.endsWith(`/stores/${sampleStore.id}/members`)) {
        return jsonRes({
          members: [
            {
              id: 'm1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              user_id: ownerUser.id,
              email: ownerUser.email,
              name: ownerUser.name,
              role: 'owner',
              created_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/tenants/tenant-1/stores')) return jsonRes({ stores: [sampleStore] });
      if (url.endsWith(`/stores/${sampleStore.id}/domains`)) {
        return jsonRes({
          domains: [
            {
              id: 'd1',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              domain: 'moto1.localhost',
              verification_status: 'verified',
              is_primary: true,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
            {
              id: 'd2',
              tenant_id: 'tenant-1',
              store_id: 'store-1',
              domain: 'moto2.localhost',
              verification_status: 'verified',
              is_primary: false,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/categories')) return jsonRes({ categories: [] });
      if (url.endsWith(`/stores/${sampleStore.id}/themes/moto/preview-sessions`) && init?.method === 'POST') {
        return jsonRes(
          {
            exchange_code: 'multi-code',
            expires_at: '2026-12-24T12:15:00Z',
            preview_domains: ['moto1.localhost', 'moto2.localhost'],
          },
          201,
        );
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes/moto/reset-draft`) && init?.method === 'POST') {
        const resetCfg: StoreThemeConfig = {
          ...overview.configs[0]!,
          revision: 2,
          has_unpublished_changes: false,
        };
        overview = { ...overview, configs: [resetCfg] };
        return jsonRes({ theme: resetCfg });
      }
      if (url.endsWith(`/stores/${sampleStore.id}/themes`)) return jsonRes(overview);
      return jsonRes({});
    });

    renderThemesRoute();
    await screen.findByLabelText('Brand name');

    // Multi-domain preview picker
    fireEvent.click(screen.getByRole('button', { name: /preview draft/i }));
    const pickerDialog = await screen.findByRole('dialog');
    expect(within(pickerDialog).getByText('moto1.localhost')).toBeInTheDocument();
    fireEvent.click(within(pickerDialog).getByText('moto2.localhost'));

    await waitFor(() => {
      expect(openSpy).toHaveBeenCalledWith(
        'http://moto2.localhost:4321/preview/enter?code=multi-code',
        '_blank',
        'noopener,noreferrer',
      );
    });

    // Reset draft
    fireEvent.click(screen.getByRole('button', { name: /reset draft/i }));
    const resetDialog = await screen.findByRole('alertdialog');
    fireEvent.click(within(resetDialog).getByRole('button', { name: /reset draft/i }));
    await screen.findByText('Draft reset to last published configuration.');
  });
});
