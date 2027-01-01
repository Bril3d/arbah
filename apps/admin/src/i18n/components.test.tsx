import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { SectionSettingsForm } from '@/components/themes/SectionSettingsForm';
import { ThemeBrandingForm } from '@/components/themes/ThemeBrandingForm';
import { ThemeLiveSummary } from '@/components/themes/ThemeLiveSummary';
import type { GlobalSettings, PageSection, StoreThemeConfig, ThemeConfigDocument, ThemeMetadata } from '@/lib/types';
import { I18nProvider } from './index';

function makeQueryClient() {
  return new QueryClient({ defaultOptions: { queries: { retry: false } } });
}

const SAMPLE_HERO: PageSection = {
  id: 'hero-1',
  type: 'hero_showcase',
  enabled: true,
  settings: {
    heading: 'Summer Drop',
    subheading: 'Fresh arrivals',
    primary_cta_label: 'Shop now',
    primary_cta_href: '/products',
    show_search_bar: true,
    highlights: ['Fast delivery'],
  },
};

const SAMPLE_META: ThemeMetadata = {
  key: 'moto',
  name: 'Moto',
  description: 'Industrial motorsport theme',
  version: '1.0.0',
  status: 'implemented',
  selectable: true,
  font_presets: ['moto_industrial', 'modern'],
  radius_presets: ['machined', 'rounded'],
  allowed_sections: {
    home: ['hero_showcase', 'category_grid', 'featured_products', 'feature_strip', 'promo_banner', 'brand_story', 'faq_or_notices'],
    catalog: ['promo_banner', 'feature_strip', 'faq_or_notices'],
    product: ['feature_strip', 'faq_or_notices', 'promo_banner'],
  },
};

const SAMPLE_GLOBAL: GlobalSettings = {
  branding: {
    brand_name: 'Arbah Demo',
    tagline: 'Quality goods',
    announcement: 'Free shipping',
    logo_url: null,
  },
  tokens: {
    palette_preset: 'paddock_light',
    font_preset: 'moto_industrial',
    radius_preset: 'machined',
    bg_canvas: '#F4F5F6',
    bg_surface: '#FFFFFF',
    bg_muted: '#E8EBEE',
    header_bg: '#14181F',
    text_ink: '#14181F',
    text_muted: '#4A5568',
    border_hairline: '#D2D7DF',
    accent_primary: '#C83E1D',
    accent_secondary: '#1E3A5F',
  },
  header: { show_search: true, search_placeholder: 'Search', show_order_lookup: true },
  footer: { support_note: 'Mon-Fri', show_store_meta: true },
  seo: { title: 'Demo Store', description: 'Demo description' },
};

const SAMPLE_DOC: ThemeConfigDocument = {
  global_settings: SAMPLE_GLOBAL,
  pages: {
    home: { sections: [SAMPLE_HERO] },
    catalog: { settings: { grid_columns: 4, show_sku_on_cards: true, show_stock_badge: true, show_category_pills: true }, sections: [] },
    product: { settings: { show_specs_table: true, show_weight: true, show_compatibility_notice: true }, sections: [] },
  },
};

const SAMPLE_SERVER_THEME: StoreThemeConfig = {
  theme_key: 'moto',
  theme_version: '1.0.0',
  draft_config: SAMPLE_DOC,
  published_config: SAMPLE_DOC,
  revision: 3,
  published_revision: 2,
  has_unpublished_changes: true,
  updated_at: '2026-06-15T10:00:00Z',
  published_at: '2026-06-14T10:00:00Z',
  active: true,
};

describe('Theme editor i18n and RTL isolation', () => {
  afterEach(() => {
    window.localStorage.clear();
    document.documentElement.lang = 'en';
    document.documentElement.dir = 'ltr';
  });

  it('renders SectionSettingsForm in French and Arabic with LTR path isolation', async () => {
    const qc = makeQueryClient();
    const { rerender } = render(
      <QueryClientProvider client={qc}>
        <I18nProvider initialLocale="fr">
          <SectionSettingsForm
            section={SAMPLE_HERO}
            storeId="store-1"
            categories={[]}
            canManage={true}
            onChange={vi.fn()}
          />
        </I18nProvider>
      </QueryClientProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText(/Modifier Bannière principale/)).toBeInTheDocument();
    });
    expect(screen.getByLabelText('Titre')).toBeInTheDocument();
    expect(screen.getByLabelText('Lien du bouton principal')).toHaveAttribute('dir', 'ltr');
    expect(screen.getByRole('button', { name: /Ajouter un point fort/i })).toBeInTheDocument();

    rerender(
      <QueryClientProvider client={qc}>
        <I18nProvider key="ar" initialLocale="ar">
          <SectionSettingsForm
            section={SAMPLE_HERO}
            storeId="store-1"
            categories={[]}
            canManage={true}
            onChange={vi.fn()}
          />
        </I18nProvider>
      </QueryClientProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText(/تعديل البانر الرئيسي/)).toBeInTheDocument();
    });
    expect(document.documentElement.dir).toBe('rtl');
    expect(screen.getByLabelText('العنوان')).toBeInTheDocument();
    expect(screen.getByLabelText('مسار الزر الأساسي')).toHaveAttribute('dir', 'ltr');
    expect(screen.getByText('hero-1')).toHaveAttribute('dir', 'ltr');
  });

  it('renders ThemeBrandingForm color fields and WCAG badges localized in Arabic', async () => {
    const qc = makeQueryClient();
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider initialLocale="ar">
          <ThemeBrandingForm
            value={SAMPLE_GLOBAL}
            themeMeta={SAMPLE_META}
            storeId="store-1"
            canManage={true}
            issues={[]}
            onChange={vi.fn()}
          />
        </I18nProvider>
      </QueryClientProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText('خلفية الصفحة')).toBeInTheDocument();
    });
    expect(screen.getByLabelText('فحوصات تباين WCAG')).toBeInTheDocument();
    expect(screen.getByLabelText('خلفية الصفحة')).toBeInTheDocument();
    expect(screen.getByLabelText('اللون الأساسي')).toHaveAttribute('dir', 'ltr');
  });

  it('renders ThemeLiveSummary swatches and revision badges in Arabic', async () => {
    render(
      <I18nProvider initialLocale="ar">
        <ThemeLiveSummary
          themeMeta={SAMPLE_META}
          serverTheme={SAMPLE_SERVER_THEME}
          draft={SAMPLE_DOC}
          activePage="home"
          isDirty={false}
          issues={[]}
        />
      </I18nProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText('مراجعة #3')).toBeInTheDocument();
    });
    expect(screen.getByText('مراجعة #2')).toBeInTheDocument();
    expect(screen.getByText('السلة (0)')).toBeInTheDocument();
    expect(screen.getByText('الخلفية')).toBeInTheDocument();
  });
});
