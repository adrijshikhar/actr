import { useMemo } from 'react';
import type { TelemetrySample } from '@/lib/api';

export function formatElapsed(seconds: number): string {
  if (!seconds || seconds <= 0) return '00:00';
  const hours = Math.floor(seconds / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  const secs = Math.floor(seconds % 60);
  if (hours > 0) {
    return `${String(hours).padStart(2, '0')}:${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
  }
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
}

export interface BaseTelemetryPoint {
  elapsedSec: number;
  elapsedLabel: string;
  timeFormatted: string;
  raw: TelemetrySample;
}

export function useTelemetrySeries<T extends BaseTelemetryPoint>(
  data: TelemetrySample[] | undefined,
  mapSample: (sample: TelemetrySample, base: BaseTelemetryPoint) => T
): { points: T[]; hasElapsed: boolean } {
  const hasElapsed = useMemo(() => {
    return Boolean(data && data.some((d) => (d.step_elapsed_sec ?? 0) > 0));
  }, [data]);

  const points = useMemo<T[]>(() => {
    if (!data || data.length === 0) return [];
    const startMs = data[0]?.timestamp ? new Date(data[0].timestamp).getTime() : 0;

    return data.map((d) => {
      let elapsedSec = d.step_elapsed_sec ?? 0;
      if (!hasElapsed && startMs > 0 && d.timestamp) {
        const currentMs = new Date(d.timestamp).getTime();
        elapsedSec = Math.max(0, Math.floor((currentMs - startMs) / 1000));
      }

      const timeFormatted = d.timestamp
        ? new Date(d.timestamp).toLocaleTimeString([], { hour12: false })
        : `T+${elapsedSec}s`;

      const base: BaseTelemetryPoint = {
        elapsedSec,
        elapsedLabel: formatElapsed(elapsedSec),
        timeFormatted,
        raw: d,
      };

      return mapSample(d, base);
    });
  }, [data, hasElapsed, mapSample]);

  return { points, hasElapsed };
}
