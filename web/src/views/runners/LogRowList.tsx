import * as React from 'react';
import { Skeleton } from '@/components/ui/controls';
import { RowFade } from '@/components/ui/motion';
import { logLeadingRows, type LogEntry } from './logBuffer';
import type { LogState } from './logSession';
import { PHONE_ROW_HEIGHT, ROW_HEIGHT } from './useLogViewport';

export type RenderRow<E> = (entry: E) => React.ReactElement<{ className?: string }>;

export function LogSkeleton({ height = ROW_HEIGHT }: { height?: number }) {
  return (
    <div aria-hidden="true" className="flex items-center gap-3 px-4" style={{ height }}>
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

/** Entries that have faded in, for every list that shows them (card and full screen). Dropped entries leave by themselves. */
const faded = new WeakSet<LogEntry>();

function Row<E extends LogEntry>({ entry, state, renderRow }: { entry: E } & Omit<RowListProps<E>, 'endNotice'>) {
  // Decided at the first mount, so a later line does not change the element and a row that scrolls back in stays still.
  const [fade] = React.useState(() => state.fresh.includes(entry.id) && !faded.has(entry));
  React.useEffect(() => {
    if (fade) faded.add(entry);
  }, [fade, entry]);
  const row = renderRow(entry);
  return fade ? <RowFade>{row}</RowFade> : row;
}

function EndNotice({ children }: { children?: string }) {
  return <div className="label-12 flex h-6 items-center px-4 text-gray-900">{children}</div>;
}

/** Fixed-height rows: only the ones on screen plus the overscan are drawn. */
export function WindowedRows<E extends LogEntry>({ state, renderRow, endNotice, first, last, total }:
  RowListProps<E> & { first: number; last: number; total: number }) {
  const start = logLeadingRows(state);
  return (
    <div style={{ paddingTop: first * ROW_HEIGHT, paddingBottom: (total - last) * ROW_HEIGHT }}>
      {Array.from({ length: last - first }, (_, index) => {
        const position = first + index;
        const entry = state.entries[position - start];
        if (entry) return <Row key={entry.id} entry={entry} state={state} renderRow={renderRow} />;
        if (position !== 0 || state.hasOlder) return <LogSkeleton key={`pending-${position}`} />;
        return <EndNotice key="end">{endNotice}</EndNotice>;
      })}
    </div>
  );
}

/** Rows that wrap: the browser skips the ones off screen (content-visibility). */
export function FlowRows<E extends LogEntry>({ state, renderRow, endNotice }: RowListProps<E>) {
  if (!state.entries.length) return null;
  return (
    <div className="border-b">
      {state.hasOlder && !state.stalled && <LogSkeleton height={PHONE_ROW_HEIGHT} />}
      {!state.hasOlder && endNotice && <EndNotice>{endNotice}</EndNotice>}
      {state.entries.map((entry) => <Row key={entry.id} entry={entry} state={state} renderRow={renderRow} />)}
      {state.hasNewer && <LogSkeleton height={PHONE_ROW_HEIGHT} />}
    </div>
  );
}
