import { useState, useEffect, useCallback, useRef } from 'react';
import {
  fetchStatus,
  startService,
  stopService,
  ApiError,
  type StatusResponse,
} from '@/lib/api';

const POLL_INTERVAL_MS = 5000;

export interface UseDaemonStatusOptions {
  paused?: boolean;
  onAuthRequired?: () => void;
}

export function useDaemonStatus(options: UseDaemonStatusOptions = {}) {
  const { paused = false, onAuthRequired } = options;

  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [statusLoading, setStatusLoading] = useState(true);
  const [statusError, setStatusError] = useState<string | null>(null);
  const [lastRefreshed, setLastRefreshed] = useState<Date>(() => new Date());
  const [serviceActionLoading, setServiceActionLoading] = useState(false);
  const [serviceError, setServiceError] = useState<string | null>(null);

  const abortRef = useRef<AbortController | null>(null);
  const onAuthRequiredRef = useRef(onAuthRequired);
  onAuthRequiredRef.current = onAuthRequired;

  const refreshStatus = useCallback(async (isManual = false) => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    if (isManual) setStatusLoading(true);
    try {
      const next = await fetchStatus(controller.signal);
      if (controller.signal.aborted) return;
      setStatus(next);
      setStatusError(null);
      setLastRefreshed(new Date());
    } catch (err: unknown) {
      if (controller.signal.aborted) return;
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return;
      }
      const msg = err instanceof Error ? err.message : 'Failed to fetch daemon status';
      setStatusError(msg);
    } finally {
      if (!controller.signal.aborted) {
        setStatusLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    if (paused) {
      abortRef.current?.abort();
      return;
    }

    refreshStatus(true);

    const interval = window.setInterval(() => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        return;
      }
      refreshStatus(false);
    }, POLL_INTERVAL_MS);

    const handleVisibility = () => {
      if (document.visibilityState === 'visible') {
        refreshStatus(false);
      }
    };
    document.addEventListener('visibilitychange', handleVisibility);

    return () => {
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', handleVisibility);
      abortRef.current?.abort();
    };
  }, [paused, refreshStatus]);

  const handleStartService = useCallback(async () => {
    setServiceActionLoading(true);
    setServiceError(null);
    try {
      await startService();
      await refreshStatus(true);
      return { ok: true as const };
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return { ok: false as const, error: 'Authentication required' };
      }
      const msg = err instanceof Error ? err.message : 'Failed to start daemon service';
      setServiceError(msg);
      return { ok: false as const, error: msg };
    } finally {
      setServiceActionLoading(false);
    }
  }, [refreshStatus]);

  const handleStopService = useCallback(async () => {
    setServiceActionLoading(true);
    setServiceError(null);
    try {
      await stopService();
      await refreshStatus(true);
      return { ok: true as const };
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return { ok: false as const, error: 'Authentication required' };
      }
      const msg = err instanceof Error ? err.message : 'Failed to stop daemon service';
      setServiceError(msg);
      return { ok: false as const, error: msg };
    } finally {
      setServiceActionLoading(false);
    }
  }, [refreshStatus]);

  const applyAuthenticatedStatus = useCallback((next: StatusResponse) => {
    setStatus(next);
    setStatusError(null);
    setStatusLoading(false);
    setLastRefreshed(new Date());
  }, []);

  const clearServiceError = useCallback(() => setServiceError(null), []);

  return {
    status,
    statusLoading,
    statusError,
    lastRefreshed,
    refreshStatus,
    serviceActionLoading,
    serviceError,
    clearServiceError,
    handleStartService,
    handleStopService,
    applyAuthenticatedStatus,
  };
}
