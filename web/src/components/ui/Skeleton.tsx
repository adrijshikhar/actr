import { cn } from '@/lib/utils';

export function SkeletonBlock({ className }: { className?: string }) {
  return (
    <div
      aria-hidden="true"
      className={cn('animate-pulse rounded-geist bg-surface-2', className)}
    />
  );
}

export function SkeletonCard({ className }: { className?: string }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        'rounded-geist border border-border bg-surface-1 card-pad space-y-2.5',
        className
      )}
    >
      <SkeletonBlock className="h-3.5 w-24" />
      <SkeletonBlock className="h-7 w-20" />
      <SkeletonBlock className="h-3 w-32" />
    </div>
  );
}

export function SkeletonTableRows({
  rows = 5,
  columns = 5,
}: {
  rows?: number;
  columns?: number;
}) {
  return (
    <>
      {Array.from({ length: rows }).map((_, rowIdx) => (
        <tr key={rowIdx} className="row-density border-b border-border last:border-b-0">
          {Array.from({ length: columns }).map((__, colIdx) => (
            <td key={colIdx} className="px-3 py-2">
              <SkeletonBlock
                className={cn(
                  'h-4',
                  colIdx === 0 ? 'w-32' : colIdx === columns - 1 ? 'w-14 ml-auto' : 'w-20'
                )}
              />
            </td>
          ))}
        </tr>
      ))}
    </>
  );
}
