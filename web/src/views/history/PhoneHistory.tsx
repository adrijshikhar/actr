import * as React from 'react';
import { History, Search, SlidersHorizontal } from 'lucide-react';
import { useTopBar } from '@/components/shell/TopBarSlots';
import { Button, IconButton } from '@/components/ui/button';
import { EmptyState } from '@/components/ui/empty-state';
import { Input } from '@/components/ui/input';
import { Note } from '@/components/ui/note';
import { Chip } from '@/components/ui/phone';
import { RollingCount } from '@/components/ui/rolling-count';
import { AccessTokenBanner } from '@/components/ui/banner';
import { useOptionalAppContext } from '../runners/useOptionalAppContext';
import { HistoryFilterDrawer, STATUS_OPTIONS } from './HistoryFilterDrawer';
import { toastCutoffLabels } from './historyBuffer';
import { PhoneRunList, PhoneRunSkeleton } from './PhoneRunList';
import type { HistoryFilterState } from './useHistoryFilters';
import { useHistoryList } from './useHistoryList';
import { useHistorySync, useKnownRepositories } from './useHistorySync';
import { useNewRunIds } from './useNewRunIds';

export type PhoneHistoryProps = HistoryFilterState & {
  onSelectRun: (id: string) => void;
  onRefresh?: () => void;
};

function FilterChips({ state, total }: { state: PhoneHistoryProps; total: number | null }) {
  const { status, repo, endedSince } = state.filters;
  if (status === 'all' && !repo && !endedSince) return null;
  const statusLabel = STATUS_OPTIONS.find((option) => option.value === status)?.label ?? status;
  return (
    <div className="flex flex-wrap items-center gap-2">
      {status !== 'all' && <Chip onRemove={() => state.setStatus('all')}>{statusLabel}</Chip>}
      {repo && <Chip onRemove={() => state.setRepo('')}>{repo}</Chip>}
      {endedSince && <Chip onRemove={state.clearEndedSince}>{toastCutoffLabels.get(endedSince) ?? 'Last 24 hours'}</Chip>}
      {total !== null && (
        <span data-testid="history-count" className="label-13 ml-auto tabular-nums text-gray-900">
          <RollingCount value={total} /> {total === 1 ? 'run' : 'runs'}
        </span>
      )}
    </div>
  );
}

function PhoneResults({ list, state }: { list: ReturnType<typeof useHistoryList>; state: PhoneHistoryProps }) {
  const newIds = useNewRunIds(list.runs, JSON.stringify(state.filters));
  if (list.runs.length > 0) {
    return (
      <PhoneRunList runs={list.runs} newIds={newIds} loadingMore={list.loadingMore}
        onReachEnd={list.loadMore} onSelectRun={state.onSelectRun} />
    );
  }
  if (list.loading) return <div className="-mx-4 border-y"><PhoneRunSkeleton rows={6} /></div>;
  if (list.error) return null;
  return (
    <div className="-mx-4 border-t pt-2">
      <EmptyState
        icon={<History />}
        title={state.hasFilters ? 'No runs found' : 'No runs yet'}
        description={state.hasFilters ? 'No runs match these filters.' : undefined}
        action={state.hasFilters && <Button variant="secondary" size="large" onClick={state.clearAll}>Clear filters</Button>}
      />
    </div>
  );
}

export function PhoneHistory(props: PhoneHistoryProps) {
  const ctx = useOptionalAppContext();
  const [drawerOpen, setDrawerOpen] = React.useState(false);
  const [opening, setOpening] = React.useState(0); // the drawer's key: each opening starts a fresh draft
  const list = useHistoryList(props.filters, Boolean(ctx?.isUnauthorized));
  const reload = useHistorySync(ctx, list.refresh, props.onRefresh);
  useTopBar({ onReload: reload });
  const repositories = useKnownRepositories(ctx?.runners ?? [], list.runs);

  if (list.error === 'unauthorized') return <AccessTokenBanner />;
  return (
    <div className="-mt-1 flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <div className="min-w-0 flex-1">
          <Input type="text" sizeVariant="large" value={props.search} placeholder="Search runs" aria-label="Search runs"
            onChange={(e) => props.setSearch(e.target.value)}
            leadingIcon={<Search className="h-4 w-4" aria-hidden="true" />} />
        </div>
        <IconButton label="Filter runs" icon={SlidersHorizontal} size="phone" onClick={() => { setOpening(opening + 1); setDrawerOpen(true); }} />
      </div>
      <FilterChips state={props} total={list.total} />
      {list.error && (
        <Note tone="red" title="Could not load run history"
          action={<Button variant="secondary" size="large" onClick={list.retry}>Try again</Button>} />
      )}
      <PhoneResults list={list} state={props} />
      {opening > 0 && (
        <HistoryFilterDrawer key={opening} open={drawerOpen} filters={props.filters} repositories={repositories}
          onApply={(status, repo) => { props.setStatus(status); props.setRepo(repo); }}
          onClose={() => setDrawerOpen(false)} />
      )}
    </div>
  );
}
