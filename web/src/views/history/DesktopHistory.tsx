import { AccessTokenBanner } from '@/components/ui/banner';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Note } from '@/components/ui/note';
import { Pager } from '@/components/ui/pager';
import type { RunRecord } from '@/lib/api';
import { useOptionalAppContext } from '../runners/useOptionalAppContext';
import { HistoryFiltersBar } from './HistoryFiltersBar';
import { HistoryTable } from './HistoryTable';
import { HISTORY_PAGE_SIZE } from './historyBuffer';
import { useHistoryBuffer } from './useHistoryBuffer';
import type { HistoryFilterState } from './useHistoryFilters';
import { useHistorySync, useKnownRepositories } from './useHistorySync';
import { useNewRunIds } from './useNewRunIds';

export type DesktopHistoryProps = HistoryFilterState & {
  initialRuns: RunRecord[];
  onSelectRun: (id: string) => void;
  onRefresh?: () => void;
};

function HistoryCard({ buffer, state }: { buffer: ReturnType<typeof useHistoryBuffer>; state: DesktopHistoryProps }) {
  const newIds = useNewRunIds(buffer.runs, JSON.stringify([state.filters, buffer.page]));
  const showPager = buffer.runs.length > 0 && buffer.total !== null && buffer.total > 0;
  return (
    <Card className="flex min-h-[240px] flex-1 flex-col overflow-hidden p-0 md:p-0 contain-[size]">
      {(buffer.error === null || buffer.runs.length > 0) && (
        <HistoryTable runs={buffer.runs} newIds={newIds} loading={buffer.loading} hasFilters={state.hasFilters}
          onSelectRun={state.onSelectRun} onClearFilters={state.clearAll} />
      )}
      {showPager && buffer.total !== null && (
        <Pager page={buffer.page} pageSize={HISTORY_PAGE_SIZE} total={buffer.total} itemLabel="runs"
          onPageChange={buffer.goToPage} className="mt-auto shrink-0" />
      )}
    </Card>
  );
}

export function DesktopHistory(props: DesktopHistoryProps) {
  const ctx = useOptionalAppContext();
  const buffer = useHistoryBuffer(props.filters, props.initialRuns, Boolean(ctx?.isUnauthorized));
  const reload = useHistorySync(ctx, buffer.refreshVisiblePage, props.onRefresh);
  const repositories = useKnownRepositories(ctx?.runners ?? [], buffer.runs);

  if (buffer.error === 'unauthorized') return <AccessTokenBanner />;
  return (
    <div className="flex flex-1 flex-col gap-6">
      <HistoryFiltersBar
        searchQuery={props.search}
        onSearchChange={props.setSearch}
        statusFilter={props.filters.status}
        onStatusChange={props.setStatus}
        repoFilter={props.filters.repo}
        onRepoChange={props.setRepo}
        repositories={repositories}
        endedSince={props.filters.endedSince}
        onClearEndedSince={props.clearEndedSince}
        onReload={reload}
      />
      {buffer.error === 'request' && (
        <Note tone="red" title="Could not load run history"
          action={<Button variant="secondary" size="small" onClick={() => void buffer.refreshVisiblePage()}>Try again</Button>} />
      )}
      <HistoryCard buffer={buffer} state={props} />
    </div>
  );
}
