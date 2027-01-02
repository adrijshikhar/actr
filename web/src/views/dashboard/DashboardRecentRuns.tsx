import * as React from 'react';
import { ChevronRight, Info } from 'lucide-react';
import type { RunRecord } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';
import { ReloadButton } from '@/components/ui/button';
import { ActionLink, Card, CardHead } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/controls';
import { RowFade } from '@/components/ui/motion';
import { StatusIcon } from '@/components/ui/status-icon';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tooltip } from '@/components/ui/tooltip';
import { FirstStartState, NoRunsState } from './DashboardEmptyState';

export interface DashboardRecentRunsProps {
  runs: RunRecord[];
  isLoading: boolean;
  isUnauthorized: boolean;
  isFirstStart: boolean;
  runsUnknown?: boolean;
  onSelectRun: (runId: string) => void;
  onViewAll: () => void;
  onGetStarted: () => void;
  onReload: () => void | Promise<void>;
}

const DRIVER_TOOLTIP =
  'host runs the steps on this computer. docker runs them in a container.';

// Status, Run ID, Workflow (2 columns), Repository, Driver, Duration, Started, chevron.
// Widths are the drawn width plus the 8 px cell padding (24 at the ends); the three
// unset columns share the rest equally, which gives Workflow twice the Repository.
const COLUMN_WIDTHS = ['w-[88px]', 'w-[112px]', '', '', '', 'w-[104px]', 'w-[104px]', 'w-[104px]', 'w-12'];
const SKELETON_WIDTHS = ['w-4', 'w-16', 'w-[180px]', 'w-[88px]', 'w-10', 'w-12', 'w-14', 'w-4'];

function DriverHeader() {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span>Driver</span>
      <Tooltip content={DRIVER_TOOLTIP} mode="explanation">
        <button
          type="button"
          aria-label="Driver info"
          className="hit-44 inline-flex h-4 w-4 items-center justify-center rounded-full hover:text-gray-1000"
        >
          <Info className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />
        </button>
      </Tooltip>
    </span>
  );
}

function RunsHeader() {
  return (
    <TableHeader className="[&_th]:sticky [&_th]:top-0 [&_th]:z-10 [&_th]:h-10 [&_th]:bg-background-100 [&_th]:shadow-[inset_0_-1px_0_var(--ds-gray-400)]">
      <tr>
        <TableHead>Status</TableHead>
        <TableHead>Run ID</TableHead>
        <TableHead colSpan={2}>Workflow</TableHead>
        <TableHead>Repository</TableHead>
        <TableHead><DriverHeader /></TableHead>
        <TableHead>Duration</TableHead>
        <TableHead>Started</TableHead>
        <TableHead><span className="sr-only">Open</span></TableHead>
      </tr>
    </TableHeader>
  );
}

function RunRow({ run, onSelectRun, ...props }: { run: RunRecord; onSelectRun: (id: string) => void; className?: string }) {
  const workflow = run.workflow || run.name || 'default';
  const repo = run.repo_alias || run.repo || '--';
  return (
    <TableRow
      {...props}
      interactive
      tabIndex={0}
      onClick={() => onSelectRun(run.id)}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onSelectRun(run.id); }
      }}
    >
      <TableCell><StatusIcon status={run.status} /></TableCell>
      <TableCell className="label-13-mono whitespace-nowrap text-gray-900">{run.id.slice(0, 8)}</TableCell>
      <TableCell colSpan={2} className="truncate font-medium" title={workflow}>{workflow}</TableCell>
      <TableCell className="truncate text-gray-900" title={repo}>{repo}</TableCell>
      <TableCell className="truncate text-gray-900">{run.driver || '--'}</TableCell>
      <TableCell className="whitespace-nowrap tabular-nums text-gray-900">{formatRunDuration(run)}</TableCell>
      <TableCell className="whitespace-nowrap tabular-nums text-gray-900">{formatRelativeTime(run.started_at)}</TableCell>
      <TableCell><ChevronRight className="h-4 w-4 text-gray-900" strokeWidth={1.5} aria-hidden="true" /></TableCell>
    </TableRow>
  );
}

function LoadingRows() {
  return (
    <>
      {Array.from({ length: 7 }, (_, row) => (
        <TableRow key={row}>
          {SKELETON_WIDTHS.map((width, idx) => (
            <TableCell key={idx} colSpan={idx === 2 ? 2 : 1}>
              <Skeleton className={`h-3 max-w-full ${width}`} />
            </TableCell>
          ))}
        </TableRow>
      ))}
    </>
  );
}

/** A row that was not there at the first load fades in; the answer for an id never changes. */
function useIsNewRow(runs: RunRecord[], isLoading: boolean) {
  const first = React.useRef<Set<string> | null>(null);
  if (!isLoading && !first.current) first.current = new Set(runs.map((run) => run.id));
  return (id: string) => Boolean(first.current) && !first.current?.has(id);
}

function RunsTable({ runs, isLoading, onSelectRun }: Pick<DashboardRecentRunsProps, 'runs' | 'isLoading' | 'onSelectRun'>) {
  const isNew = useIsNewRow(runs, isLoading);
  return (
    // The card body scrolls, not the table's own wrapper, so that the header can stick.
    <div className="min-h-0 flex-1 overflow-auto [&>div]:overflow-visible">
      <Table className="min-w-[800px] table-fixed">
        <colgroup>
          {COLUMN_WIDTHS.map((width, idx) => <col key={idx} className={width} />)}
        </colgroup>
        <RunsHeader />
        <TableBody>
          {isLoading ? (
            <LoadingRows />
          ) : (
            runs.map((run) => {
              const row = <RunRow key={run.id} run={run} onSelectRun={onSelectRun} />;
              return isNew(run.id) ? <RowFade key={run.id}>{row}</RowFade> : row;
            })
          )}
        </TableBody>
      </Table>
    </div>
  );
}

function RunsBody(props: DashboardRecentRunsProps) {
  const { runs, isLoading, isUnauthorized, isFirstStart, onGetStarted } = props;
  if (isUnauthorized || (props.runsUnknown && !isLoading && runs.length === 0)) {
    return <div className="label-14 flex flex-1 items-center justify-center text-gray-900">--</div>;
  }
  if (!isLoading && runs.length === 0) {
    return (
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
        <div className="my-auto">
          {isFirstStart ? <FirstStartState isPhone={false} onGetStarted={onGetStarted} /> : <NoRunsState onGetStarted={onGetStarted} />}
        </div>
      </div>
    );
  }
  return <RunsTable runs={runs} isLoading={isLoading} onSelectRun={props.onSelectRun} />;
}

export function DashboardRecentRuns(props: DashboardRecentRunsProps) {
  const runs = props.runs.slice(0, 10);
  const showTools = !props.isUnauthorized && (props.isLoading || props.runsUnknown || runs.length > 0);
  return (
    <Card className="flex min-h-[200px] flex-1 flex-col overflow-hidden p-0 md:p-0 [contain:size]">
      <CardHead
        className="shrink-0"
        title="Recent runs"
        right={
          showTools && (
            <>
              <ActionLink label="View all" onClick={props.onViewAll} />
              <ReloadButton disabled={props.isLoading} onReload={props.onReload} />
            </>
          )
        }
      />
      <RunsBody {...props} runs={runs} />
    </Card>
  );
}
