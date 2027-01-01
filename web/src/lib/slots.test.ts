import { describe, expect, it } from 'vitest';
import type { RunnerInfo } from './api';
import { calculateSlotSummary } from './slots';

function makeRunner(overrides: Partial<RunnerInfo> = {}): RunnerInfo {
  return {
    repo: 'org/repo',
    name: 'runner-1',
    labels: ['self-hosted'],
    max_concurrency: 2,
    active_slots: 0,
    status: 'idle',
    ...overrides,
  };
}

describe('calculateSlotSummary without global cap', () => {
  it('computes used, total, free, busy, and idle from runners without global cap', () => {
    const runners = [
      makeRunner({ name: 'r1', max_concurrency: 2, active_slots: 2 }),
      makeRunner({ name: 'r2', max_concurrency: 2, active_slots: 1 }),
      makeRunner({ name: 'r3', max_concurrency: 2, active_slots: 0 }),
      makeRunner({ name: 'r4', max_concurrency: 2, active_slots: 0 }),
    ];

    expect(calculateSlotSummary(runners)).toEqual({
      usedSlots: 3,
      totalSlots: 8,
      freeSlots: 5,
      busyRunners: 2,
      idleRunners: 2,
      hasRunners: true,
    });
  });

  it('handles zero runners cleanly', () => {
    expect(calculateSlotSummary([])).toEqual({
      usedSlots: 0,
      totalSlots: 0,
      freeSlots: 0,
      busyRunners: 0,
      idleRunners: 0,
      hasRunners: false,
    });
  });
});

describe('calculateSlotSummary with global cap', () => {
  it('caps free slots by maxConcurrentJobs - runningJobs when smaller', () => {
    const runners = [
      makeRunner({ name: 'r1', max_concurrency: 4, active_slots: 1 }),
      makeRunner({ name: 'r2', max_concurrency: 4, active_slots: 1 }),
    ];

    expect(calculateSlotSummary(runners, 3, 2)).toEqual({
      usedSlots: 2,
      totalSlots: 8,
      freeSlots: 1,
      busyRunners: 2,
      idleRunners: 0,
      hasRunners: true,
    });
  });

  it('uses usedSlots as runningJobs when activeJobs argument is omitted', () => {
    const runners = [
      makeRunner({ name: 'r1', max_concurrency: 4, active_slots: 2 }),
      makeRunner({ name: 'r2', max_concurrency: 4, active_slots: 0 }),
    ];

    expect(calculateSlotSummary(runners, 2)).toEqual({
      usedSlots: 2,
      totalSlots: 8,
      freeSlots: 0,
      busyRunners: 1,
      idleRunners: 1,
      hasRunners: true,
    });
  });
});
