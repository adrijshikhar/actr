import type { RunRecord, StepMetadata, TelemetrySample } from '@/lib/api';
import { normalizeStatus } from '@/lib/status';

const MB = 1024 * 1024;
const DEFAULT_MEMORY_MAX_BYTES = 64 * MB;

interface OptionalCoreFields {
  cpu_cores?: number;
  host_cpu_cores?: number;
  core_count?: number;
}

function readCoreCount(obj: unknown): number | undefined {
  if (!obj || typeof obj !== 'object') return undefined;
  const candidate = obj as OptionalCoreFields;
  const raw = candidate.cpu_cores ?? candidate.host_cpu_cores ?? candidate.core_count;
  return typeof raw === 'number' && Number.isFinite(raw) && raw > 0 ? raw : undefined;
}

export function extractCpuCoreCount(
  run?: RunRecord | null,
  samples?: TelemetrySample[]
): number | undefined {
  const fromRun = readCoreCount(run) ?? readCoreCount(run?.metrics_summary);
  if (fromRun) return fromRun;
  if (!samples) return undefined;
  for (const s of samples) {
    const found = readCoreCount(s);
    if (found) return found;
  }
  return undefined;
}

export function normalizeStepCpu(rawCpu: number, cores?: number): number {
  if (!Number.isFinite(rawCpu) || rawCpu < 0) return 0;
  return Math.min(100, cores && cores > 0 ? rawCpu / cores : rawCpu);
}

// The server sends a summary of zeros for a run without measurements.
function measuredSummary(run: RunRecord | null, samples: TelemetrySample[]) {
  const summary = run?.metrics_summary;
  if (samples.length > 0 || (summary?.peak_rss_bytes ?? 0) > 0 || (summary?.peak_cpu_percent ?? 0) > 0) return summary;
  return undefined;
}

export function computePeakCpu(
  run: RunRecord | null,
  samples: TelemetrySample[],
  knownCores?: number
): number | null {
  const cores = knownCores ?? extractCpuCoreCount(run, samples);
  const summaryPeak = measuredSummary(run, samples)?.peak_cpu_percent;
  const hasSummary = typeof summaryPeak === 'number' && Number.isFinite(summaryPeak);
  if (!hasSummary && samples.length === 0) return null;

  let peak = hasSummary ? normalizeStepCpu(summaryPeak, cores) : 0;
  for (const s of samples) {
    const val = normalizeStepCpu(s.step_cpu ?? 0, cores);
    if (val > peak) peak = val;
  }
  return peak;
}

export function computePeakRss(
  run: RunRecord | null,
  samples: TelemetrySample[]
): number | null {
  const summaryRss = measuredSummary(run, samples)?.peak_rss_bytes;
  const hasSummary = typeof summaryRss === 'number' && Number.isFinite(summaryRss);
  if (!hasSummary && samples.length === 0) return null;

  let peak = hasSummary ? Math.max(0, summaryRss) : 0;
  for (const s of samples) {
    const val = Math.max(0, s.step_rss_bytes ?? 0);
    if (val > peak) peak = val;
  }
  return peak;
}

export function computeDiskWritten(
  run: RunRecord | null,
  samples: TelemetrySample[]
): number | null {
  if (run?.driver?.toLowerCase() === 'docker') return null;
  const summaryDisk = measuredSummary(run, samples)?.total_disk_written_bytes;
  if (typeof summaryDisk === 'number' && Number.isFinite(summaryDisk) && summaryDisk > 0) {
    return summaryDisk;
  }
  if (samples.length === 0) {
    return typeof summaryDisk === 'number' && Number.isFinite(summaryDisk) && summaryDisk >= 0 ? summaryDisk : null;
  }
  const latest = samples[samples.length - 1];
  if (typeof latest.disk_written_bytes === 'number' && Number.isFinite(latest.disk_written_bytes) && latest.disk_written_bytes >= 0) {
    return latest.disk_written_bytes;
  }
  return null;
}

export function computeNetworkIo(
  run: RunRecord | null,
  samples: TelemetrySample[]
): number | null {
  const summary = measuredSummary(run, samples);
  if (summary) {
    const total = (summary.total_net_rx_bytes || 0) + (summary.total_net_tx_bytes || 0);
    if (total > 0) return total;
  }
  if (samples.length === 0) {
    return summary && (typeof summary.total_net_rx_bytes === 'number' || typeof summary.total_net_tx_bytes === 'number') ? 0 : null;
  }
  const latest = samples[samples.length - 1];
  const hasRx = typeof latest.net_rx_bytes === 'number' && Number.isFinite(latest.net_rx_bytes);
  const hasTx = typeof latest.net_tx_bytes === 'number' && Number.isFinite(latest.net_tx_bytes);
  if (hasRx || hasTx) {
    return Math.max(0, latest.net_rx_bytes ?? 0) + Math.max(0, latest.net_tx_bytes ?? 0);
  }
  return null;
}

export function computeRunMemoryDomain(peakRssBytes: number): [number, number] {
  if (!Number.isFinite(peakRssBytes) || peakRssBytes <= 0) {
    return [0, DEFAULT_MEMORY_MAX_BYTES];
  }
  const withHeadroom = peakRssBytes * 1.1;
  let bound = MB;
  while (bound < withHeadroom && bound < Number.MAX_SAFE_INTEGER / 2) {
    bound *= 2;
  }
  return [0, bound];
}

export function computeFourStepTicks(maxValue: number): number[] {
  return [0, maxValue * 0.25, maxValue * 0.5, maxValue * 0.75, maxValue];
}

export function formatMetricBytesParts(
  bytes: number | null | undefined
): { figure: string; unit?: string } {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) {
    return { figure: '--' };
  }
  if (bytes === 0) return { figure: '0', unit: 'B' };
  const k = 1024;
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const idx = Math.min(Math.floor(Math.log(bytes) / Math.log(k)), units.length - 1);
  if (idx === 0) {
    return { figure: String(Math.round(bytes)), unit: 'B' };
  }
  return {
    figure: String(parseFloat((bytes / Math.pow(k, idx)).toFixed(1))),
    unit: units[idx],
  };
}

export function isStepFailed(step: StepMetadata): boolean {
  const canonical = normalizeStatus(step.status);
  if (canonical === 'failed') return true;
  if (['running', 'waiting', 'queued', 'cancelled', 'interrupted'].includes(canonical)) return false;
  return typeof step.exit_code === 'number' && step.exit_code !== 0;
}

export function findFailedStep(steps: StepMetadata[]): { step: StepMetadata; index: number } | null {
  for (let i = 0; i < steps.length; i++) {
    if (isStepFailed(steps[i])) {
      return { step: steps[i], index: i };
    }
  }
  return null;
}

export function formatFailedStepSummary(
  runStatus: string | null | undefined,
  steps: StepMetadata[]
): string | null {
  if (normalizeStatus(runStatus) !== 'failed' || steps.length === 0) return null;
  const found = findFailedStep(steps);
  if (!found) return null;
  const stepNum = found.step.number > 0 ? found.step.number : found.index + 1;
  const base = `Failed at step ${stepNum} of ${steps.length}`;
  if (typeof found.step.exit_code === 'number' && found.step.exit_code !== 0) {
    return `${base}, exit code ${found.step.exit_code}`;
  }
  return base;
}
