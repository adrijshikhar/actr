import type { TelemetrySample } from '@/lib/api';
import { formatClockTime, type LogTimeMode } from '@/lib/format';

export interface TimedPoint {
  elapsedLabel: string;
  clock: string;
  /** Elapsed and clock time, for the tooltip. */
  time: string;
  raw: TelemetrySample;
}

function formatElapsed(seconds: number): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  const hours = Math.floor(seconds / 3600);
  const rest = `${pad(Math.floor((seconds % 3600) / 60))}:${pad(Math.floor(seconds % 60))}`;
  return hours > 0 ? `${pad(hours)}:${rest}` : rest;
}

/** Samples on a time base: the step's own elapsed seconds, else seconds since the first sample. */
export function buildTimeline(
  data: TelemetrySample[],
  logTimes: LogTimeMode
): { points: TimedPoint[]; xKey: 'elapsedLabel' | 'clock' } {
  const hasElapsed = data.some((d) => (d.step_elapsed_sec ?? 0) > 0);
  const startMs = data[0]?.timestamp ? new Date(data[0].timestamp).getTime() : 0;
  const points = data.map((d) => {
    let elapsed = d.step_elapsed_sec ?? 0;
    if (!hasElapsed && startMs > 0 && d.timestamp) {
      elapsed = Math.max(0, Math.floor((new Date(d.timestamp).getTime() - startMs) / 1000));
    }
    const elapsedLabel = formatElapsed(elapsed);
    const clock = d.timestamp ? formatClockTime(d.timestamp, logTimes) : `T+${elapsed}s`;
    return { elapsedLabel, clock, time: `${elapsedLabel} · ${clock}`, raw: d };
  });
  return { points, xKey: hasElapsed ? 'elapsedLabel' : 'clock' };
}
