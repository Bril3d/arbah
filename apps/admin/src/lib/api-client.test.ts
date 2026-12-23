import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  apiRequest,
  clearMemoryCsrf,
  primeCsrfToken,
  setUnauthenticatedHandler,
} from './api-client';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('apiRequest security & CSRF behavior', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    clearMemoryCsrf();
    setUnauthenticatedHandler(null);
    document.cookie = 'arbah_csrf=; Max-Age=0; path=/';
    window.localStorage.clear();
    window.sessionStorage.clear();
  });

  it('sends credentials=include and X-Store-ID on scoped requests without touching web storage', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(jsonResponse({ orders: [] }));

    await apiRequest('/orders', { storeId: 'store-123' });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [, init] = fetchMock.mock.calls[0]!;
    expect(init?.credentials).toBe('include');
    expect((init?.headers as Record<string, string>)['X-Store-ID']).toBe('store-123');
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
  });

  it('bootstraps CSRF via /auth/csrf and retries once when server reports csrf_failed', async () => {
    primeCsrfToken('stale-csrf-token');
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        jsonResponse({ error: { code: 'csrf_failed', message: 'invalid csrf' } }, 403),
      )
      .mockResolvedValueOnce(jsonResponse({ csrf_token: 'fresh-csrf-token' }, 200))
      .mockResolvedValueOnce(jsonResponse({ product: { id: 'p1' } }, 201));

    const res = await apiRequest<{ product: { id: string } }>('/products', {
      method: 'POST',
      storeId: 'store-123',
      body: { name: 'Kettle' },
    });

    expect(res.product.id).toBe('p1');
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect((fetchMock.mock.calls[0]![1]?.headers as Record<string, string>)['X-CSRF-Token']).toBe(
      'stale-csrf-token',
    );
    expect(fetchMock.mock.calls[1]![0]).toMatch(/\/auth\/csrf$/);
    expect((fetchMock.mock.calls[2]![1]?.headers as Record<string, string>)['X-CSRF-Token']).toBe(
      'fresh-csrf-token',
    );
  });

  it('invokes unauthenticated handler on 401 unless skipAuthRedirect is set', async () => {
    const onUnauth = vi.fn();
    setUnauthenticatedHandler(onUnauth);

    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ error: { code: 'unauthorized', message: 'expired' } }, 401))
      .mockResolvedValueOnce(jsonResponse({ error: { code: 'unauthorized', message: 'expired' } }, 401));

    await expect(apiRequest('/auth/me', { skipAuthRedirect: true })).rejects.toBeInstanceOf(ApiError);
    expect(onUnauth).not.toHaveBeenCalled();

    await expect(apiRequest('/orders', { storeId: 'store-123' })).rejects.toBeInstanceOf(ApiError);
    expect(onUnauth).toHaveBeenCalledTimes(1);
  });
});
