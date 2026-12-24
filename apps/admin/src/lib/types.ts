export interface User {
  id: string;
  email: string;
  name: string;
}

export type StoreRole = 'owner' | 'admin' | 'staff' | 'unknown';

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
  upload_status: 'pending' | 'ready' | 'failed';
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
  events?: PaymentEvent[];
  created_at: string;
  updated_at: string;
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
