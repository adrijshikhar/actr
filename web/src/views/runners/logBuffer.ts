/** What both logs share. `count` rises when the runner log repeats an entry. */
export interface LogEntry {
  id: number;
  count?: number;
}

export const PAGE_SIZE = 50;
export const PREFETCH_ROWS = 2 * PAGE_SIZE;
export const FIRST_PAGE_SIZE = PAGE_SIZE + PREFETCH_ROWS;
export const BUFFER_LIMIT = 2_000;

export type LogDirection = 'older' | 'newer';

export interface LogRows<E extends LogEntry = LogEntry> {
  entries: E[];
  hasOlder: boolean;
  hasNewer: boolean;
  /** Set when the server stopped at its scan limit: the next request starts here, not at the outer entry. */
  olderNext?: number;
  newerNext?: number;
  /** Older entries wait for the button. */
  stalled?: boolean;
  /** Rows above the first entry when nothing older is left: 1 for the end notice. */
  endRows?: number;
}

export function mergeLogRows<E extends LogEntry, R extends LogRows<E>>(
  rows: R,
  incoming: E[],
  direction: LogDirection,
  preserveOlder = direction === 'older'
): R {
  const byId = new Map(rows.entries.map((event) => [event.id, event]));
  for (const event of incoming) {
    const current = byId.get(event.id);
    if (!current || (current.count ?? 0) < (event.count ?? 0)) byId.set(event.id, event);
  }
  const entries = [...byId.values()].sort((a, b) => a.id - b.id);
  if (entries.length <= BUFFER_LIMIT) return { ...rows, entries };
  return preserveOlder
    ? { ...rows, entries: entries.slice(0, BUFFER_LIMIT), hasNewer: true, newerNext: undefined }
    : { ...rows, entries: entries.slice(-BUFFER_LIMIT), hasOlder: true, olderNext: undefined, stalled: false };
}

interface LogAnchor {
  id: number;
  offset: number;
}

export function logLeadingRows(rows: LogRows) {
  if (rows.stalled) return 0;
  return rows.hasOlder ? PAGE_SIZE : rows.endRows ?? 1;
}

export function captureLogAnchor(rows: LogRows, scrollTop: number, rowHeight: number): LogAnchor | null {
  const start = logLeadingRows(rows) * rowHeight;
  const index = Math.max(0, Math.min(rows.entries.length - 1, Math.floor((scrollTop - start) / rowHeight)));
  const entry = rows.entries[index];
  return entry ? { id: entry.id, offset: scrollTop - start - index * rowHeight } : null;
}

export function restoreLogAnchor(rows: LogRows, anchor: LogAnchor, rowHeight: number) {
  const index = rows.entries.findIndex((entry) => entry.id >= anchor.id);
  const row = index < 0 ? rows.entries.length - 1 : index;
  return (logLeadingRows(rows) + Math.max(0, row)) * rowHeight + anchor.offset;
}

export function shouldLoadLogPage(
  rows: LogRows,
  direction: LogDirection,
  top: number,
  height: number,
  rowHeight: number
) {
  const first = logLeadingRows(rows);
  if (direction === 'older') return rows.hasOlder && Math.floor(top / rowHeight) - first < PREFETCH_ROWS;
  return rows.hasNewer && first + rows.entries.length - Math.ceil((top + height) / rowHeight) < PREFETCH_ROWS;
}
