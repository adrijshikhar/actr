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
  isLoading?: boolean;
  isUnauthorized?: boolean;
  pushToast?: (toast: ToastItemInput) => void;
  openRunDetail?: (runId: string) => void;
  openHistoryWithStatus?: (statusFilter: string | null) => void;
  fetchFailedRuns?: () => Promise<RunRecord[]>;
  batchWindowMs?: number;
}

function useOptionalAppContext() {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

function defaultFetchFailedRuns(): Promise<RunRecord[]> {
  return fetchRuns({ status: 'failed', limit: 100 }).then((res) => res.runs);
}

function dispatchFailureBatch(
  batch: RunRecord[],
  pushToast: (toast: ToastItemInput) => void,
  openRunDetail: (runId: string) => void,
  openHistoryWithStatus: (statusFilter: string | null) => void
) {
  if (batch.length === 0) return;
  setStoredLastVisit(Date.now());
  if (typeof document !== 'undefined' && document.hidden && canSendFailNotification()) {
    const payload = buildFailureNotificationPayload(batch);
    try {
      new Notification(payload.title, { body: payload.body });
    } catch {
      // Ignore notification constructor failure in restricted environments
    }
    return;
  }
  if (batch.length === 1) {
    pushToast(buildSingleRunFailureToast(batch[0], openRunDetail));
    return;
  }
  pushToast(buildMultiRunFailureToast(batch, false, () => openHistoryWithStatus('failed')));
}

function useResolvedToastDeps(options?: UseRunFailureToastsOptions) {
  const ctx = useOptionalAppContext();
  return {
    runs: options?.runs ?? ctx?.runs ?? [],
    isLoading: options?.isLoading ?? ctx?.isLoading ?? false,
    isUnauthorized: options?.isUnauthorized ?? ctx?.isUnauthorized ?? false,
    pushToast: options?.pushToast ?? ctx?.pushToast ?? (() => {}),
    openRunDetail: options?.openRunDetail ?? ctx?.openRunDetail ?? (() => {}),
    openHistoryWithStatus: options?.openHistoryWithStatus ?? ctx?.openHistoryWithStatus ?? (() => {}),
    fetchFailedRuns: options?.fetchFailedRuns ?? defaultFetchFailedRuns,
    batchWindowMs: options?.batchWindowMs ?? 2000,
  };
}

function useBatchFailureFlusher(
  batchWindowMs: number,
  pushToast: (toast: ToastItemInput) => void,
  openRunDetail: (runId: string) => void,
  openHistoryWithStatus: (statusFilter: string | null) => void
) {
  const pendingRef = React.useRef<RunRecord[]>([]);
  const timerRef = React.useRef<ReturnType<typeof setTimeout> | null>(null);
  const callbacksRef = React.useRef({ pushToast, openRunDetail, openHistoryWithStatus });
  callbacksRef.current = { pushToast, openRunDetail, openHistoryWithStatus };

  React.useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, []);

  return React.useCallback(
    (newlyFailed: RunRecord[]) => {
      for (const run of newlyFailed) {
        if (!pendingRef.current.some((item) => item.id === run.id)) {
          pendingRef.current.push(run);
        }
      }
      if (timerRef.current) return;
      timerRef.current = setTimeout(() => {
        timerRef.current = null;
        const batch = pendingRef.current.splice(0);
        const cb = callbacksRef.current;
        dispatchFailureBatch(batch, cb.pushToast, cb.openRunDetail, cb.openHistoryWithStatus);
      }, batchWindowMs);
    },
    [batchWindowMs]
  );
}

function checkOnOpenFailures(opts: {
  runsRef: React.MutableRefObject<RunRecord[]>;
  mountedRef: React.MutableRefObject<boolean>;
  lastVisit: number;
  fetchFailedRuns: () => Promise<RunRecord[]>;
  pushToast: (toast: ToastItemInput) => void;
  openRunDetail: (runId: string) => void;
  openHistoryWithStatus: (statusFilter: string | null) => void;
}) {
  void opts
    .fetchFailedRuns()
    .catch(() => [] as RunRecord[])
    .then((fetched) => {
      if (!opts.mountedRef.current) return;
      const missed = collectSinceLastVisitFailures(opts.runsRef.current, fetched, opts.lastVisit);
      if (missed.length === 1) {
        opts.pushToast(buildSingleRunFailureToast(missed[0], opts.openRunDetail));
      } else if (missed.length > 1) {
        opts.pushToast(
          buildMultiRunFailureToast(missed, true, () => opts.openHistoryWithStatus('failed'))
        );
      }
    });
}

function useVisibilityLastVisit(checkedOnOpenRef: React.MutableRefObject<boolean>) {
  React.useEffect(() => {
    if (typeof document === 'undefined') return;
    const onHide = () => {
      if (document.hidden && checkedOnOpenRef.current) setStoredLastVisit(Date.now());
    };
    document.addEventListener('visibilitychange', onHide);
    return () => document.removeEventListener('visibilitychange', onHide);
  }, [checkedOnOpenRef]);
}

export function useRunFailureToasts(options?: UseRunFailureToastsOptions): void {
  const deps = useResolvedToastDeps(options);
  const checkedOnOpenRef = React.useRef(false);
  const mountedRef = React.useRef(true);
  const latestRunsRef = React.useRef(deps.runs);
  latestRunsRef.current = deps.runs;
  const openedAtRef = React.useRef<number>(Date.now());
  const prevStatusesRef = React.useRef<Map<string, CanonicalStatus>>(new Map());
  const enqueueBatch = useBatchFailureFlusher(deps.batchWindowMs, deps.pushToast, deps.openRunDetail, deps.openHistoryWithStatus);

  React.useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  useVisibilityLastVisit(checkedOnOpenRef);

  React.useEffect(() => {
    if (deps.isLoading || deps.isUnauthorized) return;
    if (checkedOnOpenRef.current) {
      const newlyFailed = detectLiveFailureTransitions(deps.runs, prevStatusesRef.current, openedAtRef.current);
      if (newlyFailed.length > 0) enqueueBatch(newlyFailed);
      return;
    }
    checkedOnOpenRef.current = true;
    openedAtRef.current = Date.now();
    seedRunStatuses(deps.runs, prevStatusesRef.current);
    const lastVisit = getStoredLastVisit();
    setStoredLastVisit(openedAtRef.current);
    if (lastVisit !== null) {
      checkOnOpenFailures({ runsRef: latestRunsRef, mountedRef, lastVisit, ...deps });
    }
  }, [deps.runs, deps.isLoading, deps.isUnauthorized, deps.fetchFailedRuns, deps.pushToast, deps.openRunDetail, deps.openHistoryWithStatus, enqueueBatch]);
}
