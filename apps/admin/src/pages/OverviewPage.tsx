import { lazy, Suspense, useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { RefreshCw } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import type { AnalyticsGranularity } from '@/lib/analytics-types';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import {
  useAnalyticsCashFlow,
  useAnalyticsInventory,
  useAnalyticsOrders,
  useAnalyticsOverview,
  useAnalyticsProducts,
  useAnalyticsRecentActivity,
  useAnalyticsRevenue,
} from '@/components/analytics/useAnalyticsQueries';
import { StatusBreakdownCard } from '@/components/analytics/StatusBreakdownCard';
const LazyRevenueTrendChart = lazy(() =>
  import('@/components/analytics/AnalyticsCharts').then((m) => ({ default: m.RevenueTrendChart })),
);
const LazyOrderTrendChart = lazy(() =>
  import('@/components/analytics/AnalyticsCharts').then((m) => ({ default: m.OrderTrendChart })),
);
const LazyCashFlowTrendChart = lazy(() =>
  import('@/components/analytics/AnalyticsCharts').then((m) => ({ default: m.CashFlowTrendChart })),
);
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { EmptyState, InlineBanner, LoadingRows, PageHeader } from '@/components/shared/ui-states';
import { OnboardingChecklist } from '@/components/onboarding/OnboardingChecklist';

type RangePreset = '7d' | '30d' | '90d' | 'ytd' | 'custom';

function toLocalISODate(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function computePresetRange(preset: Exclude<RangePreset, 'custom'>): { from: string; to: string } {
  const today = new Date();
  const to = toLocalISODate(today);
  if (preset === 'ytd') {
    return { from: `${today.getFullYear()}-01-01`, to };
  }
  const days = preset === '7d' ? 6 : preset === '90d' ? 89 : 29;
  const start = new Date(today);
  start.setDate(start.getDate() - days);
  return { from: toLocalISODate(start), to };
}

function DeltaLabel({
  percent,
  deltaText,
  previousText,
  invertTone = false,
}: {
  percent: string | null | undefined;
  deltaText?: string;
  previousText?: string;
  invertTone?: boolean;
}) {
  const { t } = useI18n();
  if (percent === undefined) return null;
  if (percent === null) {
    return (
      <span className="text-xs text-muted-foreground">
        {previousText
          ? t('commerce.overview.extra.noBaselinePrev', { prev: previousText })
          : t('commerce.overview.extra.noBaseline')}
      </span>
    );
  }
  const num = Number(percent);
  const isPositive = num > 0;
  const isNegative = num < 0;
  const good = invertTone ? isNegative : isPositive;
  const bad = invertTone ? isPositive : isNegative;
  const colorClass = good
    ? 'text-emerald-700'
    : bad
      ? 'text-rose-700'
      : 'text-muted-foreground';
  const sign = isPositive ? '+' : '';

  return (
    <span className={`text-xs font-medium tabular-nums ${colorClass}`}>
      {deltaText
        ? t('commerce.overview.extra.vsPrevDelta', { sign, pct: percent, delta: deltaText })
        : t('commerce.overview.extra.vsPrev', { sign, pct: percent })}
    </span>
  );
}

export function OverviewPage() {
  const { store, canManage } = useStoreSession();
  const { t, formatMoney, formatDateTime, dir } = useI18n();
  const qc = useQueryClient();

  const initial30d = useMemo(() => computePresetRange('30d'), []);
  const [preset, setPreset] = useState<RangePreset>('30d');
  const [fromDate, setFromDate] = useState<string>(initial30d.from);
  const [toDate, setToDate] = useState<string>(initial30d.to);
  const [granularity, setGranularity] = useState<AnalyticsGranularity>('day');
  const [compare, setCompare] = useState<boolean>(true);
  const [productSort, setProductSort] = useState<'revenue' | 'units'>('revenue');
  const [inventoryFilter, setInventoryFilter] = useState<'all' | 'low_stock' | 'out_of_stock'>('all');
  const [inventoryPage, setInventoryPage] = useState<number>(1);
  const lowStockThreshold = 5;

  const rangeValid = Boolean(fromDate && toDate && fromDate <= toDate);
  const analyticsEnabled = canManage && rangeValid;

  const overviewQuery = useAnalyticsOverview(store.id, analyticsEnabled, {
    from: fromDate,
    to: toDate,
    compare,
    lowStockThreshold,
  });
  const revenueQuery = useAnalyticsRevenue(store.id, analyticsEnabled, {
    from: fromDate,
    to: toDate,
    granularity,
  });
  const cashFlowGranularity: 'day' | 'week' | 'month' =
    granularity === 'hour' ? 'day' : granularity;
  const cashFlowQuery = useAnalyticsCashFlow(store.id, analyticsEnabled, {
    from: fromDate,
    to: toDate,
    granularity: cashFlowGranularity,
  });
  const ordersAnalyticsQuery = useAnalyticsOrders(store.id, analyticsEnabled, {
    from: fromDate,
    to: toDate,
    granularity,
  });
  const productsQuery = useAnalyticsProducts(store.id, analyticsEnabled, {
    from: fromDate,
    to: toDate,
    sort: productSort,
    page: 1,
    limit: 5,
  });
  const inventoryQuery = useAnalyticsInventory(store.id, canManage, {
    lowStockThreshold,
    filter: inventoryFilter,
    page: inventoryPage,
    limit: 8,
  });
  const activityQuery = useAnalyticsRecentActivity(store.id, canManage, {
    lowStockThreshold,
    limit: 8,
  });

  // Recent orders remain readable for all roles including staff.
  const recentOrdersQuery = useQuery({
    queryKey: ['store', store.id, 'orders', { page: 1, limit: 8 }],
    queryFn: () => adminApi.listOrders(store.id, { page: 1, limit: 8 }),
  });

  const handlePresetChange = (next: RangePreset) => {
    setPreset(next);
    if (next !== 'custom') {
      const r = computePresetRange(next);
      setFromDate(r.from);
      setToDate(r.to);
      if (next === '90d' || next === 'ytd') {
        setGranularity('week');
      } else {
        setGranularity('day');
      }
    }
  };

  const handleRefresh = () => {
    void qc.invalidateQueries({ queryKey: ['store', store.id, 'analytics'] });
    void qc.invalidateQueries({ queryKey: ['store', store.id, 'orders'] });
  };

  const currency = overviewQuery.data?.currency_code ?? store.currency_code;
  const tz = overviewQuery.data?.time_zone ?? store.time_zone;
  const metrics = overviewQuery.data?.metrics;
  const cmp = overviewQuery.data?.comparisons;
  const invSummary = overviewQuery.data?.inventory ?? inventoryQuery.data?.summary;
  const orders = recentOrdersQuery.data?.orders ?? [];
  const isRefreshing =
    overviewQuery.isFetching ||
    revenueQuery.isFetching ||
    cashFlowQuery.isFetching ||
    ordersAnalyticsQuery.isFetching ||
    productsQuery.isFetching ||
    inventoryQuery.isFetching;

  const invTotal = inventoryQuery.data?.pagination.total ?? 0;
  const invLimit = inventoryQuery.data?.pagination.limit ?? 8;
  const invTotalPages = Math.max(1, Math.ceil(invTotal / invLimit));

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('commerce.overview.title')}
        description={`${t('commerce.overview.subtitle')} — ${store.name} (${tz})`}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={handleRefresh}
              disabled={isRefreshing}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${isRefreshing ? 'animate-spin' : ''}`} />
              <span>{t('common.actions.refresh')}</span>
            </Button>
            {canManage && (
              <Button asChild size="sm">
                <Link to="/stores/$storeId/products" params={{ storeId: store.id }}>
                  {t('commerce.overview.manageCatalog')}
                </Link>
              </Button>
            )}
          </div>
        }
      />

      <OnboardingChecklist storeId={store.id} storeName={store.name} canManage={canManage} />

      {!canManage ? (
        <InlineBanner
          tone="info"
          title={t('commerce.overview.extra.restrictedTitle')}
          message={t('commerce.overview.extra.restrictedDesc')}
        />
      ) : (
        <>
          {/* Filter Toolbar */}
          <Card>
            <CardContent className="p-4 flex flex-col lg:flex-row lg:items-center justify-between gap-4">
              <div className="flex flex-wrap items-center gap-2">
                {(['7d', '30d', '90d', 'ytd', 'custom'] as const).map((p) => (
                  <Button
                    key={p}
                    type="button"
                    size="sm"
                    variant={preset === p ? 'default' : 'outline'}
                    onClick={() => handlePresetChange(p)}
                  >
                    {p === '7d'
                      ? t('commerce.overview.presets.d7')
                      : p === '30d'
                        ? t('commerce.overview.presets.d30')
                        : p === '90d'
                          ? t('commerce.overview.presets.d90')
                          : p === 'ytd'
                            ? t('commerce.overview.ytd')
                            : t('commerce.overview.presets.custom')}
                  </Button>
                ))}
              </div>

              <div className="flex flex-wrap items-center gap-3">
                <div className="flex items-center gap-1.5">
                  <label htmlFor="analytics-from" className="text-xs text-muted-foreground">
                    {t('commerce.overview.fromLabel')}
                  </label>
                  <Input
                    id="analytics-from"
                    type="date"
                    value={fromDate}
                    onChange={(e) => {
                      setPreset('custom');
                      setFromDate(e.target.value);
                    }}
                    className="h-8 w-[140px] text-xs"
                  />
                </div>
                <div className="flex items-center gap-1.5">
                  <label htmlFor="analytics-to" className="text-xs text-muted-foreground">
                    {t('commerce.overview.toLabel')}
                  </label>
                  <Input
                    id="analytics-to"
                    type="date"
                    value={toDate}
                    onChange={(e) => {
                      setPreset('custom');
                      setToDate(e.target.value);
                    }}
                    className="h-8 w-[140px] text-xs"
                  />
                </div>

                <Select
                  dir={dir}
                  value={granularity}
                  onValueChange={(v) => setGranularity(v as AnalyticsGranularity)}
                >
                  <SelectTrigger className="h-8 w-[110px] text-xs" aria-label={t('commerce.overview.extra.granularityAria')}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="day">{t('commerce.overview.granularity.daily')}</SelectItem>
                    <SelectItem value="week">{t('commerce.overview.granularity.weekly')}</SelectItem>
                    <SelectItem value="month">{t('commerce.overview.granularity.monthly')}</SelectItem>
                    <SelectItem value="hour">{t('commerce.overview.granularity.hourly')}</SelectItem>
                  </SelectContent>
                </Select>

                <label className="flex items-center gap-2 text-xs text-muted-foreground cursor-pointer select-none">
                  <Switch checked={compare} onCheckedChange={setCompare} aria-label={t('commerce.overview.comparePrev')} />
                  <span>{t('commerce.overview.comparePrev')}</span>
                </label>
              </div>
            </CardContent>
          </Card>

          {!rangeValid && (
            <InlineBanner
              tone="error"
              title={t('commerce.overview.extra.invalidRangeTitle')}
              message={t('commerce.overview.extra.invalidRangeDesc')}
            />
          )}

          {overviewQuery.isError && (
            <InlineBanner
              tone="error"
              title={t('commerce.overview.extra.loadErrorTitle')}
              message={localizeApiError(overviewQuery.error, t, 'common.errors.generic')}
            />
          )}

          {/* KPI Cards — never show 0 while loading or on error */}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.kpis.netCashRetained')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums">
                  {overviewQuery.isLoading
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError || !metrics
                      ? t('commerce.overview.unavailable')
                      : formatMoney(metrics.net_cash_retained ?? metrics.collected_revenue, currency)}
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-1">
                <p className="text-xs text-muted-foreground tabular-nums">
                  {metrics
                    ? t('commerce.overview.extra.paidRefundedLine', {
                        paid: formatMoney(metrics.amount_paid ?? metrics.collected_revenue, currency),
                        refunded: formatMoney(metrics.amount_refunded ?? metrics.refunded_amount, currency),
                      })
                    : t('commerce.overview.extra.paidLessRefunds')}
                </p>
                {compare && cmp && (
                  <DeltaLabel
                    percent={cmp.collected_revenue.change_percent}
                    previousText={formatMoney(cmp.collected_revenue.previous, currency)}
                  />
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.kpis.confirmedSales')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums">
                  {overviewQuery.isLoading
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError || !metrics
                      ? t('commerce.overview.unavailable')
                      : formatMoney(metrics.confirmed_sales, currency)}
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-1">
                <p className="text-xs text-muted-foreground">
                  {metrics
                    ? t('commerce.overview.extra.confirmedOrdersCount', { count: metrics.confirmed_orders })
                    : t('commerce.overview.extra.excludesPendingCancelled')}
                </p>
                {compare && cmp && (
                  <DeltaLabel
                    percent={cmp.confirmed_sales.change_percent}
                    previousText={formatMoney(cmp.confirmed_sales.previous, currency)}
                  />
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.kpis.pendingCod')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums text-amber-700">
                  {overviewQuery.isLoading
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError || !metrics
                      ? t('commerce.overview.unavailable')
                      : formatMoney(metrics.pending_cod_amount, currency)}
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-1">
                <p className="text-xs text-muted-foreground">{t('commerce.overview.pendingCodSub')}</p>
                {compare && cmp && (
                  <DeltaLabel
                    percent={cmp.pending_cod_amount.change_percent}
                    invertTone
                    previousText={formatMoney(cmp.pending_cod_amount.previous, currency)}
                  />
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.kpis.ordersCount')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums">
                  {overviewQuery.isLoading
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError || !metrics
                      ? t('commerce.overview.unavailable')
                      : metrics.total_orders}
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-1">
                <p className="text-xs text-muted-foreground tabular-nums">
                  {metrics
                    ? t('commerce.overview.extra.ordersBreakdownLine', {
                        pending: metrics.pending_orders,
                        cancelled: metrics.cancelled_orders,
                        units: metrics.units_sold,
                      })
                    : t('commerce.overview.extra.allStatusesWindow')}
                </p>
                {compare && cmp && (
                  <DeltaLabel
                    percent={cmp.total_orders.change_percent}
                    deltaText={`${cmp.total_orders.delta >= 0 ? '+' : ''}${cmp.total_orders.delta}`}
                  />
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.kpis.averageOrderValue')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums">
                  {overviewQuery.isLoading
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError || !metrics
                      ? t('commerce.overview.unavailable')
                      : formatMoney(metrics.average_order_value, currency)}
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-1">
                <p className="text-xs text-muted-foreground">{t('commerce.overview.aovSub')}</p>
                {compare && cmp && (
                  <DeltaLabel
                    percent={cmp.average_order_value.change_percent}
                    previousText={formatMoney(cmp.average_order_value.previous, currency)}
                  />
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.netMerchandiseSales')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums">
                  {overviewQuery.isLoading
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError || !metrics
                      ? t('commerce.overview.unavailable')
                      : formatMoney(metrics.net_sales, currency)}
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-1">
                <p className="text-xs text-muted-foreground tabular-nums">
                  {metrics
                    ? t('commerce.overview.extra.discountsShippingLine', {
                        discounts: formatMoney(metrics.discounts, currency),
                        shipping: formatMoney(metrics.shipping_charges, currency),
                      })
                    : t('commerce.overview.extra.subtotalLessDiscounts')}
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.kpis.lowStock')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums">
                  {overviewQuery.isLoading && !invSummary
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError && !invSummary
                      ? t('commerce.overview.unavailable')
                      : (invSummary?.low_stock_count ?? 0) + (invSummary?.out_of_stock_count ?? 0)}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-xs text-muted-foreground tabular-nums">
                  {invSummary
                    ? t('commerce.overview.extra.stockCountsLine', {
                        out: invSummary.out_of_stock_count,
                        low: invSummary.low_stock_count,
                        threshold: invSummary.low_stock_threshold,
                      })
                    : t('commerce.overview.lowStockSub')}
                </p>
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-2">
                <CardDescription>{t('commerce.overview.refundOwedLabel')}</CardDescription>
                <CardTitle className="text-2xl font-semibold tabular-nums">
                  {overviewQuery.isLoading
                    ? t('commerce.overview.loadingPlaceholder')
                    : overviewQuery.isError || !metrics
                      ? t('commerce.overview.unavailable')
                      : formatMoney(metrics.cancelled_value, currency)}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-xs text-muted-foreground tabular-nums">
                  {metrics
                    ? t('commerce.overview.extra.refundOwedLine', {
                        amount: formatMoney(metrics.outstanding_refund_amount ?? '0.00', currency),
                      })
                    : t('commerce.overview.extra.excludedFromGross')}
                </p>
              </CardContent>
            </Card>
          </div>

          {/* Main Charts Row */}
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
            <Suspense fallback={<Card className="lg:col-span-2 p-6"><LoadingRows rows={6} /></Card>}>
              <LazyRevenueTrendChart
                points={revenueQuery.data?.points ?? []}
                currency={currency}
                timeZone={tz}
                granularity={granularity}
                isLoading={revenueQuery.isLoading}
                isError={revenueQuery.isError}
                onRetry={() => void revenueQuery.refetch()}
              />
            </Suspense>
            <Suspense fallback={<Card className="p-6"><LoadingRows rows={6} /></Card>}>
              <LazyOrderTrendChart
                trends={ordersAnalyticsQuery.data?.trends ?? []}
                timeZone={tz}
                granularity={granularity}
                isLoading={ordersAnalyticsQuery.isLoading}
                isError={ordersAnalyticsQuery.isError}
              />
            </Suspense>
          </div>

          {/* Cash Flow Section (Ledger — strictly by transaction occurred_at date) */}
          <div className="space-y-4">
            <div className="flex flex-col sm:flex-row sm:items-baseline justify-between gap-1">
              <div>
                <h2 className="text-lg font-semibold tracking-tight">{t('commerce.overview.cashFlowHeader')}</h2>
                <p className="text-xs text-muted-foreground">
                  {t('commerce.overview.cashFlowNote')}
                </p>
                {granularity === 'hour' && (
                  <p className="mt-1 text-xs font-medium text-amber-700" role="status">
                    {t('commerce.overview.granularity.cashFlowDailyNote')}
                  </p>
                )}
              </div>
              {canManage && (
                <Link
                  to="/stores/$storeId/payments"
                  params={{ storeId: store.id }}
                  className="text-xs font-medium text-primary hover:underline"
                >
                  {t('commerce.overview.openLedger')}
                </Link>
              )}
            </div>

            {cashFlowQuery.data?.summary.has_pre_ledger_payments && (
              <InlineBanner
                tone="info"
                title={t('commerce.overview.extra.preLedgerTitle')}
                message={t('commerce.overview.extra.preLedgerDesc', {
                  count: cashFlowQuery.data.summary.legacy_paid_payments_without_ledger,
                })}
              />
            )}

            {cashFlowQuery.isError && (
              <InlineBanner
                tone="error"
                title={t('commerce.overview.extra.cashFlowLoadErrorTitle')}
                message={localizeApiError(cashFlowQuery.error, t, 'common.errors.generic')}
              />
            )}

            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>{t('commerce.overview.extra.moneyCollected')}</CardDescription>
                  <CardTitle className="text-xl font-semibold tabular-nums text-emerald-700">
                    {cashFlowQuery.isLoading
                      ? t('commerce.overview.loadingPlaceholder')
                      : cashFlowQuery.isError || !cashFlowQuery.data
                        ? t('commerce.overview.unavailable')
                        : formatMoney(cashFlowQuery.data.summary.collections_total, currency)}
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-xs text-muted-foreground tabular-nums">
                    {cashFlowQuery.data
                      ? t('commerce.overview.extra.collectionsMeta', {
                          ok: cashFlowQuery.data.summary.collection_count,
                          fail: cashFlowQuery.data.summary.failed_collection_count,
                        })
                      : t('commerce.overview.extra.collectionsFallback')}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>{t('commerce.overview.extra.moneyRefunded')}</CardDescription>
                  <CardTitle className="text-xl font-semibold tabular-nums text-rose-700">
                    {cashFlowQuery.isLoading
                      ? t('commerce.overview.loadingPlaceholder')
                      : cashFlowQuery.isError || !cashFlowQuery.data
                        ? t('commerce.overview.unavailable')
                        : formatMoney(cashFlowQuery.data.summary.refunds_total, currency)}
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-xs text-muted-foreground tabular-nums">
                    {cashFlowQuery.data
                      ? t('commerce.overview.extra.refundsMeta', {
                          ok: cashFlowQuery.data.summary.refund_count,
                          pending: formatMoney(cashFlowQuery.data.summary.pending_refunds_total, currency),
                        })
                      : t('commerce.overview.extra.refundsFallback')}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>{t('commerce.overview.extra.providerFees')}</CardDescription>
                  <CardTitle className="text-xl font-semibold tabular-nums">
                    {cashFlowQuery.isLoading
                      ? t('commerce.overview.loadingPlaceholder')
                      : cashFlowQuery.isError || !cashFlowQuery.data
                        ? t('commerce.overview.unavailable')
                        : formatMoney(cashFlowQuery.data.summary.fees_total, currency)}
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-xs text-muted-foreground tabular-nums">
                    {cashFlowQuery.data
                      ? t('commerce.overview.extra.feesMeta', {
                          count: cashFlowQuery.data.summary.fee_count,
                          reversals: formatMoney(cashFlowQuery.data.summary.reversals_total, currency),
                          pending: formatMoney(cashFlowQuery.data.summary.pending_reversals_total ?? '0.00', currency),
                        })
                      : t('commerce.overview.extra.feesFallback')}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>{t('commerce.overview.extra.netCashLedger')}</CardDescription>
                  <CardTitle className="text-xl font-semibold tabular-nums">
                    {cashFlowQuery.isLoading
                      ? t('commerce.overview.loadingPlaceholder')
                      : cashFlowQuery.isError || !cashFlowQuery.data
                        ? t('commerce.overview.unavailable')
                        : formatMoney(cashFlowQuery.data.summary.net_cash_retained, currency)}
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-xs text-muted-foreground tabular-nums">
                    {cashFlowQuery.data
                      ? t('commerce.overview.extra.adjustmentsNet', {
                          amount: formatMoney(cashFlowQuery.data.summary.adjustments_net, currency),
                        })
                      : t('commerce.overview.extra.netCashFormula')}
                  </p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>{t('commerce.overview.extra.pendingCodCollection')}</CardDescription>
                  <CardTitle className="text-xl font-semibold tabular-nums text-amber-700">
                    {cashFlowQuery.isLoading
                      ? t('commerce.overview.loadingPlaceholder')
                      : cashFlowQuery.isError || !cashFlowQuery.data
                        ? t('commerce.overview.unavailable')
                        : formatMoney(cashFlowQuery.data.summary.pending_cod_total, currency)}
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-xs text-muted-foreground">{t('commerce.overview.extra.pendingCodBalanceDesc')}</p>
                </CardContent>
              </Card>

              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>{t('commerce.overview.extra.outstandingRefunds')}</CardDescription>
                  <CardTitle className="text-xl font-semibold tabular-nums">
                    {cashFlowQuery.isLoading
                      ? t('commerce.overview.loadingPlaceholder')
                      : cashFlowQuery.isError || !cashFlowQuery.data
                        ? t('commerce.overview.unavailable')
                        : formatMoney(cashFlowQuery.data.summary.outstanding_refund_obligations, currency)}
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-xs text-muted-foreground">{t('commerce.overview.extra.outstandingRefundsDesc')}</p>
                </CardContent>
              </Card>
            </div>

            <Suspense fallback={<Card className="p-6"><LoadingRows rows={5} /></Card>}>
              <LazyCashFlowTrendChart
                points={cashFlowQuery.data?.points ?? []}
                currency={currency}
                timeZone={tz}
                granularity={cashFlowGranularity}
                isLoading={cashFlowQuery.isLoading}
                isError={cashFlowQuery.isError}
              />
            </Suspense>
          </div>

          {/* Status & Payment Breakdowns */}
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
            <StatusBreakdownCard
              title={t('commerce.overview.extra.orderStatusBreakdown')}
              description={t('commerce.overview.extra.cancellationRate', {
                rate: ordersAnalyticsQuery.data?.cancellation_rate ?? '0.00',
              })}
              buckets={ordersAnalyticsQuery.data?.by_order_status ?? []}
              currency={currency}
              total={ordersAnalyticsQuery.data?.total_orders ?? 0}
              isLoading={ordersAnalyticsQuery.isLoading}
              isError={ordersAnalyticsQuery.isError}
            />
            <StatusBreakdownCard
              title={t('commerce.overview.extra.paymentStatusBreakdown')}
              description={t('commerce.overview.extra.paymentBreakdownDesc')}
              buckets={ordersAnalyticsQuery.data?.by_payment_status ?? []}
              currency={currency}
              total={ordersAnalyticsQuery.data?.total_orders ?? 0}
              isLoading={ordersAnalyticsQuery.isLoading}
              isError={ordersAnalyticsQuery.isError}
            />
            <Card>
              <CardHeader className="pb-3">
                <CardTitle>{t('commerce.overview.extra.paymentMethodsTitle')}</CardTitle>
                <CardDescription>{t('commerce.overview.extra.paymentMethodsDesc')}</CardDescription>
              </CardHeader>
              <CardContent>
                {ordersAnalyticsQuery.isLoading ? (
                  <LoadingRows rows={3} />
                ) : ordersAnalyticsQuery.isError ? (
                  <InlineBanner tone="error" message={t('commerce.overview.extra.paymentMethodsError')} />
                ) : (ordersAnalyticsQuery.data?.by_payment_method ?? []).length === 0 ? (
                  <EmptyState
                    title={t('commerce.overview.extra.noPaymentsYet')}
                    description={t('commerce.overview.extra.noPaymentsDesc')}
                  />
                ) : (
                  <div className="space-y-3">
                    {(ordersAnalyticsQuery.data?.by_payment_method ?? []).map((pm) => (
                      <div key={pm.payment_method} className="flex items-center justify-between border-b border-border pb-2 last:border-0">
                        <div>
                          <div className="text-sm font-medium uppercase"><bdi dir="ltr">{pm.payment_method}</bdi></div>
                          <div className="text-xs text-muted-foreground tabular-nums">
                            {t('commerce.overview.extra.methodOrdersCount', { count: pm.count })}
                          </div>
                        </div>
                        <div className="text-sm font-semibold tabular-nums">
                          {formatMoney(pm.amount, currency)}
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </CardContent>
            </Card>
          </div>

          {/* Lower Sections: Top Products & Recent Activity */}
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
            <Card className="lg:col-span-2">
              <CardHeader className="flex flex-row items-center justify-between gap-2 pb-3">
                <div>
                  <CardTitle>{t('commerce.overview.topProductsTitle')}</CardTitle>
                  <CardDescription>{t('commerce.overview.topProductsDesc')}</CardDescription>
                </div>
                <div className="flex items-center gap-1.5">
                  <Button
                    type="button"
                    size="sm"
                    variant={productSort === 'revenue' ? 'default' : 'outline'}
                    onClick={() => setProductSort('revenue')}
                  >
                    {t('commerce.overview.revenueTab')}
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant={productSort === 'units' ? 'default' : 'outline'}
                    onClick={() => setProductSort('units')}
                  >
                    {t('commerce.overview.unitsTab')}
                  </Button>
                </div>
              </CardHeader>
              <CardContent>
                {productsQuery.isLoading ? (
                  <LoadingRows rows={5} />
                ) : productsQuery.isError ? (
                  <InlineBanner tone="error" message={t('commerce.overview.extra.topProductsError')} />
                ) : (productsQuery.data?.items ?? []).length === 0 ? (
                  <EmptyState
                    title={t('commerce.overview.extra.noSalesWindow')}
                    description={t('commerce.overview.extra.noSalesWindowDesc')}
                  />
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t('commerce.overview.extra.colProduct')}</TableHead>
                        <TableHead>{t('commerce.overview.extra.colSku')}</TableHead>
                        <TableHead className="text-end">{t('commerce.overview.extra.colUnits')}</TableHead>
                        <TableHead className="text-end">{t('commerce.overview.extra.colOrders')}</TableHead>
                        <TableHead className="text-end">{t('commerce.overview.extra.colNetSales')}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {(productsQuery.data?.items ?? []).map((item, idx) => (
                        <TableRow key={`${item.product_id ?? 'deleted'}-${item.sku}-${idx}`}>
                          <TableCell>
                            <div className="font-medium text-sm">{item.product_name}</div>
                            {item.product_deleted && (
                              <Badge variant="outline" className="mt-1 text-[10px]">{t('commerce.overview.extra.deletedBadge')}</Badge>
                            )}
                            {!item.product_deleted && item.product_archived && (
                              <Badge variant="secondary" className="mt-1 text-[10px]">{t('commerce.overview.extra.archivedBadge')}</Badge>
                            )}
                          </TableCell>
                          <TableCell className="font-mono text-xs text-muted-foreground"><bdi dir="ltr">{item.sku}</bdi></TableCell>
                          <TableCell className="text-end tabular-nums">{item.units_sold}</TableCell>
                          <TableCell className="text-end tabular-nums">{item.order_count}</TableCell>
                          <TableCell className="text-end font-medium tabular-nums">
                            {formatMoney(item.net_item_sales, currency)}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="pb-3">
                <CardTitle>{t('commerce.overview.recentActivityTitle')}</CardTitle>
                <CardDescription>{t('commerce.overview.recentActivityDesc')}</CardDescription>
              </CardHeader>
              <CardContent>
                {activityQuery.isLoading ? (
                  <LoadingRows rows={5} />
                ) : activityQuery.isError ? (
                  <InlineBanner tone="error" message={t('commerce.overview.extra.recentActivityError')} />
                ) : (activityQuery.data?.items ?? []).length === 0 ? (
                  <EmptyState
                    title={t('commerce.overview.extra.noRecentActivity')}
                    description={t('commerce.overview.extra.noRecentActivityDesc')}
                  />
                ) : (
                  <ul className="space-y-3">
                    {(activityQuery.data?.items ?? []).map((ev) => (
                      <li key={`${ev.kind}-${ev.id}`} className="border-b border-border pb-2.5 last:border-0 text-xs space-y-0.5">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-medium text-foreground truncate">{ev.title}</span>
                          <Badge
                            variant={ev.kind === 'out_of_stock' ? 'destructive' : ev.kind === 'low_stock' ? 'outline' : 'secondary'}
                            className="shrink-0 text-[10px]"
                          >
                            {ev.kind.replace(/_/g, ' ')}
                          </Badge>
                        </div>
                        <div className="text-muted-foreground truncate">{ev.detail}</div>
                        <div className="text-[11px] text-muted-foreground tabular-nums">
                          {formatDateTime(ev.created_at, tz)}
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
              </CardContent>
            </Card>
          </div>

          {/* Store-wide Low-Stock & Out-of-Stock Alerts */}
          <Card>
            <CardHeader className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 pb-3">
              <div>
                <CardTitle>{t('commerce.overview.lowStockAlertsTitle')}</CardTitle>
                <CardDescription>
                  {t('commerce.overview.extra.lowStockThresholdDesc', { threshold: lowStockThreshold })}
                </CardDescription>
              </div>
              <div className="flex items-center gap-1.5">
                {(['all', 'out_of_stock', 'low_stock'] as const).map((f) => (
                  <Button
                    key={f}
                    type="button"
                    size="sm"
                    variant={inventoryFilter === f ? 'default' : 'outline'}
                    onClick={() => {
                      setInventoryFilter(f);
                      setInventoryPage(1);
                    }}
                  >
                    {f === 'all' ? t('commerce.overview.allAlerts') : f === 'out_of_stock' ? t('commerce.overview.outOfStockFilter') : t('commerce.overview.lowStockFilter')}
                  </Button>
                ))}
              </div>
            </CardHeader>
            <CardContent className="space-y-4">
              {inventoryQuery.isLoading ? (
                <LoadingRows rows={4} />
              ) : inventoryQuery.isError ? (
                <InlineBanner tone="error" message={t('commerce.overview.extra.inventoryAlertsError')} />
              ) : (inventoryQuery.data?.items ?? []).length === 0 ? (
                <EmptyState
                  title={t('commerce.overview.extra.stockHealthyTitle')}
                  description={t('commerce.overview.extra.stockHealthyDesc')}
                />
              ) : (
                <>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t('commerce.overview.extra.colProductVariant')}</TableHead>
                        <TableHead>{t('commerce.overview.extra.colSku')}</TableHead>
                        <TableHead>{t('commerce.overview.extra.colState')}</TableHead>
                        <TableHead className="text-end">{t('commerce.overview.extra.colStock')}</TableHead>
                        <TableHead className="text-end">{t('commerce.overview.extra.colReserved')}</TableHead>
                        <TableHead className="text-end">{t('commerce.overview.extra.colAvailable')}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {(inventoryQuery.data?.items ?? []).map((item) => (
                        <TableRow key={item.inventory_item_id}>
                          <TableCell>
                            <Link
                              to="/stores/$storeId/products/$productId"
                              params={{ storeId: store.id, productId: item.product_id }}
                              className="font-medium text-primary hover:underline text-sm"
                            >
                              {item.product_name}
                            </Link>
                            {item.variant_options && (
                              <div className="text-xs text-muted-foreground">{item.variant_options}</div>
                            )}
                          </TableCell>
                          <TableCell className="font-mono text-xs text-muted-foreground"><bdi dir="ltr">{item.sku}</bdi></TableCell>
                          <TableCell>
                            <Badge variant={item.stock_state === 'out_of_stock' ? 'destructive' : 'outline'}>
                              {item.stock_state === 'out_of_stock'
                                ? t('commerce.overview.extra.outOfStockBadge')
                                : t('commerce.overview.extra.lowStockBadge')}
                            </Badge>
                          </TableCell>
                          <TableCell className="text-end tabular-nums">{item.stock_quantity}</TableCell>
                          <TableCell className="text-end tabular-nums text-muted-foreground">{item.reserved_quantity}</TableCell>
                          <TableCell className="text-end font-semibold tabular-nums">{item.available_quantity}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>

                  {invTotalPages > 1 && (
                    <div className="flex items-center justify-between text-xs text-muted-foreground pt-2">
                      <span className="tabular-nums">
                        {t('commerce.overview.extra.alertsPageOf', {
                          page: inventoryPage,
                          totalPages: invTotalPages,
                          total: invTotal,
                        })}
                      </span>
                      <div className="flex gap-2">
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          disabled={inventoryPage <= 1}
                          onClick={() => setInventoryPage((p) => Math.max(1, p - 1))}
                        >
                          {t('common.actions.previous')}
                        </Button>
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          disabled={inventoryPage >= invTotalPages}
                          onClick={() => setInventoryPage((p) => Math.min(invTotalPages, p + 1))}
                        >
                          {t('common.actions.next')}
                        </Button>
                      </div>
                    </div>
                  )}
                </>
              )}
            </CardContent>
          </Card>
        </>
      )}

      {/* Recent Orders (accessible to staff & owner/admin) */}
          <Card>
            <CardHeader className="flex flex-row items-center justify-between">
              <div>
                <CardTitle>{t('commerce.overview.recentOrdersTitle')}</CardTitle>
                <CardDescription>{t('commerce.overview.recentOrdersSubtitle', { store: store.name })}</CardDescription>
              </div>
              <Button asChild variant="outline" size="sm">
                <Link to="/stores/$storeId/orders" params={{ storeId: store.id }}>
                  {t('commerce.overview.allOrders')}
                </Link>
              </Button>
            </CardHeader>
            <CardContent>
              {recentOrdersQuery.isLoading ? (
                <LoadingRows rows={4} />
              ) : recentOrdersQuery.isError ? (
                <InlineBanner tone="error" message={t('commerce.overview.alerts.loadError')} />
              ) : orders.length === 0 ? (
                <EmptyState
                  title={t('commerce.overview.noOrdersYet')}
                  description={t('commerce.overview.noOrdersDesc')}
                />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('commerce.overview.extra.colOrder')}</TableHead>
                  <TableHead>{t('commerce.overview.extra.colCustomer')}</TableHead>
                  <TableHead>{t('commerce.overview.extra.colOrderStatus')}</TableHead>
                  <TableHead>{t('commerce.overview.extra.colPayment')}</TableHead>
                  <TableHead>{t('commerce.overview.extra.colFulfillment')}</TableHead>
                  <TableHead className="text-end">{t('commerce.overview.extra.colTotal')}</TableHead>
                  <TableHead className="text-end">{t('commerce.overview.extra.colPlaced')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {orders.map((ord) => (
                  <TableRow key={ord.id}>
                    <TableCell className="font-mono text-xs font-medium">
                      <Link
                        to="/stores/$storeId/orders/$orderId"
                        params={{ storeId: store.id, orderId: ord.id }}
                        className="text-primary hover:underline"
                      >
                        <bdi dir="ltr">{ord.order_number}</bdi>
                      </Link>
                    </TableCell>
                    <TableCell>
                      <div className="text-sm font-medium">{ord.customer_name}</div>
                      <div className="text-xs text-muted-foreground"><bdi dir="ltr">{ord.customer_email}</bdi></div>
                    </TableCell>
                    <TableCell>
                      <Badge variant={ord.order_status === 'cancelled' ? 'destructive' : 'secondary'}>
                        {t(`commerce.orders.statuses.${ord.order_status}`) !== `commerce.orders.statuses.${ord.order_status}`
                          ? t(`commerce.orders.statuses.${ord.order_status}`)
                          : ord.order_status}
                      </Badge>
                    </TableCell>
                    <TableCell>
                      <Badge variant={ord.payment_status === 'paid' ? 'success' : 'outline'}>
                        {t(`commerce.orders.statuses.${ord.payment_status}`) !== `commerce.orders.statuses.${ord.payment_status}`
                          ? t(`commerce.orders.statuses.${ord.payment_status}`)
                          : ord.payment_status}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">
                      {t(`commerce.orders.statuses.${ord.fulfillment_status}`) !== `commerce.orders.statuses.${ord.fulfillment_status}`
                        ? t(`commerce.orders.statuses.${ord.fulfillment_status}`)
                        : ord.fulfillment_status}
                    </TableCell>
                    <TableCell className="text-end font-medium tabular-nums">
                      {formatMoney(ord.grand_total, ord.currency_code)}
                    </TableCell>
                    <TableCell className="text-end text-xs text-muted-foreground tabular-nums">
                      {formatDateTime(ord.created_at, tz)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      {canManage && overviewQuery.data?.metric_cohort_note && (
        <p className="text-[11px] text-muted-foreground leading-relaxed">
          {overviewQuery.data.metric_cohort_note} {t('commerce.overview.extra.privacyTrackingNote')}
        </p>
      )}
    </div>
  );
}
