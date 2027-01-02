import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  fetchRun,
  fetchRunMetrics,
  ApiError,
  type RunRecord,
  type StepMetadata,
  type TelemetrySample,
} from '@/lib/api';
import { subscribeLogs, type SSELogEvent } from '@/lib/sse';
import { isRunningStatus, normalizeStatus } from '@/lib/status';
import { isEndGroupLine } from './log-lines';
import { findFailedStep } from './metrics';
import { DEFAULT_LOG_LIMIT, useLogTail } from './useStepLogs';
export { DEFAULT_LOG_LIMIT, MAX_LOG_LIMIT } from './useStepLogs';

function isLiveStatus(status?: string): boolean {
  return isRunningStatus(status) || status === 'pending';
}

function isTerminalStatus(status?: string): boolean {
  const c = normalizeStatus(status);
  return c === 'success' || c === 'failed' || c === 'cancelled' || c === 'interrupted' || c === 'skipped';
}

function applyStepEvent(prev: StepMetadata[], incoming: StepMetadata): StepMetadata[] {
  let idx = prev.findIndex((s) => Boolean(s.id) && s.id === incoming.id);
  // Two steps can share a name: it counts only when one side has no id.
  if (idx < 0) idx = prev.findIndex((s) => (!s.id || !incoming.id) && s.name === incoming.name);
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

function mergeSavedSteps(run: RunRecord, live: StepMetadata[]): StepMetadata[] {
  const saved = run.steps ?? [];
  if (isTerminalStatus(run.status)) return saved;
  // The server saves a step only when it finishes, so a saved queued row can lag behind the stream.
  return saved.map((step) => step.status === 'queued' ? live.find((s) => s.id === step.id) ?? step : step);
}

async function fetchInitialMetrics(runId: string, signal?: AbortSignal): Promise<TelemetrySample[] | null> {
  const metrics = await fetchRunMetrics(runId, signal);
  return metrics?.length ? metrics : null;
}

const METRICS_POLL_MS = 10_000;

/** The samples of a long job are megabytes: they are read again only while they are shown. */
function useLiveMetrics(
  runId: string | null,
  live: boolean,
  shown: boolean,
  setMetrics: React.Dispatch<React.SetStateAction<TelemetrySample[]>>
) {
  useEffect(() => {
    if (!runId || !live || !shown) return;
    const controller = new AbortController();
    const { signal } = controller;
    let polling = false;
    const poll = () => {
      if (polling) return;
      polling = true;
      void fetchInitialMetrics(runId, signal).then((metrics) => {
        if (!signal.aborted && metrics) setMetrics(metrics);
      }).catch(() => { /* Retry on the next poll. */ }).finally(() => { polling = false; });
    };
    poll();
    const timer = setInterval(poll, METRICS_POLL_MS);
    return () => { controller.abort(); clearInterval(timer); };
  }, [runId, live, shown, setMetrics]);
}

function useLiveStreamEffect(
  runId: string | null,
  runStatus: string | undefined,
  appendLog: (line: string, stepId?: string) => void,
  checkLogs: () => Promise<void>,
  setRun: React.Dispatch<React.SetStateAction<RunRecord | null>>,
  setSteps: React.Dispatch<React.SetStateAction<StepMetadata[]>>,
  setStreamOpen: React.Dispatch<React.SetStateAction<string | null>>
) {
  const live = isLiveStatus(runStatus);
  useEffect(() => {
    if (!runId || !live) return;
    const controller = new AbortController();
    const { signal } = controller;
    let needsRecovery = false;
    let refreshingLogs = false;
    let statusVersion = 0;
    let stepsVersion = 0;
    let runRequest = 0;
    let pollingRun = false;

    async function refreshRun() {
      const request = ++runRequest;
      const statusAtRequest = statusVersion;
      const stepsAtRequest = stepsVersion;
      try {
        const data = await fetchRun(runId!, signal);
        if (signal.aborted || request !== runRequest) return;
        if (statusVersion === statusAtRequest || isTerminalStatus(data.status)) setRun(data);
        if (stepsVersion === stepsAtRequest || isTerminalStatus(data.status)) setSteps((prev) => mergeSavedSteps(data, prev));
      } catch { /* Retry on the next poll. */ }
    }

    function refreshLogs() {
      if (refreshingLogs) return;
      refreshingLogs = true;
      void checkLogs().finally(() => { refreshingLogs = false; });
    }

    const unsub = subscribeLogs(runId, (evt: SSELogEvent) => {
      if (signal.aborted) return;
      const text = evt.log_line ?? evt.line;
      if (text !== undefined) {
        appendLog(text, evt.step_id);
        if (evt.step_id && !evt.step) {
          stepsVersion++;
          setSteps((prev) => markStepRunning(prev, evt.step_id!));
        }
      }
      if (evt.step) {
        stepsVersion++;
        setSteps((prev) => applyStepEvent(prev, evt.step as StepMetadata));
      }
      if (evt.job?.status) {
        statusVersion++;
        setRun((prev) => (prev ? { ...prev, status: evt.job.status } : prev));
      } else if (evt.type === 'job_complete' || evt.type === 'run_finished') {
        void refreshRun();
      }
    }, {
      onOpen: () => {
        if (signal.aborted) return;
        setStreamOpen(runId);
        if (needsRecovery) {
          needsRecovery = false;
          void refreshRun();
          refreshLogs();
        }
      },
      onError: () => {
        if (signal.aborted) return;
        needsRecovery = true;
        setStreamOpen(null);
      },
    });

    const interval = setInterval(() => {
      // The stream drops lines under load without an error: the stored log is the truth.
      refreshLogs();
      if (!pollingRun) {
        pollingRun = true;
        void refreshRun().finally(() => { pollingRun = false; });
      }
    }, 2500);
    return () => {
      controller.abort();
      setStreamOpen(null);
      unsub();
      clearInterval(interval);
    };
  }, [runId, live, appendLog, checkLogs, setRun, setSteps, setStreamOpen]);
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

// Decided once, when the run is first shown: a run that fails while it is read does not jump.
function useOpenOnFailedStep(
  runStatus: string | undefined,
  steps: StepMetadata[],
  decidedRef: React.MutableRefObject<boolean>,
  setSelectedStepId: (id: string | null) => void
) {
  useEffect(() => {
    if (decidedRef.current || !runStatus) return;
    const failed = normalizeStatus(runStatus) === 'failed';
    if (failed && steps.length === 0) return;
    decidedRef.current = true;
    const step = failed ? findFailedStep(steps)?.step : undefined;
    if (step?.id) setSelectedStepId(step.id);
  }, [runStatus, steps, decidedRef, setSelectedStepId]);
}

const NO_LINES: string[] = [];

export function useRunDetail(runId: string | null, metricsShown = false) {
  const [run, setRun] = useState<RunRecord | null>(null);
  const [steps, setSteps] = useState<StepMetadata[]>([]);
  const [selectedStepId, setSelectedStepId] = useState<string | null>(null);
  const [metrics, setMetrics] = useState<TelemetrySample[]>([]);
  const [loading, setLoading] = useState(true);
  const [streamOpenRunId, setStreamOpen] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const userSelectedStepRef = useRef(false);
  const loadSeqRef = useRef(0);
  const currentRun = run?.id === runId ? run : null;
  const runStatus = currentRun?.status;
  const runLogs = useLogTail(runId, undefined, false, setError);
  const stepLogs = useLogTail(runId, currentRun ? selectedStepId : null, isTerminalStatus(runStatus), setError);

  const selectedStepRef = useRef({ id: selectedStepId, check: stepLogs.check });
  useEffect(() => {
    selectedStepRef.current = { id: selectedStepId, check: stepLogs.check };
  }, [selectedStepId, stepLogs.check]);

  const selectStep = useCallback((stepId: string | null) => {
    userSelectedStepRef.current = true;
    setSelectedStepId(stepId);
  }, []);

  useEffect(() => {
    setError(null);
    userSelectedStepRef.current = false;
    setRun(null);
    setSteps([]);
    setSelectedStepId(null);
    setMetrics([]);
    setLoading(Boolean(runId));
    return () => { ++loadSeqRef.current; };
  }, [runId]);

  const { append: appendRunLog, refresh: refreshRunLogs, check: checkRunLogs } = runLogs;
  const { append: appendStepLog } = stepLogs;
  const appendLog = useCallback((line: string, stepId?: string) => {
    appendRunLog(line);
    if (stepId && stepId === selectedStepRef.current.id) appendStepLog(line);
  }, [appendRunLog, appendStepLog]);
  const checkLogs = useCallback(async () => {
    await Promise.all([checkRunLogs(), selectedStepRef.current.check()]);
  }, [checkRunLogs]);

  const loadRunData = useCallback(async () => {
    if (!runId) return;
    const seq = ++loadSeqRef.current;
    try {
      setLoading(true);
      setError(null);
      const data = await fetchRun(runId);
      if (seq !== loadSeqRef.current) return;
      setRun(data);
      setSteps((prev) => mergeSavedSteps(data, prev));
      await Promise.all([
        refreshRunLogs(),
        fetchInitialMetrics(runId).then((samples) => {
          if (seq === loadSeqRef.current && samples) setMetrics(samples);
        }).catch(() => {}),
      ]);
    } catch (error) {
      if (seq === loadSeqRef.current) setError(error instanceof ApiError && error.status === 404 ? 'Run not found.' : 'Could not load this run. Try refreshing.');
    } finally {
      if (seq === loadSeqRef.current) setLoading(false);
    }
  }, [runId, refreshRunLogs]);

  useEffect(() => { void loadRunData(); }, [loadRunData]);
  useOpenOnFailedStep(runStatus, steps, userSelectedStepRef, setSelectedStepId);
  useTerminalRefresh(runId, runStatus, loadRunData);
  useLiveStreamEffect(runId, runStatus, appendLog, checkLogs, setRun, setSteps, setStreamOpen);
  useLiveMetrics(runId, isLiveStatus(runStatus), metricsShown, setMetrics);

  const logLines = runLogs.current?.lines ?? NO_LINES;
  const wholeLog = isTerminalStatus(runStatus) && logLines.length > 0 && !runLogs.current?.truncated;
  const shownLines = useMemo(() => wholeLog ? logLines.filter((line) => !isEndGroupLine(line)).length : undefined, [logLines, wholeLog]);
  return {
    run, steps, selectedStepId, selectStep, logLines, shownLines,
    logsTruncated: Boolean(runLogs.current?.truncated),
    logLimit: runLogs.current?.limit ?? DEFAULT_LOG_LIMIT,
    loadingMoreLogs: Boolean(runLogs.current?.loadingMore),
    handleLoadMoreLogs: runLogs.loadMore,
    stepLogs, displayedLogs: selectedStepId ? stepLogs.current?.lines ?? [] : logLines,
    metrics, loading, error, loadRunData,
    isStreamOpen: Boolean(runId && streamOpenRunId === runId && isLiveStatus(runStatus)),
  };
}
