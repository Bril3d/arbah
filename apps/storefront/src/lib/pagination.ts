export interface PaginationQueryParams {
  q?: string;
  category?: string;
  sort?: string;
  min_price?: string;
  max_price?: string;
}

export interface PaginationSummary {
  currentPage: number;
  limit: number;
  total: number;
  totalPages: number;
  startItem: number;
  endItem: number;
  hasPrev: boolean;
  hasNext: boolean;
  isOutOfRange: boolean;
}

export type PageWindowEntry = number | 'ellipsis';

export const DEFAULT_CATALOG_PAGE_SIZE = 12;

export function parseCatalogPageParam(raw: string | null | undefined): number {
  const trimmed = (raw ?? '').trim();
  if (!/^\d+$/.test(trimmed)) return 1;
  const parsed = Number.parseInt(trimmed, 10);
  if (!Number.isSafeInteger(parsed) || parsed < 1) return 1;
  return parsed;
}

export function buildPaginationSummary(input: {
  page: number;
  limit: number;
  total: number;
}): PaginationSummary {
  const safeLimit = Math.max(1, Math.trunc(input.limit || DEFAULT_CATALOG_PAGE_SIZE));
  const safeTotal = Math.max(0, Math.trunc(input.total || 0));
  const totalPages = Math.max(1, Math.ceil(safeTotal / safeLimit));
  const requestedPage = Math.max(1, Math.trunc(input.page || 1));
  const isOutOfRange = safeTotal > 0 && requestedPage > totalPages;
  const currentPage = requestedPage;
  const startItem = safeTotal === 0 || isOutOfRange ? 0 : (currentPage - 1) * safeLimit + 1;
  const endItem = safeTotal === 0 || isOutOfRange ? 0 : Math.min(safeTotal, currentPage * safeLimit);

  return {
    currentPage,
    limit: safeLimit,
    total: safeTotal,
    totalPages,
    startItem,
    endItem,
    hasPrev: !isOutOfRange && currentPage > 1,
    hasNext: !isOutOfRange && currentPage < totalPages,
    isOutOfRange,
  };
}

/**
 * Produces a compact ordered page number sequence with ellipsis markers for larger catalogs.
 */
export function buildPageWindow(currentPage: number, totalPages: number): PageWindowEntry[] {
  const total = Math.max(1, Math.trunc(totalPages));
  const current = Math.min(total, Math.max(1, Math.trunc(currentPage)));

  if (total <= 7) {
    return Array.from({ length: total }, (_, idx) => idx + 1);
  }

  const pages = new Set<number>([1, total, current, current - 1, current + 1]);
  if (current <= 3) {
    pages.add(2);
    pages.add(3);
    pages.add(4);
  }
  if (current >= total - 2) {
    pages.add(total - 1);
    pages.add(total - 2);
    pages.add(total - 3);
  }

  const sorted = Array.from(pages)
    .filter((p) => p >= 1 && p <= total)
    .sort((a, b) => a - b);

  const out: PageWindowEntry[] = [];
  for (let i = 0; i < sorted.length; i++) {
    const p = sorted[i]!;
    if (i > 0 && p - sorted[i - 1]! > 1) {
      out.push('ellipsis');
    }
    out.push(p);
  }
  return out;
}

/**
 * Builds a deterministic catalog pagination URL preserving active search, category, sort, and price filters.
 * Omits `page` for page 1 so canonical URLs stay clean.
 */
export function buildPageHref(
  basePath: string,
  params: PaginationQueryParams,
  targetPage: number,
): string {
  const qs = new URLSearchParams();
  if (params.q?.trim()) qs.set('q', params.q.trim());
  if (params.category?.trim() && basePath === '/products') qs.set('category', params.category.trim());
  if (params.sort?.trim() && params.sort.trim() !== 'newest') qs.set('sort', params.sort.trim());
  if (params.min_price?.trim()) qs.set('min_price', params.min_price.trim());
  if (params.max_price?.trim()) qs.set('max_price', params.max_price.trim());
  if (targetPage > 1) qs.set('page', String(Math.trunc(targetPage)));
  const str = qs.toString();
  return str ? `${basePath}?${str}` : basePath;
}
