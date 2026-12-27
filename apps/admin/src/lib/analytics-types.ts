export type AnalyticsGranularity = 'hour' | 'day' | 'week' | 'month';

export interface AnalyticsDateRange {
  from: string;
  to: string;
  time_zone: string;
  from_date: string;
  to_date: string;
}

export interface MetricComparison {
  previous: string;
  delta: string;
  change_percent: string | null;
}

export interface CountComparison {
  previous: number;
  delta: number;
  change_percent: string | null;
}

export interface OverviewMetrics {
  gross_merchandise_value: string;
  discounts: string;
  net_sales: string;
  shipping_charges: string;
  tax_total: string;
  gross_sales: string;
  confirmed_sales: string;
  amount_paid: string;
  amount_refunded: string;
  net_cash_retained: string;
  collected_revenue: string;
  outstanding_refund_amount: string;
  pending_payment_value: string;
  pending_cod_amount: string;
  refunded_amount: string;
  cancelled_value: string;
  average_order_value: string;
  total_orders: number;
  qualifying_orders: number;
  confirmed_orders: number;
  paid_orders: number;
  pending_orders: number;
  cancelled_orders: number;
  units_sold: number;
}

export interface OverviewComparisons {
  gross_sales: MetricComparison;
  net_sales: MetricComparison;
  confirmed_sales: MetricComparison;
  collected_revenue: MetricComparison;
  pending_cod_amount: MetricComparison;
  average_order_value: MetricComparison;
  total_orders: CountComparison;
  units_sold: CountComparison;
}

export interface InventorySummary {
  tracked_items: number;
  low_stock_count: number;
  out_of_stock_count: number;
  total_available: number;
  total_reserved: number;
  low_stock_threshold: number;
}

export interface AnalyticsOverviewResponse {
  currency_code: string;
  time_zone: string;
  range: AnalyticsDateRange;
  previous_range?: AnalyticsDateRange;
  metrics: OverviewMetrics;
  inventory: InventorySummary;
  comparisons?: OverviewComparisons;
  unsupported_metrics: string[];
  metric_cohort_note: string;
}

export interface RevenuePoint {
  bucket_start: string;
  gross_sales: string;
  amount_paid: string;
  amount_refunded: string;
  net_cash_retained: string;
  collected_revenue: string;
  pending_cod_amount: string;
  cancelled_value: string;
  order_count: number;
}

export interface AnalyticsRevenueResponse {
  currency_code: string;
  time_zone: string;
  granularity: AnalyticsGranularity;
  range: AnalyticsDateRange;
  points: RevenuePoint[];
}

export interface StatusBucket {
  status: string;
  count: number;
  value: string;
}

export interface PaymentMethodBucket {
  payment_method: string;
  count: number;
  amount: string;
}

export interface OrderTrendPoint {
  bucket_start: string;
  total_orders: number;
  pending_orders: number;
  confirmed_orders: number;
  cancelled_orders: number;
}

export interface AnalyticsOrdersResponse {
  currency_code: string;
  time_zone: string;
  granularity: AnalyticsGranularity;
  range: AnalyticsDateRange;
  total_orders: number;
  cancelled_orders: number;
  cancellation_rate: string;
  by_order_status: StatusBucket[];
  by_payment_status: StatusBucket[];
  by_payment_method: PaymentMethodBucket[];
  trends: OrderTrendPoint[];
}

export interface ProductPerformanceItem {
  product_id: string | null;
  product_name: string;
  sku: string;
  image_url?: string | null;
  units_sold: number;
  order_count: number;
  gross_item_sales: string;
  discount_amount: string;
  net_item_sales: string;
  product_archived: boolean;
  product_deleted: boolean;
}

export interface AnalyticsProductsResponse {
  currency_code: string;
  time_zone: string;
  range: AnalyticsDateRange;
  sort: 'revenue' | 'units';
  items: ProductPerformanceItem[];
  pagination: { page: number; limit: number; total: number };
}

export interface InventoryAlertItem {
  inventory_item_id: string;
  product_id: string;
  variant_id?: string | null;
  product_name: string;
  product_status: string;
  sku: string;
  variant_options?: string;
  stock_quantity: number;
  reserved_quantity: number;
  available_quantity: number;
  track_inventory: boolean;
  allow_negative: boolean;
  stock_state: 'low_stock' | 'out_of_stock' | string;
  updated_at: string;
}

export interface AnalyticsInventoryResponse {
  summary: InventorySummary;
  filter: 'all' | 'low_stock' | 'out_of_stock';
  items: InventoryAlertItem[];
  pagination: { page: number; limit: number; total: number };
}

export interface ActivityEntry {
  id: string;
  kind: string;
  title: string;
  detail: string;
  entity_type: string;
  entity_id: string;
  created_at: string;
}

export interface AnalyticsRecentActivityResponse {
  time_zone: string;
  items: ActivityEntry[];
}

export interface CashFlowSummary {
  collections_total: string;
  refunds_total: string;
  reversals_total: string;
  fees_total: string;
  adjustments_inflow: string;
  adjustments_outflow: string;
  adjustments_net: string;
  net_cash_retained: string;
  pending_collections_total: string;
  pending_cod_total: string;
  pending_refunds_total: string;
  pending_reversals_total?: string;
  outstanding_refund_obligations: string;
  collection_count: number;
  refund_count: number;
  reversal_count: number;
  fee_count: number;
  adjustment_count: number;
  failed_collection_count: number;
  ledger_coverage_started_at?: string | null;
  legacy_paid_payments_without_ledger: number;
  has_pre_ledger_payments: boolean;
}

export interface CashFlowPoint {
  bucket_start: string;
  collections: string;
  refunds: string;
  reversals: string;
  fees: string;
  adjustments_net: string;
  net_cash_retained: string;
  transaction_count: number;
}

export interface AnalyticsCashFlowResponse {
  currency_code: string;
  time_zone: string;
  granularity: AnalyticsGranularity;
  range: AnalyticsDateRange;
  summary: CashFlowSummary;
  points: CashFlowPoint[];
  historical_data_note: string;
}
