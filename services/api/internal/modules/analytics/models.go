// Package analytics provides tenant-isolated, store-wide PostgreSQL aggregations
// for merchant dashboard KPIs, time series, order/payment breakdowns, product
// rankings, inventory alerts, and verified recent store activity.
package analytics

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrInvalidInput indicates malformed date ranges, granularity, thresholds, or pagination.
	ErrInvalidInput = errors.New("invalid analytics input")
	// ErrNotFound indicates the requested store was not found in scope.
	ErrNotFound = errors.New("store not found")
)

// Granularity specifies the bucket size for time-series analytics.
type Granularity string

const (
	GranularityHour  Granularity = "hour"
	GranularityDay   Granularity = "day"
	GranularityWeek  Granularity = "week"
	GranularityMonth Granularity = "month"
)

// DateRange represents a validated half-open [From, To) UTC interval anchored to a store timezone.
type DateRange struct {
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	TimeZone string    `json:"time_zone"`
	FromDate string    `json:"from_date"`
	ToDate   string    `json:"to_date"`
}

// MetricComparison captures absolute and percentage change vs the previous equivalent period.
// ChangePercent is nil when the previous period value is zero (never NaN or Infinity).
type MetricComparison struct {
	Previous      string  `json:"previous"`
	Delta         string  `json:"delta"`
	ChangePercent *string `json:"change_percent"`
}

// CountComparison captures integer count comparison vs the previous equivalent period.
type CountComparison struct {
	Previous      int64   `json:"previous"`
	Delta         int64   `json:"delta"`
	ChangePercent *string `json:"change_percent"`
}

// OverviewMetrics holds exact store-wide monetary strings and counts for a period.
type OverviewMetrics struct {
	GrossMerchandiseValue   string `json:"gross_merchandise_value"`
	Discounts               string `json:"discounts"`
	NetSales                string `json:"net_sales"`
	ShippingCharges         string `json:"shipping_charges"`
	TaxTotal                string `json:"tax_total"`
	GrossSales              string `json:"gross_sales"`
	ConfirmedSales          string `json:"confirmed_sales"`
	AmountPaid              string `json:"amount_paid"`
	AmountRefunded          string `json:"amount_refunded"`
	NetCashRetained         string `json:"net_cash_retained"`
	CollectedRevenue        string `json:"collected_revenue"`
	OutstandingRefundAmount string `json:"outstanding_refund_amount"`
	PendingPaymentValue     string `json:"pending_payment_value"`
	PendingCODAmount        string `json:"pending_cod_amount"`
	RefundedAmount          string `json:"refunded_amount"`
	CancelledValue          string `json:"cancelled_value"`
	AverageOrderValue       string `json:"average_order_value"`
	TotalOrders             int64  `json:"total_orders"`
	QualifyingOrders        int64  `json:"qualifying_orders"`
	ConfirmedOrders         int64  `json:"confirmed_orders"`
	PaidOrders              int64  `json:"paid_orders"`
	PendingOrders           int64  `json:"pending_orders"`
	CancelledOrders         int64  `json:"cancelled_orders"`
	UnitsSold               int64  `json:"units_sold"`
}

// OverviewComparisons holds optional comparisons against the immediately preceding period.
type OverviewComparisons struct {
	GrossSales       MetricComparison `json:"gross_sales"`
	NetSales         MetricComparison `json:"net_sales"`
	ConfirmedSales   MetricComparison `json:"confirmed_sales"`
	CollectedRevenue MetricComparison `json:"collected_revenue"`
	PendingCODAmount MetricComparison `json:"pending_cod_amount"`
	AverageOrderVal  MetricComparison `json:"average_order_value"`
	TotalOrders      CountComparison  `json:"total_orders"`
	UnitsSold        CountComparison  `json:"units_sold"`
}

// InventorySummary holds current store-wide tracked inventory counts.
type InventorySummary struct {
	TrackedItems      int64 `json:"tracked_items"`
	LowStockCount     int64 `json:"low_stock_count"`
	OutOfStockCount   int64 `json:"out_of_stock_count"`
	TotalAvailable    int64 `json:"total_available"`
	TotalReserved     int64 `json:"total_reserved"`
	LowStockThreshold int   `json:"low_stock_threshold"`
}

// OverviewResponse is returned by GET /api/v1/admin/analytics/overview.
type OverviewResponse struct {
	CurrencyCode     string               `json:"currency_code"`
	TimeZone         string               `json:"time_zone"`
	Range            DateRange            `json:"range"`
	PreviousRange    *DateRange           `json:"previous_range,omitempty"`
	Metrics          OverviewMetrics      `json:"metrics"`
	Inventory        InventorySummary     `json:"inventory"`
	Comparisons      *OverviewComparisons `json:"comparisons,omitempty"`
	Unsupported      []string             `json:"unsupported_metrics"`
	MetricCohortNote string               `json:"metric_cohort_note"`
}

