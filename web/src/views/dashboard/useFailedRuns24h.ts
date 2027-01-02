import * as React from 'react';
import { fetchRuns } from '@/lib/api';

const FAILED_WINDOW_MS = 24 * 60 * 60 * 1000;

export function useFailedRuns24h(
  enabled: boolean,
  totalRunsCount: number | undefined,
  activeJobs: number | undefined
) {
  const [failedRuns, setFailedRuns] = React.useState<{ total: number; endedSince: string } | null>(null);
  const ctrlRef = React.useRef<AbortController | null>(null);

  const refreshFailedRuns = React.useCallback(async () => {
    if (!enabled) return;
    ctrlRef.current?.abort();
    const ctrl = new AbortController();
    ctrlRef.current = ctrl;
    const endedSince = new Date(Date.now() - FAILED_WINDOW_MS).toISOString();
    try {
      const { total } = await fetchRuns({ limit: 1, status: 'failed', ended_since: endedSince }, ctrl.signal);
      if (!ctrl.signal.aborted) setFailedRuns({ total, endedSince });
    } catch {
      if (!ctrl.signal.aborted) setFailedRuns(null);
    }
  }, [enabled]);

  React.useEffect(() => {
    if (!enabled) {
      setFailedRuns(null);
      return;
    }
    void refreshFailedRuns();
    const timer = setInterval(() => void refreshFailedRuns(), 60_000);
    return () => {
      clearInterval(timer);
      ctrlRef.current?.abort();
    };
  }, [enabled, refreshFailedRuns, totalRunsCount, activeJobs]);

  return { failedRuns, refreshFailedRuns };
}
