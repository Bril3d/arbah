import { useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { AlertCircle, CheckCircle2, Loader2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useAuth } from '@/lib/auth-context';
import { useI18n } from '@/i18n';
import { LanguageSelector } from '@/components/shared/LanguageSelector';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

type VerifyState = 'verifying' | 'success' | 'error';

export function VerifyEmailPage() {
  const { t, dir } = useI18n();
  const { user } = useAuth();
  const qc = useQueryClient();

  const [token] = useState<string>(() => {
    if (typeof window === 'undefined') return '';
    return new URLSearchParams(window.location.search).get('token')?.trim() ?? '';
  });
  const [state, setState] = useState<VerifyState>(token ? 'verifying' : 'error');
  const submittedRef = useRef(false);

  useEffect(() => {
    // Strip the raw verification token from browser URL bar immediately after reading it into memory.
    if (typeof window !== 'undefined' && window.location.search.includes('token=')) {
      window.history.replaceState({}, document.title, window.location.pathname);
    }
    if (!token || submittedRef.current) return;
    submittedRef.current = true;

    adminApi
      .verifyEmail(token)
      .then(async () => {
        await qc.invalidateQueries({ queryKey: ['auth', 'me'] });
        setState('success');
      })
      .catch(() => {
        setState('error');
      });
  }, [token, qc]);

  return (
    <div dir={dir} className="min-h-screen bg-background flex items-center justify-center p-4 sm:p-6">
      <div className="w-full max-w-md space-y-5">
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <img src="/favicon.svg" alt="" width="28" height="28" className="h-7 w-7 shrink-0 rounded-md" />
            <span className="text-base font-semibold tracking-tight text-foreground">
              {t('common.brand.name')} — {t('common.brand.consoleTitle')}
            </span>
          </div>
          <LanguageSelector />
        </div>

        <Card>
          <CardHeader>
            <CardTitle>
              {state === 'success'
                ? t('common.auth.verifySuccessTitle')
                : state === 'error'
                  ? t('common.auth.verifyErrorTitle')
                  : t('common.auth.verifyEmailTitle')}
            </CardTitle>
            <CardDescription>
              {state === 'verifying'
                ? t('common.auth.verifyingEmail')
                : state === 'success'
                  ? t('common.auth.verifySuccessBody')
                  : t('common.auth.verifyErrorBody')}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {state === 'verifying' && (
              <div className="flex items-center justify-center gap-2 py-6 text-sm text-muted-foreground">
                <Loader2 className="h-4 w-4 animate-spin" />
                <span>{t('common.auth.verifyingEmail')}</span>
              </div>
            )}

            {state === 'success' && (
              <div className="space-y-4">
                <div className="flex items-start gap-2.5 rounded-lg border border-emerald-500/35 bg-emerald-500/10 p-3 text-xs text-foreground">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                  <span>{t('common.auth.verifySuccessBody')}</span>
                </div>
                <Button asChild className="w-full">
                  <Link to={user ? '/stores' : '/login'}>
                    {user ? t('common.auth.continueToDashboard') : t('common.actions.signIn')}
                  </Link>
                </Button>
              </div>
            )}

            {state === 'error' && (
              <div className="space-y-4">
                <div className="flex items-start gap-2.5 rounded-lg border border-destructive/35 bg-destructive/10 p-3 text-xs text-foreground">
                  <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
                  <span>{t('common.auth.verifyErrorBody')}</span>
                </div>
                <Button asChild className="w-full">
                  <Link to={user ? '/stores' : '/login'}>
                    {user ? t('common.auth.continueToDashboard') : t('common.actions.signIn')}
                  </Link>
                </Button>
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
