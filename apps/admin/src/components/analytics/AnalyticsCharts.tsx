import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { useI18n } from '@/i18n';
import { getLocaleBcp47, type SupportedLocale } from '@/i18n/config';
import type {
  AnalyticsGranularity,
  CashFlowPoint,
  OrderTrendPoint,
  RevenuePoint,
  StatusBucket,
} from '@/lib/analytics-types';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { EmptyState, InlineBanner, LoadingRows } from '@/components/shared/ui-states';

function formatBucketLabel(
  iso: string,
  tz: string,
  granularity: AnalyticsGranularity,
  locale: SupportedLocale,
): string {
  const bcp47 = getLocaleBcp47(locale);
  try {
    const d = new Date(iso);
    if (granularity === 'hour') {
      return new Intl.DateTimeFormat(bcp47, {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
        timeZone: tz || 'UTC',
      }).format(d);
    }
    if (granularity === 'month') {
      return new Intl.DateTimeFormat(bcp47, {
        month: 'short',
        year: '2-digit',
        timeZone: tz || 'UTC',
      }).format(d);
    }
    return new Intl.DateTimeFormat(bcp47, {
      month: 'short',
      day: 'numeric',
      timeZone: tz || 'UTC',
    }).format(d);
  } catch {
    return iso.slice(0, 10);
  }
}

export function RevenueTrendChart({
  points,
  currency,
  timeZone,
  granularity,
  isLoading,
  isError,
  onRetry,
}: {
  points: RevenuePoint[];
  currency: string;
  timeZone: string;
  granularity: AnalyticsGranularity;
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
}) {
  const { t, locale, formatMoney } = useI18n();
  const chartData = points.map((p) => ({
    label: formatBucketLabel(p.bucket_start, timeZone, granularity, locale),
    grossSales: Number(p.gross_sales),
    collectedRevenue: Number(p.collected_revenue),
    pendingCOD: Number(p.pending_cod_amount),
    rawGross: p.gross_sales,
    rawCollected: p.collected_revenue,
    rawPendingCOD: p.pending_cod_amount,
    orderCount: p.order_count,
  }));

  const hasAnySales = chartData.some((d) => d.grossSales > 0 || d.collectedRevenue > 0 || d.pendingCOD > 0);

  return (
    <Card className="lg:col-span-2">
      <CardHeader className="pb-2">
        <CardTitle>{t('commerce.overview.chartsExtended.revenueTrendTitle')}</CardTitle>
        <CardDescription>
          {t('commerce.overview.chartsExtended.revenueTrendDesc', { currency })}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <LoadingRows rows={6} />
        ) : isError ? (
          <InlineBanner tone="error" message={t('commerce.overview.chartsExtended.revenueLoadError')} />
        ) : !hasAnySales ? (
          <div className="space-y-2 py-8 text-center">
            <EmptyState
              title={t('commerce.overview.chartsExtended.noRevenueTitle')}
              description={t('commerce.overview.chartsExtended.noRevenueDesc')}
            />
            <button type="button" onClick={onRetry} className="text-xs underline text-muted-foreground hover:text-foreground">
              {t('common.actions.refresh')}
            </button>
          </div>
        ) : (
          <div className="h-[280px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={chartData} margin={{ top: 10, right: 12, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="hsl(var(--border))" vertical={false} />
                <XAxis
                  dataKey="label"
                  tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }}
                  tickLine={false}
                  axisLine={false}
                  minTickGap={24}
                />
                <YAxis
                  domain={[0, 'auto']}
                  tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }}
                  tickLine={false}
                  axisLine={false}
                  width={56}
                />
                <Tooltip
                  formatter={(value, name) => {
                    const labelMap: Record<string, string> = {
                      grossSales: t('commerce.overview.chartsExtended.grossSales'),
                      collectedRevenue: t('commerce.overview.chartsExtended.collectedRevenue'),
                      pendingCOD: t('commerce.overview.chartsExtended.pendingCodShort'),
                    };
                    const key = String(name ?? '');
                    return [formatMoney(String(value ?? '0'), currency), labelMap[key] ?? key];
                  }}
                  contentStyle={{
                    borderRadius: 6,
                    border: '1px solid hsl(var(--border))',
                    backgroundColor: 'hsl(var(--card))',
                    fontSize: 12,
                  }}
                />
                <Area
                  type="linear"
                  dataKey="grossSales"
                  stroke="#0f172a"
                  strokeWidth={2}
                  fill="#0f172a"
                  fillOpacity={0.08}
                />
                <Area
                  type="linear"
                  dataKey="collectedRevenue"
                  stroke="#059669"
                  strokeWidth={2}
                  fill="#059669"
                  fillOpacity={0.14}
                />
                <Area
                  type="linear"
                  dataKey="pendingCOD"
                  stroke="#d97706"
                  strokeWidth={1.75}
                  fill="#d97706"
                  fillOpacity={0.1}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        )}
        <div className="mt-3 flex flex-wrap gap-4 text-xs text-muted-foreground">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-slate-900" /> {t('commerce.overview.chartsExtended.grossSales')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-emerald-600" /> {t('commerce.overview.chartsExtended.collectedRevenue')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-amber-600" /> {t('commerce.overview.chartsExtended.pendingCodLegend')}
          </span>
        </div>
      </CardContent>
    </Card>
  );
}

