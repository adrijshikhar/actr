import * as React from 'react';
import { AccessTokenBanner, Banner } from '@/components/ui/banner';
import { Button } from '@/components/ui/button';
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

function useHistoryStatus(ctx: ReturnType<typeof useOptionalAppContext>) {
  const pendingStatus = ctx?.historyInitialStatus;
  const pendingEndedSince = ctx?.historyInitialEndedSince ?? undefined;
  const openHistoryWithStatus = ctx?.openHistoryWithStatus;
  const [filter, setFilter] = React.useState({ status: pendingStatus || 'all', endedSince: pendingEndedSince });
  React.useEffect(() => {
    if (!pendingStatus) return;
    setFilter({ status: pendingStatus, endedSince: pendingEndedSince });
    openHistoryWithStatus?.(null);
  }, [pendingStatus, pendingEndedSince, openHistoryWithStatus]);
  return [filter, setFilter] as const;
}

function useHistorySyncEffects(
  ctx: ReturnType<typeof useOptionalAppContext>,
  refreshVisiblePage: () => Promise<void>,
  onRefresh?: () => void
) {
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

function HistoryResults({
  buffer, isPhone, hasFilters, onClearFilters, onSelectRun,
}: {
  buffer: ReturnType<typeof useHistoryBuffer>;
  isPhone: boolean;
  hasFilters: boolean;
  onClearFilters: () => void;
  onSelectRun: (id: string) => void;
}) {
  const showPager = buffer.runs.length > 0 && buffer.total !== null && buffer.total > 0;
  return (
    <>
      {buffer.error === 'request' && (
        <Banner kind="error" title="Could not load run history" action={
          <Button variant="outline" size={isPhone ? 'phone' : 'default'} onClick={() => void buffer.refreshVisiblePage()}>
            Try again
          </Button>
        } />
      )}
      <div className="flex flex-1 min-h-0 flex-col overflow-hidden rounded-actr border border-actr-border bg-actr-surface">
        {(buffer.error === null || buffer.runs.length > 0) && (
          <HistoryTable runs={buffer.runs} loading={buffer.loading} isPhone={isPhone} hasFilters={hasFilters}
            onSelectRun={onSelectRun} onClearFilters={onClearFilters} />
        )}
        {showPager && buffer.total !== null && (
          <Pager page={buffer.page} pageSize={HISTORY_PAGE_SIZE} total={buffer.total} itemLabel="runs"
            onPageChange={buffer.goToPage} className="shrink-0 bg-actr-surface" />
        )}
      </div>
    </>
  );
}

export function HistoryView({ runs: initialRuns = [], onSelectRun, onRefresh }: HistoryViewProps) {
  const ctx = useOptionalAppContext();
  const [searchQuery, setSearchQuery] = React.useState('');
  const debouncedQuery = useDebouncedValue(searchQuery, 250);
  const [immediateQuery, setImmediateQuery] = React.useState<string | null>(null);
  const [{ status, endedSince }, setStatusFilter] = useHistoryStatus(ctx);
  const [repoFilter, setRepoFilter] = React.useState('');

  const effectiveQuery = immediateQuery !== null ? immediateQuery : debouncedQuery;
  React.useEffect(() => {
    if (immediateQuery !== null && debouncedQuery === immediateQuery) setImmediateQuery(null);
  }, [debouncedQuery, immediateQuery]);

  const isPhone = ctx?.isPhone ?? false;
  const buffer = useHistoryBuffer({ q: effectiveQuery, status, repo: repoFilter, endedSince }, initialRuns, Boolean(ctx?.isUnauthorized));
  useHistorySyncEffects(ctx, buffer.refreshVisiblePage, onRefresh);
  const repositories = useKnownRepositories(ctx?.runners ?? [], buffer.runs);

  const handleClearFilters = React.useCallback(() => {
    setSearchQuery('');
    setImmediateQuery('');
    setStatusFilter({ status: 'all', endedSince: undefined });
    setRepoFilter('');
  }, [setStatusFilter]);

  if (ctx?.isUnauthorized) return <p className="text-actr-muted-text">—</p>;
  if (buffer.error === 'unauthorized') return <AccessTokenBanner />;
  const hasFilters = Boolean(effectiveQuery.trim() || status !== 'all' || repoFilter || endedSince);
  return (
    <div className="flex flex-col gap-4 md:h-full md:min-h-0">
      <HistoryFiltersBar
        searchQuery={searchQuery}
        onSearchChange={(val) => { setImmediateQuery(null); setSearchQuery(val); }}
        statusFilter={status}
        onStatusChange={(status) => setStatusFilter({ status, endedSince })}
        onClearEndedSince={endedSince ? () => setStatusFilter({ status, endedSince: undefined }) : undefined}
        repoFilter={repoFilter}
        onRepoChange={setRepoFilter}
        repositories={repositories}
        isPhone={isPhone}
      />
      <HistoryResults buffer={buffer} isPhone={isPhone} hasFilters={hasFilters} onSelectRun={onSelectRun} onClearFilters={handleClearFilters} />
    </div>
  );
}
