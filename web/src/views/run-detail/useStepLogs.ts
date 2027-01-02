import { useCallback, useEffect, useRef, useState } from 'react';
import { fetchLogs } from '@/lib/api';
export const DEFAULT_LOG_LIMIT = 5000;
export const MAX_LOG_LIMIT = 20000;
const RUN_LOG_ERROR = 'Could not load logs. Try refreshing.';
const MORE_LOGS_ERROR = 'Could not load more logs. Try again.';

interface LogTail {
  key: string;
  lines: string[];
  truncated: boolean;
  limit: number;
  loadingMore: boolean;
}

function mergeLogTail(saved: string[], streamed: string[]) {
  // shortcut: match ordered text at the boundary until the log API provides a shared cursor.
  const start = Math.max(0, saved.length - streamed.length);
  for (let index = start; index < saved.length; index++) {
    const overlap = saved.length - index;
    if (saved[index] === streamed[0] && saved.slice(index).every((line, offset) => line === streamed[offset])) {
      return [...saved, ...streamed.slice(overlap)];
    }
  }
  return [...saved, ...streamed];
}

export function useLogTail(runId: string | null, stepId: string | null | undefined, finished: boolean, setError: React.Dispatch<React.SetStateAction<string | null>>) {
  const key = runId && stepId !== null ? JSON.stringify([runId, stepId]) : '';
  const keyRef = useRef(key);
  keyRef.current = key;
  const pending = useRef<{ key: string; controller: AbortController; lines: string[]; limit: number; expansion: boolean } | null>(null);
  const cache = useRef<Record<string, LogTail>>({});
  const [state, setState] = useState<LogTail | null>(null);
  const current = state?.key === key ? state : null;
  const limitRef = useRef(DEFAULT_LOG_LIMIT);
  limitRef.current = current?.limit ?? DEFAULT_LOG_LIMIT;

  const load = useCallback(async (limit: number, expansion: boolean, persistedOnly = false) => {
    if (!runId || !key) return;
    const previous = pending.current;
    previous?.controller.abort();
    const request = { key, controller: new AbortController(), lines: !persistedOnly && previous?.key === key ? previous.lines : [], limit, expansion };
    pending.current = request;
    const { signal } = request.controller;
    if (expansion) setState((prev) => prev?.key === key ? { ...prev, loadingMore: true } : prev);
    try {
      const result = await fetchLogs(runId, stepId ?? undefined, { tail: true, maxLines: limit }, signal);
      if (signal.aborted || keyRef.current !== key) return;
      const lines = request.lines.length > limit ? request.lines : mergeLogTail(result.logs || [], request.lines);
      const next = { key, lines: lines.slice(-limit), truncated: Boolean(result.truncated) || lines.length > limit, limit, loadingMore: false };
      if (finished) cache.current[key] = next;
      setState(next);
      setError((prev) => stepId || prev === RUN_LOG_ERROR || prev === MORE_LOGS_ERROR ? null : prev);
    } catch {
      if (!signal.aborted && keyRef.current === key) {
        setError(expansion ? MORE_LOGS_ERROR : stepId ? 'Could not load step logs. Try refreshing.' : RUN_LOG_ERROR);
      }
    } finally {
      if (pending.current === request) pending.current = null;
      if (!signal.aborted && keyRef.current === key) setState((prev) => prev?.key === key && prev.loadingMore ? { ...prev, loadingMore: false } : prev);
    }
  }, [runId, stepId, key, finished, setError]);

  useEffect(() => {
    if (key && stepId) {
      const cached = finished && cache.current[key];
      if (cached) setState(cached);
      else void load(limitRef.current, false);
    }
    return () => { pending.current?.controller.abort(); pending.current = null; };
  }, [key, stepId, finished, load]);

  const append = useCallback((line: string) => {
    const key = keyRef.current;
    if (!key) return;
    const request = pending.current;
    if (request?.key === key) {
      request.lines.push(line);
      if (request.lines.length > MAX_LOG_LIMIT * 2) request.lines = request.lines.slice(-MAX_LOG_LIMIT - 1);
    }
    const limit = limitRef.current;
    setState((prev) => {
      const tail = prev?.key === key ? prev : { key, lines: [], limit, truncated: false, loadingMore: false };
      const lines = [...tail.lines, line];
      return { ...tail, lines: lines.slice(-tail.limit), truncated: tail.truncated || lines.length > tail.limit };
    });
  }, []);
  const refresh = useCallback((persistedOnly = false) => {
    const request = pending.current;
    return load(request?.limit ?? limitRef.current, request?.expansion ?? false, persistedOnly);
  }, [load]);
  return { current, append, refresh, loadMore: () => load(MAX_LOG_LIMIT, true) };
}
