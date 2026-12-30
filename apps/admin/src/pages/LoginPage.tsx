import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { useAuth } from '@/lib/auth-context';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import { LanguageSelector } from '@/components/shared/LanguageSelector';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { InlineBanner } from '@/components/shared/ui-states';

type LoginValues = { email: string; password: string };
type RegisterValues = { name: string; email: string; password: string };

export function LoginPage() {
  const { login, register: registerAccount, sessionExpired, clearSessionExpired } = useAuth();
  const { t, dir } = useI18n();
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as { redirect?: string };

  const loginSchema = z.object({
    email: z.string().email(t('common.validation.invalidEmail')),
    password: z.string().min(1, t('common.validation.passwordRequired')),
  });

  const registerSchema = z.object({
    name: z.string().min(2, t('common.validation.nameMin')).max(120),
    email: z.string().email(t('common.validation.invalidEmail')),
    password: z.string().min(12, t('common.validation.passwordMin12')).max(128),
  });

  const [tab, setTab] = useState<'login' | 'register'>('login');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const loginForm = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: '', password: '' },
  });

  const registerForm = useForm<RegisterValues>({
    resolver: zodResolver(registerSchema),
    defaultValues: { name: '', email: '', password: '' },
  });

  async function onLogin(values: LoginValues) {
    setErrorMsg(null);
    setSuccessMsg(null);
    clearSessionExpired();
    try {
      await login(values.email, values.password);
      // AUD-011: Do not bounce a newly signed-in user back to a prior user's deep link
      // after an expired-session redirect; let them choose from their own authorized stores.
      const target =
        !sessionExpired && search.redirect && search.redirect.startsWith('/') && !search.redirect.startsWith('//')
          ? search.redirect
          : '/stores';
      await navigate({ to: target });
    } catch (err) {
      setErrorMsg(localizeApiError(err, t, 'common.errors.generic'));
    }
  }

  async function onRegister(values: RegisterValues) {
    setErrorMsg(null);
    setSuccessMsg(null);
    try {
      await registerAccount(values.email, values.name, values.password);
      await login(values.email, values.password);
      await navigate({ to: '/stores' });
    } catch (err) {
      setErrorMsg(localizeApiError(err, t, 'common.errors.generic'));
    }
  }

  return (
    <div dir={dir} className="min-h-screen bg-background flex items-center justify-center p-4 sm:p-6">
      <div className="w-full max-w-md space-y-5">
        <div className="flex items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex items-center gap-2.5">
              <img
                src="/favicon.svg"
                alt=""
                width="28"
                height="28"
                className="h-7 w-7 shrink-0 rounded-md"
              />
              <span className="text-base font-semibold tracking-tight text-foreground">
                {t('common.brand.name')} — {t('common.brand.consoleTitle')}
              </span>
            </div>
            <p className="text-xs text-muted-foreground">
              {t('common.auth.loginSubtitle')}
            </p>
          </div>
          <LanguageSelector />
        </div>

        {sessionExpired && (
          <InlineBanner
            tone="warning"
            title={t('common.auth.sessionExpired')}
            message={t('common.auth.sessionExpired')}
          />
        )}
        {errorMsg && <InlineBanner tone="error" message={errorMsg} />}
        {successMsg && <InlineBanner tone="success" message={successMsg} />}

        <Card>
          <CardHeader>
            <CardTitle>{tab === 'login' ? t('common.auth.loginTitle') : t('common.auth.registerTitle')}</CardTitle>
            <CardDescription>
              {tab === 'login'
                ? t('common.auth.loginSubtitle')
                : t('common.auth.registerSubtitle')}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Tabs dir={dir} value={tab} onValueChange={(v) => setTab(v as 'login' | 'register')}>
              <TabsList className="grid grid-cols-2 w-full mb-4">
                <TabsTrigger value="login">{t('common.actions.signIn')}</TabsTrigger>
                <TabsTrigger value="register">{t('common.auth.registerTab')}</TabsTrigger>
              </TabsList>

              <TabsContent value="login">
                <form onSubmit={loginForm.handleSubmit(onLogin)} className="space-y-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="login-email">{t('common.auth.email')}</Label>
                    <Input
                      id="login-email"
                      type="email"
                      dir="ltr"
                      autoComplete="email"
                      placeholder={t('common.auth.emailPlaceholder')}
                      {...loginForm.register('email')}
                    />
                    {loginForm.formState.errors.email && (
                      <p className="text-xs text-destructive">{loginForm.formState.errors.email.message}</p>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <Label htmlFor="login-password">{t('common.auth.password')}</Label>
                      <Link
                        to="/forgot-password"
                        className="text-xs font-medium text-muted-foreground hover:text-foreground transition-colors"
                      >
                        {t('common.auth.forgotPasswordLink')}
                      </Link>
                    </div>
                    <Input
                      id="login-password"
                      type="password"
                      autoComplete="current-password"
                      placeholder={t('common.auth.passwordPlaceholder')}
                      {...loginForm.register('password')}
                    />
                    {loginForm.formState.errors.password && (
                      <p className="text-xs text-destructive">{loginForm.formState.errors.password.message}</p>
                    )}
                  </div>

                  <Button type="submit" className="w-full" disabled={loginForm.formState.isSubmitting}>
                    {loginForm.formState.isSubmitting ? t('common.actions.signingIn') : t('common.actions.signIn')}
                  </Button>
                </form>
              </TabsContent>

              <TabsContent value="register">
                <form onSubmit={registerForm.handleSubmit(onRegister)} className="space-y-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="reg-name">{t('common.auth.fullName')}</Label>
                    <Input id="reg-name" type="text" autoComplete="name" {...registerForm.register('name')} />
                    {registerForm.formState.errors.name && (
                      <p className="text-xs text-destructive">{registerForm.formState.errors.name.message}</p>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="reg-email">{t('common.auth.email')}</Label>
                    <Input id="reg-email" type="email" dir="ltr" autoComplete="email" {...registerForm.register('email')} />
                    {registerForm.formState.errors.email && (
                      <p className="text-xs text-destructive">{registerForm.formState.errors.email.message}</p>
                    )}
                  </div>

                  <div className="space-y-1.5">
                    <Label htmlFor="reg-password">{t('common.auth.passwordMin12')}</Label>
                    <Input
                      id="reg-password"
                      type="password"
                      autoComplete="new-password"
                      {...registerForm.register('password')}
                    />
                    {registerForm.formState.errors.password && (
                      <p className="text-xs text-destructive">
                        {registerForm.formState.errors.password.message}
                      </p>
                    )}
                  </div>

                  <Button type="submit" className="w-full" disabled={registerForm.formState.isSubmitting}>
                    {registerForm.formState.isSubmitting ? t('common.auth.creatingAccount') : t('common.auth.createAccount')}
                  </Button>
                </form>
              </TabsContent>
            </Tabs>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
