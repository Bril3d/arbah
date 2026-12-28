import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MediaLibraryPage, getEffectiveMediaStatus } from './MediaLibraryPage';
import { adminApi } from '@/lib/admin-api';
import type { MediaAsset, Store } from '@/lib/types';

const mockStore: Store = {
  id: 'store-1',
  tenant_id: 'tenant-1',
  name: 'PULSE',
  slug: 'pulse',
  status: 'active',
  currency_code: 'TND',
  time_zone: 'Africa/Tunis',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

vi.mock('@/lib/store-context', () => ({
  useStoreSession: () => ({
    store: mockStore,
    role: 'owner',
    canManage: true,
    canOperate: true,
    canOwn: true,
    tenantStores: [mockStore],
  }),
}));

function makeAsset(overrides: Partial<MediaAsset>): MediaAsset {
  return {
    id: 'm-1',
    tenant_id: 'tenant-1',
    store_id: 'store-1',
    object_key: 'tenants/tenant-1/stores/store-1/media/m-1.png',
    original_filename: 'sample.png',
    mime_type: 'image/png',
    file_size_bytes: 2048,
    alt_text: '',
    upload_status: 'ready',
    expires_at: '2026-12-28T00:00:00Z',
    created_by: 'u-1',
    created_at: '2026-12-27T07:00:00Z',
    updated_at: '2026-12-27T07:00:00Z',
    ...overrides,
  };
}

function renderPage() {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <MediaLibraryPage />
    </QueryClientProvider>,
  );
}

describe('MediaLibraryPage status visibility and recovery', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('treats processing records with terminal or missing background jobs as failed', () => {
    expect(getEffectiveMediaStatus(makeAsset({ upload_status: 'processing', processing_job_status: 'pending' }))).toBe('processing');
    expect(getEffectiveMediaStatus(makeAsset({ upload_status: 'processing', processing_job_status: 'processing' }))).toBe('processing');
    expect(getEffectiveMediaStatus(makeAsset({ upload_status: 'processing', processing_job_status: 'dead_letter' }))).toBe('failed');
    expect(getEffectiveMediaStatus(makeAsset({ upload_status: 'processing', processing_job_status: 'failed' }))).toBe('failed');
    expect(getEffectiveMediaStatus(makeAsset({ upload_status: 'processing', processing_job_status: 'cancelled' }))).toBe('failed');
    expect(getEffectiveMediaStatus(makeAsset({ upload_status: 'processing', processing_job_status: 'missing' }))).toBe('failed');
  });

  it('distinguishes pending, queued processing, ready, and failed/dead_letter with retry', async () => {
    vi.spyOn(adminApi, 'listMedia').mockResolvedValue({
      media: [
        makeAsset({ id: 'm-ready', original_filename: 'ready.png', upload_status: 'ready', url: 'https://cdn.test/ready.png' }),
        makeAsset({ id: 'm-pending', original_filename: 'awaiting.png', upload_status: 'pending' }),
        makeAsset({
          id: 'm-proc',
          original_filename: 'queued.jpg',
          upload_status: 'processing',
          processing_job_status: 'pending',
        }),
        makeAsset({
          id: 'm-dead',
          original_filename: 'stuck-dead.jpg',
          upload_status: 'processing',
          processing_job_status: 'dead_letter',
          processing_error: 'worker lease expired after maximum attempts',
        }),
        makeAsset({
          id: 'm-missing',
          original_filename: 'lost-job.png',
          upload_status: 'processing',
          processing_job_status: 'missing',
        }),
      ],
      pagination: { page: 1, limit: 24, total: 5 },
    });
    const retrySpy = vi.spyOn(adminApi, 'retryMedia').mockResolvedValue({
      media: makeAsset({ id: 'm-dead', upload_status: 'processing', processing_job_status: 'pending' }),
    });

    renderPage();

    await waitFor(() => expect(screen.getByText('ready.png')).toBeInTheDocument());
    expect(screen.getByText('Awaiting upload verification…')).toBeInTheDocument();
    expect(screen.getByText('Queued for responsive WebP optimization…')).toBeInTheDocument();
    expect(screen.getByText('worker lease expired after maximum attempts')).toBeInTheDocument();
    expect(screen.getByText('Background processing job is missing. Retry to requeue.')).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Retry processing stuck-dead.jpg' }));
    await waitFor(() => expect(retrySpy).toHaveBeenCalledWith('store-1', 'm-dead'));
  });
});
