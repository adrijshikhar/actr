import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  fetchLogs,
  fetchRun,
  fetchRunMetrics,
  ApiError,
  type RunRecord,
  type StepMetadata,
  type TelemetrySample,
} from '@/lib/api';
import { subscribeLogs, type SSELogEvent } from '@/lib/sse';
import { isRunningStatus, normalizeStatus } from '@/lib/status';
import { findFailedStep } from './metrics';

export const DEFAULT_LOG_LIMIT = 5000;
export const MAX_LOG_LIMIT = 20000;

export interface StoredLogLine {
  line: string;
  stepId?: string;
}

function isLiveStatus(status?: string): boolean {
  return isRunningStatus(status) || status === 'pending';
}

function isTerminalStatus(status?: string): boolean {
  const c = normalizeStatus(status);
  return c === 'success' || c === 'failed' || c === 'cancelled' || c === 'interrupted' || c === 'skipped';
}

function applyStepEvent(prev: StepMetadata[], incoming: StepMetadata): StepMetadata[] {
  const idx = prev.findIndex((s) => s.id === incoming.id || s.name === incoming.name);
  if (idx >= 0) {
    const updated = [...prev];
    updated[idx] = { ...updated[idx], ...incoming };
    return updated;
  }
  return [...prev, incoming];
}

function markStepRunning(prev: StepMetadata[], stepId: string): StepMetadata[] {
  const idx = prev.findIndex((s) => s.id === stepId);
  if (idx < 0) return prev;
  const c = normalizeStatus(prev[idx].status);
  if (c === 'running' || c === 'success' || c === 'failed') return prev;
  const updated = [...prev];
  updated[idx] = { ...updated[idx], status: 'running' };
  return updated;
}

async function fetchInitialMetrics(runId: string): Promise<TelemetrySample[] | null> {
  const metrics = await fetchRunMetrics(runId);
  return metrics?.length ? metrics : null;
}

function useStepLogEffect(
  runId: string | null,
  selectedStepId: string | null,
  runStatus: string | undefined,
  cacheRef: React.MutableRefObject<Record<string, string[]>>,
  setStepLogs: React.Dispatch<React.SetStateAction<string[] | null>>,
  setError: React.Dispatch<React.SetStateAction<string | null>>
) {
  useEffect(() => {
    let active = true;
    if (!runId || !selectedStepId) { setStepLogs(null); return; }
    setStepLogs(null);
    setError(null);
    const isFinished = isTerminalStatus(runStatus);
    const cacheKey = `${runId}:${selectedStepId}`;
    if (isFinished && cacheRef.current[cacheKey]) {
      setStepLogs(cacheRef.current[cacheKey]);
      return;
    }
    fetchLogs(runId, selectedStepId, { tail: true, maxLines: DEFAULT_LOG_LIMIT })
      .then((res) => {
        if (!active) return;
        const fetched = res.logs || [];
        if (isFinished) cacheRef.current[cacheKey] = fetched;
        setStepLogs(fetched);
      })
      .catch(() => { if (active) setError('Could not load step logs. Try refreshing.'); });
    return () => { active = false; };
  }, [runId, selectedStepId, runStatus, cacheRef, setStepLogs, setError]);
}

function useLiveStreamEffect(
  runId: string | null,
  runStatus: string | undefined,
  selectedStepIdRef: React.MutableRefObject<string | null>,
  logLimitRef: React.MutableRefObject<number>,
  setRun: React.Dispatch<React.SetStateAction<RunRecord | null>>,
  setSteps: React.Dispatch<React.SetStateAction<StepMetadata[]>>,
  setLogLines: React.Dispatch<React.SetStateAction<StoredLogLine[]>>,
  setStepLogs: React.Dispatch<React.SetStateAction<string[] | null>>,
  setMetrics: React.Dispatch<React.SetStateAction<TelemetrySample[]>>,
  setStreamOpen: React.Dispatch<React.SetStateAction<string | null>>
) {
  const live = isLiveStatus(runStatus);
  useEffect(() => {
    if (!runId || !live) return;
    let active = true;
    let polling = false;
    const unsub = subscribeLogs(runId, (evt: SSELogEvent) => {
      if (!active) return;
      const text = evt.log_line || evt.line;
      if (text) {
        setLogLines((prev) => [...prev, { line: text, stepId: evt.step_id }].slice(-logLimitRef.current));
        if (evt.step_id && evt.step_id === selectedStepIdRef.current) {
          setStepLogs((prev) => (prev !== null ? [...prev, text].slice(-DEFAULT_LOG_LIMIT) : [text]));
        }
        if (evt.step_id && !evt.step) setSteps((prev) => markStepRunning(prev, evt.step_id!));
      }
      if (evt.step) setSteps((prev) => applyStepEvent(prev, evt.step as StepMetadata));
      if (evt.job?.status) {
        setRun((prev) => (prev ? { ...prev, status: evt.job!.status } : prev));
      } else if (evt.type === 'job_complete' || evt.type === 'run_finished') {
        void fetchRun(runId).then((run) => { if (active) setRun(run); }).catch(() => {});
      }
    }, {
      onOpen: () => { if (active) setStreamOpen(runId); },
      onError: () => { if (active) setStreamOpen(null); },
    });
    const interval = setInterval(async () => {
      if (!active || polling) return;
      polling = true;
      try {
        const m = await fetchInitialMetrics(runId);
        if (active && m) setMetrics(m);
      } catch { /* Ignore */ } finally { polling = false; }
    }, 2500);
    return () => { active = false; setStreamOpen(null); unsub(); clearInterval(interval); };
  }, [runId, live, selectedStepIdRef, logLimitRef, setRun, setSteps, setLogLines, setStepLogs, setMetrics, setStreamOpen]);
}

