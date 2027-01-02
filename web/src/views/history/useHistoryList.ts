import * as React from 'react';
import { fetchRun, fetchRuns, isUnauthorizedError, type RunRecord } from '@/lib/api';
import { normalizeStatus } from '@/lib/status';
import { buildRunsQueryParams, HISTORY_PAGE_SIZE, type HistoryFilters } from './historyBuffer';

const FIRST_LOAD = HISTORY_PAGE_SIZE * 3;
const NEXT_LOAD = HISTORY_PAGE_SIZE * 2;

interface ListState {
  runs: RunRecord[];
  total: number | null;
  loading: boolean;
  loadingMore: boolean;
  error: 'unauthorized' | 'request' | 'more' | null;
}

function unique(runs: RunRecord[], taken: RunRecord[]) {
  const ids = new Set(taken.map((run) => run.id));
  return runs.filter((run) => !ids.has(run.id));
}

/** The newest page replaces the top of the list; older rows stay if the two still meet. */
function mergeNewest(previous: RunRecord[], newest: RunRecord[], total: number): RunRecord[] {
  if (total <= newest.length) return newest;
  const last = newest[newest.length - 1]?.id;
  const at = previous.findIndex((run) => run.id === last);
  return at < 0 ? newest : [...newest, ...unique(previous.slice(at + 1), newest)];
}

/** Asks one by one for the active runs that the newest page no longer holds. */
async function readOlderActive(loaded: RunRecord[], newest: RunRecord[], signal: AbortSignal) {
  const older = unique(loaded, newest).filter((run) => ['running', 'queued', 'waiting'].includes(normalizeStatus(run.status)));
  const answers = await Promise.allSettled(older.map((run) => fetchRun(run.id, signal)));
  return new Map(answers.flatMap((a) => (a.status === 'fulfilled' ? [[a.value.id, a.value] as const] : [])));
}

function failed(state: ListState, err: unknown, kind: 'request' | 'more'): ListState {
  if (isUnauthorizedError(err)) {
    return { runs: [], total: null, loading: false, loadingMore: false, error: 'unauthorized' };
  }
  return { ...state, loading: false, loadingMore: false, error: kind };
}

/**
 * The phone list: one growing list, loaded ahead of the scrolling.
 * shortcut: loaded rows stay in memory and only the newest page is polled; window them if a list gets slow.
 */
export function useHistoryList(filters: HistoryFilters, disabled: boolean) {
  const { q, status, repo, endedSince } = filters;
  const [state, setState] = React.useState<ListState>({
    runs: [], total: null, loading: !disabled, loadingMore: false, error: null,
  });
  const latest = React.useRef({ filters, state });
  latest.current = { filters, state };
  const request = React.useRef(new AbortController());
  const busy = React.useRef(false);
  // The request generation that a poll is running for: polls never overlap.
  const polling = React.useRef<AbortSignal | null>(null);
  const shownKey = React.useRef('');

  const load = React.useCallback(async (offset: number, limit: number) => {
    const { signal } = request.current;
    const result = await fetchRuns(buildRunsQueryParams(latest.current.filters, offset, limit), signal);
    return signal.aborted ? null : result;
  }, []);

  // quiet: a poll after a failure must not flash the skeleton over the error.
  const loadFirst = React.useCallback(async (quiet = false) => {
    const { signal } = request.current;
    busy.current = true;
    const key = JSON.stringify(latest.current.filters);
    if (!quiet) setState((s) => ({ ...s, total: null, loading: true, loadingMore: false, error: null }));
    try {
      const result = await load(0, FIRST_LOAD);
      if (!result) return;
      shownKey.current = key;
      setState({ runs: result.runs, total: result.total, loading: false, loadingMore: false, error: null });
    } catch (err) {
      const stale = shownKey.current !== key;
      if (!signal.aborted) setState((s) => failed(stale ? { ...s, runs: [] } : s, err, 'request'));
    } finally {
      if (!signal.aborted) busy.current = false;
    }
  }, [load]);

  React.useEffect(() => {
    if (disabled) return;
    const controller = new AbortController();
    request.current = controller;
    void loadFirst();
    return () => controller.abort();
  }, [q, status, repo, endedSince, disabled, loadFirst]);

  const loadMore = React.useCallback(async () => {
    const { runs, total, error } = latest.current.state;
    if (busy.current || total === null || error || runs.length >= total) return;
    const { signal } = request.current;
    busy.current = true;
    setState((s) => ({ ...s, loadingMore: true }));
    try {
      const result = await load(runs.length, NEXT_LOAD);
      if (!result) return;
      setState((s) => ({
        ...s,
        runs: [...s.runs, ...unique(result.runs, s.runs)],
        total: result.runs.length === 0 ? s.runs.length : result.total,
        loadingMore: false,
      }));
    } catch (err) {
      if (!signal.aborted) setState((s) => failed(s, err, 'more'));
    } finally {
      if (!signal.aborted) busy.current = false;
    }
  }, [load]);

  const refresh = React.useCallback(async () => {
    if (disabled || busy.current) return;
    if (latest.current.state.total === null) return loadFirst(true);
    const { signal } = request.current;
    if (polling.current === signal) return;
    polling.current = signal;
    try {
      const result = await load(0, HISTORY_PAGE_SIZE);
      if (!result) return;
      const updated = await readOlderActive(latest.current.state.runs, result.runs, signal);
      if (signal.aborted) return;
      setState((s) => ({
        ...s,
        runs: mergeNewest(s.runs, result.runs, result.total).map((run) => updated.get(run.id) ?? run),
        total: result.total,
        error: s.error === 'more' ? 'more' : null,
      }));
    } catch (err) {
      if (!signal.aborted) setState((s) => failed(s, err, s.error === 'more' ? 'more' : 'request'));
    } finally {
      if (polling.current === signal) polling.current = null;
    }
  }, [disabled, load, loadFirst]);

  const retry = React.useCallback(() => {
    if (latest.current.state.error !== 'more') return void refresh();
    latest.current.state = { ...latest.current.state, error: null };
    setState((s) => ({ ...s, error: null }));
    void loadMore();
  }, [loadMore, refresh]);

  return { ...state, loadMore, refresh, retry };
}
