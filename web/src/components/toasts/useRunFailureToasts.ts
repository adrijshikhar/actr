import * as React from 'react';
import { canSendFailNotification, getStoredLastVisit, setStoredLastVisit } from '@/components/settings/preferences';
import { useAppContext } from '@/context/AppContext';
import { fetchRuns, type RunRecord } from '@/lib/api';
import { normalizeStatus, type CanonicalStatus } from '@/lib/status';
import type { ToastItemInput } from '@/lib/toast-queue';
import { formatClockTime } from '@/lib/format';
import { toastCutoffLabels } from '@/views/history/historyBuffer';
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
// A run can be stored a moment after its end time, so each read goes back this far.
const END_TIME_OVERLAP_MS = 60_000;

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

/** What History must show so that it holds the runs of one toast. */
function historyPreset(batch: RunRecord[], lastVisit?: number): [string, string?] {
  const statuses = new Set(batch.map((run) => normalizeStatus(run.status)));
  const status = statuses.size === 1 ? [...statuses][0] : 'all';
  const since = lastVisit ?? Math.min(...batch.map((run) => Date.parse(run.ended_at)).filter(Number.isFinite));
  if (!Number.isFinite(since)) return [status];
  const endedSince = new Date(since).toISOString();
  toastCutoffLabels.set(endedSince, lastVisit === undefined ? `Since ${formatClockTime(since)}` : 'Since last visit');
  return [status, endedSince];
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
    pushToast(buildMultiRunFailureToast(batch, lastVisit !== undefined, () => {
      openHistoryWithStatus(...historyPreset(batch, lastVisit));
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
  const { ready, runs, snapshotAt } = latest.current;
  const statuses = React.useRef(new Map<string, CanonicalStatus>());
  const pending = React.useRef<RunRecord[]>([]);
  const timer = React.useRef<ReturnType<typeof setTimeout> | null>(null);
  const reading = React.useRef<AbortController | null>(null);
  const flush = React.useCallback(() => {
    if (pending.current.length === 0 || timer.current !== null) return;
    timer.current = setTimeout(() => {
      timer.current = null;
      dispatch(pending.current.splice(0));
      rememberVisit();
    }, latest.current.batchWindowMs);
  }, [latest, dispatch, rememberVisit]);
  React.useEffect(() => () => {
    reading.current?.abort();
    reading.current = null;
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
    pending.current = [];
  }, [ready]);
  React.useEffect(() => {
    if (!ready) return;
    if (openedAt.current === null) {
      observedAt.current = snapshotAt;
      openedAt.current = snapshotAt ?? Date.now();
      seedRunStatuses(runs, statuses.current);
      return;
    }
    pending.current.push(...detectLiveFailureTransitions(runs, statuses.current, openedAt.current));
    flush();
    if (snapshotAt === null || reading.current || snapshotAt <= (observedAt.current ?? 0)) return;
    // The newest runs miss one that started long ago, so failures are also read by end time.
    const from = Math.max(openedAt.current, (observedAt.current ?? 0) - END_TIME_OVERLAP_MS);
    const request = new AbortController();
    reading.current = request;
    void latest.current.fetchFailedRuns(from, request.signal).then((fetched) => {
      if (request.signal.aborted) return;
      pending.current.push(...collectSinceLastVisitFailures([], fetched, from));
      observedAt.current = snapshotAt;
      flush();
    }).catch(() => {
      // observedAt stays, so the next poll reads the same time again.
    }).finally(() => {
      if (reading.current === request) reading.current = null;
    });
  }, [ready, runs, snapshotAt, latest, openedAt, observedAt, flush]);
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
