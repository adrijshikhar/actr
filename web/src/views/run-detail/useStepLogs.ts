import { useCallback, useEffect, useRef, useState } from 'react';
import { fetchLogs } from '@/lib/api';
export const DEFAULT_LOG_LIMIT = 5000;
export const MAX_LOG_LIMIT = 20000;
const RUN_LOG_ERROR = 'Could not load logs. Try refreshing.';
const MORE_LOGS_ERROR = 'Could not load more logs. Try again.';
const STEP_LOG_ERROR = 'Could not load step logs. Try refreshing.';
const CHECK_LINES = 200;
/** Single lines repeat in every log (empty ones, group ends), so only a block of them proves a place. */
const ANCHOR_LINES = 20;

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

/** Whether nothing is missing between the shown log and the start of the stored end. */
function reaches(shown: string[], stored: string[]) {
  // A shorter answer is the whole log: nothing comes before it.
  if (stored.length < CHECK_LINES) return true;
  const anchor = stored.slice(0, ANCHOR_LINES);
  return shown.some((_, j) => anchor.every((line, i) => line === shown[j + i]));
}

/**
 * Adds the lines of the stored end that the shown log misses. `late` are added lines at the very end,
 * which the stream may still deliver. Null when the two do not touch.
 */
function mergeStored(shown: string[], stored: string[]) {
  // The usual case, every few seconds: nothing is missing.
  const offset = shown.length - stored.length;
  if (stored.every((line, i) => line === shown[offset + i])) return { lines: shown, added: 0, late: [] };
  if (shown.length && !reaches(shown, stored)) return null;
  const common = Array.from({ length: stored.length + 1 }, () => new Uint16Array(shown.length + 1));
  for (let i = 1; i <= stored.length; i++) {
    for (let j = 1; j <= shown.length; j++) {
      common[i][j] = stored[i - 1] === shown[j - 1] ? common[i - 1][j - 1] + 1 : Math.max(common[i - 1][j], common[i][j - 1]);
    }
  }
  const pairs: [number, number][] = [];
  for (let i = stored.length, j = shown.length; i > 0 && j > 0;) {
    if (common[i - 1][j] === common[i][j]) i--;
    else if (stored[i - 1] === shown[j - 1]) pairs.unshift([--i, --j]);
    else j--;
  }
  if (!pairs.length && shown.length) return null;

  // A post step line is saved with its own step: a line shown in another place is not missing.
  const paired = new Set(pairs.map(([, j]) => j));
  const elsewhere = new Map<string, number>();
  for (let j = pairs[0]?.[1] ?? 0; j < shown.length; j++) {
    if (!paired.has(j)) elsewhere.set(shown[j], (elsewhere.get(shown[j]) ?? 0) + 1);
  }
  const missing = (from: number, to: number) => stored.slice(from, to).filter((line) => {
    const count = elsewhere.get(line) ?? 0;
    if (count) elsewhere.set(line, count - 1);
    return !count;
  });

  const lines: string[] = [];
  let i = 0;
  let j = 0;
  for (const [nextStored, nextShown] of pairs) {
    lines.push(...missing(i, nextStored), ...shown.slice(j, nextShown + 1));
    i = nextStored + 1;
    j = nextShown + 1;
  }
  const end = missing(i, stored.length);
  lines.push(...end, ...shown.slice(j));
  return { lines, added: lines.length - shown.length, late: j === shown.length ? end : [] };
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
  const shownRef = useRef<string[]>([]);
  shownRef.current = current?.lines ?? [];
  const late = useRef<{ key: string; lines: string[] }>({ key, lines: [] });
  if (late.current.key !== key) late.current = { key, lines: [] };
  const checking = useRef<AbortController | null>(null);
  const ownError = stepId ? STEP_LOG_ERROR : RUN_LOG_ERROR;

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
      setError((prev) => prev === ownError || prev === MORE_LOGS_ERROR ? null : prev);
    } catch {
      if (!signal.aborted && keyRef.current === key) {
        setError(expansion ? MORE_LOGS_ERROR : ownError);
        // An empty tail ends the loading state.
        setState((prev) => prev?.key === key ? prev : { key, lines: [], limit, truncated: false, loadingMore: false });
      }
    } finally {
      if (pending.current === request) pending.current = null;
      if (!signal.aborted && keyRef.current === key) setState((prev) => prev?.key === key && prev.loadingMore ? { ...prev, loadingMore: false } : prev);
    }
  }, [runId, stepId, key, finished, ownError, setError]);

  useEffect(() => {
    // The error of the step shown before does not belong to this one.
    if (stepId !== undefined) setError((prev) => prev === STEP_LOG_ERROR || prev === MORE_LOGS_ERROR ? null : prev);
    return () => { checking.current?.abort(); checking.current = null; };
  }, [key, stepId, setError]);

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
    const echo = late.current.lines.indexOf(line);
    late.current.lines = echo < 0 ? [] : late.current.lines.slice(echo + 1);
    if (echo >= 0) return;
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
  /** Compares the end of the shown log with the stored one and takes over what is missing. */
  const check = useCallback(async () => {
    if (!runId || !key || pending.current || checking.current) return;
    const controller = new AbortController();
    checking.current = controller;
    const { signal } = controller;
    try {
      const result = await fetchLogs(runId, stepId ?? undefined, { tail: true, maxLines: CHECK_LINES }, signal);
      if (signal.aborted || keyRef.current !== key || pending.current) return;
      setError((prev) => prev === ownError ? null : prev);
      const stored = result.logs || [];
      const shown = shownRef.current;
      // More was missed than this end holds: read the whole log again.
      if (!mergeStored(shown, stored) || (!shown.length && result.truncated)) {
        void load(limitRef.current, false, true);
        return;
      }
      setState((prev) => {
        const tail = prev?.key === key ? prev : { key, lines: [], limit: limitRef.current, truncated: false, loadingMore: false };
        const merged = mergeStored(tail.lines, stored);
        if (!merged?.added) return prev;
        late.current = { key, lines: merged.late };
        return { ...tail, lines: merged.lines.slice(-tail.limit), truncated: tail.truncated || merged.lines.length > tail.limit };
      });
    } catch {
      if (!signal.aborted && keyRef.current === key) setError(ownError);
    } finally {
      if (checking.current === controller) checking.current = null;
    }
  }, [runId, stepId, key, ownError, load, setError]);
  return { current, append, refresh, check, loadMore: () => load(MAX_LOG_LIMIT, true) };
}
