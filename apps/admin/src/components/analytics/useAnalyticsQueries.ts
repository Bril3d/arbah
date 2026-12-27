import { useQuery } from '@tanstack/react-query';
import { adminApi } from '@/lib/admin-api';
import type { AnalyticsGranularity } from '@/lib/analytics-types';

const ANALYTICS_STALE_MS = 30_000;

export function useAnalyticsOverview(
  storeId: string,
  enabled: boolean,
  params: { from: string; to: string; compare: boolean; lowStockThreshold?: number },
) {
  return useQuery({
    queryKey: [
      'store',
      storeId,
      'analytics',
      'overview',
      {
        from: params.from,
        to: params.to,
        compare: params.compare,
        lowStockThreshold: params.lowStockThreshold ?? 5,
      },
    ],
    queryFn: () =>
      adminApi.getAnalyticsOverview(storeId, {
        from: params.from || undefined,
        to: params.to || undefined,
        compare: params.compare,
        low_stock_threshold: params.lowStockThreshold ?? 5,
      }),
    enabled: enabled && Boolean(storeId),
    staleTime: ANALYTICS_STALE_MS,
  });
}

export function useAnalyticsRevenue(
  storeId: string,
  enabled: boolean,
  params: { from: string; to: string; granularity: AnalyticsGranularity },
) {
  return useQuery({
    queryKey: [
      'store',
      storeId,
      'analytics',
      'revenue',
      { from: params.from, to: params.to, granularity: params.granularity },
    ],
    queryFn: () =>
      adminApi.getAnalyticsRevenue(storeId, {
        from: params.from || undefined,
        to: params.to || undefined,
        granularity: params.granularity,
      }),
    enabled: enabled && Boolean(storeId),
    staleTime: ANALYTICS_STALE_MS,
  });
}

export function useAnalyticsCashFlow(
  storeId: string,
  enabled: boolean,
  params: { from: string; to: string; granularity: 'day' | 'week' | 'month' },
) {
  return useQuery({
    queryKey: [
      'store',
      storeId,
      'analytics',
      'cash-flow',
      { from: params.from, to: params.to, granularity: params.granularity },
    ],
    queryFn: () =>
      adminApi.getAnalyticsCashFlow(storeId, {
        from: params.from || undefined,
        to: params.to || undefined,
        granularity: params.granularity,
      }),
    enabled: enabled && Boolean(storeId),
    staleTime: ANALYTICS_STALE_MS,
  });
}

export function useAnalyticsOrders(
  storeId: string,
  enabled: boolean,
  params: { from: string; to: string; granularity: AnalyticsGranularity },
) {
  return useQuery({
    queryKey: [
      'store',
      storeId,
      'analytics',
      'orders',
      { from: params.from, to: params.to, granularity: params.granularity },
    ],
    queryFn: () =>
      adminApi.getAnalyticsOrders(storeId, {
        from: params.from || undefined,
        to: params.to || undefined,
        granularity: params.granularity,
      }),
    enabled: enabled && Boolean(storeId),
    staleTime: ANALYTICS_STALE_MS,
  });
}

export function useAnalyticsProducts(
  storeId: string,
  enabled: boolean,
  params: { from: string; to: string; sort: 'revenue' | 'units'; page?: number; limit?: number },
) {
  return useQuery({
    queryKey: [
      'store',
      storeId,
      'analytics',
      'products',
      {
        from: params.from,
        to: params.to,
        sort: params.sort,
        page: params.page ?? 1,
        limit: params.limit ?? 5,
      },
    ],
    queryFn: () =>
      adminApi.getAnalyticsProducts(storeId, {
        from: params.from || undefined,
        to: params.to || undefined,
        sort: params.sort,
        page: params.page ?? 1,
        limit: params.limit ?? 5,
      }),
    enabled: enabled && Boolean(storeId),
    staleTime: ANALYTICS_STALE_MS,
  });
}

export function useAnalyticsInventory(
  storeId: string,
  enabled: boolean,
  params: {
    lowStockThreshold?: number;
    filter?: 'all' | 'low_stock' | 'out_of_stock';
    page?: number;
    limit?: number;
  },
) {
  return useQuery({
    queryKey: [
      'store',
      storeId,
      'analytics',
      'inventory',
      {
        lowStockThreshold: params.lowStockThreshold ?? 5,
        filter: params.filter ?? 'all',
        page: params.page ?? 1,
        limit: params.limit ?? 10,
      },
    ],
    queryFn: () =>
      adminApi.getAnalyticsInventory(storeId, {
        low_stock_threshold: params.lowStockThreshold ?? 5,
        filter: params.filter ?? 'all',
        page: params.page ?? 1,
        limit: params.limit ?? 10,
      }),
    enabled: enabled && Boolean(storeId),
    staleTime: ANALYTICS_STALE_MS,
  });
}

export function useAnalyticsRecentActivity(
  storeId: string,
  enabled: boolean,
  params: { lowStockThreshold?: number; limit?: number } = {},
) {
  return useQuery({
    queryKey: [
      'store',
      storeId,
      'analytics',
      'recent-activity',
      { lowStockThreshold: params.lowStockThreshold ?? 5, limit: params.limit ?? 10 },
    ],
    queryFn: () =>
      adminApi.getAnalyticsRecentActivity(storeId, {
        low_stock_threshold: params.lowStockThreshold ?? 5,
        limit: params.limit ?? 10,
      }),
    enabled: enabled && Boolean(storeId),
    staleTime: ANALYTICS_STALE_MS,
  });
}
