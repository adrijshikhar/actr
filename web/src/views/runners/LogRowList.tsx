import * as React from 'react';
import { Skeleton } from '@/components/ui/controls';
import { RowFade } from '@/components/ui/motion';
import { logLeadingRows, type LogEntry } from './logBuffer';
import type { LogState } from './logSession';
import { ROW_HEIGHT } from './useLogViewport';

export type RenderRow<E> = (entry: E) => React.ReactElement<{ className?: string }>;

export function LogSkeleton({ height = ROW_HEIGHT }: { height?: number }) {
  return (
    <div aria-hidden="true" className="flex items-center gap-3 px-4 md:px-6" style={{ height }}>
      <Skeleton className="h-3 w-16" />
      <Skeleton className="size-4" />
      <Skeleton className="h-3 w-40 max-w-full" />
    </div>
  );
}

interface RowListProps<E extends LogEntry> {
  state: LogState<E>;
  renderRow: RenderRow<E>;
  endNotice?: string;
}

function Row<E extends LogEntry>({ entry, state, renderRow, faded }:
  { entry: E; faded: Set<number> } & Omit<RowListProps<E>, 'endNotice'>) {
  // Decided at the first mount, so a later line does not change the element and a row that scrolls back in stays still.
  const [fade] = React.useState(() => state.fresh.includes(entry.id) && !faded.has(entry.id));
  React.useEffect(() => {
    if (fade) faded.add(entry.id);
  }, [fade, entry.id, faded]);
  const row = renderRow(entry);
  return fade ? <RowFade>{row}</RowFade> : row;
}

function EndNotice({ children }: { children?: string }) {
  return <div className="label-12 flex h-8 items-center px-4 text-gray-900 md:px-6">{children}</div>;
}

/** Fixed 32 px rows: only the ones on screen plus the overscan are drawn. */
export function WindowedRows<E extends LogEntry>({ state, renderRow, endNotice, first, last, total }:
  RowListProps<E> & { first: number; last: number; total: number }) {
  const start = logLeadingRows(state);
  const faded = React.useRef(new Set<number>()).current;
  return (
    <div style={{ paddingTop: first * ROW_HEIGHT, paddingBottom: (total - last) * ROW_HEIGHT }}>
      {Array.from({ length: last - first }, (_, index) => {
        const position = first + index;
        const entry = state.entries[position - start];
        if (entry) return <Row key={entry.id} entry={entry} state={state} renderRow={renderRow} faded={faded} />;
        if (position !== 0 || state.hasOlder) return <LogSkeleton key={`pending-${position}`} />;
        return <EndNotice key="end">{endNotice}</EndNotice>;
      })}
    </div>
  );
}

/** Rows that wrap: the browser skips the ones off screen (content-visibility). */
export function FlowRows<E extends LogEntry>({ state, renderRow, endNotice }: RowListProps<E>) {
  const faded = React.useRef(new Set<number>()).current;
  if (!state.entries.length) return null;
  return (
    <div className="border-b">
      {state.hasOlder && !state.stalled && <LogSkeleton height={76} />}
      {!state.hasOlder && endNotice && <EndNotice>{endNotice}</EndNotice>}
      {state.entries.map((entry) => <Row key={entry.id} entry={entry} state={state} renderRow={renderRow} faded={faded} />)}
      {state.hasNewer && <LogSkeleton height={76} />}
    </div>
  );
}
