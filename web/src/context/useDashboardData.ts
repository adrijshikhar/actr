import * as React from 'react';
import {
  fetchRunners,
  fetchRuns,
  fetchSecrets,
  fetchServiceStatus,
  fetchStatus,
  isNetworkError,
  isUnauthorizedError,
  serverProblemOf,
  type RunnerInfo,
  type RunRecord,
  type SecretMetadata,
  type ServerProblem,
  type ServiceStatusResponse,
  type StatusResponse,
} from '@/lib/api';
import type { ToastItemInput } from '@/lib/toast-queue';

export interface DashboardDataState {
  status: StatusResponse | null;
  runs: RunRecord[];
  runsSnapshotReady: boolean;
  runsSnapshotAt: number | null;
  totalRunsCount: number;
  runners: RunnerInfo[];
  secrets: SecretMetadata[];
  serviceStatus: ServiceStatusResponse | null;
  isLoading: boolean;
  isUnauthorized: boolean;
  /** Set together with isUnauthorized: the login page is not the answer then. */
  serverProblem: ServerProblem;
  connectionLost: boolean;
  requestError: string | null;
  lastRefreshed: Date | null;
}

const INITIAL_DATA_STATE: DashboardDataState = {
  status: null,
  runs: [],
  runsSnapshotReady: false,
  runsSnapshotAt: null,
  totalRunsCount: 0,
  runners: [],
  secrets: [],
  serviceStatus: null,
  isLoading: true,
  isUnauthorized: false,
  serverProblem: '',
  connectionLost: false,
  requestError: null,
  lastRefreshed: null,
};

function isAbortError(err: unknown): boolean {
  return err instanceof DOMException && err.name === 'AbortError';
}

function useErrorHandler(
  pushToast: (toast: ToastItemInput) => void,
  setState: React.Dispatch<React.SetStateAction<DashboardDataState>>,
  connectionLostRef: React.MutableRefObject<boolean>,
  authHeld?: React.RefObject<boolean>,
  answeredRef?: React.MutableRefObject<boolean>
) {
  const markUnauthorized = React.useCallback((serverProblem: ServerProblem = '') => {
    connectionLostRef.current = false;
    if (answeredRef) answeredRef.current = false;
    setState({
      ...INITIAL_DATA_STATE,
      isLoading: false,
      isUnauthorized: true,
      serverProblem,
    });
  }, [connectionLostRef, answeredRef, setState]);

  const handleError = React.useCallback(
    (err: unknown) => {
      if (isAbortError(err)) return;
      const problem = serverProblemOf(err);
      if (problem && authHeld?.current) return;
      // After a good answer, silence is a lost connection like any other.
      const lost = isNetworkError(err) || (problem === 'no_answer' && answeredRef?.current);
      if (problem && !lost) {
        markUnauthorized(problem);
        return;
      }
      if (isUnauthorizedError(err)) {
        if (!authHeld?.current) markUnauthorized();
        return;
      }
      if (lost) {
        if (!connectionLostRef.current) {
          connectionLostRef.current = true;
          setState((prev) => ({ ...prev, connectionLost: true }));
          pushToast({
            id: 'connection-lost',
            key: 'connection',
            kind: 'warning',
            title: 'Connection lost',
            description: 'Trying again. The figures may be old.',
            priorityGroup: 'connection',
          });
        }
        return;
      }
      const message = err instanceof Error ? err.message : 'Request failed';
      setState((prev) => ({ ...prev, requestError: message }));
    },
    [markUnauthorized, pushToast, setState, connectionLostRef, authHeld, answeredRef]
  );

  return { handleError, markUnauthorized };
}

interface ChannelControl {
  abort: () => void;
  start: () => { signal: AbortSignal; isCurrent: () => boolean };
}

function useChannelController(): ChannelControl {
  const seqRef = React.useRef(0);
  const ctrlRef = React.useRef<AbortController | null>(null);

  const abort = React.useCallback(() => {
    seqRef.current += 1;
    ctrlRef.current?.abort();
    ctrlRef.current = null;
  }, []);

  const start = React.useCallback(() => {
    ctrlRef.current?.abort();
    const ctrl = new AbortController();
    ctrlRef.current = ctrl;
    const seq = ++seqRef.current;
    return {
      signal: ctrl.signal,
      isCurrent: () => !ctrl.signal.aborted && seq === seqRef.current,
    };
  }, []);

  React.useEffect(() => abort, [abort]);
  return React.useMemo(() => ({ abort, start }), [abort, start]);
}

async function fetchSecondarySnapshot(signal: AbortSignal) {
  const [runsRes, runnersRes, serviceRes] = await Promise.allSettled([
    fetchRuns({ limit: 25 }, signal),
    fetchRunners(signal),
    fetchServiceStatus(signal),
  ]);
  for (const r of [runsRes, runnersRes, serviceRes]) {
    if (r.status === 'rejected' && isUnauthorizedError(r.reason)) {
      throw r.reason;
    }
  }
  return {
    runs: runsRes.status === 'fulfilled' ? runsRes.value : null,
    runners: runnersRes.status === 'fulfilled' ? runnersRes.value : null,
    service: serviceRes.status === 'fulfilled' ? serviceRes.value : null,
    failed: [runsRes, runnersRes, serviceRes].find((r) => r.status === 'rejected'),
  };
}

/** The request number of the newest answer on screen, so that an older one cannot replace it. */
interface Newest {
  seq: number;
  runs: number;
  runners: number;
}

