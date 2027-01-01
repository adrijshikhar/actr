import React from 'react';
import { Inbox } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Button } from './button';

export interface EmptyStateProps {
  icon?: React.ComponentType<{ className?: string }>;
  title: string;
  description?: string;
  actionLabel?: string;
  onAction?: () => void;
  actionHref?: string;
  secondaryAction?: React.ReactNode;
  className?: string;
}

export function EmptyState({
  icon: Icon = Inbox,
  title,
  description,
  actionLabel,
  onAction,
  actionHref,
  secondaryAction,
  className,
}: EmptyStateProps) {
  return (
    <div
      className={cn(
        'flex flex-col items-center justify-center text-center rounded-geist border border-border bg-surface-1 px-6 py-10',
        className
      )}
    >
      <div className="inline-flex items-center justify-center w-10 h-10 rounded-full bg-surface-2 border border-border text-muted-foreground mb-3">
        <Icon className="w-5 h-5" />
      </div>
      <h3 className="text-[14px] leading-5 font-semibold text-foreground">{title}</h3>
      {description && (
        <p className="text-[13px] leading-5 text-foreground-secondary max-w-md mt-1">
          {description}
        </p>
      )}
      {(actionLabel || secondaryAction) && (
        <div className="mt-4 flex flex-wrap items-center justify-center gap-2">
          {actionLabel && actionHref && (
            <Button asChild variant="outline" size="sm">
              <a href={actionHref}>{actionLabel}</a>
            </Button>
          )}
          {actionLabel && !actionHref && onAction && (
            <Button type="button" variant="outline" size="sm" onClick={onAction}>
              {actionLabel}
            </Button>
          )}
          {secondaryAction}
        </div>
      )}
    </div>
  );
}
