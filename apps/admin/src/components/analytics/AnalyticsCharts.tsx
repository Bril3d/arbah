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
import { formatMoney } from '@/lib/format';
import type {
  AnalyticsGranularity,
  CashFlowPoint,
  OrderTrendPoint,
  RevenuePoint,
  StatusBucket,
} from '@/lib/analytics-types';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { EmptyState, InlineBanner, LoadingRows } from '@/components/shared/ui-states';

function formatBucketLabel(iso: string, tz: string, granularity: AnalyticsGranularity): string {
  try {
    const d = new Date(iso);
    if (granularity === 'hour') {
      return new Intl.DateTimeFormat('en-US', {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
        timeZone: tz || 'UTC',
      }).format(d);
    }
    if (granularity === 'month') {
      return new Intl.DateTimeFormat('en-US', {
        month: 'short',
        year: '2-digit',
        timeZone: tz || 'UTC',
      }).format(d);
    }
    return new Intl.DateTimeFormat('en-US', {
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
  const chartData = points.map((p) => ({
    label: formatBucketLabel(p.bucket_start, timeZone, granularity),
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
        <CardTitle>Revenue trend</CardTitle>
        <CardDescription>
          Gross sales vs collected cash vs unpaid COD awaiting collection ({currency})
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <LoadingRows rows={6} />
        ) : isError ? (
          <InlineBanner tone="error" message="Unable to load revenue time series." />
        ) : !hasAnySales ? (
          <div className="space-y-2 py-8 text-center">
            <EmptyState
              title="No revenue in this period"
              description="Zero-filled intervals are ready; orders placed in this window will plot here automatically."
            />
            <button type="button" onClick={onRetry} className="text-xs underline text-muted-foreground hover:text-foreground">
              Refresh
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
                      grossSales: 'Gross sales',
                      collectedRevenue: 'Collected revenue',
                      pendingCOD: 'Pending COD',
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
            <span className="h-2.5 w-2.5 rounded-full bg-slate-900" /> Gross sales
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-emerald-600" /> Collected revenue
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-amber-600" /> Pending COD (uncollected)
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
  const chartData = trends.map((t) => ({
    label: formatBucketLabel(t.bucket_start, timeZone, granularity),
    confirmed: t.confirmed_orders,
    pending: t.pending_orders,
    cancelled: t.cancelled_orders,
  }));
  const hasAny = chartData.some((d) => d.confirmed > 0 || d.pending > 0 || d.cancelled > 0);

  return (
    <Card>
      <CardHeader className="pb-2">
        <CardTitle>Order trend</CardTitle>
        <CardDescription>Confirmed, pending, and cancelled counts per bucket</CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <LoadingRows rows={6} />
        ) : isError ? (
          <InlineBanner tone="error" message="Unable to load order trend." />
        ) : !hasAny ? (
          <EmptyState title="No orders in range" description="Order counts appear here once placed." />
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
                <Bar dataKey="confirmed" stackId="a" name="Confirmed" fill="#0f172a" />
                <Bar dataKey="pending" stackId="a" name="Pending" fill="#d97706" />
                <Bar dataKey="cancelled" stackId="a" name="Cancelled" fill="#e11d48" />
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
  const chartData = points.map((p) => ({
    label: formatBucketLabel(p.bucket_start, timeZone, granularity),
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
        <CardTitle>Cash-flow trend (by transaction date)</CardTitle>
        <CardDescription>
          Actual collections, refunds, reversals, fees, and net cash retained by occurred_at ({currency})
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <LoadingRows rows={6} />
        ) : isError ? (
          <InlineBanner tone="error" message="Unable to load cash-flow time series." />
        ) : !hasAny ? (
          <EmptyState
            title="No ledger transactions in this period"
            description="Only recorded immutable ledger transactions appear here. Pre-ledger payments are not assigned fabricated dates."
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
                      collections: 'Collected',
                      refunds: 'Refunded',
                      reversals: 'Reversed',
                      fees: 'Fees',
                      netCash: 'Net cash retained',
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
            <span className="h-2.5 w-2.5 rounded-full bg-emerald-600" /> Collected
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-rose-600" /> Refunded
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-slate-900" /> Net cash retained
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
          <InlineBanner tone="error" message="Unable to load status breakdown." />
        ) : (
          <div className="space-y-3">
            {buckets.map((b) => {
              const pct = total > 0 ? Math.round((b.count / total) * 100) : 0;
              return (
                <div key={b.status} className="space-y-1">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-medium capitalize text-foreground">
                      {b.status.replace(/_/g, ' ')}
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
