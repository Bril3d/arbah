import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { Link } from '@tanstack/react-router';
import { ArrowLeft, MailCheck } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { useI18n } from '@/i18n';
import { LanguageSelector } from '@/components/shared/LanguageSelector';
import { InlineBanner } from '@/components/shared/ui-states';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';

export function ForgotPasswordPage() {
  const { t, dir, locale } = useI18n();
  const [submitted, setSubmitted] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const schema = z.object({
    email: z.string().email(t('common.validation.invalidEmail')),
  });
  type FormValues = z.infer<typeof schema>;

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { email: '' },
  });

  async function onSubmit(values: FormValues) {
    setErrorMsg(null);
    try {
      await adminApi.forgotPassword(values.email, locale);
      setSubmitted(true);
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : t('common.errors.generic'));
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
              {submitted ? t('common.auth.forgotPasswordAcceptedTitle') : t('common.auth.forgotPasswordTitle')}
            </CardTitle>
            <CardDescription>
              {submitted ? t('common.auth.forgotPasswordAcceptedBody') : t('common.auth.forgotPasswordSubtitle')}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {submitted ? (
              <div className="flex items-center gap-3 rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-sm text-foreground">
                <MailCheck className="h-5 w-5 shrink-0 text-emerald-600" />
                <span>{t('common.auth.forgotPasswordAcceptedBody')}</span>
              </div>
            ) : (
              <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4" noValidate>
                <div className="space-y-1.5">
                  <Label htmlFor="forgot-email">{t('common.auth.email')}</Label>
                  <Input
                    id="forgot-email"
                    type="email"
                    dir="ltr"
                    autoComplete="email"
                    placeholder={t('common.auth.emailPlaceholder')}
                    {...form.register('email')}
                  />
                  {form.formState.errors.email && (
                    <p className="text-xs text-destructive">{form.formState.errors.email.message}</p>
                  )}
                </div>
                <Button type="submit" className="w-full" disabled={form.formState.isSubmitting}>
                  {form.formState.isSubmitting ? t('common.auth.sendingResetLink') : t('common.auth.sendResetLink')}
                </Button>
              </form>
            )}

            <div className="pt-1 text-center">
              <Link
                to="/login"
                className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground hover:text-foreground transition-colors"
              >
                <ArrowLeft className="h-3.5 w-3.5 rtl-flip" />
                <span>{t('common.auth.backToSignIn')}</span>
              </Link>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
