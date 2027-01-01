import * as React from 'react';
import { canSendFailNotification, getStoredLastVisit, setStoredLastVisit } from '@/components/settings/preferences';
import { useAppContext } from '@/context/AppContext';
import { fetchRuns, type RunRecord } from '@/lib/api';
import type { CanonicalStatus } from '@/lib/status';
import type { ToastItemInput } from '@/lib/toast-queue';
import {
  buildFailureNotificationPayload,
  buildMultiRunFailureToast,
  buildSingleRunFailureToast,
  collectSinceLastVisitFailures,
  detectLiveFailureTransitions,
  seedRunStatuses,
} from './runFailureHelpers';

export interface UseRunFailureToastsOptions {
  runs?: RunRecord[];
  runsSnapshotReady?: boolean;
  runsSnapshotAt?: number;
  isLoading?: boolean;
  isUnauthorized?: boolean;
  pushToast?: (toast: ToastItemInput) => void;
  openRunDetail?: (runId: string) => void;
  openHistoryWithStatus?: (statusFilter: string | null, endedSince?: string) => void;
  fetchFailedRuns?: (lastVisit: number, signal: AbortSignal) => Promise<RunRecord[]>;
  batchWindowMs?: number;
}

const EMPTY_RUNS: RunRecord[] = [];
const noop = () => {};

