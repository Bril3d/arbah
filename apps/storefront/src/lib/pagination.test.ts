import { describe, expect, it } from 'vitest';
import {
  buildPageHref,
  buildPageWindow,
  buildPaginationSummary,
  parseCatalogPageParam,
} from './pagination';

describe('catalog pagination helpers', () => {
  it('computes accurate ranges, totals, and out-of-range states for 44 items at 12/page', () => {
    const p1 = buildPaginationSummary({ page: 1, limit: 12, total: 44 });
    expect(p1).toMatchObject({
      currentPage: 1,
      totalPages: 4,
      startItem: 1,
      endItem: 12,
      hasPrev: false,
      hasNext: true,
      isOutOfRange: false,
    });

    const p4 = buildPaginationSummary({ page: 4, limit: 12, total: 44 });
    expect(p4).toMatchObject({
      currentPage: 4,
      totalPages: 4,
      startItem: 37,
      endItem: 44,
      hasPrev: true,
      hasNext: false,
      isOutOfRange: false,
    });

    const p9 = buildPaginationSummary({ page: 9, limit: 12, total: 44 });
    expect(p9.isOutOfRange).toBe(true);
    expect(p9.hasPrev).toBe(false);
    expect(p9.hasNext).toBe(false);

    const empty = buildPaginationSummary({ page: 1, limit: 12, total: 0 });
    expect(empty.startItem).toBe(0);
    expect(empty.endItem).toBe(0);
    expect(empty.isOutOfRange).toBe(false);
  });

  it('builds compact page windows with ellipses for large catalogs', () => {
    expect(buildPageWindow(1, 4)).toEqual([1, 2, 3, 4]);
    expect(buildPageWindow(1, 10)).toEqual([1, 2, 3, 4, 'ellipsis', 10]);
    expect(buildPageWindow(5, 10)).toEqual([1, 'ellipsis', 4, 5, 6, 'ellipsis', 10]);
    expect(buildPageWindow(10, 10)).toEqual([1, 'ellipsis', 7, 8, 9, 10]);
  });

  it('sanitizes invalid page query values cleanly', () => {
    expect(parseCatalogPageParam(null)).toBe(1);
    expect(parseCatalogPageParam('')).toBe(1);
    expect(parseCatalogPageParam('0')).toBe(1);
    expect(parseCatalogPageParam('-3')).toBe(1);
    expect(parseCatalogPageParam('abc')).toBe(1);
    expect(parseCatalogPageParam('2.5')).toBe(1);
    expect(parseCatalogPageParam('3')).toBe(3);
  });

  it('preserves active search, category, sort, and price filters across page links and omits page=1', () => {
    const params = {
      q: 'brake',
      category: 'brakes-components',
      sort: 'price_asc',
      min_price: '50',
      max_price: '500',
    };
    const p1 = buildPageHref('/products', params, 1);
    expect(p1).toBe('/products?q=brake&category=brakes-components&sort=price_asc&min_price=50&max_price=500');
    expect(p1).not.toContain('page=');

    const p2 = buildPageHref('/products', params, 2);
    expect(p2).toBe('/products?q=brake&category=brakes-components&sort=price_asc&min_price=50&max_price=500&page=2');

    // On category routes, category lives in path rather than duplicate query param
    const catP2 = buildPageHref('/categories/helmets', { sort: 'newest', q: 'shark' }, 2);
    expect(catP2).toBe('/categories/helmets?q=shark&page=2');
  });
});