// RevenuePoint is a single zero-filled time-series bucket.
type RevenuePoint struct {
	BucketStart      time.Time `json:"bucket_start"`
	GrossSales       string    `json:"gross_sales"`
	AmountPaid       string    `json:"amount_paid"`
	AmountRefunded   string    `json:"amount_refunded"`
	NetCashRetained  string    `json:"net_cash_retained"`
	CollectedRevenue string    `json:"collected_revenue"`
	PendingCODAmount string    `json:"pending_cod_amount"`
	CancelledValue   string    `json:"cancelled_value"`
	OrderCount       int64     `json:"order_count"`
}

// RevenueSeriesResponse is returned by GET /api/v1/admin/analytics/revenue.
type RevenueSeriesResponse struct {
	CurrencyCode string         `json:"currency_code"`
	TimeZone     string         `json:"time_zone"`
	Granularity  Granularity    `json:"granularity"`
	Range        DateRange      `json:"range"`
	Points       []RevenuePoint `json:"points"`
}

// StatusBucket aggregates order count and value for one status.
type StatusBucket struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
	Value  string `json:"value"`
}

// PaymentMethodBucket aggregates count and value by payment method (e.g. cod vs prepaid).
type PaymentMethodBucket struct {
	PaymentMethod string `json:"payment_method"`
	Count         int64  `json:"count"`
	Amount        string `json:"amount"`
}

// OrderTrendPoint captures daily/hourly/weekly/monthly order counts.
type OrderTrendPoint struct {
	BucketStart     time.Time `json:"bucket_start"`
	TotalOrders     int64     `json:"total_orders"`
	PendingOrders   int64     `json:"pending_orders"`
	ConfirmedOrders int64     `json:"confirmed_orders"`
	CancelledOrders int64     `json:"cancelled_orders"`
}

// OrderAnalyticsResponse is returned by GET /api/v1/admin/analytics/orders.
type OrderAnalyticsResponse struct {
	CurrencyCode     string                `json:"currency_code"`
	TimeZone         string                `json:"time_zone"`
	Granularity      Granularity           `json:"granularity"`
	Range            DateRange             `json:"range"`
	TotalOrders      int64                 `json:"total_orders"`
	CancelledOrders  int64                 `json:"cancelled_orders"`
	CancellationRate string                `json:"cancellation_rate"`
	ByOrderStatus    []StatusBucket        `json:"by_order_status"`
	ByPaymentStatus  []StatusBucket        `json:"by_payment_status"`
	ByPaymentMethod  []PaymentMethodBucket `json:"by_payment_method"`
	Trends           []OrderTrendPoint     `json:"trends"`
}

// ProductPerformanceItem represents one product's aggregated sales across order item snapshots.
type ProductPerformanceItem struct {
	ProductID       *string `json:"product_id"`
	ProductName     string  `json:"product_name"`
	SKU             string  `json:"sku"`
	ImageURL        *string `json:"image_url,omitempty"`
	UnitsSold       int64   `json:"units_sold"`
	OrderCount      int64   `json:"order_count"`
	GrossItemSales  string  `json:"gross_item_sales"`
	DiscountAmount  string  `json:"discount_amount"`
	NetItemSales    string  `json:"net_item_sales"`
	ProductArchived bool    `json:"product_archived"`
	ProductDeleted  bool    `json:"product_deleted"`
}

// PageMeta describes paginated analytics lists.
type PageMeta struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}

// ProductPerformanceResponse is returned by GET /api/v1/admin/analytics/products.
type ProductPerformanceResponse struct {
	CurrencyCode string                   `json:"currency_code"`
	TimeZone     string                   `json:"time_zone"`
	Range        DateRange                `json:"range"`
	Sort         string                   `json:"sort"`
	Items        []ProductPerformanceItem `json:"items"`
	Pagination   PageMeta                 `json:"pagination"`
}