export function OrderTrendChart({
  trends,
  timeZone,
  granularity,
  isLoading,
  isError,
}: {
  trends: OrderTrendPoint[];
  timeZone: string;
  granularity: AnalyticsGranularity;
  isLoading: boolean;
  isError: boolean;
}) {
  const { t, locale } = useI18n();
  const chartData = trends.map((p) => ({
    label: formatBucketLabel(p.bucket_start, timeZone, granularity, locale),
    confirmed: p.confirmed_orders,
    pending: p.pending_orders,
    cancelled: p.cancelled_orders,
  }));
  const hasAny = chartData.some((d) => d.confirmed > 0 || d.pending > 0 || d.cancelled > 0);

  return (
    <Card>
      <CardHeader className="pb-2">
        <CardTitle>{t('commerce.overview.chartsExtended.orderTrendTitle')}</CardTitle>
        <CardDescription>{t('commerce.overview.chartsExtended.orderTrendDesc')}</CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <LoadingRows rows={6} />
        ) : isError ? (
          <InlineBanner tone="error" message={t('commerce.overview.chartsExtended.orderLoadError')} />
        ) : !hasAny ? (
          <EmptyState title={t('commerce.overview.chartsExtended.noOrdersTitle')} description={t('commerce.overview.chartsExtended.noOrdersDesc')} />
        ) : (
          <div className="h-[280px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={chartData} margin={{ top: 10, right: 8, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="hsl(var(--border))" vertical={false} />
                <XAxis
                  dataKey="label"
                  tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }}
                  tickLine={false}
                  axisLine={false}
                  minTickGap={24}
                />
                <YAxis
                  allowDecimals={false}
                  tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }}
                  tickLine={false}
                  axisLine={false}
                  width={32}
                />
                <Tooltip
                  contentStyle={{
                    borderRadius: 6,
                    border: '1px solid hsl(var(--border))',
                    backgroundColor: 'hsl(var(--card))',
                    fontSize: 12,
                  }}
                />
                <Bar dataKey="confirmed" stackId="a" name={t('commerce.overview.chartsExtended.confirmed')} fill="#0f172a" />
                <Bar dataKey="pending" stackId="a" name={t('commerce.overview.chartsExtended.pending')} fill="#d97706" />
                <Bar dataKey="cancelled" stackId="a" name={t('commerce.overview.chartsExtended.cancelled')} fill="#e11d48" />
              </BarChart>
            </ResponsiveContainer>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

