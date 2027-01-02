import type * as React from 'react';
import { Boxes } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Skeleton } from './controls';

export interface EmptyStateProps {
  icon?: React.ReactNode;
  title: string;
  description?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}

export function EmptyState({ icon, title, description, action, className }: EmptyStateProps) {
  return (
    <div className={cn('flex flex-col items-center justify-center gap-4 px-4 py-8 text-center md:px-6 md:py-16', className)}>
      <div
        className="flex h-12 w-12 items-center justify-center rounded-md border bg-background-100 text-gray-900 [&_svg]:h-5 [&_svg]:w-5"
        aria-hidden="true"
      >
        {icon ?? <Boxes />}
      </div>
      <div className="max-w-md space-y-1">
        <h3 className="heading-16 text-gray-1000">{title}</h3>
        {description && <p className="copy-14 text-gray-900">{description}</p>}
      </div>
      {action}
    </div>
  );
}

// old names, remove when no view uses them
export const SkeletonBlock = Skeleton;

export function SkeletonCard({ className }: { className?: string }) {
  return (
    <div className={cn('flex min-h-[152px] flex-col justify-between rounded-md border bg-background-100 p-4 md:p-6', className)}>
      <div className="flex items-center justify-between">
        <Skeleton className="h-4 w-24" />
        <Skeleton className="h-4 w-14" />
      </div>
      <Skeleton className="h-8 w-28" />
      <Skeleton className="h-4 w-36" />
    </div>
  );
}

export function SkeletonRow({ columns = 6 }: { columns?: number }) {
  return (
    <tr className="h-11 border-b">
      {Array.from({ length: columns }).map((_, idx) => (
        <td key={idx} className="px-2 first:pl-6 last:pr-6">
          <Skeleton className={idx === 0 ? 'h-4 w-4 rounded-full' : 'h-4 w-24'} />
        </td>
      ))}
    </tr>
  );
}
