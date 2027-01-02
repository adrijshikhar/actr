import type { RunRecord, RunnerInfo, RunsQueryParams } from '@/lib/api';

export const HISTORY_PAGE_SIZE = 25;
export const BUFFER_BACK_PAGES = 1;
export const BUFFER_AHEAD_PAGES = 2;

/** Words for the time limits that failure toasts set; any other limit is the Dashboard's 24 hours. */
export const toastCutoffLabels = new Map<string, string>();

export interface HistoryFilters {
  q: string;
  status: string;
  repo: string;
  endedSince?: string;
}

export interface BufferWindow {
  startPage: number;
  endPage: number;
  totalPages: number;
}

export interface MissingPageRange {
  startPage: number;
  pageCount: number;
  offset: number;
  limit: number;
}

/**
 * Computes the 1-indexed [startPage, endPage] buffer window (1 back, 2 ahead) clamped to totalPages.
 */
export function getBufferWindow(
  page: number,
  total: number | null,
  pageSize = HISTORY_PAGE_SIZE
): BufferWindow {
  if (total === null) {
    const safePage = Math.max(1, page);
    return {
      startPage: Math.max(1, safePage - BUFFER_BACK_PAGES),
      endPage: safePage + BUFFER_AHEAD_PAGES,
      totalPages: safePage + BUFFER_AHEAD_PAGES,
    };
  }
  const totalPages = Math.max(1, Math.ceil(total / pageSize));
  const safePage = Math.max(1, Math.min(page, totalPages));
  return {
    startPage: Math.max(1, safePage - BUFFER_BACK_PAGES),
    endPage: Math.min(totalPages, safePage + BUFFER_AHEAD_PAGES),
    totalPages,
  };
}

/**
 * Splits a fetched runs slice starting at startOffset into 1-indexed page buckets.
 */
export function splitRunsIntoPages(
  runs: RunRecord[],
  startOffset: number,
  pageSize = HISTORY_PAGE_SIZE
): Map<number, RunRecord[]> {
  const result = new Map<number, RunRecord[]>();
  const firstPage = Math.floor(startOffset / pageSize) + 1;
  if (runs.length === 0) {
    result.set(firstPage, []);
    return result;
  }
  for (let i = 0; i < runs.length; i += pageSize) {
    const pageNum = firstPage + Math.floor(i / pageSize);
    result.set(pageNum, runs.slice(i, i + pageSize));
  }
  return result;
}

/**
 * Returns a new page map keeping only pages within [startPage, endPage].
 */
export function pruneBufferPages(
  pages: Map<number, RunRecord[]>,
  startPage: number,
  endPage: number
): Map<number, RunRecord[]> {
  const next = new Map<number, RunRecord[]>();
  for (const [pageNum, entries] of pages.entries()) {
    if (pageNum >= startPage && pageNum <= endPage) {
      next.set(pageNum, entries);
    }
  }
  return next;
}

/**
 * Groups contiguous unbuffered pages in [startPage, endPage] into API offset/limit ranges.
 */
export function getMissingPageRanges(
  pages: Map<number, RunRecord[]>,
  startPage: number,
  endPage: number,
  pageSize = HISTORY_PAGE_SIZE
): MissingPageRange[] {
  const ranges: MissingPageRange[] = [];
  let rangeStart: number | null = null;

  for (let p = startPage; p <= endPage; p += 1) {
    if (!pages.has(p)) {
      if (rangeStart === null) rangeStart = p;
    } else if (rangeStart !== null) {
      const pageCount = p - rangeStart;
      ranges.push({
        startPage: rangeStart,
        pageCount,
        offset: (rangeStart - 1) * pageSize,
        limit: pageCount * pageSize,
      });
      rangeStart = null;
    }
  }

  if (rangeStart !== null) {
    const pageCount = endPage - rangeStart + 1;
    ranges.push({
      startPage: rangeStart,
      pageCount,
      offset: (rangeStart - 1) * pageSize,
      limit: pageCount * pageSize,
    });
  }
  return ranges;
}

/**
 * Builds query params for /api/runs from active filters and paging bounds.
 */
export function buildRunsQueryParams(
  filters: HistoryFilters,
  offset: number,
  limit: number
): RunsQueryParams {
  const params: RunsQueryParams = { limit, offset };
  const q = filters.q.trim();
  const repo = filters.repo.trim();
  if (q) params.q = q;
  if (filters.status && filters.status !== 'all') params.status = filters.status;
  if (repo) params.repo = repo;
  if (filters.endedSince) params.ended_since = filters.endedSince;
  return params;
}

/**
 * Extracts sorted unique repository names from runners, loaded runs, and previously seen repos.
 */
export function extractRepositoryOptions(
  runners: RunnerInfo[],
  runs: RunRecord[],
  extraKnown: Iterable<string> = []
): string[] {
  const known = new Set<string>();
  for (const item of extraKnown) {
    const trimmed = item.trim();
    if (trimmed) known.add(trimmed);
  }
  for (const runner of runners) {
    const trimmed = runner.repo?.trim();
    if (trimmed) known.add(trimmed);
  }
  for (const run of runs) {
    const primary = run.repo?.trim() || run.repo_alias?.trim();
    if (primary) known.add(primary);
  }
  return Array.from(known).sort((a, b) => a.localeCompare(b));
}
