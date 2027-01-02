import * as React from 'react';
import { CircleX, Info, TriangleAlert } from 'lucide-react';
import { formatClockTime, type LogTimeMode } from '@/lib/format';

export const LEVELS = {
  info: { label: 'Info', icon: Info, iconColor: 'text-gray-900', textColor: 'text-gray-1000' },
  warning: { label: 'Warning', icon: TriangleAlert, iconColor: 'text-amber-900', textColor: 'text-amber-900' },
  error: { label: 'Error', icon: CircleX, iconColor: 'text-red-900', textColor: 'text-red-900' },
} as const;

export type Level = keyof typeof LEVELS;

export const LEVEL_OPTIONS: { value: '' | Level; label: string }[] = [
  { value: '', label: 'All levels' },
  { value: 'info', label: 'Info' },
  { value: 'warning', label: 'Warning' },
  { value: 'error', label: 'Error' },
];

const DATE_FORMAT = {
  local: new Intl.DateTimeFormat('sv-SE'),
  utc: new Intl.DateTimeFormat('sv-SE', { timeZone: 'UTC' }),
};

export const zoneLabel = (mode: LogTimeMode) => (mode === 'utc' ? 'UTC' : 'Local');
export const zoneLine = (mode: LogTimeMode) => (mode === 'utc' ? 'Times in UTC' : 'Local times');

/** `date` as 2027-01-01, `short` as 01 Jan; both empty with a missing time. */
export function logTime(at: string, mode: LogTimeMode) {
  const date = new Date(at);
  if (!at || Number.isNaN(date.getTime())) return { date: '', short: '', clock: '--' };
  const parts = new Intl.DateTimeFormat('en-US', { day: '2-digit', month: 'short', timeZone: mode === 'utc' ? 'UTC' : undefined })
    .formatToParts(date);
  const part = (type: string) => parts.find((item) => item.type === type)?.value ?? '';
  return { date: DATE_FORMAT[mode].format(date), short: `${part('day')} ${part('month')}`, clock: formatClockTime(date, mode) };
}

/** True when the oldest loaded entry is not from today, so that every time needs its date. */
export function needsDate(oldest: string | undefined, mode: LogTimeMode) {
  if (!oldest) return false;
  const { date } = logTime(oldest, mode);
  return date !== '' && date !== DATE_FORMAT[mode].format(new Date());
}

/** Copies the text; `copied` is true for 2 seconds. */
export function useCopy(name: string) {
  const [result, setResult] = React.useState<'' | 'done' | 'failed'>('');
  React.useEffect(() => {
    if (result !== 'done') return;
    const timer = setTimeout(() => setResult(''), 2000);
    return () => clearTimeout(timer);
  }, [result]);
  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setResult('done');
    } catch {
      setResult('failed');
    }
  };
  const message = { '': '', done: `${name} copied.`, failed: `Could not copy the ${name.toLowerCase()}.` }[result];
  return { copied: result === 'done', message, copy, clear: () => setResult('') };
}