function useSingleRefreshers(
  handleError: (err: unknown) => void,
  setState: React.Dispatch<React.SetStateAction<DashboardDataState>>,
  newestRef: React.MutableRefObject<Newest>
) {
  const runnersCh = useChannelController();
  const runsCh = useChannelController();
  const secretsCh = useChannelController();

  const refreshRunners = React.useCallback(async () => {
    const req = runnersCh.start();
    const seq = ++newestRef.current.seq;
    try {
      const runners = await fetchRunners(req.signal);
      if (!req.isCurrent() || newestRef.current.runners > seq) return;
      newestRef.current.runners = seq;
      setState((prev) => ({ ...prev, runners }));
    } catch (err) {
      if (req.isCurrent()) handleError(err);
    }
  }, [runnersCh, handleError, setState, newestRef]);

  const refreshRuns = React.useCallback(async () => {
    const req = runsCh.start();
    const seq = ++newestRef.current.seq;
    try {
      const res = await fetchRuns({ limit: 25 }, req.signal);
      if (!req.isCurrent() || newestRef.current.runs > seq) return;
      newestRef.current.runs = seq;
      setState((prev) => ({ ...prev, runs: res.runs ?? prev.runs, totalRunsCount: res.total ?? prev.totalRunsCount }));
    } catch (err) {
      if (req.isCurrent()) handleError(err);
    }
  }, [runsCh, handleError, setState, newestRef]);

  const refreshSecrets = React.useCallback(async () => {
    const req = secretsCh.start();
    try {
      const secrets = await fetchSecrets(req.signal);
      if (req.isCurrent()) setState((prev) => ({ ...prev, secrets }));
    } catch (err) {
      if (req.isCurrent()) handleError(err);
    }
  }, [secretsCh, handleError, setState]);

  return { refreshRunners, refreshRuns, refreshSecrets };
}

function applySnapshotToState(
  prev: DashboardDataState,
  statusRes: StatusResponse,
  secondary: Awaited<ReturnType<typeof fetchSecondarySnapshot>>,
  requestedAt: number
): DashboardDataState {
  return {
    ...prev,
    status: statusRes,
    runs: secondary.runs?.runs ?? prev.runs,
    runsSnapshotReady: Boolean(secondary.runs) || prev.runsSnapshotReady,
    runsSnapshotAt: secondary.runs ? requestedAt : prev.runsSnapshotAt,
    totalRunsCount: secondary.runs?.total ?? prev.totalRunsCount,
    runners: secondary.runners ?? prev.runners,
    serviceStatus: secondary.service,
    isUnauthorized: false,
    serverProblem: '',
    // A refresh that failed in part leaves the marks of the last good one.
    ...(secondary.failed ? {} : { connectionLost: false, requestError: null, lastRefreshed: new Date() }),
    isLoading: false,
  };
}

export function useDashboardData(pushToast: (toast: ToastItemInput) => void, authHeld?: React.RefObject<boolean>) {
  const [state, setState] = React.useState<DashboardDataState>(INITIAL_DATA_STATE);
  const connectionLostRef = React.useRef(false);
  const pollCh = useChannelController();
  const pollStartedAt = React.useRef(0); // 0 while no poll runs
  const newestRef = React.useRef<Newest>({ seq: 0, runs: 0, runners: 0 });
  const answeredRef = React.useRef(false);
  const { handleError } = useErrorHandler(pushToast, setState, connectionLostRef, authHeld, answeredRef);

  const pollGlobal = React.useCallback(async (): Promise<boolean> => {
    const req = pollCh.start();
    const requestedAt = Date.now();
    const seq = ++newestRef.current.seq;
    pollStartedAt.current = requestedAt;
    try {
      const [statusRes, secondary] = await Promise.all([fetchStatus(req.signal), fetchSecondarySnapshot(req.signal)]);
      if (!req.isCurrent()) return false;
      const newest = newestRef.current;
      if (newest.runs > seq) secondary.runs = null;
      else if (secondary.runs) newest.runs = seq;
      if (newest.runners > seq) secondary.runners = null;
      else if (secondary.runners) newest.runners = seq;
      setState((prev) => applySnapshotToState(prev, statusRes, secondary, requestedAt));
      answeredRef.current = true;
      if (secondary.failed) {
        handleError(secondary.failed.reason);
        return false;
      }
      if (connectionLostRef.current) {
        connectionLostRef.current = false;
        pushToast({ id: `connected-again-${Date.now()}`, key: 'connection', kind: 'success', title: 'Connected again', priorityGroup: 'connection' });
      }
      return true;
    } catch (err) {
      if (!req.isCurrent()) return false;
      handleError(err);
      setState((prev) => ({ ...prev, isLoading: false }));
      return false;
    } finally {
      if (req.isCurrent()) pollStartedAt.current = 0;
    }
  }, [pollCh, handleError, pushToast]);

  React.useEffect(() => { void pollGlobal(); }, [pollGlobal]);
  React.useEffect(() => {
    // A server that does not answer is asked again, so that the page comes back by itself.
    if (state.isUnauthorized && state.serverProblem !== 'no_answer') return;
    // A slow answer (a phone over SSH) must not be cancelled by the next tick; one that never comes must.
    const timer = setInterval(() => { if (Date.now() - pollStartedAt.current >= 30_000) void pollGlobal(); }, 5000);
    return () => clearInterval(timer);
  }, [pollGlobal, state.isUnauthorized, state.serverProblem]);

  const setServiceStatus = React.useCallback((serviceStatus: ServiceStatusResponse | null) => {
    setState((prev) => ({ ...prev, serviceStatus }));
  }, []);

  return { ...state, pollGlobal, setServiceStatus, ...useSingleRefreshers(handleError, setState, newestRef) };
}
