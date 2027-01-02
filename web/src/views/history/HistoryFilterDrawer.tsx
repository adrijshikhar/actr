import * as React from 'react';
import { Button } from '@/components/ui/button';
import { Drawer } from '@/components/ui/drawer';
import { OptionGroup } from '@/components/ui/phone';
import { fetchRuns } from '@/lib/api';
import { buildRunsQueryParams, type HistoryFilters } from './historyBuffer';

export const STATUS_OPTIONS = [
  { value: 'all', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'success', label: 'Succeeded' },
  { value: 'failed', label: 'Failed' },
  { value: 'cancelled', label: 'Cancelled' },
  { value: 'interrupted', label: 'Interrupted' },
];

/** How many runs the chosen filters give; null while unknown. */
function useRunCount({ q, status, repo, endedSince }: HistoryFilters, enabled: boolean): number | null {
  const [count, setCount] = React.useState<number | null>(null);
  React.useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    setCount(null);
    fetchRuns(buildRunsQueryParams({ q, status, repo, endedSince }, 0, 1), controller.signal)
      .then((result) => { if (!controller.signal.aborted) setCount(result.total); })
      // The button then reads "Show runs"; the list itself reports request errors.
      .catch(() => {});
    return () => controller.abort();
  }, [q, status, repo, endedSince, enabled]);
  return count;
}

export interface HistoryFilterDrawerProps {
  open: boolean;
  filters: HistoryFilters;
  repositories: string[];
  onApply: (status: string, repo: string) => void;
  onClose: () => void;
}

/** Keyed by opening, so the draft starts from the filters in use. */
export function HistoryFilterDrawer({ open, filters, repositories, onApply, onClose }: HistoryFilterDrawerProps) {
  const [status, setStatus] = React.useState(filters.status);
  const [repo, setRepo] = React.useState(filters.repo);
  const count = useRunCount({ ...filters, status, repo }, open);
  const apply = (nextStatus: string, nextRepo: string) => { onApply(nextStatus, nextRepo); onClose(); };
  const repoOptions = [{ value: '', label: 'All' }, ...repositories.map((name) => ({ value: name, label: name }))];
  return (
    <Drawer
      open={open}
      onOpenChange={(next) => { if (!next) onClose(); }}
      title="Filter runs"
      footer={
        <>
          <Button variant="secondary" size="large" onClick={() => apply('all', '')}>Clear</Button>
          <Button size="large" onClick={() => apply(status, repo)}>
            {count === null ? 'Show runs' : `Show ${count} ${count === 1 ? 'run' : 'runs'}`}
          </Button>
        </>
      }
    >
      <OptionGroup label="Status" value={status} options={STATUS_OPTIONS} onValueChange={setStatus} />
      <OptionGroup label="Repository" value={repo} options={repoOptions} onValueChange={setRepo} />
    </Drawer>
  );
}