// InventoryAlertItem represents one tracked product or variant inventory record.
type InventoryAlertItem struct {
	InventoryItemID   string    `json:"inventory_item_id"`
	ProductID         string    `json:"product_id"`
	VariantID         *string   `json:"variant_id,omitempty"`
	ProductName       string    `json:"product_name"`
	ProductStatus     string    `json:"product_status"`
	SKU               string    `json:"sku"`
	VariantOptions    string    `json:"variant_options,omitempty"`
	StockQuantity     int       `json:"stock_quantity"`
	ReservedQuantity  int       `json:"reserved_quantity"`
	AvailableQuantity int       `json:"available_quantity"`
	TrackInventory    bool      `json:"track_inventory"`
	AllowNegative     bool      `json:"allow_negative"`
	StockState        string    `json:"stock_state"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// InventoryAnalyticsResponse is returned by GET /api/v1/admin/analytics/inventory.
type InventoryAnalyticsResponse struct {
	Summary    InventorySummary     `json:"summary"`
	Filter     string               `json:"filter"`
	Items      []InventoryAlertItem `json:"items"`
	Pagination PageMeta             `json:"pagination"`
}

// ActivityEntry describes one persisted store activity record without fabricated events.
type ActivityEntry struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Title      string    `json:"title"`
	Detail     string    `json:"detail"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// RecentActivityResponse is returned by GET /api/v1/admin/analytics/recent-activity.
type RecentActivityResponse struct {
	TimeZone string          `json:"time_zone"`
	Items    []ActivityEntry `json:"items"`
}

// StoreMeta holds currency and timezone needed for accurate analytics interpretation.
type StoreMeta struct {
	CurrencyCode string
	TimeZone     string
}

// ProductsFilter specifies validated query parameters for product performance rankings.
type ProductsFilter struct {
	Range DateRange
	Sort  string // "revenue" or "units"
	Page  int
	Limit int
}

// InventoryFilter specifies validated query parameters for inventory alerts.
type InventoryFilter struct {
	Threshold int
	State     string // "all", "low_stock", "out_of_stock"
	Page      int
	Limit     int
}

// CashFlowSummary holds exact ledger-backed money movements inside [from, to) based on occurred_at,
// alongside clearly separated point-in-time pending/refund obligations.
type CashFlowSummary struct {
	CollectionsTotal             string     `json:"collections_total"`
	RefundsTotal                 string     `json:"refunds_total"`
	ReversalsTotal               string     `json:"reversals_total"`
	FeesTotal                    string     `json:"fees_total"`
	AdjustmentsInflow            string     `json:"adjustments_inflow"`
	AdjustmentsOutflow           string     `json:"adjustments_outflow"`
	AdjustmentsNet               string     `json:"adjustments_net"`
	NetCashRetained              string     `json:"net_cash_retained"`
	PendingCollectionsTotal      string     `json:"pending_collections_total"`
	PendingCODTotal              string     `json:"pending_cod_total"`
	PendingRefundsTotal          string     `json:"pending_refunds_total"`
	PendingReversalsTotal        string     `json:"pending_reversals_total"`
	OutstandingRefundObligations string     `json:"outstanding_refund_obligations"`
	CollectionCount              int64      `json:"collection_count"`
	RefundCount                  int64      `json:"refund_count"`
	ReversalCount                int64      `json:"reversal_count"`
	FeeCount                     int64      `json:"fee_count"`
	AdjustmentCount              int64      `json:"adjustment_count"`
	FailedCollectionCount        int64      `json:"failed_collection_count"`
	LedgerCoverageStartedAt      *time.Time `json:"ledger_coverage_started_at,omitempty"`
	LegacyPaidPaymentsNoLedger   int64      `json:"legacy_paid_payments_without_ledger"`
	HasPreLedgerPayments         bool       `json:"has_pre_ledger_payments"`
}

// CashFlowPoint represents one zero-filled cash-flow bucket anchored to payment_transactions.occurred_at.
type CashFlowPoint struct {
	BucketStart      time.Time `json:"bucket_start"`
	Collections      string    `json:"collections"`
	Refunds          string    `json:"refunds"`
	Reversals        string    `json:"reversals"`
	Fees             string    `json:"fees"`
	AdjustmentsNet   string    `json:"adjustments_net"`
	NetCashRetained  string    `json:"net_cash_retained"`
	TransactionCount int64     `json:"transaction_count"`
}

// CashFlowResponse is returned by GET /api/v1/admin/analytics/cash-flow.
type CashFlowResponse struct {
	CurrencyCode       string          `json:"currency_code"`
	TimeZone           string          `json:"time_zone"`
	Granularity        Granularity     `json:"granularity"`
	Range              DateRange       `json:"range"`
	Summary            CashFlowSummary `json:"summary"`
	Points             []CashFlowPoint `json:"points"`
	HistoricalDataNote string          `json:"historical_data_note"`
}

// Repository defines tenant-scoped PostgreSQL analytics reads.
type Repository interface {
	GetStoreMeta(ctx context.Context, tenantID, userID, storeID string) (StoreMeta, error)
	GetOverviewMetrics(ctx context.Context, tenantID, userID, storeID string, dr DateRange) (OverviewMetrics, error)
	GetInventorySummary(ctx context.Context, tenantID, userID, storeID string, threshold int) (InventorySummary, error)
	GetRevenueSeries(ctx context.Context, tenantID, userID, storeID string, dr DateRange, g Granularity) ([]RevenuePoint, error)
	GetCashFlow(ctx context.Context, tenantID, userID, storeID string, dr DateRange, g Granularity) (*CashFlowResponse, error)
	GetOrderAnalytics(ctx context.Context, tenantID, userID, storeID string, dr DateRange, g Granularity) (*OrderAnalyticsResponse, error)
	GetProductPerformance(ctx context.Context, tenantID, userID, storeID string, f ProductsFilter) ([]ProductPerformanceItem, int64, error)
	GetInventoryAlerts(ctx context.Context, tenantID, userID, storeID string, f InventoryFilter) ([]InventoryAlertItem, int64, error)
	GetRecentActivity(ctx context.Context, tenantID, userID, storeID string, threshold, limit int) ([]ActivityEntry, error)
}
