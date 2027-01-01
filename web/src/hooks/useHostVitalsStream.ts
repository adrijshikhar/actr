import { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import {
  fetchMetricsHistory,
  ApiError,
  type StatusResponse,
  type TelemetrySample,
  type RunnerMetrics,
} from '@/lib/api';
import { subscribeMetrics } from '@/lib/sse';
import type { TelemetrySourceMode } from '@/components/charts';

export const TIME_WINDOWS = [
  { value: 30, label: 'Last 30s' },
  { value: 60, label: 'Last 1m' },
  { value: 120, label: 'Last 2m' },
  { value: 300, label: 'Last 5m' },
  { value: 900, label: 'Last 15m' },
  { value: 1800, label: 'Last 30m' },
  { value: 3600, label: 'Last 1h' },
  { value: 10800, label: 'Last 3h' },
  { value: 21600, label: 'Last 6h' },
  { value: 43200, label: 'Last 12h' },
  { value: 86400, label: 'Last 24h' },
  { value: 259200, label: 'Last 3d' },
  { value: 604800, label: 'Last 7d' },
];

export type RefreshCadence = '5' | '10' | '15' | '30' | '60' | '300' | '600' | 'off';

export const REFRESH_INTERVALS: { value: RefreshCadence; label: string }[] = [
  { value: '5', label: '5s' },
  { value: '10', label: '10s' },
  { value: '15', label: '15s' },
  { value: '30', label: '30s' },
  { value: '60', label: '1m' },
  { value: '300', label: '5m' },
  { value: '600', label: '10m' },
  { value: 'off', label: 'Off (Paused)' },
];

const MAX_BUFFER_CAPACITY = 86400;
const MAX_DISPLAY_POINTS = 300;
const MAX_HISTORY_LIMIT = 10000;

export function createHostSample(
  partial: Partial<TelemetrySample> & { timestamp: string }
): TelemetrySample {
  return {
    pid: 0,
    pgid: 0,
    process_count: 0,
    step_cpu: 0,
    step_rss_bytes: 0,
    step_elapsed_sec: 0,
    disk_used_bytes: 0,
    disk_free_bytes: 0,
    disk_total_bytes: 0,
    disk_used_ratio: 0,
    disk_write_rate: 0,
    disk_inodes_free: 0,
    net_rx_rate: 0,
    net_tx_rate: 0,
    host_cpu: 0,
    host_mem_used: 0,
    host_mem_total: 0,
    host_load_1m: 0,
    ...partial,
  };
}

function selectVisibleWindow(
  samples: TelemetrySample[],
  timeWindowSec: number
): TelemetrySample[] {
  if (samples.length === 0) return [];

  const newest = samples[samples.length - 1];
  const newestTime = newest?.timestamp ? new Date(newest.timestamp).getTime() : 0;
  const baseTime = !Number.isNaN(newestTime) && newestTime > 0 ? newestTime : Date.now();
  const cutoffMs = baseTime - timeWindowSec * 1000;

  let startIndex = samples.length - 1;
  while (startIndex >= 0) {
    const ts = samples[startIndex]?.timestamp;
    if (ts) {
      const t = new Date(ts).getTime();
      if (!Number.isNaN(t) && t < cutoffMs) {
        startIndex++;
        break;
      }
    }
    startIndex--;
  }
  if (startIndex < 0) startIndex = 0;

  const filtered =
    startIndex < samples.length
      ? samples.slice(startIndex)
      : samples.slice(-Math.min(timeWindowSec, samples.length));

  if (filtered.length > MAX_DISPLAY_POINTS) {
    const step = (filtered.length - 1) / (MAX_DISPLAY_POINTS - 1);
    const sampled: TelemetrySample[] = [];
    for (let i = 0; i < MAX_DISPLAY_POINTS; i++) {
      sampled.push(filtered[Math.min(Math.round(i * step), filtered.length - 1)]);
    }
    return sampled;
  }

  return filtered;
}

function mergeSamplesByTimestamp(
  historical: TelemetrySample[],
  existing: TelemetrySample[]
): TelemetrySample[] {
  const byTs = new Map<string, TelemetrySample>();
  for (const s of historical) {
    if (s.timestamp) byTs.set(s.timestamp, s);
  }
  for (const s of existing) {
    if (s.timestamp) byTs.set(s.timestamp, s);
  }
  const merged = Array.from(byTs.values()).sort((a, b) => {
    const ta = new Date(a.timestamp).getTime();
    const tb = new Date(b.timestamp).getTime();
    return ta - tb;
  });
  if (merged.length > MAX_BUFFER_CAPACITY) {
    return merged.slice(merged.length - MAX_BUFFER_CAPACITY);
  }
  return merged;
}

export interface UseHostVitalsStreamOptions {
  status?: StatusResponse | null;
  onRefreshStatus?: () => Promise<void> | void;
  onAuthRequired?: () => void;
}

export function useHostVitalsStream({
  status,
  onRefreshStatus,
  onAuthRequired,
}: UseHostVitalsStreamOptions) {
  const [metricsHistory, setMetricsHistory] = useState<TelemetrySample[]>(() => {
    if (status) {
      return [
        createHostSample({
          timestamp: new Date().toISOString(),
          host_cpu: status.host_cpu || 0,
          host_mem_used: status.host_mem_used || 0,
          host_mem_total: status.host_mem_total || 0,
        }),
      ];
    }
    return [];
  });
  const [streamActive, setStreamActive] = useState(false);
  const [lastTick, setLastTick] = useState<string | null>(null);
  const [sampleCount, setSampleCount] = useState<number>(() => (status ? 1 : 0));
  const [timeWindow, setTimeWindow] = useState<number>(60);
  const [refreshCadence, setRefreshCadence] = useState<RefreshCadence>('5');
  const [isPolling, setIsPolling] = useState(false);
  const [historyError, setHistoryError] = useState<string | null>(null);
  const [hasHistorical, setHasHistorical] = useState(false);
  const [hasLiveTicks, setHasLiveTicks] = useState(false);

  const isPaused = refreshCadence === 'off';

  const allSamplesRef = useRef<TelemetrySample[]>(metricsHistory);
  const isPausedRef = useRef<boolean>(isPaused);
  const cadenceRef = useRef<RefreshCadence>(refreshCadence);
  const lastActiveCadenceRef = useRef<Exclude<RefreshCadence, 'off'>>('5');
  const timeWindowRef = useRef<number>(timeWindow);
  const lastRenderMsRef = useRef<number>(0);
  const onAuthRequiredRef = useRef(onAuthRequired);
  onAuthRequiredRef.current = onAuthRequired;

  useEffect(() => {
    isPausedRef.current = isPaused;
  }, [isPaused]);

  useEffect(() => {
    cadenceRef.current = refreshCadence;
    if (refreshCadence !== 'off') {
      lastActiveCadenceRef.current = refreshCadence;
    }
  }, [refreshCadence]);

  useEffect(() => {
    if (status && allSamplesRef.current.length === 0) {
      const initial = createHostSample({
        timestamp: new Date().toISOString(),
        host_cpu: status.host_cpu || 0,
        host_mem_used: status.host_mem_used || 0,
        host_mem_total: status.host_mem_total || 0,
      });
      allSamplesRef.current = [initial];
      setSampleCount(1);
      setMetricsHistory([initial]);
    }
  }, [status]);

  // Hydrate historical samples on mount and when timeWindow changes
  useEffect(() => {
    timeWindowRef.current = timeWindow;
    const controller = new AbortController();
    const limit = Math.min(Math.max(timeWindow, 60), MAX_HISTORY_LIMIT);

    fetchMetricsHistory({ limit }, controller.signal)
      .then((hist) => {
        if (controller.signal.aborted) return;
        setHistoryError(null);
        if (Array.isArray(hist) && hist.length > 0) {
          setHasHistorical(true);
          allSamplesRef.current = mergeSamplesByTimestamp(hist, allSamplesRef.current);
          setSampleCount(allSamplesRef.current.length);
          setMetricsHistory(selectVisibleWindow(allSamplesRef.current, timeWindow));
        } else {
          setMetricsHistory(selectVisibleWindow(allSamplesRef.current, timeWindow));
        }
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        if (err instanceof ApiError && err.status === 401) {
          onAuthRequiredRef.current?.();
          return;
        }
        setHistoryError(err instanceof Error ? err.message : 'Failed to load metrics history');
        setMetricsHistory(selectVisibleWindow(allSamplesRef.current, timeWindow));
      });

    return () => controller.abort();
  }, [timeWindow]);

  // Single SSE mount for live 1s metrics stream
  useEffect(() => {
    const unsub = subscribeMetrics(
      (m: RunnerMetrics) => {
        setStreamActive(true);
        setHasLiveTicks(true);
        const tickTime = new Date().toLocaleTimeString();

        const sample = createHostSample({
          timestamp: m.timestamp || new Date().toISOString(),
          pid: m.pid,
          pgid: m.pgid,
          host_cpu: m.host_cpu ?? 0,
          host_mem_used: m.host_mem_used ?? 0,
          host_mem_total: m.host_mem_total ?? 0,
          host_load_1m: m.host_load_1m ?? 0,
          disk_used_bytes: m.disk_used_bytes ?? 0,
          disk_free_bytes: m.disk_free_bytes ?? 0,
          disk_total_bytes: m.disk_total_bytes ?? 0,
          disk_used_ratio: m.disk_used_ratio ?? 0,
          disk_write_rate: m.disk_write_rate ?? 0,
          net_rx_rate: m.net_rx_rate ?? 0,
          net_tx_rate: m.net_tx_rate ?? 0,
          process_count: m.process_count ?? 0,
        });

        allSamplesRef.current.push(sample);
        if (allSamplesRef.current.length > MAX_BUFFER_CAPACITY) {
          const half = Math.floor(allSamplesRef.current.length / 2);
          const compactedOlder = allSamplesRef.current
            .slice(0, half)
            .filter((_, i) => i % 2 === 0);
          allSamplesRef.current = [...compactedOlder, ...allSamplesRef.current.slice(half)];
        }

        if (isPausedRef.current) {
          return;
        }

        const currentCadence = cadenceRef.current;
        const now = Date.now();
        const cadenceSeconds = currentCadence === 'off' ? 5 : Number(currentCadence);

        if (now - lastRenderMsRef.current >= cadenceSeconds * 1000 - 100) {
          lastRenderMsRef.current = now;
          setLastTick(tickTime);
          setSampleCount(allSamplesRef.current.length);
          setMetricsHistory(selectVisibleWindow(allSamplesRef.current, timeWindowRef.current));
        }
      },
      {
        onOpen: () => setStreamActive(true),
        onError: () => setStreamActive(false),
      }
    );

    return () => {
      unsub();
      setStreamActive(false);
    };
  }, []);

  const togglePause = useCallback(() => {
    setRefreshCadence((prev) => {
      if (prev === 'off') {
        const restored = lastActiveCadenceRef.current;
        cadenceRef.current = restored;
        isPausedRef.current = false;
        lastRenderMsRef.current = Date.now();
        setSampleCount(allSamplesRef.current.length);
        setMetricsHistory(selectVisibleWindow(allSamplesRef.current, timeWindowRef.current));
        return restored;
      }
      isPausedRef.current = true;
      return 'off';
    });
  }, []);

  const handleCadenceChange = useCallback((value: string) => {
    const val = value as RefreshCadence;
    setRefreshCadence(val);
    cadenceRef.current = val;
    if (val === 'off') {
      isPausedRef.current = true;
    } else {
      lastActiveCadenceRef.current = val;
      isPausedRef.current = false;
      lastRenderMsRef.current = Date.now();
      setSampleCount(allSamplesRef.current.length);
      setMetricsHistory(selectVisibleWindow(allSamplesRef.current, timeWindowRef.current));
    }
  }, []);

  const handleManualPoll = useCallback(async () => {
    setIsPolling(true);
    try {
      await onRefreshStatus?.();
      lastRenderMsRef.current = Date.now();
      setSampleCount(allSamplesRef.current.length);
      setMetricsHistory(selectVisibleWindow(allSamplesRef.current, timeWindowRef.current));
    } finally {
      window.setTimeout(() => setIsPolling(false), 400);
    }
  }, [onRefreshStatus]);

  const dataSource: TelemetrySourceMode = useMemo(() => {
    if (hasHistorical && hasLiveTicks && !isPaused) return 'mixed';
    if (hasLiveTicks && !hasHistorical) return 'live';
    if (hasHistorical) return 'historical';
    return streamActive ? 'live' : 'historical';
  }, [hasHistorical, hasLiveTicks, isPaused, streamActive]);

  // Detect non-root host CPU unavailability (e.g. Android Termux /proc/stat restricted)
  const cpuUnavailableReason = useMemo(() => {
    if (metricsHistory.length < 2) return null;
    const recent = metricsHistory.slice(-5);
    const allZero = recent.every((s) => (s.host_cpu ?? 0) <= 0 && (s.host_load_1m ?? 0) <= 0);
    if (allZero && status?.daemon_connected) {
      return 'Restricted (non-root host)';
    }
    return null;
  }, [metricsHistory, status?.daemon_connected]);

  return {
    metricsHistory,
    streamActive,
    lastTick,
    sampleCount,
    timeWindow,
    setTimeWindow,
    refreshCadence,
    isPaused,
    isPolling,
    historyError,
    dataSource,
    cpuUnavailableReason,
    togglePause,
    handleCadenceChange,
    handleManualPoll,
  };
}