function useTerminalRefresh(
  runId: string | null,
  runStatus: string | undefined,
  loadRunData: () => Promise<void>
) {
  const prevStatusRef = useRef<{ runId: string | null; status?: string }>({ runId: null });
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    const prev = prevStatusRef.current;
    const transitioned = Boolean(runId) && prev.runId === runId && isLiveStatus(prev.status) && isTerminalStatus(runStatus);
    prevStatusRef.current = { runId, status: runStatus };
    if (transitioned) {
      if (timerRef.current !== null) clearTimeout(timerRef.current);
      timerRef.current = setTimeout(() => { timerRef.current = null; void loadRunData(); }, 600);
    }
    return () => { if (timerRef.current !== null) clearTimeout(timerRef.current); };
  }, [runId, runStatus, loadRunData]);

  useEffect(() => () => { if (timerRef.current !== null) clearTimeout(timerRef.current); }, []);
}

function usePhoneFailedStepAutoSelect(
  isPhone: boolean,
  runStatus: string | undefined,
  steps: StepMetadata[],
  selectedStepId: string | null,
  userSelectedRef: React.MutableRefObject<boolean>,
  setSelectedStepId: (id: string | null) => void
) {
  useEffect(() => {
    if (!isPhone || userSelectedRef.current || selectedStepId !== null) return;
    if (normalizeStatus(runStatus) !== 'failed' || steps.length === 0) return;
    const failed = findFailedStep(steps);
    if (failed?.step.id) setSelectedStepId(failed.step.id);
  }, [isPhone, runStatus, steps, selectedStepId, userSelectedRef, setSelectedStepId]);
}

function useRunLoader(
  runId: string | null,
  logLimitRef: React.MutableRefObject<number>,
  loadSeqRef: React.MutableRefObject<number>,
  setRun: React.Dispatch<React.SetStateAction<RunRecord | null>>,
  setSteps: React.Dispatch<React.SetStateAction<StepMetadata[]>>,
  setMetrics: React.Dispatch<React.SetStateAction<TelemetrySample[]>>,
  setLogLines: React.Dispatch<React.SetStateAction<StoredLogLine[]>>,
  setLogsTruncated: React.Dispatch<React.SetStateAction<boolean>>,
  setLoading: React.Dispatch<React.SetStateAction<boolean>>,
  setError: React.Dispatch<React.SetStateAction<string | null>>
) {
  return useCallback(async () => {
    if (!runId) return;
    const seq = ++loadSeqRef.current;
    try {
      setLoading(true);
      setError(null);
      const runData = await fetchRun(runId);
      if (seq !== loadSeqRef.current) return;
      setRun(runData);
      if (runData.steps?.length) setSteps(runData.steps);
      const m = await fetchInitialMetrics(runId).catch(() => null);
      if (seq === loadSeqRef.current && m) setMetrics(m);
      const res = await fetchLogs(runId, undefined, { tail: true, maxLines: logLimitRef.current }).catch(() => {
        if (seq === loadSeqRef.current) setError('Could not load logs. Try refreshing.');
        return null;
      });
      if (seq === loadSeqRef.current && res) {
        setLogLines((res.logs || []).map((line) => ({ line })));
        setLogsTruncated(Boolean(res.truncated));
      }
    } catch (error) {
      if (seq === loadSeqRef.current) setError(error instanceof ApiError && error.status === 404 ? 'Run not found.' : 'Could not load this run. Try refreshing.');
    } finally {
      if (seq === loadSeqRef.current) setLoading(false);
    }
  }, [runId, logLimitRef, loadSeqRef, setRun, setSteps, setMetrics, setLogLines, setLogsTruncated, setLoading, setError]);
}

