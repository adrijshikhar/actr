import * as React from 'react';
import { fetchRuns, type RunRecord } from '@/lib/api';
import {
  buildRunsQueryParams,
  getBufferWindow,
  getMissingPageRanges,
  HISTORY_PAGE_SIZE,
  pruneBufferPages,
  splitRunsIntoPages,
  type HistoryFilters,
  type MissingPageRange,
} from './historyBuffer';

function isAbortError(err: unknown): boolean {
  return err instanceof DOMException && err.name === 'AbortError';
}

function mergeRangeIntoPages(pages: Map<number, RunRecord[]>, runs: RunRecord[], range: MissingPageRange) {
  const split = splitRunsIntoPages(runs, range.offset, HISTORY_PAGE_SIZE);
  for (let i = 0; i < range.pageCount; i += 1) {
    const p = range.startPage + i;
    const bucket = split.get(p);
    if (bucket) pages.set(p, bucket);
    else if (i === 0 && runs.length === 0) pages.set(p, []);
  }
}

interface BufferRefs {
  pages: React.MutableRefObject<Map<number, RunRecord[]>>;
  epoch: React.MutableRefObject<number>;
  page: React.MutableRefObject<number>;
  filters: React.MutableRefObject<HistoryFilters>;
  mainCtrl: React.MutableRefObject<AbortController | null>;
  prefetchCtrl: React.MutableRefObject<AbortController | null>;
  pollCtrl: React.MutableRefObject<AbortController | null>;
}

function useBufferRefs(filters: HistoryFilters, initialRuns: RunRecord[]): BufferRefs {
  const pages = React.useRef<Map<number, RunRecord[]>>(
    initialRuns.length > 0 ? splitRunsIntoPages(initialRuns.slice(0, HISTORY_PAGE_SIZE), 0) : new Map()
  );
  const epoch = React.useRef(0);
  const page = React.useRef(1);
  const filtersRef = React.useRef(filters);
  filtersRef.current = filters;
  const mainCtrl = React.useRef<AbortController | null>(null);
  const prefetchCtrl = React.useRef<AbortController | null>(null);
  const pollCtrl = React.useRef<AbortController | null>(null);
  return { pages, epoch, page, filters: filtersRef, mainCtrl, prefetchCtrl, pollCtrl };
}

function abortAllControllers(refs: BufferRefs) {
  refs.mainCtrl.current?.abort();
  refs.prefetchCtrl.current?.abort();
  refs.pollCtrl.current?.abort();
  refs.mainCtrl.current = null;
  refs.prefetchCtrl.current = null;
  refs.pollCtrl.current = null;
}

function usePrefetcher(refs: BufferRefs, setTotal: React.Dispatch<React.SetStateAction<number>>) {
  return React.useCallback(
    async (targetPage: number, knownTotal: number, activeEpoch: number, activeFilters: HistoryFilters) => {
      const win = getBufferWindow(targetPage, knownTotal);
      refs.pages.current = pruneBufferPages(refs.pages.current, win.startPage, win.endPage);
      const missing = getMissingPageRanges(refs.pages.current, win.startPage, win.endPage);
      if (missing.length === 0) return;
      refs.prefetchCtrl.current?.abort();
      const ctrl = new AbortController();
      refs.prefetchCtrl.current = ctrl;
      for (const range of missing) {
        if (ctrl.signal.aborted || refs.epoch.current !== activeEpoch) return;
        try {
          const res = await fetchRuns(buildRunsQueryParams(activeFilters, range.offset, range.limit), ctrl.signal);
          if (ctrl.signal.aborted || refs.epoch.current !== activeEpoch) return;
          mergeRangeIntoPages(refs.pages.current, res.runs || [], range);
          setTotal(res.total || 0);
        } catch (err) {
          if (isAbortError(err)) return;
        }
      }
    },
    [refs, setTotal]
  );
}

interface ResetParams {
  refs: BufferRefs;
  filters: HistoryFilters;
  disabled: boolean;
  setPage: React.Dispatch<React.SetStateAction<number>>;
  setTotal: React.Dispatch<React.SetStateAction<number>>;
  setVisibleRuns: React.Dispatch<React.SetStateAction<RunRecord[]>>;
  setIsInitialLoading: React.Dispatch<React.SetStateAction<boolean>>;
  setIsPageLoading: React.Dispatch<React.SetStateAction<boolean>>;
}

function useFilterResetEffect(p: ResetParams) {
  React.useEffect(() => {
    if (p.disabled) return;
    abortAllControllers(p.refs);
    const activeEpoch = ++p.refs.epoch.current;
    const ctrl = new AbortController();
    p.refs.mainCtrl.current = ctrl;
    const loadReset = async () => {
      try {
        const res = await fetchRuns(buildRunsQueryParams(p.filters, 0, HISTORY_PAGE_SIZE * 3), ctrl.signal);
        if (ctrl.signal.aborted || p.refs.epoch.current !== activeEpoch) return;
        const win = getBufferWindow(1, res.total || 0);
        p.refs.pages.current = pruneBufferPages(splitRunsIntoPages(res.runs || [], 0), win.startPage, win.endPage);
        p.refs.page.current = 1;
        p.setPage(1);
        p.setTotal(res.total || 0);
        p.setVisibleRuns(p.refs.pages.current.get(1) ?? []);
      } catch (err) {
        if (isAbortError(err)) return;
      } finally {
        if (!ctrl.signal.aborted && p.refs.epoch.current === activeEpoch) {
          p.setIsInitialLoading(false);
          p.setIsPageLoading(false);
        }
      }
    };
    void loadReset();
    return () => abortAllControllers(p.refs);
  }, [p.filters.q, p.filters.status, p.filters.repo, p.disabled]);
}

