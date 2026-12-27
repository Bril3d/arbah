package analytics

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
)

const slowAnalyticsQueryThreshold = 250 * time.Millisecond

var unsupportedMetrics = []string{
	"visitors",
	"sessions",
	"conversion_rate",
}

const cohortNote = "Financial metrics on the order-cohort overview (amount paid, refunds, net cash retained, pending COD, and outstanding refunds) are cohort-aligned to orders placed within [from, to) in the store timezone. For actual money movement dates, use GET /api/v1/admin/analytics/cash-flow."

// Service coordinates store-scoped analytics validation, querying, and comparisons.
type Service struct {
	repo   Repository
	logger *slog.Logger
	now    func() time.Time
}

// ServiceOption configures optional Service behavior.
type ServiceOption func(*Service)

// WithLogger attaches a structured logger for slow-query warnings.
func WithLogger(logger *slog.Logger) ServiceOption {
	return func(s *Service) {
		if logger != nil {
			s.logger = logger
		}
	}
}

// WithClock overrides the clock used for default date ranges (useful in tests).
func WithClock(nowFn func() time.Time) ServiceOption {
	return func(s *Service) {
		if nowFn != nil {
			s.now = nowFn
		}
	}
}

// NewService constructs an analytics Service.
func NewService(repo Repository, opts ...ServiceOption) (*Service, error) {
	if repo == nil {
		return nil, errors.New("analytics: repository must not be nil")
	}
	svc := &Service{
		repo:   repo,
		logger: slog.Default(),
		now:    time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc, nil
}

func (s *Service) logSlow(op string, start time.Time) {
	dur := time.Since(start)
	if dur >= slowAnalyticsQueryThreshold {
		// Low-cardinality warning only: never log store IDs, customer data, or raw SQL.
		s.logger.Warn("slow analytics query",
			slog.String("operation", op),
			slog.Int64("duration_ms", dur.Milliseconds()),
		)
	}
}

func (s *Service) GetOverview(
	ctx context.Context,
	tenantID, userID, storeID string,
	rawFrom, rawTo, rawThreshold string,
	compare bool,
) (*OverviewResponse, error) {
	start := time.Now()
	defer s.logSlow("overview", start)

	threshold, err := ParseLowStockThreshold(rawThreshold)
	if err != nil {
		return nil, err
	}
	meta, err := s.repo.GetStoreMeta(ctx, tenantID, userID, storeID)
	if err != nil {
		return nil, err
	}
	dr, err := ParseDateRange(rawFrom, rawTo, meta.TimeZone, s.now(), GranularityDay)
	if err != nil {
		return nil, err
	}

	metrics, err := s.repo.GetOverviewMetrics(ctx, tenantID, userID, storeID, dr)
	if err != nil {
		return nil, err
	}
	inv, err := s.repo.GetInventorySummary(ctx, tenantID, userID, storeID, threshold)
	if err != nil {
		return nil, err
	}

	resp := &OverviewResponse{
		CurrencyCode:     meta.CurrencyCode,
		TimeZone:         dr.TimeZone,
		Range:            dr,
		Metrics:          metrics,
		Inventory:        inv,
		Unsupported:      unsupportedMetrics,
		MetricCohortNote: cohortNote,
	}

	if compare {
		prevRange := BuildPreviousRange(dr)
		prevMetrics, err := s.repo.GetOverviewMetrics(ctx, tenantID, userID, storeID, prevRange)
		if err != nil {
			return nil, err
		}
		resp.PreviousRange = &prevRange
		resp.Comparisons = &OverviewComparisons{
			GrossSales:       CompareMoney(metrics.GrossSales, prevMetrics.GrossSales),
			NetSales:         CompareMoney(metrics.NetSales, prevMetrics.NetSales),
			ConfirmedSales:   CompareMoney(metrics.ConfirmedSales, prevMetrics.ConfirmedSales),
			CollectedRevenue: CompareMoney(metrics.CollectedRevenue, prevMetrics.CollectedRevenue),
			PendingCODAmount: CompareMoney(metrics.PendingCODAmount, prevMetrics.PendingCODAmount),
			AverageOrderVal:  CompareMoney(metrics.AverageOrderValue, prevMetrics.AverageOrderValue),
			TotalOrders:      CompareCount(metrics.TotalOrders, prevMetrics.TotalOrders),
			UnitsSold:        CompareCount(metrics.UnitsSold, prevMetrics.UnitsSold),
		}
	}

	return resp, nil
}

func (s *Service) GetRevenueSeries(
	ctx context.Context,
	tenantID, userID, storeID string,
	rawFrom, rawTo, rawGranularity string,
) (*RevenueSeriesResponse, error) {
	start := time.Now()
	defer s.logSlow("revenue", start)

	g, err := ParseGranularity(rawGranularity)
	if err != nil {
		return nil, err
	}
	meta, err := s.repo.GetStoreMeta(ctx, tenantID, userID, storeID)
	if err != nil {
		return nil, err
	}
	dr, err := ParseDateRange(rawFrom, rawTo, meta.TimeZone, s.now(), g)
	if err != nil {
		return nil, err
	}

	points, err := s.repo.GetRevenueSeries(ctx, tenantID, userID, storeID, dr, g)
	if err != nil {
		return nil, err
	}
	return &RevenueSeriesResponse{
		CurrencyCode: meta.CurrencyCode,
		TimeZone:     dr.TimeZone,
		Granularity:  g,
		Range:        dr,
		Points:       points,
	}, nil
}

func (s *Service) GetCashFlow(
	ctx context.Context,
	tenantID, userID, storeID string,
	rawFrom, rawTo, rawGranularity string,
) (*CashFlowResponse, error) {
	start := time.Now()
	defer s.logSlow("cash_flow", start)

	g, err := ParseGranularity(rawGranularity)
	if err != nil {
		return nil, err
	}
	if g == GranularityHour {
		return nil, errors.Join(ErrInvalidInput, errors.New("cash-flow granularity must be one of day, week, month"))
	}
	meta, err := s.repo.GetStoreMeta(ctx, tenantID, userID, storeID)
	if err != nil {
		return nil, err
	}
	dr, err := ParseDateRange(rawFrom, rawTo, meta.TimeZone, s.now(), g)
	if err != nil {
		return nil, err
	}

	res, err := s.repo.GetCashFlow(ctx, tenantID, userID, storeID, dr, g)
	if err != nil {
		return nil, err
	}
	res.CurrencyCode = meta.CurrencyCode
	res.TimeZone = dr.TimeZone
	res.Granularity = g
	res.Range = dr
	if res.Summary.HasPreLedgerPayments {
		res.HistoricalDataNote = "Cash-flow series strictly counts immutable payment_transactions by occurred_at. Pre-ledger paid payments are excluded from historical buckets rather than assigned fabricated dates."
	} else {
		res.HistoricalDataNote = "Cash-flow figures reflect actual immutable payment_transactions bucketed by occurred_at in the store timezone. Order-cohort sales remain available in Overview."
	}
	return res, nil
}

func (s *Service) GetOrderAnalytics(
	ctx context.Context,
	tenantID, userID, storeID string,
	rawFrom, rawTo, rawGranularity string,
) (*OrderAnalyticsResponse, error) {
	start := time.Now()
	defer s.logSlow("orders", start)

	g, err := ParseGranularity(rawGranularity)
	if err != nil {
		return nil, err
	}
	meta, err := s.repo.GetStoreMeta(ctx, tenantID, userID, storeID)
	if err != nil {
		return nil, err
	}
	dr, err := ParseDateRange(rawFrom, rawTo, meta.TimeZone, s.now(), g)
	if err != nil {
		return nil, err
	}

	res, err := s.repo.GetOrderAnalytics(ctx, tenantID, userID, storeID, dr, g)
	if err != nil {
		return nil, err
	}
	res.CurrencyCode = meta.CurrencyCode
	res.TimeZone = dr.TimeZone
	return res, nil
}

func (s *Service) GetProductPerformance(
	ctx context.Context,
	tenantID, userID, storeID string,
	rawFrom, rawTo, rawSort, rawPage, rawLimit string,
) (*ProductPerformanceResponse, error) {
	start := time.Now()
	defer s.logSlow("products", start)

	sortMode := strings.ToLower(strings.TrimSpace(rawSort))
	if sortMode == "" {
		sortMode = "revenue"
	}
	if sortMode != "revenue" && sortMode != "units" {
		return nil, errors.Join(ErrInvalidInput, errors.New("sort must be 'revenue' or 'units'"))
	}
	page, limit, err := ParsePagination(rawPage, rawLimit, defaultPageLimit)
	if err != nil {
		return nil, err
	}
	meta, err := s.repo.GetStoreMeta(ctx, tenantID, userID, storeID)
	if err != nil {
		return nil, err
	}
	dr, err := ParseDateRange(rawFrom, rawTo, meta.TimeZone, s.now(), GranularityDay)
	if err != nil {
		return nil, err
	}

	items, total, err := s.repo.GetProductPerformance(ctx, tenantID, userID, storeID, ProductsFilter{
		Range: dr,
		Sort:  sortMode,
		Page:  page,
		Limit: limit,
	})
	if err != nil {
		return nil, err
	}
	return &ProductPerformanceResponse{
		CurrencyCode: meta.CurrencyCode,
		TimeZone:     dr.TimeZone,
		Range:        dr,
		Sort:         sortMode,
		Items:        items,
		Pagination:   PageMeta{Page: page, Limit: limit, Total: total},
	}, nil
}

func (s *Service) GetInventoryAnalytics(
	ctx context.Context,
	tenantID, userID, storeID string,
	rawThreshold, rawFilter, rawPage, rawLimit string,
) (*InventoryAnalyticsResponse, error) {
	start := time.Now()
	defer s.logSlow("inventory", start)

	threshold, err := ParseLowStockThreshold(rawThreshold)
	if err != nil {
		return nil, err
	}
	stateFilter := strings.ToLower(strings.TrimSpace(rawFilter))
	if stateFilter == "" {
		stateFilter = "all"
	}
	if stateFilter != "all" && stateFilter != "low_stock" && stateFilter != "out_of_stock" {
		return nil, errors.Join(ErrInvalidInput, errors.New("filter must be one of all, low_stock, out_of_stock"))
	}
	page, limit, err := ParsePagination(rawPage, rawLimit, defaultInvPageLimit)
	if err != nil {
		return nil, err
	}

	summary, err := s.repo.GetInventorySummary(ctx, tenantID, userID, storeID, threshold)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repo.GetInventoryAlerts(ctx, tenantID, userID, storeID, InventoryFilter{
		Threshold: threshold,
		State:     stateFilter,
		Page:      page,
		Limit:     limit,
	})
	if err != nil {
		return nil, err
	}
	return &InventoryAnalyticsResponse{
		Summary:    summary,
		Filter:     stateFilter,
		Items:      items,
		Pagination: PageMeta{Page: page, Limit: limit, Total: total},
	}, nil
}

func (s *Service) GetRecentActivity(
	ctx context.Context,
	tenantID, userID, storeID string,
	rawThreshold, rawLimit string,
) (*RecentActivityResponse, error) {
	start := time.Now()
	defer s.logSlow("recent_activity", start)

	threshold, err := ParseLowStockThreshold(rawThreshold)
	if err != nil {
		return nil, err
	}
	limit, err := ParseActivityLimit(rawLimit)
	if err != nil {
		return nil, err
	}
	meta, err := s.repo.GetStoreMeta(ctx, tenantID, userID, storeID)
	if err != nil {
		return nil, err
	}
	tzName, _ := ResolveLocation(meta.TimeZone)
	items, err := s.repo.GetRecentActivity(ctx, tenantID, userID, storeID, threshold, limit)
	if err != nil {
		return nil, err
	}
	return &RecentActivityResponse{
		TimeZone: tzName,
		Items:    items,
	}, nil
}
