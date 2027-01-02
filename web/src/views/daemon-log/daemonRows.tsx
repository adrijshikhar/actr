import { cn } from '@/lib/utils';
import type { LogTimeMode } from '@/lib/format';
import { LEVELS, logTime } from '../runners/logFormat';
import type { DaemonEntry } from './daemonLogApi';

export function daemonEntriesAsText(entries: DaemonEntry[], timeMode: LogTimeMode) {
  return entries.map((entry) => {
    const { date, clock } = logTime(entry.time, timeMode);
    const level = entry.level ? LEVELS[entry.level].label : '';
    return [date && `${date} ${clock}`, level, entry.message, entry.fields].filter(Boolean).join('\t');
  }).join('\n');
}

/** Time and level icon; a line without both is plain text. */
function meta(entry: DaemonEntry, timeMode: LogTimeMode, dated: boolean, width: string) {
  if (!entry.time && !entry.level) return null;
  const time = logTime(entry.time, timeMode);
  const level = entry.level ? LEVELS[entry.level] : null;
  const Icon = level?.icon;
  return (
    <>
      <span className={cn('shrink-0 text-gray-900', width)}>
        {entry.time && <time dateTime={entry.time}>{dated && `${time.short} `}{time.clock}</time>}
      </span>
      {Icon && level
        ? <Icon className={cn('size-4 shrink-0', level.iconColor)} strokeWidth={1.5} role="img" aria-label={level.label} />
        : <span className="size-4 shrink-0" />}
    </>
  );
}

const textColor = (entry: DaemonEntry) => (entry.level ? LEVELS[entry.level].textColor : 'text-gray-1000');
const fieldColor = (entry: DaemonEntry) => (entry.level === 'error' ? 'text-red-900' : 'text-gray-900');

export function daemonRow(entry: DaemonEntry, timeMode: LogTimeMode, dated: boolean) {
  return (
    <div key={entry.id} data-id={entry.id} className={cn('label-13-mono flex h-6 items-center gap-3 px-4', entry.level === 'error' && 'bg-red-200')}>
      {meta(entry, timeMode, dated, dated ? 'w-[120px]' : 'w-16')}
      <span title={entry.message} className={cn('min-w-0 truncate whitespace-pre', textColor(entry))}>{entry.message}</span>
      {entry.fields && (
        <span title={entry.fields} className={cn('min-w-0 flex-1 basis-0 truncate', fieldColor(entry))}>{entry.fields}</span>
      )}
    </div>
  );
}

export function phoneDaemonRow(entry: DaemonEntry, timeMode: LogTimeMode, dated: boolean) {
  const head = meta(entry, timeMode, dated, 'label-12-mono');
  return (
    <div key={entry.id} data-id={entry.id}
      className={cn('flex flex-col gap-0.5 border-t px-4 py-2 first:border-t-0 [contain-intrinsic-size:auto_71px] [content-visibility:auto]', entry.level === 'error' && 'bg-red-200')}>
      {head && <div className="flex h-4 items-center gap-2">{head}</div>}
      <p className={cn('copy-13-mono whitespace-pre-wrap wrap-break-word', textColor(entry))}>{entry.message}</p>
      {entry.fields && <p className={cn('copy-13-mono wrap-break-word', fieldColor(entry))}>{entry.fields}</p>}
    </div>
  );
}
