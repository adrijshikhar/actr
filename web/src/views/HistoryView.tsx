import * as React from 'react';
import { Pager } from '@/components/ui/pager';
import type { RunRecord, RunnerInfo } from '@/lib/api';
import { useOptionalAppContext } from './runners/useOptionalAppContext';
import { HistoryFiltersBar } from './history/HistoryFiltersBar';
import { HistoryTable } from './history/HistoryTable';
import { extractRepositoryOptions, HISTORY_PAGE_SIZE } from './history/historyBuffer';
import { useHistoryBuffer } from './history/useHistoryBuffer';

export interface HistoryViewProps {
  runs?: RunRecord[];
  onSelectRun: (id: string) => void;
  onRefresh?: () => void;
}

function useDebouncedValue<T>(value: T, delayMs: number): T {
  const [debounced, setDebounced] = React.useState(value);
  React.useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delayMs);
    return () => clearTimeout(timer);
  }, [value, delayMs]);
  return debounced;
}

function useHistorySyncEffects(
  ctx: ReturnType<typeof useOptionalAppContext>,
  setStatusFilter: React.Dispatch<React.SetStateAction<string>>,
  refreshVisiblePage: () => Promise<void>,
  onRefresh?: () => void
) {
  React.useEffect(() => {
    const pendingStatus = ctx?.historyInitialStatus;
    if (!pendingStatus) return;
    setStatusFilter(pendingStatus);
    ctx.openHistoryWithStatus(null);
  }, [ctx?.historyInitialStatus, ctx?.openHistoryWithStatus, setStatusFilter]);

  React.useEffect(() => {
    const ref = ctx?.refreshHandlerRef;
    if (!ref) return;
    const handler = async () => { onRefresh?.(); await refreshVisiblePage(); };
    ref.current = handler;
    return () => { if (ref.current === handler) ref.current = null; };
  }, [ctx?.refreshHandlerRef, onRefresh, refreshVisiblePage]);

  React.useEffect(() => {
    if (ctx?.isUnauthorized) return;
    const timer = setInterval(() => void refreshVisiblePage(), 5000);
    return () => clearInterval(timer);
  }, [ctx?.isUnauthorized, refreshVisiblePage]);
}

function useKnownRepositories(runners: RunnerInfo[], visibleRuns: RunRecord[]) {
  const [knownRepos, setKnownRepos] = React.useState<string[]>([]);
  React.useEffect(() => {
    const next = extractRepositoryOptions(runners, visibleRuns, knownRepos);
    if (next.length !== knownRepos.length || next.some((r, i) => r !== knownRepos[i])) {
      setKnownRepos(next);
    }
  }, [runners, visibleRuns, knownRepos]);
  return React.useMemo(
    () => extractRepositoryOptions(runners, visibleRuns, knownRepos),
    [runners, visibleRuns, knownRepos]
  );
}

export function HistoryView({ runs: initialRuns = [], onSelectRun, onRefresh }: HistoryViewProps) {
  const ctx = useOptionalAppContext();
  const [searchQuery, setSearchQuery] = React.useState('');
  const debouncedQuery = useDebouncedValue(searchQuery, 250);
  const [immediateQuery, setImmediateQuery] = React.useState<string | null>(null);
  const [statusFilter, setStatusFilter] = React.useState<string>(() => ctx?.historyInitialStatus || 'all');
  const [repoFilter, setRepoFilter] = React.useState('');

  const effectiveQuery = immediateQuery !== null ? immediateQuery : debouncedQuery;
  React.useEffect(() => {
    if (immediateQuery !== null && debouncedQuery === immediateQuery) setImmediateQuery(null);
  }, [debouncedQuery, immediateQuery]);

  const buffer = useHistoryBuffer({ q: effectiveQuery, status: statusFilter, repo: repoFilter }, initialRuns, Boolean(ctx?.isUnauthorized));
  useHistorySyncEffects(ctx, setStatusFilter, buffer.refreshVisiblePage, onRefresh);
  const repositories = useKnownRepositories(ctx?.runners ?? [], buffer.visibleRuns);

  const handleClearFilters = React.useCallback(() => {
    setSearchQuery('');
    setImmediateQuery('');
    setStatusFilter('all');
    setRepoFilter('');
  }, []);

  const showPager = buffer.visibleRuns.length > 0 && buffer.total > 0;
  return (
    <div className="flex flex-col gap-4 md:h-full md:min-h-0">
      <HistoryFiltersBar
        searchQuery={searchQuery}
        onSearchChange={(val) => { setImmediateQuery(null); setSearchQuery(val); }}
        statusFilter={statusFilter}
        onStatusChange={setStatusFilter}
        repoFilter={repoFilter}
        onRepoChange={setRepoFilter}
        repositories={repositories}
        isPhone={ctx?.isPhone ?? false}
      />
      <div className="flex flex-1 min-h-0 flex-col overflow-hidden rounded-actr border border-actr-border bg-actr-surface">
        <HistoryTable runs={buffer.visibleRuns} loading={buffer.isInitialLoading || buffer.isPageLoading} onSelectRun={onSelectRun} onClearFilters={handleClearFilters} />
        {showPager && (
          <Pager page={buffer.page} pageSize={HISTORY_PAGE_SIZE} total={buffer.total} itemLabel="runs" onPageChange={buffer.goToPage} className="shrink-0 bg-actr-surface" />
        )}
      </div>
    </div>
  );
}
