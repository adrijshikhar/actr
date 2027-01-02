import { request } from '@/lib/api';
import { openEventStream } from '@/lib/eventStream';
import type { LogPage, LogStreamHandlers } from '../runners/logSession';

export interface DaemonEntry {
  id: number;
  /** Empty for a line that is not structured. */
  time: string;
  level: '' | 'info' | 'warning' | 'error';
  message: string;
  fields: string;
}

export interface DaemonLogFilters {
  q: string;
  level: DaemonEntry['level'];
}

export const EMPTY_DAEMON_FILTERS: DaemonLogFilters = { q: '', level: '' };

function daemonQuery(values: Record<string, string | number | undefined>) {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(values)) {
    if (value) query.set(key, String(value));
  }
  return query;
}

export function fetchDaemonLog(
  filters: DaemonLogFilters,
  page: { limit: number; before?: number; after?: number },
  signal: AbortSignal
) {
  return request<LogPage<DaemonEntry>>(`/api/daemon-log?${daemonQuery({ ...filters, ...page })}`, { signal });
}

export function openDaemonLogStream(filters: DaemonLogFilters, cursor: number, handlers: LogStreamHandlers<DaemonEntry>) {
  const close = openEventStream(`/api/daemon-log/stream?${daemonQuery({ ...filters, cursor })}`, {
    open: handlers.open,
    error: handlers.error,
    event: (type, data, lastEventId) => {
      if (type === 'reset') {
        handlers.reset?.();
        return;
      }
      if (type !== 'daemon-log') return;
      try {
        handlers.event(JSON.parse(data) as DaemonEntry, Number(lastEventId));
      } catch {
        close();
        handlers.error();
      }
    },
  });
  return close;
}
