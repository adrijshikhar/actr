import * as React from 'react';
import { Skeleton } from '@/components/ui/controls';
import { RowFade } from '@/components/ui/motion';
import { ListRow } from '@/components/ui/phone';
import { StatusIcon } from '@/components/ui/status-icon';
import type { RunRecord } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';

function PhoneRunRow({ run, onSelectRun }: { run: RunRecord; onSelectRun: (id: string) => void }) {
  return (
    <ListRow
      // The line between rows is inside the 56.
      className="h-[55px]"
      icon={<StatusIcon status={run.status} />}
      name={run.workflow || run.name || '--'}
      sub={run.repo_alias || run.repo || '--'}
      right={formatRunDuration(run)}
      rightSub={formatRelativeTime(run.started_at)}
      onClick={() => onSelectRun(run.id)}
    />
  );
}

export function PhoneRunSkeleton({ rows }: { rows: number }) {
  return (
    <div aria-busy="true">
      {Array.from({ length: rows }).map((_, idx) => (
        <div key={idx} className="flex h-14 items-center gap-3 border-t px-4 first:border-t-0">
          <Skeleton className="h-4 w-4 rounded-full" />
          <Skeleton className="h-4 w-40" />
        </div>
      ))}
    </div>
  );
}

/** Calls onReach while the end of the list is within two pages of the view. */
function EndSentinel({ onReach, count }: { onReach: () => void; count: number }) {
  const ref = React.useRef<HTMLDivElement | null>(null);
  React.useEffect(() => {
    const node = ref.current;
    if (!node) return;
    const observer = new IntersectionObserver(
      (entries) => { if (entries.some((entry) => entry.isIntersecting)) onReach(); },
      { root: node.closest('main'), rootMargin: '0px 0px 3400px 0px' }
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, [onReach, count]);
  return <div ref={ref} aria-hidden="true" />;
}

export interface PhoneRunListProps {
  runs: RunRecord[];
  newIds: ReadonlySet<string>;
  loadingMore: boolean;
  onReachEnd: () => void;
  onSelectRun: (id: string) => void;
}

export function PhoneRunList({ runs, newIds, loadingMore, onReachEnd, onSelectRun }: PhoneRunListProps) {
  return (
    <div className="-mx-4 border-y bg-background-100">
      {runs.map((run) => {
        const row = (
          <div key={run.id} className="border-t first:border-t-0 [contain-intrinsic-size:auto_56px] [content-visibility:auto]">
            <PhoneRunRow run={run} onSelectRun={onSelectRun} />
          </div>
        );
        return newIds.has(run.id) ? <RowFade key={run.id}>{row}</RowFade> : row;
      })}
      {loadingMore && <PhoneRunSkeleton rows={3} />}
      <EndSentinel onReach={onReachEnd} count={runs.length} />
    </div>
  );
}
