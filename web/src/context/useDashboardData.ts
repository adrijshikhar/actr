import * as React from 'react';
import {
  fetchRunners,
  fetchRuns,
  fetchSecrets,
  fetchServiceStatus,
  fetchStatus,
  isNetworkError,
  isUnauthorizedError,
  type RunnerInfo,
  type RunRecord,
  type SecretMetadata,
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
  connectionLostRef: React.MutableRefObject<boolean>
) {
  const markUnauthorized = React.useCallback(() => {
    connectionLostRef.current = false;
    setState({
      ...INITIAL_DATA_STATE,
      isLoading: false,
      isUnauthorized: true,
    });
  }, [connectionLostRef, setState]);

  const handleError = React.useCallback(
    (err: unknown) => {
      if (isAbortError(err)) return;
      if (isUnauthorizedError(err)) {
        markUnauthorized();
        return;
      }
      if (isNetworkError(err)) {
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
    [markUnauthorized, pushToast, setState, connectionLostRef]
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
  };
}

function useSingleRefreshers(
  handleError: (err: unknown) => void,
  setState: React.Dispatch<React.SetStateAction<DashboardDataState>>
) {
  const runnersCh = useChannelController();
  const runsCh = useChannelController();
  const secretsCh = useChannelController();

  const refreshRunners = React.useCallback(async () => {
    const req = runnersCh.start();
    try {
      const runners = await fetchRunners(req.signal);
      if (req.isCurrent()) setState((prev) => ({ ...prev, runners }));
    } catch (err) {
      if (req.isCurrent()) handleError(err);
    }
  }, [runnersCh, handleError, setState]);

  const refreshRuns = React.useCallback(async () => {
    const req = runsCh.start();
    try {
      const res = await fetchRuns({ limit: 25 }, req.signal);
      if (req.isCurrent()) setState((prev) => ({ ...prev, runs: res.runs, totalRunsCount: res.total }));
    } catch (err) {
      if (req.isCurrent()) handleError(err);
    }
  }, [runsCh, handleError, setState]);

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
    runs: secondary.runs ? secondary.runs.runs : prev.runs,
    runsSnapshotReady: Boolean(secondary.runs) || prev.runsSnapshotReady,
    runsSnapshotAt: secondary.runs ? requestedAt : prev.runsSnapshotAt,
    totalRunsCount: secondary.runs ? secondary.runs.total : prev.totalRunsCount,
    runners: secondary.runners ?? prev.runners,
    serviceStatus: secondary.service,
    isUnauthorized: false,
    connectionLost: false,
    requestError: null,
    lastRefreshed: new Date(),
    isLoading: false,
  };
}

export function useDashboardData(pushToast: (toast: ToastItemInput) => void) {
  const [state, setState] = React.useState<DashboardDataState>(INITIAL_DATA_STATE);
  const connectionLostRef = React.useRef(false);
  const pollCh = useChannelController();
  const { handleError } = useErrorHandler(pushToast, setState, connectionLostRef);

  const pollGlobal = React.useCallback(async (): Promise<boolean> => {
    const req = pollCh.start();
    const requestedAt = Date.now();
    try {
      const [statusRes, secondary] = await Promise.all([fetchStatus(req.signal), fetchSecondarySnapshot(req.signal)]);
      if (!req.isCurrent()) return false;
      setState((prev) => applySnapshotToState(prev, statusRes, secondary, requestedAt));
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
    }
  }, [pollCh, handleError, pushToast]);

  React.useEffect(() => { void pollGlobal(); }, [pollGlobal]);
  React.useEffect(() => {
    if (state.isUnauthorized) return;
    const timer = setInterval(() => void pollGlobal(), 5000);
    return () => clearInterval(timer);
  }, [pollGlobal, state.isUnauthorized]);

  const setServiceStatus = React.useCallback((serviceStatus: ServiceStatusResponse | null) => {
    setState((prev) => ({ ...prev, serviceStatus }));
  }, []);

  return { ...state, pollGlobal, setServiceStatus, ...useSingleRefreshers(handleError, setState) };
}
