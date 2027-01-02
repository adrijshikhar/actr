import * as React from 'react';
import type { RunRecord } from '@/lib/api';
import { ReloadButton } from '@/components/ui/button';
import { ActionLink, Card, CardHead } from '@/components/ui/card';
import { RowFade } from '@/components/ui/motion';
import { Table, TableBody } from '@/components/ui/table';
import { cn } from '@/lib/utils';
import { RUN_TABLE_FIT, RunLoadingRows, RunRow, RunTableHeader } from '../history/HistoryTable';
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

const MAX_ROWS = 20;
const HEAD_HEIGHT = 32;
const ROW_HEIGHT = 36;

/** A row that was not there at the first load fades in; the answer for an id never changes. */
function useIsNewRow(runs: RunRecord[], isLoading: boolean) {
  const first = React.useRef<Set<string> | null>(null);
  if (!isLoading && !first.current) first.current = new Set(runs.map((run) => run.id));
  return (id: string) => Boolean(first.current) && !first.current?.has(id);
}

/** How many whole rows the body has room for; 20 while the height is not known. */
function useRowsThatFit() {
  const [node, setNode] = React.useState<HTMLDivElement | null>(null);
  const [rows, setRows] = React.useState(MAX_ROWS);
  React.useLayoutEffect(() => {
    if (!node) return;
    const measure = () => {
      const height = node.clientHeight;
      if (height) setRows(Math.max(1, Math.min(MAX_ROWS, Math.floor((height - HEAD_HEIGHT) / ROW_HEIGHT))));
    };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, [node]);
  return [setNode, rows] as const;
}

function RunsTable({ runs, isLoading, onSelectRun }: Pick<DashboardRecentRunsProps, 'runs' | 'isLoading' | 'onSelectRun'>) {
  const isNew = useIsNewRow(runs, isLoading);
  const [body, rows] = useRowsThatFit();
  return (
    <div ref={body} className={cn('min-h-0 flex-1 overflow-hidden', RUN_TABLE_FIT)}>
      <Table>
        <RunTableHeader />
        <TableBody>
          {isLoading ? (
            <RunLoadingRows count={rows} />
          ) : (
            runs.slice(0, rows).map((run) => {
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
    return <div className="label-13 flex flex-1 items-center justify-center text-gray-900">--</div>;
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
  const runs = props.runs.slice(0, MAX_ROWS);
  const showTools = !props.isUnauthorized && (props.isLoading || props.runsUnknown || runs.length > 0);
  return (
    <Card className="flex min-h-40 flex-1 flex-col overflow-hidden p-0 md:p-0 contain-[size]">
      <CardHead
        className="shrink-0"
        title="Recent runs"
        right={
          showTools && (
            <div className="flex items-center gap-3">
              <ActionLink label="View all" onClick={props.onViewAll} />
              <ReloadButton disabled={props.isLoading} onReload={props.onReload} />
            </div>
          )
        }
      />
      <RunsBody {...props} runs={runs} />
    </Card>
  );
}
