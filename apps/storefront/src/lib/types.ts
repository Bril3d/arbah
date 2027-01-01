export interface PublicStoreResolution {
  store_id: string;
  tenant_id: string;
  store_name: string;
  store_slug: string;
  currency_code: string;
  time_zone: string;
  domain: string;
  public_settings: Record<string, unknown>;
}

export interface PublicCategory {
  id: string;
  parent_id?: string | null;
  name: string;
  slug: string;
  description: string;
  image_url?: string | null;
  sort_order: number;
  translations?: Record<string, { name?: string; description?: string }>;
}

export interface PublicVariant {
  id: string;
  sku: string;
  price: string;
  compare_at_price?: string | null;
  currency_code: string;
  weight_grams?: number | null;
  options: Record<string, string>;
  in_stock: boolean;
  available_quantity?: number | null;
}

export interface PublicMediaVariant {
  name: 'thumbnail' | 'small' | 'medium' | 'large' | 'xlarge' | string;
  url: string;
  mime_type: string;
  width: number;
  height: number;
  file_size_bytes?: number;
}

export interface PublicVehicleCompatibility {
  make: string;
  model: string;
  year_start?: number | null;
  year_end?: number | null;
  notes?: string | null;
}

export interface PublicProductMedia {
  id: string;
  media_id: string;
  product_id: string;
  url: string;
  alt_text: string;
  mime_type: string;
  width?: number | null;
  height?: number | null;
  file_size_bytes: number;
  position: number;
  is_primary: boolean;
  variants?: PublicMediaVariant[];
}

export interface PublicProduct {
  id: string;
  store_id: string;
  name: string;
  slug: string;
  description: string;
  short_description: string;
  product_type: 'simple' | 'variable';
  brand?: string | null;
  sku?: string | null;
  price?: string | null;
  compare_at_price?: string | null;
  min_price?: string | null;
  max_price?: string | null;
  currency_code: string;
  weight_grams?: number | null;
  seo_title: string;
  seo_description: string;
  translations?: Record<
    string,
    {
      name?: string;
      description?: string;
      short_description?: string;
      seo_title?: string;
      seo_description?: string;
    }
  >;
  categories?: PublicCategory[];
  variants?: PublicVariant[];
  compatibility?: PublicVehicleCompatibility[];
  image_url?: string | null;
  image_alt?: string | null;
  image_width?: number | null;
  image_height?: number | null;
  image_variants?: PublicMediaVariant[];
  images?: PublicProductMedia[];
  in_stock: boolean;
  available_quantity?: number | null;
}

export type ThemeKey = 'moto' | 'pulse' | 'volt' | 'atelier' | 'maison' | 'motion';

export type ThemeStatus = 'implemented' | 'registered_stub' | 'planned';

export type SectionType =
  | 'hero_showcase'
  | 'category_grid'
  | 'featured_products'
  | 'feature_strip'
  | 'promo_banner'
  | 'brand_story'
  | 'faq_or_notices';

export type PageKey = 'home' | 'catalog' | 'product';

export interface ThemeBranding {
  brand_name: string;
  tagline: string;
  logo_url?: string | null;
  announcement?: string | null;
}

export interface ThemeTokens {
  palette_preset: string;
  bg_canvas: string;
  bg_surface: string;
  bg_muted: string;
  header_bg: string;
  text_ink: string;
  text_muted: string;
  border_hairline: string;
  accent_primary: string;
  accent_secondary: string;
  font_preset: string;
  radius_preset: string;
}

export interface ThemeHeaderSettings {
  show_search: boolean;
  search_placeholder: string;
  show_order_lookup: boolean;
}

export interface ThemeFooterSettings {
  support_note: string;
  show_store_meta: boolean;
}

export interface ThemeSEOSettings {
  title: string;
  description: string;
}

export interface GlobalThemeSettings {
  branding: ThemeBranding;
  tokens: ThemeTokens;
  header: ThemeHeaderSettings;
  footer: ThemeFooterSettings;
  seo: ThemeSEOSettings;
}

export interface CatalogPageSettings {
  grid_columns: number;
  show_sku_on_cards: boolean;
  show_stock_badge: boolean;
  show_category_pills: boolean;
}

export interface ProductPageSettings {
  show_specs_table: boolean;
  show_weight: boolean;
  show_compatibility_notice: boolean;
}

export interface PageSection {
  id: string;
  type: SectionType | string;
  enabled: boolean;
  settings: Record<string, unknown>;
}

export interface ThemePagesConfig {
  home: {
    sections: PageSection[];
  };
  catalog: {
    sections: PageSection[];
    settings: CatalogPageSettings;
  };
  product: {
    sections: PageSection[];
    settings: ProductPageSettings;
  };
}

export interface ThemeGlobalCopyTranslation {
  tagline?: string;
  announcement?: string;
  search_placeholder?: string;
  support_note?: string;
}

export interface ThemeFeatureItemPatch {
  title?: string;
  description?: string;
}

export interface ThemeCalloutPatch {
  label?: string;
  value?: string;
}

export interface ThemeSectionCopyPatch {
  heading?: string;
  subheading?: string;
  label?: string;
  title?: string;
  description?: string;
  primary_cta_label?: string;
  secondary_cta_label?: string;
  cta_label?: string;
  body?: string;
  image_alt?: string;
  highlights?: string[];
  items?: ThemeFeatureItemPatch[];
  callouts?: ThemeCalloutPatch[];
}

