import { request } from '@/lib/api';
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
  const source = new EventSource(`/api/daemon-log/stream?${daemonQuery({ ...filters, cursor })}`);
  source.onopen = handlers.open;
  source.onerror = handlers.error;
  const receive = (message: MessageEvent<string>) => {
    try {
      handlers.event(JSON.parse(message.data) as DaemonEntry, Number(message.lastEventId));
    } catch {
      handlers.error();
    }
  };
  const reset = () => handlers.reset?.();
  source.addEventListener('daemon-log', receive as EventListener);
  source.addEventListener('reset', reset);
  return () => {
    source.onopen = null;
    source.onerror = null;
    source.removeEventListener('daemon-log', receive as EventListener);
    source.removeEventListener('reset', reset);
    source.close();
  };
}