function useLoadMoreLogs(
  runId: string | null,
  loadingMoreLogs: boolean,
  logLimit: number,
  loadSeqRef: React.MutableRefObject<number>,
  logLimitRef: React.MutableRefObject<number>,
  setLoadingMoreLogs: React.Dispatch<React.SetStateAction<boolean>>,
  setLogLimit: React.Dispatch<React.SetStateAction<number>>,
  setLogLines: React.Dispatch<React.SetStateAction<StoredLogLine[]>>,
  setLogsTruncated: React.Dispatch<React.SetStateAction<boolean>>,
  setError: React.Dispatch<React.SetStateAction<string | null>>
) {
  return useCallback(async () => {
    if (!runId || loadingMoreLogs || logLimit >= MAX_LOG_LIMIT) return;
    const seq = loadSeqRef.current;
    try {
      setLoadingMoreLogs(true);
      const res = await fetchLogs(runId, undefined, { tail: true, maxLines: MAX_LOG_LIMIT });
      if (seq !== loadSeqRef.current) return;
      logLimitRef.current = MAX_LOG_LIMIT;
      setLogLimit(MAX_LOG_LIMIT);
      setLogLines((res.logs || []).map((line) => ({ line })));
      setLogsTruncated(Boolean(res.truncated));
    } catch {
      if (seq === loadSeqRef.current) setError('Could not load more logs. Try again.');
    } finally {
      if (seq === loadSeqRef.current) setLoadingMoreLogs(false);
    }
  }, [runId, loadingMoreLogs, logLimit, loadSeqRef, logLimitRef, setLoadingMoreLogs, setLogLimit, setLogLines, setLogsTruncated, setError]);
}

export function useRunDetail(runId: string | null, isPhone: boolean) {
  const [run, setRun] = useState<RunRecord | null>(null);
  const [steps, setSteps] = useState<StepMetadata[]>([]);
  const [selectedStepId, setSelectedStepId] = useState<string | null>(null);
  const [logLines, setLogLines] = useState<StoredLogLine[]>([]);
  const [logsTruncated, setLogsTruncated] = useState(false);
  const [logLimit, setLogLimit] = useState(DEFAULT_LOG_LIMIT);
  const [loadingMoreLogs, setLoadingMoreLogs] = useState(false);
  const [stepLogs, setStepLogs] = useState<string[] | null>(null);
  const [metrics, setMetrics] = useState<TelemetrySample[]>([]);
  const [loading, setLoading] = useState(true);
  const [streamOpenRunId, setStreamOpen] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const cacheRef = useRef<Record<string, string[]>>({});
  const selectedStepIdRef = useRef<string | null>(selectedStepId);
  const userSelectedStepRef = useRef(false);
  const logLimitRef = useRef(DEFAULT_LOG_LIMIT);
  const loadSeqRef = useRef(0);

  useEffect(() => { selectedStepIdRef.current = selectedStepId; }, [selectedStepId]);
  useEffect(() => { logLimitRef.current = logLimit; }, [logLimit]);
  const selectStep = useCallback((stepId: string | null) => { userSelectedStepRef.current = true; setStepLogs(null); setSelectedStepId(stepId); }, []);

  useEffect(() => {
    ++loadSeqRef.current;
    setError(null);
    userSelectedStepRef.current = false; logLimitRef.current = DEFAULT_LOG_LIMIT;
    setRun(null); setSteps([]); setSelectedStepId(null); setLogLines([]); setLogsTruncated(false);
    setLogLimit(DEFAULT_LOG_LIMIT); setLoadingMoreLogs(false); setStepLogs(null); setMetrics([]); setLoading(Boolean(runId));
    return () => { ++loadSeqRef.current; };
  }, [runId]);

  const loadRunData = useRunLoader(runId, logLimitRef, loadSeqRef, setRun, setSteps, setMetrics, setLogLines, setLogsTruncated, setLoading, setError);
  useEffect(() => { void loadRunData(); }, [loadRunData]);
  usePhoneFailedStepAutoSelect(isPhone, run?.status, steps, selectedStepId, userSelectedStepRef, setSelectedStepId);
  useStepLogEffect(runId, selectedStepId, run?.status, cacheRef, setStepLogs, setError);
  useTerminalRefresh(runId, run?.status, loadRunData);
  useLiveStreamEffect(runId, run?.status, selectedStepIdRef, logLimitRef, setRun, setSteps, setLogLines, setStepLogs, setMetrics, setStreamOpen);

  const handleLoadMoreLogs = useLoadMoreLogs(runId, loadingMoreLogs, logLimit, loadSeqRef, logLimitRef, setLoadingMoreLogs, setLogLimit, setLogLines, setLogsTruncated, setError);
  const displayedLogs = useMemo(() => {
    if (!selectedStepId) return logLines.map((l) => l.line);
    if (stepLogs !== null) return stepLogs;
    return [];
  }, [logLines, selectedStepId, stepLogs]);

  return { run, steps, selectedStepId, selectStep, logLines, logsTruncated, logLimit, loadingMoreLogs, handleLoadMoreLogs, displayedLogs, metrics, loading, error, loadRunData, isStreamOpen: Boolean(runId && streamOpenRunId === runId && isLiveStatus(run?.status)) };
}
