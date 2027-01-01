import * as React from 'react';
import { Boxes } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface EmptyStateProps {
  icon?: React.ReactNode;
  title: string;
  description?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  className,
}: EmptyStateProps) {
  return (
    <div
      className={cn(
        'flex min-h-[230px] flex-col items-center justify-center gap-3 px-6 py-8 text-center',
        className
      )}
    >
      <div className="text-actr-muted-text" aria-hidden="true">
        {icon ?? <Boxes className="h-10 w-10 stroke-[1.5]" />}
      </div>
      <div className="space-y-1 max-w-md">
        <h3 className="text-[15px] leading-[22px] font-semibold text-actr-heading">
          {title}
        </h3>
        {description && (
          <p className="text-[13px] leading-[20px] text-actr-muted-text">{description}</p>
        )}
      </div>
      {action && <div className="pt-1">{action}</div>}
    </div>
  );
}

export function SkeletonBlock({ className }: { className?: string }) {
  return <div className={cn('rounded-actr-sm bg-actr-muted animate-pulse', className)} />;
}

export function SkeletonCard({ className }: { className?: string }) {
  return (
    <div
      className={cn(
        'flex min-h-[160px] flex-col justify-between rounded-actr border border-actr-border bg-actr-surface p-4',
        className
      )}
    >
      <div className="flex items-center justify-between">
        <SkeletonBlock className="h-4 w-24" />
        <SkeletonBlock className="h-4 w-14" />
      </div>
      <SkeletonBlock className="h-8 w-28" />
      <SkeletonBlock className="h-3.5 w-36" />
    </div>
  );
}

export function SkeletonRow({ columns = 6 }: { columns?: number }) {
  return (
    <tr className="h-[47px] border-b border-actr-border">
      {Array.from({ length: columns }).map((_, idx) => (
        <td key={idx} className="px-4">
          <SkeletonBlock className={idx === 0 ? 'h-4 w-4 rounded-full' : 'h-4 w-24'} />
        </td>
      ))}
    </tr>
  );
}
