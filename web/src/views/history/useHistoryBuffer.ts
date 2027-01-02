import * as React from 'react';
import { fetchRuns, isUnauthorizedError, type RunRecord } from '@/lib/api';
import {
  buildRunsQueryParams,
  getBufferWindow,
  getMissingPageRanges,
  HISTORY_PAGE_SIZE,
  pruneBufferPages,
  splitRunsIntoPages,
  type HistoryFilters,
} from './historyBuffer';

function requestRuns(filters: HistoryFilters, page: number, pageCount: number, signal: AbortSignal) {
  const offset = (page - 1) * HISTORY_PAGE_SIZE;
  return fetchRuns(buildRunsQueryParams(filters, offset, pageCount * HISTORY_PAGE_SIZE), signal);
}

async function readPage(filters: HistoryFilters, target: number, pageCount: number, signal: AbortSignal) {
  let page = target;
  while (true) {
    const result = await requestRuns(filters, page, pageCount, signal);
    const lastPage = getBufferWindow(page, result.total).totalPages;
    if (page <= lastPage || signal.aborted) return { ...result, page };
    page = lastPage;
  }
}

interface HistoryState {
  page: number;
  total: number | null;
  runs: RunRecord[];
  loading: boolean;
  error: 'unauthorized' | 'request' | null;
}

function useHistoryRequests(filters: HistoryFilters, disabled: boolean) {
  const source = React.useRef({ filters, disabled });
  source.current = { filters, disabled };
  const cache = React.useRef(new Map<number, RunRecord[]>());
  const currentPage = React.useRef(1);
  const ready = React.useRef(false);
  // The filters and total of the rows on screen.
  const shown = React.useRef<{ key: string; total: number | null }>({ key: '', total: null });
  const foreground = React.useRef<AbortController | null>(null);
  const background = React.useRef<AbortController | null>(null);

  const cancel = React.useCallback(() => {
    foreground.current?.abort();
    background.current?.abort();
    foreground.current = null;
    background.current = null;
  }, []);

  const prefetch = React.useCallback(async (page: number, total: number) => {
    background.current?.abort();
    const ctrl = new AbortController();
    background.current = ctrl;
    const { filters } = source.current;
    const { startPage, endPage } = getBufferWindow(page, total);
    cache.current = pruneBufferPages(cache.current, startPage, endPage);
    const missing = getMissingPageRanges(cache.current, startPage, endPage);

    for (const range of missing) {
      try {
        const { runs } = await requestRuns(filters, range.startPage, range.pageCount, ctrl.signal);
        if (ctrl.signal.aborted || runs.length === 0) return;
        for (const [page, pageRuns] of splitRunsIntoPages(runs, range.offset)) {
          cache.current.set(page, pageRuns);
        }
      } catch {
        // The visible page can still be loaded normally when selected.
        return;
      }
    }
  }, []);

  return { source, cache, currentPage, ready, shown, foreground, cancel, prefetch };
}

function useLoadPage(
  requests: ReturnType<typeof useHistoryRequests>,
  setState: React.Dispatch<React.SetStateAction<HistoryState>>
) {
  const { source, cache, currentPage, ready, shown, foreground, cancel, prefetch } = requests;
  return React.useCallback(async (target: number, pageCount: number, showLoading: boolean) => {
    if (source.current.disabled) return;
    foreground.current?.abort();
    const ctrl = new AbortController();
    foreground.current = ctrl;
    if (showLoading) setState((state) => ({ ...state, loading: true, error: null }));

    const key = JSON.stringify(source.current.filters);
    try {
      const result = await readPage(source.current.filters, target, pageCount, ctrl.signal);
      if (ctrl.signal.aborted) return;
      const { page, total, runs, offset } = result;
      const before = cache.current.get(page);
      // A new or removed run shifts every page boundary, so the other buffered pages are out of date.
      const moved = ready.current && (total !== shown.current.total
        || (before !== undefined && (before.length !== runs.length || before.some((run, i) => run.id !== runs[i].id))));
      if (page !== target || (moved && pageCount === 1)) cache.current.clear();
      shown.current = { key, total };
      for (const [cachedPage, pageRuns] of splitRunsIntoPages(runs, offset)) {
        cache.current.set(cachedPage, pageRuns);
      }
      ready.current = true;
      currentPage.current = page;
      setState({ page, total, runs: cache.current.get(page) ?? [], loading: false, error: null });
      if (pageCount > 1 || page !== target || moved) void prefetch(page, total);
    } catch (err) {
      if (ctrl.signal.aborted) return;
      const unauthorized = isUnauthorizedError(err);
      if (unauthorized) {
        cancel();
        cache.current.clear();
        ready.current = false;
      }
      const stale = shown.current.key !== key;
      setState((state) => ({
        ...state,
        ...(unauthorized || stale ? { runs: [], total: null } : {}),
        loading: false,
        error: unauthorized ? 'unauthorized' : 'request',
      }));
    } finally {
      if (foreground.current === ctrl) foreground.current = null;
    }
  }, [source, cache, currentPage, ready, shown, foreground, cancel, prefetch, setState]);
}

export function useHistoryBuffer(filters: HistoryFilters, initialRuns: RunRecord[], disabled: boolean) {
  const { q, status, repo, endedSince } = filters;
  const requests = useHistoryRequests(filters, disabled);
  const { cache, currentPage, ready, shown, foreground, cancel, prefetch } = requests;
  const [state, setState] = React.useState<HistoryState>(() => {
    const unfiltered = status === 'all' && !endedSince;
    if (unfiltered) shown.current.key = JSON.stringify(filters);
    return {
      page: 1, total: null, runs: unfiltered ? initialRuns.slice(0, HISTORY_PAGE_SIZE) : [],
      loading: !disabled, error: null,
    };
  });
  const loadPage = useLoadPage(requests, setState);

  React.useEffect(() => {
    ready.current = false;
    currentPage.current = 1;
    cache.current.clear();
    setState((previous) => ({
      page: 1, total: null, runs: disabled ? [] : previous.runs, loading: !disabled, error: null,
    }));
    if (!disabled) void loadPage(1, 3, true);
    return cancel;
  }, [q, status, repo, endedSince, disabled, cancel, cache, currentPage, loadPage, ready]);

  const goToPage = (page: number) => {
    if (state.total === null || disabled) return;
    const target = Math.max(1, Math.min(page, getBufferWindow(page, state.total).totalPages));
    if (target === currentPage.current) return;
    cancel();
    currentPage.current = target;
    const cached = cache.current.get(target);
    setState({ page: target, total: state.total, runs: cached ?? [], loading: !cached, error: null });
    if (cached) void prefetch(target, state.total);
    else void loadPage(target, getBufferWindow(target, state.total).endPage - target + 1, true);
  };

  const refreshVisiblePage = React.useCallback(async () => {
    if (foreground.current) return;
    await loadPage(currentPage.current, ready.current ? 1 : 3, false);
  }, [currentPage, foreground, loadPage, ready]);

  return { ...state, goToPage, refreshVisiblePage };
}
