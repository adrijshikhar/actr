import * as React from 'react';
import { fetchMetricsHistory, type RunnerMetrics, type StatusResponse, type TelemetrySample } from '@/lib/api';
import { subscribeMetrics } from '@/lib/sse';
import {
  appendTelemetrySample,
  mapTelemetrySample,
  mergeTelemetryHistory,
  selectVisibleWindow,
  type RefreshCadence,
} from './vitalsUtils';

export interface MetricsFeedOptions {
  isUnauthorized: boolean;
  timeWindow: number;
  refreshCadence: RefreshCadence;
  isPaused: boolean;
  status: StatusResponse | null;
}

const MIN_HISTORY = 500;
// The server returns no more. Samples are at most one per second for each job.
const MAX_HISTORY = 10_000;

function historyLimit(timeWindowSec: number): number {
  return Math.min(MAX_HISTORY, Math.max(MIN_HISTORY, timeWindowSec));
}

function useInitialStatusSample(
  status: StatusResponse | null,
  bufferRef: React.MutableRefObject<TelemetrySample[]>,
  syncVisible: () => void
) {
  React.useEffect(() => {
    if (status && status.host_cpu != null && bufferRef.current.length === 0) {
      bufferRef.current = [
        mapTelemetrySample({
          host_cpu: status.host_cpu ?? undefined,
          host_mem_used: status.host_mem_used,
          host_mem_total: status.host_mem_total,
        }),
      ];
      syncVisible();
    }
  }, [status, bufferRef, syncVisible]);
}

function useMetricsStreamSubscription(params: {
  isUnauthorized: boolean;
  loadHistory: () => Promise<void>;
  bufferRef: React.MutableRefObject<TelemetrySample[]>;
  hasRealDataRef: React.MutableRefObject<boolean>;
  isPausedRef: React.MutableRefObject<boolean>;
  cadenceRef: React.MutableRefObject<RefreshCadence>;
  lastRenderRef: React.MutableRefObject<number>;
  syncVisible: () => void;
  setDisconnected: (disconnected: boolean) => void;
}) {
  const { setDisconnected, isUnauthorized, loadHistory, bufferRef, hasRealDataRef, isPausedRef, cadenceRef, lastRenderRef, syncVisible } = params;
  React.useEffect(() => {
    if (isUnauthorized) return;
    void loadHistory();
    return subscribeMetrics((m: RunnerMetrics) => {
      setDisconnected(false);
      const base = hasRealDataRef.current ? bufferRef.current : [];
      hasRealDataRef.current = true;
      bufferRef.current = appendTelemetrySample(base, mapTelemetrySample(m));
      if (isPausedRef.current) return;
      const now = Date.now();
      const cadenceSec = cadenceRef.current === 'off' ? 5 : Number(cadenceRef.current);
      if (now - lastRenderRef.current >= cadenceSec * 1000 - 100) {
        lastRenderRef.current = now;
        syncVisible();
      }
    }, { onError: () => setDisconnected(true) });
  }, [isUnauthorized, loadHistory, bufferRef, hasRealDataRef, isPausedRef, cadenceRef, lastRenderRef, syncVisible, setDisconnected]);
}

export function useMetricsFeed({
  isUnauthorized,
  timeWindow,
  refreshCadence,
  isPaused,
  status,
}: MetricsFeedOptions) {
  const [visibleMetrics, setVisibleMetrics] = React.useState<TelemetrySample[]>([]);
  const bufferRef = React.useRef<TelemetrySample[]>([]);
  const hasRealDataRef = React.useRef(false);
  const isPausedRef = React.useRef(isPaused);
  const cadenceRef = React.useRef(refreshCadence);
  const windowRef = React.useRef(timeWindow);
  const lastRenderRef = React.useRef(0);
  const loadedLimitRef = React.useRef(MIN_HISTORY);
  const [disconnected, setDisconnected] = React.useState(false);
  const historyControllerRef = React.useRef<AbortController | null>(null);
  React.useEffect(() => () => historyControllerRef.current?.abort(), [isUnauthorized]);

  isPausedRef.current = isPaused;
  cadenceRef.current = refreshCadence;
  windowRef.current = timeWindow;

  const syncVisible = React.useCallback(() => {
    setVisibleMetrics(selectVisibleWindow(bufferRef.current, windowRef.current));
  }, []);

  const loadHistory = React.useCallback(async () => {
    if (isUnauthorized) return;
    historyControllerRef.current?.abort();
    const controller = new AbortController();
    historyControllerRef.current = controller;
    const limit = historyLimit(windowRef.current);
    try {
      const history = await fetchMetricsHistory(limit, undefined, controller.signal);
      if (controller.signal.aborted) return;
      loadedLimitRef.current = limit;
      if (history.length > 0) {
        const existing = hasRealDataRef.current ? bufferRef.current : [];
        hasRealDataRef.current = true;
        bufferRef.current = mergeTelemetryHistory(history, existing);
        if (!isPausedRef.current) syncVisible();
      }
    } catch {
      // SSE stream continues even if history fetch fails
    }
  }, [isUnauthorized, syncVisible]);

  React.useEffect(() => {
    syncVisible();
    if (historyLimit(timeWindow) > loadedLimitRef.current) void loadHistory().then(syncVisible);
  }, [timeWindow, syncVisible, loadHistory]);
  useInitialStatusSample(status, bufferRef, syncVisible);
  useMetricsStreamSubscription({
    isUnauthorized, loadHistory, bufferRef, hasRealDataRef, isPausedRef, cadenceRef, lastRenderRef, syncVisible, setDisconnected,
  });

  return { visibleMetrics, disconnected, loadHistory, syncVisible, lastRenderRef };
}
