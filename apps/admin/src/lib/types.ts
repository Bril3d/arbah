export interface User {
  id: string;
  email: string;
  name: string;
  email_verified?: boolean;
  email_verified_at?: string | null;
}

export interface SessionResponse {
  authenticated: boolean;
  user: User | null;
}

export type StoreRole = 'owner' | 'admin' | 'staff' | 'unknown';

export interface UserStoreSummary {
  id: string;
  tenant_id: string;
  tenant_name: string;
  tenant_slug: string;
  tenant_status: string;
  name: string;
  slug: string;
  status: string;
  currency_code: string;
  time_zone: string;
  role: 'owner' | 'admin' | 'staff';
  created_at: string;
}

export interface Tenant {
  id: string;
  name: string;
  slug: string;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface Store {
  id: string;
  tenant_id: string;
  name: string;
  slug: string;
  status: string;
  currency_code: string;
  time_zone: string;
  created_at: string;
  updated_at: string;
}

export interface StoreLocaleSettings {
  default_locale: 'en' | 'fr' | 'ar';
  enabled_locales: Array<'en' | 'fr' | 'ar'>;
  show_language_switcher: boolean;
}

export interface CategoryTranslation {
  name?: string;
  description?: string;
}

export interface ProductTranslation {
  name?: string;
  description?: string;
  short_description?: string;
  seo_title?: string;
  seo_description?: string;
}

export interface MembershipSummary {
  id: string;
  tenant_id: string;
  store_id: string;
  user_id: string;
  role: StoreRole;
  created_at: string;
}

export interface StoreMember {
  id: string;
  tenant_id: string;
  store_id: string;
  user_id: string;
  email: string;
  name: string;
  role: 'owner' | 'admin' | 'staff';
  created_at: string;
}

export interface StoreDomain {
  id: string;
  tenant_id: string;
  store_id: string;
  domain: string;
  verification_status: 'pending' | 'verified' | 'failed';
  is_primary: boolean;
  verification_expires_at?: string | null;
  verified_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface DomainChallenge {
  txt_record_name: string;
  txt_record_value: string;
  token: string;
  expires_at: string;
}

export interface PageMeta {
  page: number;
  limit: number;
  total: number;
}

export interface Category {
  id: string;
  tenant_id: string;
  store_id: string;
  parent_id?: string | null;
  name: string;
  slug: string;
  description: string;
  image_url?: string | null;
  sort_order: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface ProductVariant {
  id: string;
  tenant_id: string;
  store_id: string;
  product_id: string;
  sku: string;
  price: string;
  compare_at_price?: string | null;
  currency_code: string;
  weight_grams?: number | null;
  status: 'active' | 'archived';
  options: Record<string, string>;
  created_at: string;
  updated_at: string;
}

export interface ProductMediaVariant {
  name: string;
  url: string;
  mime_type: string;
  width: number;
  height: number;
  file_size_bytes?: number;
}

export interface ProductMedia {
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
  variants?: ProductMediaVariant[];
  created_at: string;
}

export interface Product {
  id: string;
  tenant_id: string;
  store_id: string;
  name: string;
  slug: string;
  description: string;
  short_description: string;
  status: 'draft' | 'active' | 'archived';
  product_type: 'simple' | 'variable';
  brand?: string | null;
  sku?: string | null;
  price?: string | null;
  compare_at_price?: string | null;
  currency_code: string;
  weight_grams?: number | null;
  seo_title: string;
  seo_description: string;
  categories?: Category[];
  variants?: ProductVariant[];
  images?: ProductMedia[];
  created_at: string;
  updated_at: string;
}

export interface InventoryItem {
  id: string;
  tenant_id: string;
  store_id: string;
  product_id: string;
  variant_id?: string | null;
  variant_sku?: string | null;
  stock_quantity: number;
  reserved_quantity: number;
  available_quantity: number;
  track_inventory: boolean;
  allow_negative: boolean;
  created_at: string;
  updated_at: string;
}

export interface InventoryMovement {
  id: string;
  tenant_id: string;
  store_id: string;
  inventory_item_id: string;
  product_id: string;
  variant_id?: string | null;
  delta: number;
  quantity_before: number;
  quantity_after: number;
  movement_type: string;
  order_id?: string | null;
  reason: string;
  performed_by?: string;
  created_at: string;
}

export interface MediaVariant {
  id: string;
  name: string;
  mime_type: string;
  width: number;
  height: number;
  file_size_bytes: number;
  url?: string;
  created_at: string;
}

export interface MediaAsset {
  id: string;
  tenant_id: string;
  store_id: string;
  object_key: string;
  original_filename: string;
  mime_type: string;
  file_size_bytes: number;
  width?: number | null;
  height?: number | null;
  alt_text: string;
  upload_status: 'pending' | 'processing' | 'ready' | 'failed';
  processing_job_status?: 'pending' | 'processing' | 'completed' | 'failed' | 'dead_letter' | 'cancelled' | 'missing';
  processing_error?: string;
  processing_attempts?: number;
  processed_at?: string | null;
  url?: string;
  variants?: MediaVariant[];
  expires_at: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface PresignedUpload {
  url: string;
  method: string;
  expires_at: string;
  headers?: Record<string, string>;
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

export interface OrderStatusEvent {
  id: string;
  actor_type: string;
  actor_user_id?: string | null;
  event_type: string;
  previous_order_status?: string | null;
  new_order_status: string;
  previous_fulfillment_status?: string | null;
  new_fulfillment_status?: string | null;
  reason?: string;
  created_at: string;
}

export interface AppliedDiscountSnapshot {
  discount_id: string;
  code?: string | null;
  is_automatic: boolean;
  discount_type: string;
  target: string;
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

export type OrderStatus =
  | 'pending'
  | 'confirmed'
  | 'processing'
  | 'shipped'
  | 'delivered'
  | 'cancelled';

export type FulfillmentStatus =
  | 'unfulfilled'
  | 'partially_fulfilled'
  | 'fulfilled';

export interface Order {
  id: string;
  tenant_id: string;
  store_id: string;
  cart_id: string;
  order_number: string;
  customer_name: string;
  customer_email: string;
  customer_phone?: string;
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
  order_status: OrderStatus;
  payment_status: string;
  fulfillment_status: FulfillmentStatus;
  refund_required: boolean;
  customer_note?: string;
  tracking_number?: string | null;
  shipping_carrier?: string | null;
  fulfillment_note?: string;
  items?: OrderItem[];
  addresses?: OrderAddress[];
  history?: OrderStatusEvent[];
  created_at: string;
  updated_at: string;
}

export interface PaymentMethodConfig {
  id: string;
  tenant_id: string;
  store_id: string;
  provider: string;
  method_type: string;
  display_name: string;
  enabled: boolean;
  configuration: Record<string, unknown>;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

export interface PaymentEvent {
  id: string;
  payment_id: string;
  event_type: string;
  event_reference?: string | null;
  actor_user_id?: string | null;
  metadata: Record<string, unknown>;
  created_at: string;
}

export interface Payment {
  id: string;
  tenant_id: string;
  store_id: string;
  order_id: string;
  order_number?: string;
  payment_method_id?: string | null;
  provider: string;
  payment_method: string;
  amount: string;
  refunded_amount: string;
  currency_code: string;
  status: string;
  provider_transaction_ref?: string | null;
  collected_by?: string | null;
  collected_at?: string | null;
  collection_note?: string;
  refund_required?: boolean;
  remaining_refundable_amount?: string;
  pending_refund_amount?: string;
  pending_reversal_amount?: string;
  reversed_amount?: string;
  effective_payment_state?: string;
  legacy_pre_ledger?: boolean;
  events?: PaymentEvent[];
  created_at: string;
  updated_at: string;
}

export type PaymentTransactionType = 'collection' | 'refund' | 'reversal' | 'fee' | 'adjustment';
export type PaymentTransactionStatus = 'pending' | 'succeeded' | 'failed' | 'reversed';
export type PaymentTransactionDirection = 'inflow' | 'outflow';

export interface PaymentTransaction {
  id: string;
  tenant_id: string;
  store_id: string;
  payment_id: string;
  order_id: string;
  order_number?: string;
  transaction_type: PaymentTransactionType;
  status: PaymentTransactionStatus;
  direction: PaymentTransactionDirection;
  amount: string;
  currency_code: string;
  provider: string;
  provider_reference?: string | null;
  idempotency_key: string;
  related_transaction_id?: string | null;
  actor_user_id?: string | null;
  reason?: string;
  occurred_at: string;
  created_at: string;
  metadata: Record<string, unknown>;
}

export interface ReconciliationFinding {
  anomaly_type: string;
  severity: 'high' | 'medium' | 'info' | string;
  payment_id?: string | null;
  order_id?: string | null;
  order_number?: string;
  legacy_pre_ledger: boolean;
  message: string;
  expected?: string;
  actual?: string;
}

export interface ReconciliationSummary {
  currency_code: string;
  total_collections: string;
  total_refunds: string;
  total_reversals: string;
  total_fees: string;
  total_adjustments_inflow: string;
  total_adjustments_outflow: string;
  net_cash_retained: string;
  pending_collections: string;
  pending_cod_collections: string;
  pending_refunds: string;
  pending_reversals?: string;
  outstanding_refund_amount: string;
  unreconciled_payments_count: number;
  legacy_paid_without_ledger: number;
  stuck_pending_count?: number;
  stuck_pending_threshold_days?: number;
  ledger_coverage_started_at?: string | null;
  historical_data_note?: string;
}

export interface ReconciliationReport {
  generated_at: string;
  summary: ReconciliationSummary;
  findings: ReconciliationFinding[];
}

export interface StorePricingSettings {
  store_id: string;
  tax_inclusive: boolean;
  missing_weight_policy: 'zero' | 'default' | 'reject';
  default_weight_grams: number;
  updated_at: string;
}

export interface ShippingZone {
  id: string;
  tenant_id: string;
  store_id: string;
  name: string;
  countries: string[];
  regions: string[];
  postal_patterns: string[];
  priority: number;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface WeightTier {
  max_weight_grams: number;
  price: string;
}

export interface ShippingConditions {
  min_order_amount?: string;
  max_order_amount?: string;
  min_weight_grams?: number | null;
  max_weight_grams?: number | null;
  base_weight_grams?: number | null;
  per_kg_price?: string;
  tiers?: WeightTier[];
  require_minimum?: boolean;
}

export interface ShippingMethod {
  id: string;
  tenant_id: string;
  store_id: string;
  zone_id: string;
  name: string;
  description: string;
  method_type: 'flat_rate' | 'free' | 'weight_based' | 'min_order_free';
  price: string;
  currency_code: string;
  conditions: ShippingConditions;
  sort_order: number;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface TaxRule {
  id: string;
  tenant_id: string;
  store_id: string;
  name: string;
  rate_percent: string;
  country_code: string;
  region_code?: string;
  postal_pattern?: string;
  applies_to: 'all' | 'products' | 'categories';
  product_ids?: string[];
  category_ids?: string[];
  apply_to_shipping: boolean;
  priority: number;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface Discount {
  id: string;
  tenant_id: string;
  store_id: string;
  code?: string | null;
  is_automatic: boolean;
  description: string;
  discount_type: 'percentage' | 'fixed_amount' | 'free_shipping';
  value: string;
  currency_code?: string | null;
  min_order_amount?: string | null;
  max_discount_amount?: string | null;
  usage_limit?: number | null;
  per_customer_limit?: number | null;
  usage_count: number;
  stackable: boolean;
  starts_at?: string | null;
  expires_at?: string | null;
  is_active: boolean;
  eligible_product_ids?: string[];
  eligible_category_ids?: string[];
  excluded_product_ids?: string[];
  created_at: string;
  updated_at: string;
}

export interface ApiErrorEnvelope {
  error?: {
    code?: string;
    message?: string;
  };
  request_id?: string;
}

// --- Multi-Theme Storefront Engine Types ---

export type ThemeKey = 'moto' | 'pulse' | 'volt' | 'atelier' | 'maison' | 'motion';

export type ThemeStatus = 'implemented' | 'planned';

export type SectionType =
  | 'hero_showcase'
  | 'category_grid'
  | 'featured_products'
  | 'feature_strip'
  | 'promo_banner'
  | 'brand_story'
  | 'faq_or_notices';

export type PageKey = 'home' | 'catalog' | 'product';

export type PalettePreset =
  | 'paddock_light'
  | 'asphalt_contrast'
  | 'pulse_acid'
  | 'volt_electric'
  | 'atelier_blush'
  | 'maison_nordic'
  | 'motion_volt'
  | 'fashion_editorial'
  | 'beauty_soft'
  | 'home_warm'
  | 'tech_clean'
  | 'arbah_neutral'
  | 'custom';
export type FontPreset =
  | 'moto_industrial'
  | 'moto_technical'
  | 'pulse_condensed'
  | 'volt_geometric'
  | 'atelier_serif'
  | 'maison_sans'
  | 'motion_athletic'
  | 'editorial'
  | 'modern';
export type RadiusPreset = 'flat' | 'machined' | 'sharp' | 'soft';
export type FeatureStripIcon = 'wrench' | 'shield' | 'truck' | 'gauge' | 'check';

export interface ThemeMetadata {
  key: ThemeKey;
  name: string;
  version: string;
  description: string;
  status: ThemeStatus;
  selectable: boolean;
  font_presets: string[];
  radius_presets: string[];
  allowed_sections: Record<PageKey, SectionType[]>;
}

export type ThemeSummary = ThemeMetadata;

export interface ThemeBranding {
  brand_name: string;
  tagline: string;
  logo_url: string | null;
  announcement: string | null;
}

export interface ThemeTokens {
  palette_preset: PalettePreset | string;
  bg_canvas: string;
  bg_surface: string;
  bg_muted: string;
  header_bg: string;
  text_ink: string;
  text_muted: string;
  border_hairline: string;
  accent_primary: string;
  accent_secondary: string;
  font_preset: FontPreset | string;
  radius_preset: RadiusPreset | string;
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

export interface GlobalSettings {
  branding: ThemeBranding;
  tokens: ThemeTokens;
  header: ThemeHeaderSettings;
  footer: ThemeFooterSettings;
  seo: ThemeSEOSettings;
}

export interface HeroShowcaseSettings {
  heading: string;
  subheading: string;
  primary_cta_label: string;
  primary_cta_href: string;
  secondary_cta_label?: string;
  secondary_cta_href?: string;
  image_url?: string | null;
  image_alt?: string;
  show_search_bar: boolean;
  highlights: string[];
}

export interface CategoryGridSettings {
  heading: string;
  subheading: string;
  max_items: number;
  layout: 'grid' | 'rail';
}

export interface FeaturedProductsSettings {
  heading: string;
  subheading: string;
  filter: 'newest' | 'category';
  category_slug?: string;
  limit: number;
  columns: 3 | 4;
}

export interface FeatureStripItem {
  title: string;
  description: string;
  icon: FeatureStripIcon;
}

export interface FeatureStripSettings {
  heading?: string;
  items: FeatureStripItem[];
}

export interface PromoBannerSettings {
  label?: string;
  title: string;
  description: string;
  cta_label: string;
  cta_href: string;
  tone: 'accent' | 'dark' | 'surface';
}

export interface BrandStoryCallout {
  label: string;
  value: string;
}

export interface BrandStorySettings {
  heading: string;
  body: string;
  image_url?: string | null;
  image_alt?: string;
  callouts: BrandStoryCallout[];
}

export interface FAQItem {
  question: string;
  answer: string;
}

export interface FAQOrNoticesSettings {
  heading: string;
  items: FAQItem[];
}

export interface PageSection {
  id: string;
  type: SectionType;
  enabled: boolean;
  settings: Record<string, unknown>;
}

export interface HomePageConfig {
  sections: PageSection[];
}

export interface CatalogPageSettings {
  grid_columns: 3 | 4;
  show_sku_on_cards: boolean;
  show_stock_badge: boolean;
  show_category_pills: boolean;
}

export interface CatalogPageConfig {
  sections: PageSection[];
  settings: CatalogPageSettings;
}

export interface ProductPageSettings {
  show_specs_table: boolean;
  show_weight: boolean;
  show_compatibility_notice: boolean;
}

export interface ProductPageConfig {
  sections: PageSection[];
  settings: ProductPageSettings;
}

export interface PagesConfig {
  home: HomePageConfig;
  catalog: CatalogPageConfig;
  product: ProductPageConfig;
}

export interface ThemeConfigDocument {
  global_settings: GlobalSettings;
  pages: PagesConfig;
}

export interface StoreThemeConfig {
  theme_key: ThemeKey;
  theme_version: string;
  draft_config: ThemeConfigDocument;
  published_config: ThemeConfigDocument | null;
  revision: number;
  published_revision: number | null;
  has_unpublished_changes: boolean;
  published_at: string | null;
  updated_at: string | null;
  active: boolean;
}

export interface StoreThemesOverview {
  active_theme_key: ThemeKey;
  selection_revision: number;
  has_previewed?: boolean;
  registry: ThemeMetadata[];
  configs: StoreThemeConfig[];
}

export type StoreThemeState = StoreThemesOverview;

export interface PreviewSessionCreated {
  exchange_code: string;
  expires_at: string;
  preview_domains: string[];
}

// --- Multi-Carrier Delivery Integration Types ---

export interface DeliveryProviderCapabilities {
  test_connection: boolean;
  create_shipment: boolean;
  get_shipment: boolean;
  cancel_shipment: boolean;
  get_label: boolean;
  track_shipment: boolean;
  webhooks: boolean;
  cod_collection_tracking: boolean;
  cod_remittance_tracking: boolean;
  idempotency_keys: boolean;
}

export interface DeliveryCredentialField {
  key: string;
  label: string;
  type: 'secret' | 'text' | 'select' | string;
  required: boolean;
  description?: string;
}

export interface DeliveryProviderInfo {
  id: string;
  name: string;
  country: string;
  description: string;
  website_url?: string;
  docs_url?: string;
  implemented: boolean;
  availability_status: 'available' | 'coming_soon' | string;
  blocked_reason?: string;
  credential_help?: string;
  credential_fields?: DeliveryCredentialField[];
  capabilities: DeliveryProviderCapabilities;
}

export interface DeliveryIntegration {
  id: string;
  tenant_id: string;
  store_id: string;
  provider_id: string;
  name: string;
  credentials_configured: boolean;
  credentials_summary: string;
  config: Record<string, unknown>;
  enabled: boolean;
  connection_status: 'untested' | 'connected' | 'failed' | 'disconnected' | string;
  last_tested_at?: string | null;
  last_test_succeeded_at?: string | null;
  last_error?: string;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ShipmentEvent {
  id: string;
  tenant_id: string;
  store_id: string;
  shipment_id: string;
  event_type: string;
  normalized_status?: string | null;
  provider_status: string;
  provider_event_id?: string | null;
  source: string;
  message?: string;
  metadata?: Record<string, unknown>;
  occurred_at: string;
  created_at: string;
}

export interface Shipment {
  id: string;
  tenant_id: string;
  store_id: string;
  order_id: string;
  order_number?: string;
  integration_id: string;
  integration_name?: string;
  provider_id: string;
  external_shipment_id?: string | null;
  tracking_number?: string | null;
  provider_status: string;
  status: string;
  currency_code: string;
  shipping_fee?: string | null;
  cod_expected_amount: string;
  cod_collected_amount?: string | null;
  cod_remitted_amount?: string | null;
  cod_status: string;
  label_url?: string | null;
  label_content_type?: string | null;
  locality_id?: number | null;
  is_fragile?: boolean;
  allow_open_package?: boolean;
  exchange_count?: number;
  package_notes?: string;
  provider_state_code?: number | null;
  pickup_batch_id?: string | null;
  attempt_count: number;
  needs_reconciliation?: boolean;
  last_error?: string;
  last_synced_at?: string | null;
  shipped_at?: string | null;
  delivered_at?: string | null;
  cancelled_at?: string | null;
  created_at: string;
  updated_at: string;
  events?: ShipmentEvent[];
}

export interface ProviderLocality {
  provider_id: string;
  locality_id: number;
  locality_name: string;
  delegation_name: string;
  governorate_name: string;
  synced_at?: string;
}

export interface PickupBatch {
  id: string;
  tenant_id: string;
  store_id: string;
  integration_id: string;
  provider_id: string;
  provider_pickup_id?: string | null;
  status: string;
  receipt_url?: string | null;
  shipment_count: number;
  metadata?: Record<string, unknown>;
  last_error?: string;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
}