export interface ThemeLocaleTranslation {
  global_settings?: ThemeGlobalCopyTranslation;
  sections?: Record<string, ThemeSectionCopyPatch>;
}

export interface ThemeConfigDocument {
  global_settings: GlobalThemeSettings;
  pages: ThemePagesConfig;
  translations?: Record<string, ThemeLocaleTranslation>;
}

export interface PublicThemeResolution {
  store_id: string;
  store_name: string;
  store_slug: string;
  currency_code: string;
  time_zone: string;
  domain: string;
  theme_key: ThemeKey | string;
  theme_version: string;
  revision: number;
  published_at?: string | null;
  is_draft: boolean;
  locale?: {
    default_locale: string;
    enabled_locales: string[];
    show_language_switcher: boolean;
  };
  config: ThemeConfigDocument;
}

export interface PreviewExchangeResult {
  preview_token: string;
  theme_key: string;
  expires_at: string;
}

export interface PageMeta {
  page: number;
  limit: number;
  total: number;
}

export interface Destination {
  country_code: string;
  region_code?: string;
  postal_code?: string;
}

export interface AppliedDiscountSnapshot {
  discount_id: string;
  code?: string | null;
  is_automatic: boolean;
  discount_type: 'percentage' | 'fixed_amount' | 'free_shipping';
  target: 'merchandise' | 'shipping';
  description?: string;
  amount: string;
}

export interface AppliedTaxSnapshot {
  tax_rule_id: string;
  name: string;
  rate_percent: string;
  taxable_amount: string;
  tax_amount: string;
}

export interface PriceBreakdown {
  currency_code: string;
  tax_inclusive: boolean;
  product_subtotal: string;
  merchandise_discount: string;
  shipping_method_id?: string | null;
  shipping_method_name?: string;
  shipping_subtotal: string;
  shipping_discount: string;
  shipping_total: string;
  discount_total: string;
  taxable_amount: string;
  tax_total: string;
  grand_total: string;
  applied_discounts?: AppliedDiscountSnapshot[];
  applied_taxes?: AppliedTaxSnapshot[];
}

export interface CartItem {
  id: string;
  product_id: string;
  variant_id?: string | null;
  name: string;
  product_slug: string;
  sku: string;
  image_url?: string | null;
  variant_options?: Record<string, string>;
  unit_price: string;
  added_unit_price: string;
  price_changed: boolean;
  currency_code: string;
  quantity: number;
  line_subtotal: string;
  available: boolean;
  unavailable_reason?: string | null;
  in_stock: boolean;
  available_quantity?: number | null;
}

export interface Cart {
  id: string;
  store_id: string;
  status: 'active' | 'expired' | 'converted';
  currency_code: string;
  item_count: number;
  subtotal: string;
  discount_total: string;
  shipping_total: string;
  tax_total: string;
  tax_inclusive: boolean;
  grand_total: string;
  applied_discount_code?: string | null;
  discount_feedback?: string;
  estimated_destination?: Destination | null;
  estimated_shipping_method_id?: string | null;
  pricing?: PriceBreakdown | null;
  items: CartItem[];
  expires_at: string;
  created_at: string;
  updated_at: string;
}

export interface PublicShippingMethod {
  id: string;
  zone_id: string;
  zone_name: string;
  name: string;
  description: string;
  method_type: 'flat_rate' | 'free' | 'weight_based' | 'min_order_free';
  base_price: string;
  estimated_cost?: string;
  currency_code: string;
}

export interface PublicPaymentMethod {
  id: string;
  store_id: string;
  provider: string;
  method_type: string;
  display_name: string;
  configuration: Record<string, unknown>;
  sort_order: number;
}

export interface OrderAddress {
  address_type: string;
  full_name: string;
  phone?: string;
  line1: string;
  line2?: string;
  city: string;
  state_region?: string;
  postal_code?: string;
  country_code: string;
  instructions?: string;
}

export interface OrderItem {
  id: string;
  product_id?: string | null;
  variant_id?: string | null;
  product_name: string;
  sku: string;
  variant_description?: string;
  variant_options?: Record<string, string>;
  image_url?: string | null;
  unit_price: string;
  currency_code: string;
  quantity: number;
  line_subtotal: string;
  discount_amount: string;
  tax_rate_percent: string;
  tax_amount: string;
  created_at: string;
}

export interface PublicStatusEvent {
  event_type: string;
  order_status: string;
  fulfillment_status?: string | null;
  reason?: string;
  created_at: string;
}

export interface PublicOrder {
  store_id: string;
  order_number: string;
  customer_name: string;
  currency_code: string;
  subtotal: string;
  discount_total: string;
  tax_total: string;
  shipping_total: string;
  grand_total: string;
  tax_inclusive: boolean;
  shipping_method_id?: string | null;
  shipping_method_name?: string;
  applied_discounts?: AppliedDiscountSnapshot[];
  applied_taxes?: AppliedTaxSnapshot[];
  order_status: string;
  payment_status: string;
  fulfillment_status: string;
  refund_required: boolean;
  customer_note?: string;
  tracking_number?: string | null;
  shipping_carrier?: string | null;
  items: OrderItem[];
  addresses: OrderAddress[];
  timeline?: PublicStatusEvent[];
  created_at: string;
  updated_at: string;
}

export interface ApiErrorPayload {
  error?: {
    code?: string;
    message?: string;
  };
  request_id?: string;
}
