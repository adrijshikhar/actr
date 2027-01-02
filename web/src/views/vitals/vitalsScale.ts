import { formatBytes } from '@/lib/format';

const STEPS = [1, 2, 5, 8, 10, 20, 25, 50, 80, 100, 200, 250, 256, 500, 512, 1024];
const UNITS = ['B', 'KB', 'MB', 'GB', 'TB'];
const GB = 1024 ** 3;
const INTERVALS = 4;
const EMPTY_RATE_MAX = 1024 ** 2;

export interface Axis {
  ticks: number[];
  format: (value: number) => string;
  /** The phone writes zero with the unit of the axis (`0 GB`). */
  phoneZero: string;
}

const ticksOf = (step: number) => Array.from({ length: INTERVALS + 1 }, (_, i) => i * step);

/** An axis from 0 in four round steps that covers `max`. */
export function buildAxis(max: number, suffix: '' | '/s'): Axis {
  const raw = (max > 0 ? max : EMPTY_RATE_MAX) / INTERVALS;
  let index = Math.max(0, Math.floor(Math.log(raw) / Math.log(1024)));
  let size = STEPS.find((s) => s * 1024 ** index >= raw) ?? 1024;
  if (size === 1024) {
    size = 1;
    index += 1;
  }
  const unit = `${UNITS[index] ?? 'TB'}${suffix}`;
  return {
    ticks: ticksOf(size * 1024 ** index),
    format: (v) => (v === 0 ? `0 B${suffix}` : `${parseFloat((v / 1024 ** index).toFixed(1))} ${unit}`),
    phoneZero: `0 ${unit}`,
  };
}

/** 0 to the host total; a total that does not divide into half GBs is rounded up. */
export function memoryAxis(totalBytes: number): Axis {
  if (!(totalBytes > 0)) return buildAxis(0, '');
  const half = GB / 2;
  const step = Math.ceil(totalBytes / INTERVALS / half) * half;
  return { ticks: ticksOf(step), format: (v) => formatBytes(v), phoneZero: '0 GB' };
}

export const CPU_AXIS: Axis = { ticks: ticksOf(25), format: (v) => `${v}%`, phoneZero: '0%' };

/** Evenly spread samples for the time labels. With few samples, `count` of them would stand unevenly and touch. */
export function timeIndexes(length: number, most: number): number[] {
  const count = length < most * 2 ? 3 : most;
  const all = Array.from({ length: count }, (_, i) => Math.round((i * (length - 1)) / (count - 1)));
  return [...new Set(all)];
}
