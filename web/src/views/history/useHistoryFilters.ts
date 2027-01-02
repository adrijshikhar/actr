import * as React from 'react';
import type { AppContextValue } from '@/context/AppContext';
import type { HistoryFilters } from './historyBuffer';

function useDebouncedValue<T>(value: T, delayMs: number): T {
  const [debounced, setDebounced] = React.useState(value);
  React.useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delayMs);
    return () => clearTimeout(timer);
  }, [value, delayMs]);
  return debounced;
}

interface StatusFilter {
  status: string;
  endedSince?: string;
}

/** The filter kept in this history entry; an older version of the page may have left another shape. */
function savedFilter(): StatusFilter | undefined {
  const saved = window.history.state?.historyFilter;
  const known = typeof saved?.status === 'string' && (saved.endedSince === undefined || typeof saved.endedSince === 'string');
  return known ? saved : undefined;
}

/** Status comes preset when the Dashboard opens History, and stays through back. */
function useStatusFilter(ctx: AppContextValue | null, onPreset: () => void) {
  const pendingStatus = ctx?.historyInitialStatus;
  const pendingEndedSince = ctx?.historyInitialEndedSince ?? undefined;
  const openHistoryWithStatus = ctx?.openHistoryWithStatus;
  const [filter, setFilter] = React.useState<StatusFilter>(() =>
    (pendingStatus ? { status: pendingStatus, endedSince: pendingEndedSince } : savedFilter() ?? { status: 'all' }));
  React.useEffect(() => {
    window.history.replaceState({ ...window.history.state, historyFilter: filter }, '');
  }, [filter]);
  React.useEffect(() => {
    if (!pendingStatus) return;
    onPreset();
    setFilter({ status: pendingStatus, endedSince: pendingEndedSince });
    openHistoryWithStatus?.(null);
  }, [pendingStatus, pendingEndedSince, openHistoryWithStatus, onPreset]);
  return [filter, setFilter] as const;
}

export function useHistoryFilters(ctx: AppContextValue | null) {
  const [search, setSearch] = React.useState('');
  const debounced = useDebouncedValue(search, 250);
  // Set by Clear filters, which must not wait for the debounce.
  const [immediate, setImmediate] = React.useState<string | null>(null);
  const [repo, setRepo] = React.useState('');
  const clearSearchAndRepo = React.useCallback(() => {
    setSearch('');
    setImmediate('');
    setRepo('');
  }, []);
  const [{ status, endedSince }, setStatusFilter] = useStatusFilter(ctx, clearSearchAndRepo);
  const q = immediate ?? debounced;
  React.useEffect(() => {
    if (immediate !== null && debounced === immediate) setImmediate(null);
  }, [debounced, immediate]);

  const filters: HistoryFilters = { q, status, repo, endedSince };
  return {
    filters,
    search,
    hasFilters: Boolean(q.trim() || status !== 'all' || repo || endedSince),
    setSearch: (next: string) => { setImmediate(null); setSearch(next); },
    setStatus: (next: string) => setStatusFilter((prev) => ({ ...prev, status: next })),
    setRepo,
    clearEndedSince: () => setStatusFilter((prev) => ({ ...prev, endedSince: undefined })),
    clearAll: () => {
      clearSearchAndRepo();
      setStatusFilter({ status: 'all', endedSince: undefined });
    },
  };
}

export type HistoryFilterState = ReturnType<typeof useHistoryFilters>;
