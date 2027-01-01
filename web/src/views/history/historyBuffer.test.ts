import { describe, expect, it } from 'vitest';
import type { RunRecord, RunnerInfo } from '@/lib/api';
import {
  extractRepositoryOptions,
  getBufferWindow,
  getMissingPageRanges,
  HISTORY_PAGE_SIZE,
  pruneBufferPages,
  splitRunsIntoPages,
} from './historyBuffer';

function makeRun(id: string, repo = 'adrijshikhar/actr', repoAlias?: string): RunRecord {
  return {
    id,
    name: `Run ${id}`,
    workflow: `Workflow ${id}`,
    repo,
    repo_alias: repoAlias,
    owner: 'adrijshikhar',
    status: 'success',
    started_at: '2027-01-01T12:00:00Z',
    ended_at: '2027-01-01T12:01:00Z',
    duration_sec: 60,
    driver: 'host',
  };
}

describe('historyBuffer math', () => {
  it('computes 1-back and 2-ahead window clamped to totalPages', () => {
    expect(getBufferWindow(1, 142)).toEqual({ startPage: 1, endPage: 3, totalPages: 6 });
    expect(getBufferWindow(2, 142)).toEqual({ startPage: 1, endPage: 4, totalPages: 6 });
    expect(getBufferWindow(3, 142)).toEqual({ startPage: 2, endPage: 5, totalPages: 6 });
    expect(getBufferWindow(6, 142)).toEqual({ startPage: 5, endPage: 6, totalPages: 6 });
    expect(getBufferWindow(1, 0)).toEqual({ startPage: 1, endPage: 1, totalPages: 1 });
  });

  it('splits a 75-item initial batch into pages 1, 2, and 3', () => {
    const batch = Array.from({ length: 75 }, (_, i) => makeRun(`r-${i + 1}`));
    const pages = splitRunsIntoPages(batch, 0, HISTORY_PAGE_SIZE);

    expect(pages.size).toBe(3);
    expect(pages.get(1)?.length).toBe(25);
    expect(pages.get(2)?.[0].id).toBe('r-26');
    expect(pages.get(3)?.[24].id).toBe('r-75');
  });

  it('prunes pages outside the 1-back / 2-ahead window and computes missing ranges', () => {
    const batch = Array.from({ length: 75 }, (_, i) => makeRun(`r-${i + 1}`));
    const pages = splitRunsIntoPages(batch, 0);

    const missingAtPage2 = getMissingPageRanges(pages, 1, 4);
    expect(missingAtPage2).toEqual([{ startPage: 4, pageCount: 1, offset: 75, limit: 25 }]);

    pages.set(4, [makeRun('r-76')]);
    const prunedAtPage3 = pruneBufferPages(pages, 2, 5);
    expect(prunedAtPage3.has(1)).toBe(false);
    expect(prunedAtPage3.has(2)).toBe(true);
    expect(prunedAtPage3.has(4)).toBe(true);

    const missingAtPage3 = getMissingPageRanges(prunedAtPage3, 2, 5);
    expect(missingAtPage3).toEqual([{ startPage: 5, pageCount: 1, offset: 100, limit: 25 }]);
  });

  it('requests 75 items on initial empty buffer when total is unknown', () => {
    const empty = new Map<number, RunRecord[]>();
    const missing = getMissingPageRanges(empty, 1, 3);
    expect(missing).toEqual([{ startPage: 1, pageCount: 3, offset: 0, limit: 75 }]);
  });
});

describe('extractRepositoryOptions', () => {
  it('merges and sorts unique repo names from runners, runs, and prior options', () => {
    const runners: RunnerInfo[] = [
      { name: 'r1', repo: 'adrijshikhar/aim', labels: [], max_concurrency: 2, active_slots: 0, status: 'idle' },
      { name: 'r2', repo: 'adrijshikhar/actr', labels: [], max_concurrency: 2, active_slots: 0, status: 'idle' },
    ];
    const runs: RunRecord[] = [
      makeRun('1', 'adrijshikhar/actr', 'actr'),
      makeRun('2', 'adrijshikhar/binsight', 'binsight'),
      makeRun('3', '', 'legacy-repo'),
    ];

    expect(extractRepositoryOptions(runners, runs, ['adrijshikhar/aim'])).toEqual([
      'adrijshikhar/actr',
      'adrijshikhar/aim',
      'adrijshikhar/binsight',
      'legacy-repo',
    ]);
  });
});
