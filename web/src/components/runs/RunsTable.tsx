import React from 'react';
import { ChevronRight } from 'lucide-react';
import type { RunRecord } from '@/lib/api';
import { clickableRow } from '@/lib/a11y';
import { buildHashUrl } from '@/lib/router';
import { cn, formatDuration, formatRelativeTime } from '@/lib/utils';
import { SkeletonTableRows } from '@/components/ui/Skeleton';
import { RunStatusBadge } from './RunStatusBadge';

export interface RunsTableProps {
  runs: RunRecord[];
  loading?: boolean;
  onSelectRun: (runId: string) => void;
  emptyState?: React.ReactNode;
  showRunnerColumn?: boolean;
  skeletonRows?: number;
  className?: string;
}

export function RunsTable({
  runs,
  loading = false,
  onSelectRun,
  emptyState,
  showRunnerColumn = true,
  skeletonRows = 5,
  className,
}: RunsTableProps) {
  if (!loading && runs.length === 0 && emptyState) {
    return <>{emptyState}</>;
  }

  const colCount = showRunnerColumn ? 6 : 5;

  return (
    <div
      className={cn(
        'rounded-geist border border-border bg-surface-1 overflow-x-auto',
        className
      )}
    >
      <table className="w-full border-collapse text-left text-[13px]">
        <thead>
          <tr className="border-b border-border bg-surface-2 text-[12px] font-medium text-muted-foreground">
            <th scope="col" className="px-3 py-2.5">
              Workflow / Run
            </th>
            <th scope="col" className="px-3 py-2.5">
              Repository
            </th>
            {showRunnerColumn && (
              <th scope="col" className="px-3 py-2.5">
                Driver
              </th>
            )}
            <th scope="col" className="px-3 py-2.5">
              Status
            </th>
            <th scope="col" className="px-3 py-2.5 text-right tabular-nums">
              Duration
            </th>
            <th scope="col" className="px-3 py-2.5 text-right tabular-nums">
              Started
            </th>
          </tr>
        </thead>
        <tbody>
          {loading && runs.length === 0 ? (
            <SkeletonTableRows rows={skeletonRows} columns={colCount} />
          ) : (
            runs.map((run) => {
              const href = buildHashUrl({ tab: 'run-detail', runId: run.id });
              const rowProps = clickableRow(() => onSelectRun(run.id));
              return (
                <tr
                  key={run.id}
                  {...rowProps}
                  className="row-density border-b border-border last:border-b-0 hover:bg-surface-2 transition-colors cursor-pointer focus-inset"
                >
                  <td className="px-3 py-2 max-w-[260px]">
                    <a
                      href={href}
                      onClick={(e) => {
                        e.preventDefault();
                        onSelectRun(run.id);
                      }}
                      className="group inline-flex items-center gap-1.5 font-medium text-foreground hover:text-accent-foreground transition-colors max-w-full"
                    >
                      <span className="truncate">{run.workflow || run.name || run.id}</span>
                      <ChevronRight className="w-3.5 h-3.5 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" />
                    </a>
                    <div className="font-mono text-[11px] text-muted-foreground tabular-nums truncate">
                      #{run.id}
                    </div>
                  </td>

                  <td className="px-3 py-2 font-mono text-[12px] text-foreground-secondary max-w-[200px] truncate">
                    {run.repo_alias || run.repo || '-'}
                  </td>

                  {showRunnerColumn && (
                    <td className="px-3 py-2 font-mono text-[12px] text-muted-foreground">
                      {run.driver || '-'}
                    </td>
                  )}

                  <td className="px-3 py-2">
                    <RunStatusBadge status={run.status} />
                  </td>

                  <td className="px-3 py-2 numeric-cell font-mono text-[12px] text-foreground-secondary whitespace-nowrap">
                    {formatDuration(run.duration_sec)}
                  </td>

                  <td
                    className="px-3 py-2 numeric-cell font-mono text-[12px] text-muted-foreground whitespace-nowrap"
                    title={run.started_at || undefined}
                  >
                    {formatRelativeTime(run.started_at)}
                  </td>
                </tr>
              );
            })
          )}
        </tbody>
      </table>
    </div>
  );
}
