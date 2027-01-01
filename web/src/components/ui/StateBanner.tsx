import React from 'react';
import { AlertCircle, AlertTriangle, CheckCircle2, Info, RotateCcw, X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Button } from './button';

export type BannerVariant = 'error' | 'warn' | 'ok' | 'info';

export interface StateBannerProps {
  variant?: BannerVariant;
  title?: string;
  message: string;
  onRetry?: () => void;
  retryLabel?: string;
  onDismiss?: () => void;
  className?: string;
  actions?: React.ReactNode;
}

const VARIANT_STYLES: Record<
  BannerVariant,
  { container: string; icon: React.ComponentType<{ className?: string }> }
> = {
  error: {
    container: 'border-status-err/40 bg-status-err-bg text-status-err',
    icon: AlertCircle,
  },
  warn: {
    container: 'border-status-warn/40 bg-status-warn-bg text-status-warn',
    icon: AlertTriangle,
  },
  ok: {
    container: 'border-status-ok/40 bg-status-ok-bg text-status-ok',
    icon: CheckCircle2,
  },
  info: {
    container: 'border-accent-foreground/40 bg-selection text-accent-foreground',
    icon: Info,
  },
};

export function StateBanner({
  variant = 'info',
  title,
  message,
  onRetry,
  retryLabel = 'Retry',
  onDismiss,
  className,
  actions,
}: StateBannerProps) {
  const { container, icon: Icon } = VARIANT_STYLES[variant];
  const role = variant === 'error' || variant === 'warn' ? 'alert' : 'status';

  return (
    <div
      role={role}
      className={cn(
        'flex flex-wrap items-center justify-between gap-3 rounded-geist border px-3.5 py-2.5 text-[13px]',
        container,
        className
      )}
    >
      <div className="flex items-start gap-2.5 min-w-0 flex-1">
        <Icon className="w-4 h-4 flex-shrink-0 mt-0.5" />
        <div className="min-w-0">
          {title && <div className="font-semibold text-foreground">{title}</div>}
          <div className="text-foreground-secondary break-words">{message}</div>
        </div>
      </div>

      {(onRetry || onDismiss || actions) && (
        <div className="flex items-center gap-2 flex-shrink-0">
          {actions}
          {onRetry && (
            <Button type="button" variant="outline" size="sm" onClick={onRetry}>
              <RotateCcw className="w-3 h-3" />
              {retryLabel}
            </Button>
          )}
          {onDismiss && (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={onDismiss}
              aria-label="Dismiss notification"
              className="h-7 w-7"
            >
              <X className="w-3.5 h-3.5" />
            </Button>
          )}
        </div>
      )}
    </div>
  );
}
