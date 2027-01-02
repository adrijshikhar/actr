import * as React from 'react';
import { ArrowDown } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import type { LogEntry } from './logBuffer';
import type { LogState } from './logSession';
import { FlowRows, LogSkeleton, WindowedRows, type RenderRow } from './LogRowList';
import { useLogViewport } from './useLogViewport';

export interface LogTexts {
  failed: string;
  /** `entry` and `entries`, or `line` and `lines`. */
  one: string;
  many: string;
  emptyTitle: string;
  emptyText: string;
  endNotice?: string;
}

export interface LogController<E extends LogEntry> {
  state: LogState<E>;
  session: React.RefObject<{
    setViewport: (following: boolean, direction: 'older' | 'newer') => void;
    loadPage: (direction: 'older' | 'newer') => void;
    loadOlder: () => void;
  } | null>;
  reload: () => void;
}

interface LogBodyProps<E extends LogEntry> {
  log: LogController<E>;
  node: HTMLDivElement | null;
  setNode: (node: HTMLDivElement | null) => void;
  renderRow: RenderRow<E>;
  texts: LogTexts;
  labelledBy: string;
  phone: boolean;
  filtered: boolean;
  onClearFilters: () => void;
  copyMessage?: string;
  /** Where the new-entries button sits. */
  buttonClass?: string;
}

function Notice({ children }: { children: React.ReactNode }) {
  return <div className="label-14 flex shrink-0 flex-wrap items-center gap-3 border-b px-4 py-2 md:px-6">{children}</div>;
}

function EmptyLog<E extends LogEntry>({ log, texts, phone, filtered, onClearFilters, skeletons }:
  LogBodyProps<E> & { skeletons: number }) {
  const { state } = log;
  if (state.loading || (state.hasOlder && !state.stalled)) {
    return <div className="h-full overflow-hidden">{Array.from({ length: skeletons }, (_, index) => <LogSkeleton key={index} />)}</div>;
  }
  if (state.stalled) return null;
  return (
    <div className="flex h-full min-h-24 flex-col items-center justify-center gap-4 p-4 text-center" role="status">
      {filtered ? (
        <>
          <p className="copy-14 text-gray-900">No {texts.many} match these filters.</p>
          <Button variant="secondary" size={phone ? 'large' : 'small'} onClick={onClearFilters}>Clear filters</Button>
        </>
      ) : (
        <>
          <h3 className="heading-16">{texts.emptyTitle}</h3>
          <p className="copy-14 text-gray-900">{texts.emptyText}</p>
        </>
      )}
    </div>
  );
}

/** States, scroll area and the new-entries button of the runner log and the daemon log. */
export function LogBody<E extends LogEntry>(props: LogBodyProps<E>) {
  const { log, node, setNode, renderRow, texts, phone } = props;
  const { state, session, reload } = log;
  const view = useLogViewport(node, state, phone, session, reload);
  const rows = { state, renderRow, endNotice: texts.endNotice };
  const size = phone ? 'large' : 'small';
  return (
    <>
      {state.failed && (
        <Notice>
          <span role="alert">{texts.failed}</span>
          <Button variant="secondary" size={size} onClick={reload}>Try again</Button>
        </Notice>
      )}
      {state.stalled && (
        <Notice>
          <Button variant="secondary" size={size} onClick={() => session.current?.loadOlder()}>Load older {texts.many}</Button>
        </Notice>
      )}
      <div className="relative flex min-h-0 flex-1 flex-col">
        <div ref={setNode} role="log" aria-labelledby={props.labelledBy} aria-live="off" aria-busy={state.loading || undefined}
          tabIndex={0} onScroll={view.onScroll}
          className={cn('relative min-h-0 flex-1 overflow-y-auto overscroll-contain [overflow-anchor:none] focus-visible:-outline-offset-2', !phone && 'py-2')}>
          {phone ? <FlowRows {...rows} /> : <WindowedRows {...rows} {...view.window} />}
          {!state.entries.length && !state.failed && <EmptyLog {...props} skeletons={view.skeletonCount} />}
        </div>
        {state.newCount > 0 && (
          <Button variant="secondary" size={size} onClick={view.jumpToNewest}
            className={cn('absolute bottom-4 border-gray-500', props.buttonClass ?? 'right-4 md:right-[120px]')}>
            <ArrowDown className="size-4" aria-hidden="true" />
            {state.newCount} new {state.newCount === 1 ? texts.one : texts.many}
          </Button>
        )}
        <p role="status" className="sr-only">{props.copyMessage}</p>
      </div>
    </>
  );
}
