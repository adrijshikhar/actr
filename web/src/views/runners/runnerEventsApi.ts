import { request } from '@/lib/api';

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
  level: '' | 'warning' | 'error';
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
  handlers: { open: () => void; error: () => void; event: (event: RunnerEvent, cursor: number) => void }
) {
  const query = runnerEventQuery(filters);
  query.set('cursor', String(cursor));
  const source = new EventSource(`/api/runner-events/stream?${query}`);
  source.onopen = handlers.open;
  source.onerror = handlers.error;
  const receive = (message: MessageEvent<string>) => {
    try {
      handlers.event(JSON.parse(message.data) as RunnerEvent, Number(message.lastEventId));
    } catch {
      handlers.error();
    }
  };
  source.addEventListener('runner-event', receive as EventListener);
  return () => {
    source.onopen = null;
    source.onerror = null;
    source.removeEventListener('runner-event', receive as EventListener);
    source.close();
  };
}
