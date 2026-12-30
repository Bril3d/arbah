import React from 'react';
import { AlertCircle, CheckCircle2, Info } from 'lucide-react';
import { useI18n } from '@/i18n';
import { cn } from '@/lib/utils';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';

export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string;
  description?: string;
  actions?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 pb-5 border-b border-border">
      <div className="space-y-1 min-w-0">
        <h1 className="text-xl sm:text-2xl font-semibold tracking-tight text-foreground">{title}</h1>
        {description && <p className="text-sm text-muted-foreground max-w-2xl">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2 shrink-0">{actions}</div>}
    </div>
  );
}

export function InlineBanner({
  tone = 'error',
  title,
  message,
  action,
  className,
}: {
  tone?: 'error' | 'success' | 'info' | 'warning';
  title?: string;
  message: string;
  action?: React.ReactNode;
  className?: string;
}) {
  const styles = {
    error: 'border-destructive/35 bg-destructive/8 text-destructive',
    success: 'border-success/35 bg-success/8 text-success',
    warning: 'border-warning/35 bg-warning/8 text-warning',
    info: 'border-border bg-muted text-foreground',
  }[tone];

  const Icon = tone === 'success' ? CheckCircle2 : tone === 'info' ? Info : AlertCircle;

  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      className={cn(
        'flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-md border px-3.5 py-3 text-sm',
        styles,
        className,
      )}
    >
      <div className="flex items-start gap-2.5 min-w-0">
        <Icon className="h-4 w-4 mt-0.5 shrink-0" />
        <div className="space-y-0.5 min-w-0">
          {title && <div className="font-medium leading-snug">{title}</div>}
          <div className="text-xs sm:text-sm leading-relaxed opacity-95">{message}</div>
        </div>
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}

export function EmptyState({
  title,
  description,
  action,
}: {
  title: string;
  description: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="rounded-lg border border-dashed border-border bg-card px-6 py-12 text-center space-y-3">
      <h2 className="text-sm font-semibold text-foreground">{title}</h2>
      <p className="text-xs sm:text-sm text-muted-foreground max-w-md mx-auto leading-relaxed">
        {description}
      </p>
      {action && <div className="pt-1">{action}</div>}
    </div>
  );
}

export function LoadingRows({ rows = 5 }: { rows?: number }) {
  return (
    <div className="rounded-lg border border-border bg-card divide-y divide-border" aria-busy="true">
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="px-4 py-3.5 flex items-center justify-between gap-4">
          <div className="h-4 w-44 bg-muted rounded animate-pulse" />
          <div className="h-4 w-24 bg-muted rounded animate-pulse" />
        </div>
      ))}
    </div>
  );
}

export function ConfirmActionDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  confirmTone = 'destructive',
  busy = false,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  title: string;
  description: string;
  confirmLabel?: string;
  confirmTone?: 'destructive' | 'default';
  busy?: boolean;
  onConfirm: () => void;
}) {
  const { t } = useI18n();
  const label = confirmLabel ?? t('common.actions.confirm');
  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={busy}>{t('common.actions.cancel')}</AlertDialogCancel>
          <AlertDialogAction
            disabled={busy}
            className={
              confirmTone === 'default'
                ? 'bg-primary text-primary-foreground hover:bg-primary/90'
                : undefined
            }
            onClick={onConfirm}
          >
            {busy ? t('common.states.loading') : label}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
