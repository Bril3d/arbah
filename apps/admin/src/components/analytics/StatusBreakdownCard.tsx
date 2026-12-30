import { useI18n } from '@/i18n';
import type { StatusBucket } from '@/lib/analytics-types';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { InlineBanner, LoadingRows } from '@/components/shared/ui-states';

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
