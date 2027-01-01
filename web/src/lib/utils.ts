import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';
import {
  formatAppVersion,
  formatBytes as formatBytesStrict,
  formatDuration as formatDurationStrict,
  formatRate as formatRateStrict,
  formatRelativeTime as formatRelativeTimeStrict,
  type FormatDurationOptions,
} from './format';

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function formatBytes(bytes?: number | null, decimals = 1): string {
  return formatBytesStrict(bytes, decimals);
}

export function formatRate(bytesPerSec?: number | null, decimals = 1): string {
  return formatRateStrict(bytesPerSec, decimals);
}

export function formatDuration(
  seconds?: number | null,
  options?: FormatDurationOptions
): string {
  return formatDurationStrict(seconds, options);
}

export function formatRelativeTime(dateStr?: string | null): string {
  return formatRelativeTimeStrict(dateStr);
}

export { formatAppVersion };

export function getProgressWidthClass(percent: number): string {
  const clamped = Math.max(0, Math.min(100, Math.round(percent)));
  if (clamped <= 0) return 'w-0';
  if (clamped <= 5) return 'w-[5%]';
  if (clamped <= 10) return 'w-[10%]';
  if (clamped <= 15) return 'w-[15%]';
  if (clamped <= 20) return 'w-[20%]';
  if (clamped <= 25) return 'w-[25%]';
  if (clamped <= 30) return 'w-[30%]';
  if (clamped <= 35) return 'w-[35%]';
  if (clamped <= 40) return 'w-[40%]';
  if (clamped <= 45) return 'w-[45%]';
  if (clamped <= 50) return 'w-[50%]';
  if (clamped <= 55) return 'w-[55%]';
  if (clamped <= 60) return 'w-[60%]';
  if (clamped <= 65) return 'w-[65%]';
  if (clamped <= 70) return 'w-[70%]';
  if (clamped <= 75) return 'w-[75%]';
  if (clamped <= 80) return 'w-[80%]';
  if (clamped <= 85) return 'w-[85%]';
  if (clamped <= 90) return 'w-[90%]';
  if (clamped <= 95) return 'w-[95%]';
  return 'w-full';
}
