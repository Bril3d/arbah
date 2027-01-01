import { useEffect, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { AlertCircle, CheckCircle2, Loader2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError, clearMemoryCsrf } from '@/lib/api-client';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import { LanguageSelector } from '@/components/shared/LanguageSelector';
import { InlineBanner } from '@/components/shared/ui-states';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';

type ValidationState = 'checking' | 'valid' | 'invalid' | 'done';

export function ResetPasswordPage() {
  const { t, dir, locale } = useI18n();
  const qc = useQueryClient();

  const [token] = useState<string>(() => {
    if (typeof window === 'undefined') return '';
    return new URLSearchParams(window.location.search).get('token')?.trim() ?? '';
  });
  const [state, setState] = useState<ValidationState>(token ? 'checking' : 'invalid');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const validatedRef = useRef(false);

  useEffect(() => {
    // Strip the raw reset token from the browser URL bar immediately after reading it into memory.
    if (typeof window !== 'undefined' && window.location.search.includes('token=')) {
      window.history.replaceState({}, document.title, window.location.pathname);
    }
    if (!token || validatedRef.current) return;
    validatedRef.current = true;

    adminApi
      .validatePasswordReset(token)
      .then(() => {
        setState('valid');
      })
      .catch(() => {
        setState('invalid');
      });
  }, [token]);

  const schema = z
    .object({
      new_password: z
        .string()
        .min(8, t('common.auth.passwordTooShort'))
        .max(128, t('common.auth.passwordTooShort')),
      confirm_password: z.string(),
    })
    .refine((v) => v.new_password === v.confirm_password, {
      message: t('common.auth.passwordMismatch'),
      path: ['confirm_password'],
    });
  type FormValues = z.infer<typeof schema>;

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { new_password: '', confirm_password: '' },
  });

  async function onSubmit(values: FormValues) {
    setErrorMsg(null);
    try {
      await adminApi.resetPassword(token, values.new_password, locale);
      clearMemoryCsrf();
      qc.setQueryData(['auth', 'me'], null);
      qc.removeQueries({ predicate: (q) => !(q.queryKey[0] === 'auth' && q.queryKey[1] === 'me') });
      setState('done');
    } catch (err) {
      if (err instanceof ApiError && err.code === 'invalid_token') {
        setState('invalid');
        return;
      }
      setErrorMsg(localizeApiError(err, t, 'common.errors.generic'));
    }
  }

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

        {errorMsg && <InlineBanner tone="error" message={errorMsg} />}

        <Card>
          <CardHeader>
            <CardTitle>
              {state === 'invalid'
                ? t('common.auth.invalidResetLinkTitle')
                : state === 'done'
                  ? t('common.auth.resetSuccessTitle')
                  : t('common.auth.resetPasswordTitle')}
            </CardTitle>
            <CardDescription>
              {state === 'checking'
                ? t('common.auth.validatingLink')
                : state === 'invalid'
                  ? t('common.auth.invalidResetLinkBody')
                  : state === 'done'
                    ? t('common.auth.resetSuccessBody')
                    : t('common.auth.resetPasswordSubtitle')}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {state === 'checking' && (
              <div className="flex items-center justify-center gap-2 py-6 text-sm text-muted-foreground">
                <Loader2 className="h-4 w-4 animate-spin" />
                <span>{t('common.auth.validatingLink')}</span>
              </div>
            )}

            {state === 'invalid' && (
              <div className="space-y-4">
                <div className="flex items-start gap-2.5 rounded-lg border border-destructive/35 bg-destructive/10 p-3 text-xs text-foreground">
                  <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
                  <span>{t('common.auth.invalidResetLinkBody')}</span>
                </div>
                <Button asChild className="w-full">
                  <Link to="/forgot-password">{t('common.auth.requestNewLink')}</Link>
                </Button>
                <Button asChild variant="outline" className="w-full">
                  <Link to="/login">{t('common.auth.backToSignIn')}</Link>
                </Button>
              </div>
            )}

            {state === 'done' && (
              <div className="space-y-4">
                <div className="flex items-start gap-2.5 rounded-lg border border-emerald-500/35 bg-emerald-500/10 p-3 text-xs text-foreground">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                  <span>{t('common.auth.resetSuccessBody')}</span>
                </div>
                <Button asChild className="w-full">
                  <Link to="/login">{t('common.actions.signIn')}</Link>
                </Button>
              </div>
            )}

            {state === 'valid' && (
              <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4" noValidate>
                <div className="space-y-1.5">
                  <Label htmlFor="reset-new-password">{t('common.auth.newPassword')}</Label>
                  <Input
                    id="reset-new-password"
                    type="password"
                    autoComplete="new-password"
                    {...form.register('new_password')}
                  />
                  {form.formState.errors.new_password && (
                    <p className="text-xs text-destructive">{form.formState.errors.new_password.message}</p>
                  )}
                </div>

                <div className="space-y-1.5">
                  <Label htmlFor="reset-confirm-password">{t('common.auth.confirmPassword')}</Label>
                  <Input
                    id="reset-confirm-password"
                    type="password"
                    autoComplete="new-password"
                    {...form.register('confirm_password')}
                  />
                  {form.formState.errors.confirm_password && (
                    <p className="text-xs text-destructive">{form.formState.errors.confirm_password.message}</p>
                  )}
                </div>

                <Button type="submit" className="w-full" disabled={form.formState.isSubmitting}>
                  {form.formState.isSubmitting
                    ? t('common.auth.resettingPassword')
                    : t('common.auth.resetPasswordAction')}
                </Button>
              </form>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