function useOptionalAppContext() {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

async function defaultFetchFailedRuns(lastVisit: number, signal: AbortSignal): Promise<RunRecord[]> {
  const ended_since = new Date(lastVisit).toISOString();
  const byStatus = await Promise.all(['failed', 'interrupted'].map(async (status) => {
    const runs: RunRecord[] = [];
    const limit = 100;
    for (let offset = 0; ; offset += limit) {
      const page = await fetchRuns({ status, ended_since, limit, offset }, signal);
      runs.push(...page.runs);
      if (page.runs.length < limit || offset + limit >= page.total) return runs;
    }
  }));
  return byStatus.flat();
}

function useResolvedToastDeps(options?: UseRunFailureToastsOptions) {
  const ctx = useOptionalAppContext();
  const isLoading = options?.isLoading ?? ctx?.isLoading ?? false;
  const isUnauthorized = options?.isUnauthorized ?? ctx?.isUnauthorized ?? false;
  const snapshotReady = options?.runsSnapshotReady ?? (options?.runs !== undefined || Boolean(ctx?.runsSnapshotReady));
  return {
    runs: options?.runs ?? ctx?.runs ?? EMPTY_RUNS,
    ready: snapshotReady && !isLoading && !isUnauthorized,
    snapshotAt: options?.runsSnapshotAt ?? ctx?.runsSnapshotAt ?? null,
    pushToast: options?.pushToast ?? ctx?.pushToast ?? noop,
    openRunDetail: options?.openRunDetail ?? ctx?.openRunDetail ?? noop,
    openHistoryWithStatus: options?.openHistoryWithStatus ?? ctx?.openHistoryWithStatus ?? noop,
    fetchFailedRuns: options?.fetchFailedRuns ?? defaultFetchFailedRuns,
    batchWindowMs: options?.batchWindowMs ?? 2000,
  };
}

type ToastDeps = ReturnType<typeof useResolvedToastDeps>;
type DispatchFailures = (runs: RunRecord[], lastVisit?: number) => void;

function rememberLastVisit(timestamp: number) {
  if (timestamp > (getStoredLastVisit() ?? 0)) setStoredLastVisit(timestamp);
}

function notifyFailureBatch(batch: RunRecord[]): boolean {
  if (typeof document === 'undefined' || !document.hidden || !canSendFailNotification()) return false;
  const payload = buildFailureNotificationPayload(batch);
  try {
    new Notification(payload.title, { body: payload.body });
    return true;
  } catch {
    return false;
  }
}

function useDispatchFailures(latest: React.RefObject<ToastDeps>): DispatchFailures {
  const reported = React.useRef(new Set<string>());
  return React.useCallback((runs, lastVisit) => {
    const batch = runs.filter((run) => {
      if (reported.current.has(run.id)) return false;
      reported.current.add(run.id);
      return true;
    });
    if (batch.length === 0) return;
    const { pushToast, openRunDetail, openHistoryWithStatus } = latest.current;
    if (lastVisit === undefined && notifyFailureBatch(batch)) return;
    if (batch.length === 1) {
      pushToast(buildSingleRunFailureToast(batch[0], openRunDetail));
      return;
    }
    const endedSince = lastVisit === undefined ? undefined : new Date(lastVisit).toISOString();
    pushToast(buildMultiRunFailureToast(batch, lastVisit !== undefined, () => {
      if (endedSince === undefined) openHistoryWithStatus('failed');
      else openHistoryWithStatus('failed', endedSince);
    }));
  }, [latest]);
}

function useMissedFailureCheck(
  latest: React.RefObject<ToastDeps>,
  openedAt: React.RefObject<number | null>,
  checked: React.RefObject<boolean>,
  dispatch: DispatchFailures,
) {
  const { ready, runs } = latest.current;
  const pending = React.useRef<AbortController | null>(null);
  React.useEffect(() => () => {
    pending.current?.abort();
    pending.current = null;
  }, [ready]);
  React.useEffect(() => {
    if (!ready || checked.current || pending.current || openedAt.current === null) return;
    const checkpoint = openedAt.current;
    const lastVisit = getStoredLastVisit();
    if (lastVisit === null) {
      checked.current = true;
      rememberLastVisit(checkpoint);
      return;
    }
    const request = new AbortController();
    pending.current = request;
    void latest.current.fetchFailedRuns(lastVisit, request.signal).then((fetched) => {
      if (request.signal.aborted) return;
      dispatch(collectSinceLastVisitFailures(latest.current.runs, fetched, lastVisit), lastVisit);
      checked.current = true;
      rememberLastVisit(checkpoint);
    }).catch(() => {
      // Keep the checkpoint and retry on the next successful runs poll.
      request.abort();
    }).finally(() => {
      if (pending.current === request) pending.current = null;
    });
  }, [ready, runs, latest, openedAt, checked, dispatch]);
}

function useLiveFailureBatches(
  latest: React.RefObject<ToastDeps>,
  openedAt: React.RefObject<number | null>,
  observedAt: React.RefObject<number | null>,
  dispatch: DispatchFailures,
  rememberVisit: () => void,
) {
  const { ready, runs, snapshotAt, batchWindowMs } = latest.current;
  const statuses = React.useRef(new Map<string, CanonicalStatus>());
  const pending = React.useRef<RunRecord[]>([]);
  const timer = React.useRef<ReturnType<typeof setTimeout> | null>(null);
  React.useEffect(() => () => {
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
    pending.current = [];
  }, [ready]);
  React.useEffect(() => {
    if (!ready) return;
    observedAt.current = snapshotAt;
    if (openedAt.current === null) {
      openedAt.current = snapshotAt ?? Date.now();
      seedRunStatuses(runs, statuses.current);
      return;
    }
    pending.current.push(...detectLiveFailureTransitions(runs, statuses.current, openedAt.current));
    if (pending.current.length === 0 || timer.current !== null) return;
    timer.current = setTimeout(() => {
      timer.current = null;
      dispatch(pending.current.splice(0));
      rememberVisit();
    }, batchWindowMs);
  }, [ready, runs, snapshotAt, batchWindowMs, dispatch, openedAt, observedAt, rememberVisit]);
  return pending;
}

export function useRunFailureToasts(options?: UseRunFailureToastsOptions): void {
  const deps = useResolvedToastDeps(options);
  const latest = React.useRef(deps);
  latest.current = deps;
  const openedAt = React.useRef<number | null>(null);
  const observedAt = React.useRef<number | null>(null);
  const checked = React.useRef(false);
  const dispatch = useDispatchFailures(latest);
  const rememberVisit = React.useCallback(() => {
    if (checked.current && latest.current.ready && observedAt.current !== null) {
      rememberLastVisit(observedAt.current);
    }
  }, []);
  const pending = useLiveFailureBatches(latest, openedAt, observedAt, dispatch, rememberVisit);
  useMissedFailureCheck(latest, openedAt, checked, dispatch);

  React.useEffect(() => {
    const onVisibilityChange = () => {
      if (document.hidden && pending.current.length === 0) rememberVisit();
    };
    document.addEventListener('visibilitychange', onVisibilityChange);
    return () => document.removeEventListener('visibilitychange', onVisibilityChange);
  }, [rememberVisit, pending]);
}
