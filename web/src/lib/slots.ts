import type { RunnerInfo } from './api';

export interface SlotSummary {
  usedSlots: number;
  totalSlots: number;
  freeSlots: number;
  busyRunners: number;
  idleRunners: number;
  hasRunners: boolean;
}

export function calculateSlotSummary(
  runners: RunnerInfo[],
  maxConcurrentJobs?: number | null,
  activeJobs?: number | null
): SlotSummary {
  if (!runners || runners.length === 0) {
    return {
      usedSlots: 0,
      totalSlots: 0,
      freeSlots: 0,
      busyRunners: 0,
      idleRunners: 0,
      hasRunners: false,
    };
  }

  let usedSlots = 0;
  let totalSlots = 0;
  let busyRunners = 0;
  let idleRunners = 0;

  for (const runner of runners) {
    const max = Math.max(0, runner.max_concurrency ?? 0);
    const active = Math.max(0, runner.active_slots ?? 0);
    totalSlots += max;
    usedSlots += active;
    if (active > 0) {
      busyRunners += 1;
    } else {
      idleRunners += 1;
    }
  }

  const runnerFreeSlots = Math.max(0, totalSlots - usedSlots);
  const runningJobs = activeJobs ?? usedSlots;
  const freeSlots =
    maxConcurrentJobs !== null && maxConcurrentJobs !== undefined && maxConcurrentJobs > 0
      ? Math.min(runnerFreeSlots, Math.max(0, maxConcurrentJobs - runningJobs))
      : runnerFreeSlots;

  return {
    usedSlots,
    totalSlots,
    freeSlots,
    busyRunners,
    idleRunners,
    hasRunners: true,
  };
}
