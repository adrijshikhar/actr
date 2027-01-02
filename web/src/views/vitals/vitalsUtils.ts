import type { RunnerMetrics, StatusResponse, TelemetrySample } from '@/lib/api';

export const MAX_BUFFER_CAPACITY = 86400;
export const MAX_DISPLAY_POINTS = 300;
export const DEFAULT_TIME_WINDOW_SEC = 300;

export const TIME_WINDOWS = [
  { value: 30, label: 'Last 30 seconds' },
  { value: 60, label: 'Last 1 minute' },
  { value: 120, label: 'Last 2 minutes' },
  { value: 300, label: 'Last 5 minutes' },
  { value: 900, label: 'Last 15 minutes' },
  { value: 1800, label: 'Last 30 minutes' },
  { value: 3600, label: 'Last 1 hour' },
  { value: 10800, label: 'Last 3 hours' },
  { value: 21600, label: 'Last 6 hours' },
  { value: 43200, label: 'Last 12 hours' },
  { value: 86400, label: 'Last 24 hours' },
  { value: 259200, label: 'Last 3 days' },
  { value: 604800, label: 'Last 7 days' },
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
  { value: 'off', label: 'Off' },
];

export function mapTelemetrySample(
  partial: Partial<RunnerMetrics> & { timestamp?: string }
): TelemetrySample {
  return {
    timestamp: partial.timestamp || new Date().toISOString(),
    pid: partial.pid ?? 0,
    pgid: partial.pgid ?? 0,
    process_count: partial.process_count ?? 0,
    step_cpu: partial.step_cpu ?? 0,
    step_rss_bytes: partial.step_rss_bytes ?? 0,
    step_working_set_bytes: partial.step_working_set_bytes,
    step_elapsed_sec: partial.step_elapsed_sec ?? 0,
    active_step_name: partial.active_step_name,
    thread_count: partial.thread_count,
    cpu_throttled_sec: partial.cpu_throttled_sec,
    disk_used_bytes: partial.disk_used_bytes ?? 0,
    disk_free_bytes: partial.disk_free_bytes ?? 0,
    disk_total_bytes: partial.disk_total_bytes ?? 0,
    disk_used_ratio: partial.disk_used_ratio ?? 0,
    disk_write_rate: partial.disk_write_rate,
    step_disk_read_rate: partial.step_disk_read_rate,
    disk_inodes_free: partial.disk_inodes_free ?? 0,
    disk_written_bytes: partial.disk_written_bytes,
    net_rx_rate: partial.net_rx_rate,
    net_tx_rate: partial.net_tx_rate,
    net_rx_bytes: partial.net_rx_bytes,
    net_tx_bytes: partial.net_tx_bytes,
    host_cpu: partial.host_cpu,
    host_mem_used: partial.host_mem_used ?? 0,
    host_mem_total: partial.host_mem_total ?? 0,
    host_load_1m: partial.host_load_1m,
    trace_id: partial.trace_id,
    span_id: partial.span_id,
  };
}

export function selectVisibleWindow(
  samples: TelemetrySample[],
  timeWindowSec: number
): TelemetrySample[] {
  if (samples.length === 0) return [];
  const newest = samples[samples.length - 1];
  const newestMs = newest?.timestamp ? Date.parse(newest.timestamp) : NaN;
  const baseTime = Number.isFinite(newestMs) && newestMs > 0 ? newestMs : Date.now();
  const cutoffMs = baseTime - timeWindowSec * 1000;

  let startIndex = samples.length - 1;
  while (startIndex >= 0) {
    const t = samples[startIndex]?.timestamp ? Date.parse(samples[startIndex].timestamp) : NaN;
    if (Number.isFinite(t) && t < cutoffMs) {
      startIndex += 1;
      break;
    }
    startIndex -= 1;
  }
  if (startIndex < 0) startIndex = 0;

  const filtered =
    startIndex < samples.length
      ? samples.slice(startIndex)
      : samples.slice(-Math.min(timeWindowSec, samples.length));

  if (filtered.length <= MAX_DISPLAY_POINTS) return filtered;

  const step = (filtered.length - 1) / (MAX_DISPLAY_POINTS - 1);
  const sampled: TelemetrySample[] = [];
  for (let i = 0; i < MAX_DISPLAY_POINTS; i++) {
    sampled.push(filtered[Math.min(Math.round(i * step), filtered.length - 1)]);
  }
  return sampled;
}

export function appendTelemetrySample(
  buffer: TelemetrySample[],
  sample: TelemetrySample
): TelemetrySample[] {
  const next = [...buffer, sample];
  if (next.length <= MAX_BUFFER_CAPACITY) return next;
  const half = Math.floor(next.length / 2);
  const compacted = next.slice(0, half).filter((_, idx) => idx % 2 === 0);
  return [...compacted, ...next.slice(half)];
}

export function mergeTelemetryHistory(
  history: TelemetrySample[],
  existing: TelemetrySample[]
): TelemetrySample[] {
  const mapped = history.map((item) => mapTelemetrySample(item));
  if (existing.length === 0) return mapped;
  const seen = new Set(mapped.map((item) => item.timestamp));
  const tail = existing.filter((item) => !seen.has(item.timestamp));
  return [...mapped, ...tail].sort(
    (a, b) => Date.parse(a.timestamp) - Date.parse(b.timestamp)
  );
}

export function hasRunningJobs(status?: StatusResponse | null): boolean {
  return (status?.active_jobs ?? 0) > 0;
}
