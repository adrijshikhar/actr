import * as React from 'react';
import { getStatusMeta, type CanonicalStatus } from '@/lib/status';
import { StatusIcon } from './status-icon';
import { cn } from '@/lib/utils';

const GRAY = 'bg-gray-200 text-gray-1000';
const BLUE = 'bg-blue-300 text-blue-900';
const GREEN = 'bg-green-300 text-green-900';
const RED = 'bg-red-300 text-red-900';

const STATUS_BADGE_CLASSES: Record<CanonicalStatus, string> = {
  running: BLUE,
  busy: BLUE,
  success: GREEN,
  idle: GREEN,
  failed: RED,
  offline: RED,
  queued: 'bg-amber-300 text-amber-900',
  interrupted: GRAY,
  cancelled: GRAY,
  waiting: GRAY,
  skipped: GRAY,
  unknown: GRAY,
};

export interface StatusBadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  status?: string | null;
  size?: 'small' | 'medium';
  showIcon?: boolean;
  labelOverride?: string;
}

export function StatusBadge({
  status,
  size = 'medium',
  showIcon = false,
  labelOverride,
  className,
  ...props
}: StatusBadgeProps) {
  const meta = getStatusMeta(status);
  return (
    <span
      className={cn(
        'button-12 inline-flex select-none items-center gap-1.5 whitespace-nowrap rounded-xl',
        size === 'small' ? 'h-5 px-2' : 'h-6 px-3',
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
        'button-12 inline-flex select-none items-center whitespace-nowrap rounded-xl tabular-nums',
        GRAY,
        kind === 'steps' ? 'h-5 px-2' : 'h-6 px-3',
        className
      )}
      {...props}
    >
      {children}
    </span>
  );
}
