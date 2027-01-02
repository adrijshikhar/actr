import { cn } from '@/lib/utils';
import type { LogTimeMode } from '@/lib/format';
import { LEVELS, logTime } from './logFormat';
import type { RunnerEvent } from './runnerEventsApi';

export function runnerEventsAsText(events: RunnerEvent[], timeMode: LogTimeMode) {
  return events.map((event) => {
    const { date, clock } = logTime(event.at, timeMode);
    const count = event.count > 1 ? `\t${event.count} times` : '';
    return `${date} ${clock}\t${LEVELS[event.level].label}\t${event.runner}\t${event.message}${count}`;
  }).join('\n');
}

function lastSeen(event: RunnerEvent, timeMode: LogTimeMode) {
  if (event.count <= 1) return undefined;
  const { date, clock } = logTime(event.last_at, timeMode);
  return `Last seen ${date} ${clock}`;
}

export function runnerRow(event: RunnerEvent, timeMode: LogTimeMode, dated: boolean) {
  const level = LEVELS[event.level];
  const Icon = level.icon;
  const time = logTime(event.at, timeMode);
  return (
    <div key={event.id} data-id={event.id} className={cn('label-13-mono flex h-6 items-center gap-3 px-4', event.level === 'error' && 'bg-red-200')}>
      <time dateTime={event.at} className={cn('shrink-0 text-gray-900', dated ? 'w-[120px]' : 'w-16')}>
        {dated && `${time.short} `}{time.clock}
      </time>
      <Icon className={cn('size-4 shrink-0', level.iconColor)} strokeWidth={1.5} role="img" aria-label={level.label} />
      <span title={event.runner} className="w-[168px] shrink-0 truncate text-gray-900">{event.runner}</span>
      <span title={event.message} className={cn('min-w-0 flex-1 truncate', level.textColor)}>{event.message}</span>
      {event.count > 1 && (
        <span className="label-12 shrink-0 font-sans tabular-nums text-gray-900" title={lastSeen(event, timeMode)}>{event.count} times</span>
      )}
    </div>
  );
}

/** `oneLine` cuts the text, for the card on the Runners page. */
export function phoneRunnerRow(event: RunnerEvent, timeMode: LogTimeMode, dated: boolean, oneLine = false) {
  const level = LEVELS[event.level];
  const Icon = level.icon;
  const time = logTime(event.at, timeMode);
  return (
    <div key={event.id} data-id={event.id}
      className={cn('flex flex-col gap-0.5 border-t px-4 py-2 first:border-t-0 [contain-intrinsic-size:auto_53px] [content-visibility:auto]', event.level === 'error' && 'bg-red-200')}>
      <div className="flex h-4 items-center gap-2">
        <time dateTime={event.at} className="label-12-mono shrink-0 text-gray-900">{dated && `${time.short} `}{time.clock}</time>
        <Icon className={cn('size-4 shrink-0', level.iconColor)} strokeWidth={1.5} role="img" aria-label={level.label} />
        <span className="label-12 min-w-0 truncate text-gray-900">{event.runner}</span>
        {event.count > 1 && (
          <span className="label-12 ml-auto shrink-0 tabular-nums text-gray-900" title={lastSeen(event, timeMode)}>{event.count} times</span>
        )}
      </div>
      <p className={cn('copy-13', oneLine ? 'truncate' : 'wrap-break-word', level.textColor)} title={oneLine ? event.message : undefined}>
        {event.message}
      </p>
    </div>
  );
}