function useGoToPageAction(
  refs: BufferRefs,
  total: number,
  prefetchWindow: ReturnType<typeof usePrefetcher>,
  setPage: React.Dispatch<React.SetStateAction<number>>,
  setTotal: React.Dispatch<React.SetStateAction<number>>,
  setVisibleRuns: React.Dispatch<React.SetStateAction<RunRecord[]>>,
  setIsPageLoading: React.Dispatch<React.SetStateAction<boolean>>
) {
  return React.useCallback(
    (nextPage: number) => {
      const totalPages = Math.max(1, Math.ceil(total / HISTORY_PAGE_SIZE));
      const target = Math.max(1, Math.min(nextPage, totalPages));
      refs.page.current = target;
      setPage(target);
      const cached = refs.pages.current.get(target);
      if (cached !== undefined) {
        setIsPageLoading(false);
        setVisibleRuns(cached);
        void prefetchWindow(target, total, refs.epoch.current, refs.filters.current);
        return;
      }
      const activeEpoch = refs.epoch.current;
      const activeFilters = refs.filters.current;
      refs.mainCtrl.current?.abort();
      const ctrl = new AbortController();
      refs.mainCtrl.current = ctrl;
      setIsPageLoading(true);
      const win = getBufferWindow(target, total);
      const pageCount = win.endPage - target + 1;
      const offset = (target - 1) * HISTORY_PAGE_SIZE;
      const limit = pageCount * HISTORY_PAGE_SIZE;
      void fetchRuns(buildRunsQueryParams(activeFilters, offset, limit), ctrl.signal)
        .then((res) => {
          if (ctrl.signal.aborted || refs.epoch.current !== activeEpoch) return;
          mergeRangeIntoPages(refs.pages.current, res.runs || [], { startPage: target, pageCount, offset, limit });
          setTotal(res.total || 0);
          if (refs.page.current === target) setVisibleRuns(refs.pages.current.get(target) ?? []);
          void prefetchWindow(target, res.total || 0, activeEpoch, activeFilters);
        })
        .catch((err) => { if (!isAbortError(err)) setIsPageLoading(false); })
        .finally(() => { if (!ctrl.signal.aborted && refs.epoch.current === activeEpoch) setIsPageLoading(false); });
    },
    [total, prefetchWindow, refs, setPage, setTotal, setVisibleRuns, setIsPageLoading]
  );
}

function useRefreshVisiblePage(
  refs: BufferRefs,
  disabled: boolean,
  setTotal: React.Dispatch<React.SetStateAction<number>>,
  setVisibleRuns: React.Dispatch<React.SetStateAction<RunRecord[]>>
) {
  return React.useCallback(async () => {
    if (disabled) return;
    const activeEpoch = refs.epoch.current;
    const targetPage = refs.page.current;
    const activeFilters = refs.filters.current;
    refs.pollCtrl.current?.abort();
    const ctrl = new AbortController();
    refs.pollCtrl.current = ctrl;
    try {
      const offset = (targetPage - 1) * HISTORY_PAGE_SIZE;
      const res = await fetchRuns(buildRunsQueryParams(activeFilters, offset, HISTORY_PAGE_SIZE), ctrl.signal);
      if (ctrl.signal.aborted || refs.epoch.current !== activeEpoch) return;
      const pageRuns = res.runs || [];
      refs.pages.current.set(targetPage, pageRuns);
      setTotal(res.total || 0);
      if (refs.page.current === targetPage) setVisibleRuns(pageRuns);
    } catch (err) {
      if (isAbortError(err)) return;
    }
  }, [disabled, refs, setTotal, setVisibleRuns]);
}

export interface UseHistoryBufferResult {
  page: number;
  total: number;
  visibleRuns: RunRecord[];
  isInitialLoading: boolean;
  isPageLoading: boolean;
  goToPage: (nextPage: number) => void;
  refreshVisiblePage: () => Promise<void>;
}

export function useHistoryBuffer(
  filters: HistoryFilters,
  initialRuns: RunRecord[] = [],
  disabled = false
): UseHistoryBufferResult {
  const refs = useBufferRefs(filters, initialRuns);
  const [page, setPage] = React.useState(1);
  const [total, setTotal] = React.useState(initialRuns.length);
  const [visibleRuns, setVisibleRuns] = React.useState<RunRecord[]>(() => initialRuns.slice(0, HISTORY_PAGE_SIZE));
  const [isInitialLoading, setIsInitialLoading] = React.useState(initialRuns.length === 0);
  const [isPageLoading, setIsPageLoading] = React.useState(false);
  const prefetchWindow = usePrefetcher(refs, setTotal);

  useFilterResetEffect({ refs, filters, disabled, setPage, setTotal, setVisibleRuns, setIsInitialLoading, setIsPageLoading });
  const goToPage = useGoToPageAction(refs, total, prefetchWindow, setPage, setTotal, setVisibleRuns, setIsPageLoading);
  const refreshVisiblePage = useRefreshVisiblePage(refs, disabled, setTotal, setVisibleRuns);

  return { page, total, visibleRuns, isInitialLoading, isPageLoading, goToPage, refreshVisiblePage };
}
