import * as React from 'react';
import type { LogTimeMode } from '@/lib/format';
import { needsDate, useCopy } from './logFormat';
import type { LogTexts } from './LogBody';
import { EMPTY_RUNNER_FILTERS, type RunnerEventFilters } from './runnerEventsApi';
import { RUNNER_SOURCE } from './runnerSource';
import { useLog } from './useLog';
import { useLogOnScreen } from './useLogViewport';

export const RUNNER_TEXTS: LogTexts = {
  failed: 'The runner log could not be loaded.',
  one: 'entry',
  many: 'entries',
  emptyTitle: 'No entries yet',
  emptyText: 'Entries appear when a runner connects or runs a job.',
  endNotice: 'The runner log keeps up to 50,000 entries for up to 30 days.',
};

export interface RunnerLogProps {
  runners: string[];
  timeMode: LogTimeMode;
  refreshRef: React.RefObject<(() => void) | null>;
}

/** What the desktop card and the phone page of the runner log share. */
export function useRunnerLogPanel({ refreshRef, timeMode }: RunnerLogProps) {
  const [filters, setFilters] = React.useState(EMPTY_RUNNER_FILTERS);
  const [node, setNode] = React.useState<HTMLDivElement | null>(null);
  const onScreen = useLogOnScreen(node);
  const log = useLog(RUNNER_SOURCE, filters, onScreen);
  const clipboard = useCopy('Runner log');
  const { reload } = log;

  React.useEffect(() => {
    refreshRef.current = reload;
    return () => {
      if (refreshRef.current === reload) refreshRef.current = null;
    };
  }, [refreshRef, reload]);

  function changeFilters(next: Partial<RunnerEventFilters>) {
    clipboard.clear();
    setFilters((current) => ({ ...current, ...next }));
  }
  return {
    log, node, setNode, filters, changeFilters, clipboard,
    dated: needsDate(log.state.entries[0]?.at, timeMode),
    filtered: Object.values(filters).some(Boolean),
    clearFilters: () => changeFilters(EMPTY_RUNNER_FILTERS),
  };
}
