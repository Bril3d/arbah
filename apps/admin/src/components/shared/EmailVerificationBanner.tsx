import { useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { MailCheck, MailWarning, RefreshCw } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-client';
import { useAuth } from '@/lib/auth-context';
import { useI18n } from '@/i18n';
import { localizeApiError } from '@/i18n/errors';
import { Button } from '@/components/ui/button';

const COOLDOWN_SECONDS = 60;

export function EmailVerificationBanner() {
  const { user } = useAuth();
  const { t, locale } = useI18n();
  const qc = useQueryClient();

  const [sending, setSending] = useState(false);
  const [cooldown, setCooldown] = useState(0);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; text: string } | null>(null);

  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = window.setInterval(() => {
      setCooldown((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [cooldown]);

  if (!user || user.email_verified !== false) {
    return null;
  }

  async function handleResend() {
    if (sending || cooldown > 0) return;
    setSending(true);
    setFeedback(null);
    try {
      await adminApi.resendVerification(locale);
      setCooldown(COOLDOWN_SECONDS);
      setFeedback({ tone: 'success', text: t('common.auth.resendSent') });
    } catch (err) {
      if (err instanceof ApiError && err.code === 'already_verified') {
        await qc.invalidateQueries({ queryKey: ['auth', 'me'] });
        return;
      }
      if (err instanceof ApiError && err.code === 'cooldown_active') {
        setCooldown(COOLDOWN_SECONDS);
        setFeedback({
          tone: 'error',
          text: t('common.auth.resendCooldown', { seconds: COOLDOWN_SECONDS }),
        });
        return;
      }
      setFeedback({ tone: 'error', text: localizeApiError(err, t, 'common.auth.resendFailed') });
    } finally {
      setSending(false);
    }
  }

  return (
    <div
      role="status"
      aria-live="polite"
      className="mb-5 flex flex-col gap-3 rounded-lg border border-amber-500/35 bg-amber-500/10 px-4 py-3 text-sm text-foreground sm:flex-row sm:items-center sm:justify-between"
    >
      <div className="flex items-start gap-2.5 min-w-0">
        {feedback?.tone === 'success' ? (
          <MailCheck className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
        ) : (
          <MailWarning className="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
        )}
        <div className="min-w-0 space-y-0.5">
          <div className="font-medium text-foreground">{t('common.auth.verifyBannerTitle')}</div>
          <p className="text-xs text-muted-foreground">
            {t('common.auth.verifyBannerBody', { email: user.email })}
          </p>
          {feedback && (
            <p
              className={
                feedback.tone === 'success'
                  ? 'text-xs font-medium text-emerald-700 dark:text-emerald-400'
                  : 'text-xs font-medium text-destructive'
              }
            >
              {feedback.text}
            </p>
          )}
        </div>
      </div>

      <Button
        type="button"
        variant="outline"
        size="sm"
        className="shrink-0 self-start sm:self-center"
        disabled={sending || cooldown > 0}
        onClick={() => void handleResend()}
      >
        <RefreshCw className={sending ? 'h-3.5 w-3.5 animate-spin' : 'h-3.5 w-3.5'} />
        <span>
          {sending
            ? t('common.auth.resendingVerification')
            : cooldown > 0
              ? t('common.auth.resendCooldown', { seconds: cooldown })
              : t('common.auth.resendVerification')}
        </span>
      </Button>
    </div>
  );
}
