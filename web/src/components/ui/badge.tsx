import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { getStatusMeta, type CanonicalStatus } from '@/lib/status';
import { StatusIcon } from './status-icon';
import { cn } from '@/lib/utils';

const STATUS_BADGE_CLASSES: Record<CanonicalStatus, string> = {
  running: 'text-actr-accent-text bg-actr-selection border-actr-accent-line',
  busy: 'text-actr-accent-text bg-actr-selection border-actr-accent-line',
  success: 'text-actr-ok bg-actr-ok-bg border-actr-ok-line',
  idle: 'text-actr-ok bg-actr-ok-bg border-actr-ok-line',
  failed: 'text-actr-err bg-actr-err-bg border-actr-err-line',
  offline: 'text-actr-err bg-actr-err-bg border-actr-err-line',
  queued: 'text-actr-warn bg-actr-warn-bg border-actr-warn-line',
  interrupted: 'text-actr-fg bg-transparent border-actr-border',
  cancelled: 'text-actr-muted-text bg-transparent border-actr-border',
  waiting: 'text-actr-muted-text bg-transparent border-actr-border',
  skipped: 'text-actr-muted-text bg-transparent border-actr-border',
  unknown: 'text-actr-muted-text bg-transparent border-actr-border',
};

export interface StatusBadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  status?: string | null;
  showIcon?: boolean;
  labelOverride?: string;
}

export function StatusBadge({
  status,
  showIcon = false,
  labelOverride,
  className,
  ...props
}: StatusBadgeProps) {
  const meta = getStatusMeta(status);
  return (
    <span
      className={cn(
        'inline-flex h-[22px] items-center gap-1.5 rounded-full border px-2 text-[12px] leading-[16px] font-medium whitespace-nowrap select-none',
        STATUS_BADGE_CLASSES[meta.canonical],
        className
      )}
      {...props}
    >
      {showIcon && meta.iconName && <StatusIcon status={status} size={14} decorative />}
      <span>{labelOverride ?? meta.label}</span>
    </span>
  );
}

export interface ChipBadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  kind?: 'count' | 'steps';
}

export function ChipBadge({ kind = 'count', className, children, ...props }: ChipBadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center rounded-full border border-actr-border bg-actr-secondary text-actr-muted-text font-medium whitespace-nowrap select-none tabular-nums',
        kind === 'steps'
          ? 'h-5 px-2 text-[10px] leading-[15px]'
          : 'h-[22px] px-2 text-[12px] leading-[16px]',
        className
      )}
      {...props}
    >
      {children}
    </span>
  );
}

// Temporary Phase 2 compatibility wrapper preserving existing Badge API
const badgeVariants = cva(
  'inline-flex h-[22px] items-center gap-1 rounded-full border px-2 text-[12px] leading-[16px] font-medium whitespace-nowrap transition-colors',
  {
    variants: {
      variant: {
        default: 'border-transparent bg-actr-primary-fill text-actr-primary-fg',
        secondary: 'border-actr-border bg-actr-secondary text-actr-muted-text',
        destructive: 'border-actr-err-line bg-actr-err-bg text-actr-err',
        outline: 'border-actr-border bg-transparent text-actr-fg',
        success: 'border-actr-ok-line bg-actr-ok-bg text-actr-ok',
        warning: 'border-actr-warn-line bg-actr-warn-bg text-actr-warn',
        info: 'border-actr-accent-line bg-actr-selection text-actr-accent-text',
      },
    },
    defaultVariants: {
      variant: 'default',
    },
  }
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLDivElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <div className={cn(badgeVariants({ variant }), className)} {...props} />;
}

export { badgeVariants };
