import { useCallback, useEffect, useRef, useState } from 'react';
import { fetchLogs } from '@/lib/api';
export const DEFAULT_LOG_LIMIT = 5000;
export const MAX_LOG_LIMIT = 20000;

interface StepLogs {
  key: string;
  lines: string[];
  truncated: boolean;
  limit: number;
  loadingMore: boolean;
}

export function useStepLogs(runId: string | null, stepId: string | null, finished: boolean, setError: (error: string | null) => void) {
  const key = runId && stepId ? JSON.stringify([runId, stepId]) : '';
  const keyRef = useRef(key);
  keyRef.current = key;
  const controller = useRef<AbortController | null>(null);
  const cache = useRef<Record<string, StepLogs>>({});
  const [state, setState] = useState<StepLogs | null>(null);
  const current = state?.key === key ? state : null;

  const load = useCallback(async (limit: number, expansion: boolean) => {
    if (!runId || !stepId || !key || controller.current) return;
    const request = new AbortController();
    controller.current = request;
    if (expansion) setState((prev) => prev?.key === key ? { ...prev, loadingMore: true } : prev);
    try {
      const result = await fetchLogs(runId, stepId, { tail: true, maxLines: limit }, request.signal);
      if (request.signal.aborted || keyRef.current !== key) return;
      const next = { key, lines: result.logs || [], truncated: Boolean(result.truncated), limit, loadingMore: false };
      if (finished) cache.current[key] = next;
      setState(next);
      setError(null);
    } catch {
      if (!request.signal.aborted && keyRef.current === key) setError(expansion ? 'Could not load more logs. Try again.' : 'Could not load step logs. Try refreshing.');
    } finally {
      if (controller.current === request) controller.current = null;
      if (!request.signal.aborted && keyRef.current === key) setState((prev) => prev?.key === key ? { ...prev, loadingMore: false } : prev);
    }
  }, [runId, stepId, key, finished, setError]);

  useEffect(() => {
    if (key) {
      const cached = finished && cache.current[key];
      if (cached) setState(cached);
      else { setState(null); void load(DEFAULT_LOG_LIMIT, false); }
    }
    return () => { controller.current?.abort(); controller.current = null; };
  }, [key, finished, load]);

  const append = useCallback((line: string) => {
    setState((prev) => {
      if (!prev || prev.key !== keyRef.current) return prev;
      const lines = [...prev.lines, line];
      return { ...prev, lines: lines.slice(-prev.limit), truncated: prev.truncated || lines.length > prev.limit };
    });
  }, []);
  const limit = current?.limit ?? DEFAULT_LOG_LIMIT;
  const refresh = useCallback(() => load(limit, false), [load, limit]);
  return { current, append, refresh, loadMore: () => load(MAX_LOG_LIMIT, true) };
}
