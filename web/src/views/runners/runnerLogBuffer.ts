import type { RunnerEvent } from './runnerEventsApi';

export const PAGE_SIZE = 50;
export const PREFETCH_ROWS = 2 * PAGE_SIZE;
export const FIRST_PAGE_SIZE = PAGE_SIZE + PREFETCH_ROWS;
export const BUFFER_LIMIT = 2_000;

export type LogDirection = 'older' | 'newer';

export interface RunnerLogRows {
  entries: RunnerEvent[];
  hasOlder: boolean;
  hasNewer: boolean;
}

export function mergeLogRows(
  rows: RunnerLogRows,
  incoming: RunnerEvent[],
  direction: LogDirection,
  preserveOlder = direction === 'older'
): RunnerLogRows {
  const byId = new Map(rows.entries.map((event) => [event.id, event]));
  for (const event of incoming) {
    const current = byId.get(event.id);
    if (!current || current.count < event.count) byId.set(event.id, event);
  }
  const entries = [...byId.values()].sort((a, b) => a.id - b.id);
  if (entries.length <= BUFFER_LIMIT) return { ...rows, entries };
  return preserveOlder
    ? { ...rows, entries: entries.slice(0, BUFFER_LIMIT), hasNewer: true }
    : { ...rows, entries: entries.slice(-BUFFER_LIMIT), hasOlder: true };
}

interface LogAnchor {
  id: number;
  offset: number;
}

export function logLeadingRows(rows: RunnerLogRows) {
  return rows.hasOlder ? PAGE_SIZE : 1;
}

export function captureLogAnchor(rows: RunnerLogRows, scrollTop: number, rowHeight: number): LogAnchor | null {
  const start = logLeadingRows(rows) * rowHeight;
  const index = Math.max(0, Math.min(rows.entries.length - 1, Math.floor((scrollTop - start) / rowHeight)));
  const entry = rows.entries[index];
  return entry ? { id: entry.id, offset: scrollTop - start - index * rowHeight } : null;
}

export function restoreLogAnchor(rows: RunnerLogRows, anchor: LogAnchor, rowHeight: number) {
  const index = rows.entries.findIndex((entry) => entry.id >= anchor.id);
  const row = index < 0 ? rows.entries.length - 1 : index;
  return (logLeadingRows(rows) + Math.max(0, row)) * rowHeight + anchor.offset;
}

export function shouldLoadLogPage(
  rows: RunnerLogRows,
  direction: LogDirection,
  top: number,
  height: number,
  rowHeight: number
) {
  const first = logLeadingRows(rows);
  if (direction === 'older') return rows.hasOlder && Math.floor(top / rowHeight) - first < PREFETCH_ROWS;
  return rows.hasNewer && first + rows.entries.length - Math.ceil((top + height) / rowHeight) < PREFETCH_ROWS;
}
