import { request } from '@/lib/api';
import { openEventStream } from '@/lib/eventStream';
import type { LogStreamHandlers } from './logSession';

export type RunnerEventLevel = 'info' | 'warning' | 'error';

export interface RunnerEvent {
  id: number;
  at: string;
  last_at: string;
  level: RunnerEventLevel;
  runner: string;
  message: string;
  count: number;
  run_id?: string;
}

export interface RunnerEventFilters {
  q: string;
  runner: string;
  level: '' | RunnerEventLevel;
}

interface RunnerEventPage {
  events: RunnerEvent[];
  has_more: boolean;
  cursor: number;
}

export const EMPTY_RUNNER_FILTERS: RunnerEventFilters = { q: '', runner: '', level: '' };

function runnerEventQuery(filters: RunnerEventFilters) {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, value);
  }
  return query;
}

export function fetchRunnerEvents(
  filters: RunnerEventFilters,
  page: { limit: number; before?: number; after?: number },
  signal: AbortSignal
) {
  const query = runnerEventQuery(filters);
  query.set('limit', String(page.limit));
  if (page.before) query.set('before', String(page.before));
  if (page.after) query.set('after', String(page.after));
  return request<RunnerEventPage>(`/api/runner-events?${query}`, { signal });
}

export function openRunnerEventStream(
  filters: RunnerEventFilters,
  cursor: number,
  handlers: LogStreamHandlers<RunnerEvent>
) {
  const query = runnerEventQuery(filters);
  query.set('cursor', String(cursor));
  const close = openEventStream(`/api/runner-events/stream?${query}`, {
    open: handlers.open,
    error: handlers.error,
    event: (type, data, lastEventId) => {
      if (type !== 'runner-event') return;
      try {
        handlers.event(JSON.parse(data) as RunnerEvent, Number(lastEventId));
      } catch {
        close();
        handlers.error();
      }
    },
  });
  return close;
}
