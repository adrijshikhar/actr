import { CircleX, Info, TriangleAlert } from 'lucide-react';
import { SkeletonBlock } from '@/components/ui/empty-state';
import { formatClockTime, type LogTimeMode } from '@/lib/format';
import { cn } from '@/lib/utils';
import { logLeadingRows, type RunnerLogRows as LogRows } from './runnerLogBuffer';
import type { RunnerEvent } from './runnerEventsApi';

const LEVELS = {
  info: { label: 'Info', icon: Info, iconColor: 'text-actr-muted-text', textColor: 'text-actr-fg' },
  warning: { label: 'Warning', icon: TriangleAlert, iconColor: 'text-actr-warn-solid', textColor: 'text-actr-warn' },
  error: { label: 'Error', icon: CircleX, iconColor: 'text-actr-err', textColor: 'text-actr-err' },
} as const;

const DATE_FORMAT = {
  local: new Intl.DateTimeFormat('sv-SE'),
  utc: new Intl.DateTimeFormat('sv-SE', { timeZone: 'UTC' }),
};

function runnerEventTime(at: string, timeMode: LogTimeMode) {
  const date = new Date(at);
  const clock = formatClockTime(date, timeMode);
  if (clock === '—') return { date: '', clock };
  return { date: DATE_FORMAT[timeMode].format(date), clock };
}

export function runnerEventsAsText(events: RunnerEvent[], timeMode: LogTimeMode) {
  return events.map((event) => {
    const { date, clock } = runnerEventTime(event.at, timeMode);
    const count = event.count > 1 ? `\t${event.count} times` : '';
    return `${date} ${clock}\t${LEVELS[event.level].label}\t${event.runner}\t${event.message}${count}`;
  }).join('\n');
}

function RunnerLogRow({ event, timeMode, allRunners }: { event: RunnerEvent; timeMode: LogTimeMode; allRunners: boolean }) {
  const level = LEVELS[event.level];
  const Icon = level.icon;
  const time = runnerEventTime(event.at, timeMode);
  const last = event.count > 1 ? runnerEventTime(event.last_at, timeMode) : null;
  return (
    <div className={cn(
      'grid h-10 grid-cols-[auto_14px_minmax(0,1fr)_64px] grid-rows-2 items-center gap-x-2 px-4 font-mono text-[12px] leading-5',
      'md:h-5 md:grid-cols-[auto_14px_minmax(0,152px)_minmax(0,1fr)_64px] md:grid-rows-1 md:gap-x-3',
      event.level === 'error' && 'bg-actr-err-bg'
    )}>
      <time dateTime={event.at} className="text-actr-chart-axis">
        <span className="hidden md:inline">{time.date} </span>{time.clock}
      </time>
      <Icon className={cn('size-3.5', level.iconColor)} role="img" aria-label={level.label} />
      <span title={event.runner} className={cn('truncate text-actr-muted-text', !allRunners && 'invisible md:visible')}>{event.runner}</span>
      <span title={event.message} className={cn('col-span-4 row-start-2 truncate md:col-span-1 md:row-start-1', level.textColor)}>{event.message}</span>
      <span className="col-start-4 row-start-1 truncate text-right text-actr-chart-axis md:col-start-5"
        title={last ? `Last seen ${last.date} ${last.clock}` : undefined}>
        {last && `${event.count} times`}
      </span>
    </div>
  );
}

export function RunnerLogSkeleton({ rowHeight }: { rowHeight: number }) {
  return (
    <div aria-hidden="true" className="flex items-center gap-3 px-4" style={{ height: rowHeight }}>
      <SkeletonBlock className="h-2 w-16 md:w-28" />
      <SkeletonBlock className="size-2" />
      <SkeletonBlock className="h-2 w-24" />
      <SkeletonBlock className="hidden h-2 w-40 md:block" />
    </div>
  );
}

interface RowsProps {
  rows: LogRows;
  timeMode: LogTimeMode;
  allRunners: boolean;
  first: number;
  last: number;
  total: number;
  rowHeight: number;
}

export function RunnerLogRows({ rows, timeMode, allRunners, first, last, total, rowHeight }: RowsProps) {
  const start = logLeadingRows(rows);
  return (
    <div style={{ paddingTop: first * rowHeight, paddingBottom: (total - last) * rowHeight }}>
      {Array.from({ length: last - first }, (_, index) => {
        const position = first + index;
        const event = rows.entries[position - start];
        if (event) return <RunnerLogRow key={event.id} event={event} timeMode={timeMode} allRunners={allRunners} />;
        if (position !== 0 || rows.hasOlder) return <RunnerLogSkeleton key={`pending-${position}`} rowHeight={rowHeight} />;
        return (
          <div key="end" className="flex items-center px-4 text-[12px] text-actr-muted-text" style={{ height: rowHeight }}>
            Older entries were removed after 30 days.
          </div>
        );
      })}
    </div>
  );
}
