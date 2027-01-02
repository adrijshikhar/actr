import { ChevronRight, Info } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { EmptyState } from '@/components/ui/empty-state';
import { Skeleton } from '@/components/ui/controls';
import { RowFade } from '@/components/ui/motion';
import { StatusIcon } from '@/components/ui/status-icon';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tooltip } from '@/components/ui/tooltip';
import type { RunRecord } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';
import { cn } from '@/lib/utils';

const DRIVER_TOOLTIP = 'host runs the steps on the machine itself. docker runs them in a container.';

export interface HistoryTableProps {
  runs: RunRecord[];
  newIds: ReadonlySet<string>;
  loading: boolean;
  hasFilters: boolean;
  onSelectRun: (id: string) => void;
  onClearFilters: () => void;
}

export function RunRow({ run, onSelectRun, className }: { run: RunRecord; onSelectRun: (id: string) => void; className?: string }) {
  const workflowLabel = run.workflow || run.name || '--';
  return (
    <TableRow
      interactive
      tabIndex={0}
      aria-label={`View run ${workflowLabel}`}
      className={className}
      onClick={() => onSelectRun(run.id)}
      onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onSelectRun(run.id); } }}
    >
      <TableCell><StatusIcon status={run.status} /></TableCell>
      <TableCell className="label-13-mono whitespace-nowrap text-gray-900">{run.id.slice(0, 8)}</TableCell>
      <TableCell className="max-w-0 truncate font-medium" title={workflowLabel}>{workflowLabel}</TableCell>
      <TableCell className="max-w-0 truncate text-gray-900" title={run.repo || run.repo_alias || ''}>
        {run.repo_alias || run.repo || '--'}
      </TableCell>
      <TableCell className="whitespace-nowrap text-gray-900">{run.driver || '--'}</TableCell>
      <TableCell className="whitespace-nowrap tabular-nums text-gray-900">{formatRunDuration(run)}</TableCell>
      <TableCell className="whitespace-nowrap tabular-nums text-gray-900">{formatRelativeTime(run.started_at)}</TableCell>
      <TableCell className="text-gray-900"><ChevronRight className="h-4 w-4" aria-hidden="true" /></TableCell>
    </TableRow>
  );
}

function DriverHeader() {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span>Driver</span>
      <Tooltip content={DRIVER_TOOLTIP} mode="explanation">
        <button
          type="button"
          aria-label="Driver info"
          className="inline-flex h-4 w-4 items-center justify-center rounded-full text-gray-900 hover:text-gray-1000"
        >
          <Info className="h-4 w-4" aria-hidden="true" />
        </button>
      </Tooltip>
    </span>
  );
}

/** For the table's wrapper: a narrow card drops Run ID, then Driver, then Repository, and never scrolls sideways. */
export const RUN_TABLE_FIT =
  '@container @max-[860px]:[&_tr>:nth-child(2)]:hidden @max-[700px]:[&_tr>:nth-child(5)]:hidden @max-[560px]:[&_tr>:nth-child(4)]:hidden';

// Widths include the cell padding: 16 at the ends, 8 on each side between columns.
export function RunTableHeader() {
  return (
    <TableHeader className="sticky top-0 z-10 border-b-0 bg-background-100 [&_th]:shadow-[inset_0_-1px_0_var(--ds-gray-400)]">
      <tr>
        <TableHead className="w-20">Status</TableHead>
        <TableHead className="w-28">Run ID</TableHead>
        <TableHead className="w-[35%]">Workflow</TableHead>
        <TableHead className="w-[18%]">Repository</TableHead>
        <TableHead className="w-[104px]"><DriverHeader /></TableHead>
        <TableHead className="w-[104px]">Duration</TableHead>
        <TableHead className="w-[104px]">Started</TableHead>
        <TableHead className="w-10"><span className="sr-only">Open</span></TableHead>
      </tr>
    </TableHeader>
  );
}

const SKELETON_WIDTHS = ['w-4', 'w-16', 'w-[180px]', 'w-[88px]', 'w-10', 'w-12', 'w-14', 'w-4'];

/** Skeletons in the columns of RunRow. They shrink with the column. */
export function RunLoadingRows({ count }: { count: number }) {
  return (
    <>
      {Array.from({ length: count }, (_, row) => (
        <TableRow key={row}>
          {SKELETON_WIDTHS.map((width, idx) => (
            <TableCell key={idx}>
              <Skeleton className={`h-3 max-w-full ${width}`} />
            </TableCell>
          ))}
        </TableRow>
      ))}
    </>
  );
}

export function HistoryTable({ runs, newIds, loading, hasFilters, onSelectRun, onClearFilters }: HistoryTableProps) {
  if (!loading && runs.length === 0) {
    return (
      <div className="flex flex-1 items-center justify-center">
        <EmptyState
          title={hasFilters ? 'No runs found' : 'No runs yet'}
          description={hasFilters ? 'No runs match these filters.' : undefined}
          action={hasFilters && <Button variant="secondary" onClick={onClearFilters}>Clear filters</Button>}
        />
      </div>
    );
  }
  return (
    // The table's own wrapper must not scroll, or the header cannot stick.
    <div className={cn('min-h-0 flex-1 overflow-auto [&>div]:overflow-visible', RUN_TABLE_FIT)}>
      <Table>
        <RunTableHeader />
        <TableBody>
          {loading && runs.length === 0
            ? <RunLoadingRows count={6} />
            : runs.map((run) => {
                const row = <RunRow key={run.id} run={run} onSelectRun={onSelectRun} />;
                return newIds.has(run.id) ? <RowFade key={run.id}>{row}</RowFade> : row;
              })}
        </TableBody>
      </Table>
    </div>
  );
}