export function CashFlowTrendChart({
  points,
  currency,
  timeZone,
  granularity,
  isLoading,
  isError,
}: {
  points: CashFlowPoint[];
  currency: string;
  timeZone: string;
  granularity: 'day' | 'week' | 'month';
  isLoading: boolean;
  isError: boolean;
}) {
  const { t, locale, formatMoney } = useI18n();
  const chartData = points.map((p) => ({
    label: formatBucketLabel(p.bucket_start, timeZone, granularity, locale),
    collections: Number(p.collections),
    refunds: Number(p.refunds),
    reversals: Number(p.reversals),
    fees: Number(p.fees),
    netCash: Number(p.net_cash_retained),
  }));
  const hasAny = chartData.some(
    (d) => d.collections !== 0 || d.refunds !== 0 || d.reversals !== 0 || d.fees !== 0 || d.netCash !== 0,
  );

  return (
    <Card>
      <CardHeader className="pb-2">
        <CardTitle>{t('commerce.overview.chartsExtended.cashFlowTrendTitle')}</CardTitle>
        <CardDescription>
          {t('commerce.overview.chartsExtended.cashFlowTrendDesc', { currency })}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <LoadingRows rows={6} />
        ) : isError ? (
          <InlineBanner tone="error" message={t('commerce.overview.chartsExtended.cashFlowLoadError')} />
        ) : !hasAny ? (
          <EmptyState
            title={t('commerce.overview.chartsExtended.noLedgerTitle')}
            description={t('commerce.overview.chartsExtended.noLedgerDesc')}
          />
        ) : (
          <div className="h-[260px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={chartData} margin={{ top: 10, right: 12, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="hsl(var(--border))" vertical={false} />
                <XAxis
                  dataKey="label"
                  tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }}
                  tickLine={false}
                  axisLine={false}
                  minTickGap={24}
                />
                <YAxis
                  tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }}
                  tickLine={false}
                  axisLine={false}
                  width={56}
                />
                <Tooltip
                  formatter={(value, name) => {
                    const labelMap: Record<string, string> = {
                      collections: t('commerce.overview.chartsExtended.collected'),
                      refunds: t('commerce.overview.chartsExtended.refunded'),
                      reversals: t('commerce.overview.chartsExtended.reversed'),
                      fees: t('commerce.overview.chartsExtended.fees'),
                      netCash: t('commerce.overview.chartsExtended.netCashRetained'),
                    };
                    const key = String(name ?? '');
                    return [formatMoney(String(value ?? '0'), currency), labelMap[key] ?? key];
                  }}
                  contentStyle={{
                    borderRadius: 6,
                    border: '1px solid hsl(var(--border))',
                    backgroundColor: 'hsl(var(--card))',
                    fontSize: 12,
                  }}
                />
                <Area type="linear" dataKey="collections" stroke="#059669" strokeWidth={2} fill="#059669" fillOpacity={0.12} />
                <Area type="linear" dataKey="refunds" stroke="#e11d48" strokeWidth={1.75} fill="#e11d48" fillOpacity={0.08} />
                <Area type="linear" dataKey="netCash" stroke="#0f172a" strokeWidth={2} fill="#0f172a" fillOpacity={0.05} />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        )}
        <div className="mt-3 flex flex-wrap gap-4 text-xs text-muted-foreground">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-emerald-600" /> {t('commerce.overview.chartsExtended.collected')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-rose-600" /> {t('commerce.overview.chartsExtended.refunded')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-slate-900" /> {t('commerce.overview.chartsExtended.netCashRetained')}
          </span>
        </div>
      </CardContent>
    </Card>
  );
}

const STATUS_BAR_COLORS: Record<string, string> = {
  pending: 'bg-amber-500',
  confirmed: 'bg-sky-600',
  processing: 'bg-indigo-600',
  shipped: 'bg-blue-700',
  delivered: 'bg-emerald-600',
  cancelled: 'bg-rose-600',
  paid: 'bg-emerald-600',
  unpaid: 'bg-slate-400',
  failed: 'bg-rose-600',
  partially_refunded: 'bg-orange-500',
  refunded: 'bg-rose-700',
};

export function StatusBreakdownCard({
  title,
  description,
  buckets,
  currency,
  total,
  isLoading,
  isError,
}: {
  title: string;
  description: string;
  buckets: StatusBucket[];
  currency: string;
  total: number;
  isLoading: boolean;
  isError: boolean;
}) {
  const { t, formatMoney } = useI18n();
  return (
    <Card>
      <CardHeader className="pb-3">
        <CardTitle>{title}</CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <LoadingRows rows={5} />
        ) : isError ? (
          <InlineBanner tone="error" message={t('commerce.overview.chartsExtended.statusLoadError')} />
        ) : (
          <div className="space-y-3">
            {buckets.map((b) => {
              const pct = total > 0 ? Math.round((b.count / total) * 100) : 0;
              return (
                <div key={b.status} className="space-y-1">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-medium text-foreground">
                      {t(`commerce.orders.statuses.${b.status}`) !== `commerce.orders.statuses.${b.status}`
                        ? t(`commerce.orders.statuses.${b.status}`)
                        : b.status.replace(/_/g, ' ')}
                    </span>
                    <span className="tabular-nums text-muted-foreground">
                      {b.count} · {formatMoney(b.value, currency)} ({pct}%)
                    </span>
                  </div>
                  <div className="h-2 w-full rounded-full bg-muted overflow-hidden">
                    <div
                      className={`h-full rounded-full transition-all ${STATUS_BAR_COLORS[b.status] ?? 'bg-slate-600'}`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
