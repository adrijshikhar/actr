import * as React from 'react';
import type { AppContextValue } from '@/context/AppContext';
import type { RunRecord, RunnerInfo } from '@/lib/api';
import { extractRepositoryOptions } from './historyBuffer';

/** Hooks the reload of the page into the shell and polls every 5 seconds. */
export function useHistorySync(
  ctx: AppContextValue | null,
  refresh: () => Promise<void>,
  onRefresh: (() => void) | undefined,
  unauthorized: boolean
) {
  const reload = React.useCallback(async () => { onRefresh?.(); await refresh(); }, [onRefresh, refresh]);

  React.useEffect(() => {
    const ref = ctx?.refreshHandlerRef;
    if (!ref) return;
    ref.current = reload;
    return () => { if (ref.current === reload) ref.current = null; };
  }, [ctx?.refreshHandlerRef, reload]);

  React.useEffect(() => {
    if (ctx?.isUnauthorized) return;
    const timer = setInterval(() => void refresh(), 5000);
    return () => clearInterval(timer);
  }, [ctx?.isUnauthorized, refresh]);

  // Only the global data leads to the login page, so a 401 here asks for it at once.
  const refreshAll = ctx?.refreshAll;
  React.useEffect(() => {
    if (unauthorized) void refreshAll?.();
  }, [unauthorized, refreshAll]);

  return reload;
}

export function useKnownRepositories(runners: RunnerInfo[], visibleRuns: RunRecord[]) {
  const [known, setKnown] = React.useState<string[]>([]);
  const next = React.useMemo(
    () => extractRepositoryOptions(runners, visibleRuns, known),
    [runners, visibleRuns, known]
  );
  React.useEffect(() => {
    if (next.length !== known.length || next.some((r, i) => r !== known[i])) setKnown(next);
  }, [next, known]);
  return next;
}
