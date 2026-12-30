import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createMemoryHistory } from '@tanstack/react-router';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '@/i18n';
import { AuthProvider } from '@/lib/auth-context';
import { clearMemoryCsrf } from '@/lib/api-client';
import { createAdminRouter } from '@/router';

function jsonRes(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function renderApp(initialEntry: string) {
  const router = createAdminRouter(createMemoryHistory({ initialEntries: [initialEntry] }));
  const qc = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  const view = render(
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <AuthProvider>
          <RouterProvider router={router} />
        </AuthProvider>
      </QueryClientProvider>
    </I18nProvider>,
  );

  return { router, qc, ...view };
}

describe('Account lifecycle flows', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    clearMemoryCsrf();
    window.localStorage.clear();
    window.sessionStorage.clear();
    window.history.replaceState({}, '', '/');
  });

  it('shows Forgot password link on LoginPage and submits generic confirmation', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) {
        return jsonRes({ authenticated: false, user: null }, 200);
      }
      if (url.endsWith('/auth/csrf')) {
        return jsonRes({ csrf_token: 'csrf-tok-123' }, 200);
      }
      if (url.endsWith('/auth/password/forgot')) {
        return jsonRes({ status: 'accepted', message: 'If an account exists...' }, 200);
      }
      return jsonRes({ error: { code: 'not_found', message: 'not found' } }, 404);
    });

    renderApp('/login');
    const forgotLink = await screen.findByRole('link', { name: /forgot password/i });
    fireEvent.click(forgotLink);

    await screen.findByRole('heading', { name: /reset your password/i });
    const emailInput = screen.getByLabelText(/email/i);
    fireEvent.change(emailInput, { target: { value: 'merchant@example.tn' } });
    fireEvent.click(screen.getByRole('button', { name: /send reset link/i }));

    await waitFor(() => {
      expect(screen.getByText(/check your inbox/i)).toBeTruthy();
    });
    expect(window.localStorage.length).toBeLessThanOrEqual(1); // never stores auth tokens
  });

  it('strips token from URL, validates password mismatch, resets password, and clears auth cache', async () => {
    window.history.replaceState({}, '', '/reset-password?token=raw-reset-token-1234567890');
    let resetPayload: Record<string, unknown> | null = null;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) {
        return jsonRes({
          authenticated: true,
          user: { id: 'u1', email: 'm@example.tn', name: 'M', email_verified: true },
        });
      }
      if (url.endsWith('/auth/csrf')) {
        return jsonRes({ csrf_token: 'csrf-tok-123' }, 200);
      }
      if (url.endsWith('/auth/password/validate')) {
        return jsonRes({ valid: true }, 200);
      }
      if (url.endsWith('/auth/password/reset')) {
        resetPayload = JSON.parse(String(init?.body ?? '{}'));
        return jsonRes({ status: 'password_reset' }, 200);
      }
      return jsonRes({}, 404);
    });

    const { qc } = renderApp('/reset-password');

    await waitFor(() => {
      expect(window.location.search).toBe('');
    });

    const newPwd = await screen.findByLabelText(/^new password$/i);
    const confirmPwd = screen.getByLabelText(/confirm new password/i);

    fireEvent.change(newPwd, { target: { value: 'StrongPassword#2026' } });
    fireEvent.change(confirmPwd, { target: { value: 'DifferentPassword#2026' } });
    fireEvent.click(screen.getByRole('button', { name: /update password/i }));

    expect(await screen.findByText(/passwords do not match/i)).toBeTruthy();
    expect(resetPayload).toBeNull();

    fireEvent.change(confirmPwd, { target: { value: 'StrongPassword#2026' } });
    fireEvent.click(screen.getByRole('button', { name: /update password/i }));

    await waitFor(() => {
      expect(screen.getByText(/password updated/i)).toBeTruthy();
    });
    expect(resetPayload).toMatchObject({ token: 'raw-reset-token-1234567890', new_password: 'StrongPassword#2026' });
    expect(qc.getQueryData(['auth', 'me'])).toBeNull();
    expect(JSON.stringify(window.localStorage)).not.toContain('raw-reset-token');
  });

  it('shows expired/invalid state on ResetPasswordPage when validation fails', async () => {
    window.history.replaceState({}, '', '/reset-password?token=expired-tok-0000000000000');
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) return jsonRes({ authenticated: false, user: null });
      if (url.endsWith('/auth/csrf')) {
        return jsonRes({ csrf_token: 'csrf-tok-123' }, 200);
      }
      if (url.endsWith('/auth/password/validate')) {
        return jsonRes({ error: { code: 'invalid_token', message: 'invalid or expired' } }, 400);
      }
      return jsonRes({}, 404);
    });

    renderApp('/reset-password');
    expect(await screen.findByText(/reset link invalid or expired/i)).toBeTruthy();
    expect(screen.getByRole('link', { name: /request a new link/i })).toBeTruthy();
  });

  it('verifies email token once, strips URL param, and invalidates auth query', async () => {
    window.history.replaceState({}, '', '/verify-email?token=verify-tok-1234567890');
    let verifyCalls = 0;
    let sessionCalls = 0;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) {
        sessionCalls++;
        return jsonRes({
          authenticated: true,
          user: { id: 'u1', email: 'm@example.tn', name: 'M', email_verified: sessionCalls > 1 },
        });
      }
      if (url.endsWith('/auth/csrf')) {
        return jsonRes({ csrf_token: 'csrf-tok-123' }, 200);
      }
      if (url.endsWith('/auth/email/verify')) {
        verifyCalls++;
        return jsonRes({ verified: true, user: { id: 'u1', email: 'm@example.tn', name: 'M', email_verified: true } });
      }
      return jsonRes({}, 404);
    });

    renderApp('/verify-email');
    expect(await screen.findByText(/email verified/i)).toBeTruthy();
    expect(window.location.search).toBe('');
    expect(verifyCalls).toBe(1);
    expect(sessionCalls).toBeGreaterThanOrEqual(2);
  });

  it('displays non-blocking verification banner with resend cooldown for unverified merchants', async () => {
    let resendCalls = 0;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/auth/session')) {
        return jsonRes({
          authenticated: true,
          user: { id: 'u1', email: 'unverified@example.tn', name: 'U', email_verified: false },
        });
      }
      if (url.endsWith('/auth/stores')) {
        return jsonRes({ stores: [] });
      }
      if (url.endsWith('/plans')) {
        return jsonRes({ plans: [] });
      }
      if (url.endsWith('/auth/email/resend')) {
        resendCalls++;
        return jsonRes({ status: 'sent', message: 'sent' }, 200);
      }
      if (url.endsWith('/auth/csrf')) {
        return jsonRes({ csrf_token: 'csrf-tok-123' }, 200);
      }
      return jsonRes({}, 404);
    });

    renderApp('/stores');
    expect(await screen.findByText(/verify your email address/i)).toBeTruthy();

    const resendBtn = screen.getByRole('button', { name: /resend email/i });
    fireEvent.click(resendBtn);

    await waitFor(() => {
      expect(screen.getByText(/verification email sent/i)).toBeTruthy();
    });
    expect(resendCalls).toBe(1);
    expect((screen.getByRole('button', { name: /please wait/i }) as HTMLButtonElement).disabled).toBe(true);
  });
});
