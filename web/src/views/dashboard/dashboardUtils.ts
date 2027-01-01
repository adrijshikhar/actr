import type { RunRecord, RunnerInfo, ServiceStatusResponse, StatusResponse } from '@/lib/api';
import { calculateSlotSummary, type SlotSummary } from '@/lib/slots';
import { isRunningStatus, normalizeStatus } from '@/lib/status';

const TWENTY_FOUR_HOURS_MS = 24 * 60 * 60 * 1000;

export function countFailedInLast24Hours(runs: RunRecord[], nowMs = Date.now()): number {
  const cutoff = nowMs - TWENTY_FOUR_HOURS_MS;
  let count = 0;
  for (const run of runs) {
    if (normalizeStatus(run.status) !== 'failed') continue;
    if (!run.ended_at) continue;
    const endedMs = Date.parse(run.ended_at);
    if (!Number.isFinite(endedMs)) continue;
    if (endedMs >= cutoff) count += 1;
  }
  return count;
}

export function splitValueUnit(formatted: string): { value: string; unit: string } {
  const idx = formatted.indexOf(' ');
  if (idx === -1) return { value: formatted, unit: '' };
  return {
    value: formatted.slice(0, idx),
    unit: formatted.slice(idx + 1),
  };
}

export function resolveDaemonRunning(
  status: StatusResponse | null,
  serviceStatus: ServiceStatusResponse | null
): boolean {
  if (serviceStatus) return serviceStatus.status === 'running';
  return Boolean(status?.daemon_connected);
}

export interface DashboardDerivedState {
  daemonRunning: boolean;
  slotSummary: SlotSummary;
  runnerCount: number;
  activeJobsCount: number;
  totalRunsCount: number;
  hasRunners: boolean;
  isFirstStart: boolean;
}

export function deriveDashboardState(params: {
  status: StatusResponse | null;
  runs: RunRecord[];
  runners: RunnerInfo[];
  serviceStatus: ServiceStatusResponse | null;
  totalRunsCount?: number;
}): DashboardDerivedState {
  const { status, runs, runners, serviceStatus, totalRunsCount } = params;
  const daemonRunning = resolveDaemonRunning(status, serviceStatus);
  const slotSummary = calculateSlotSummary(
    runners,
    status?.max_concurrent_jobs,
    status?.active_jobs
  );
  const runnerCount = runners.length > 0 ? runners.length : (status?.total_runners ?? 0);
  const runningFromList = runs.filter((r) => isRunningStatus(r.status)).length;
  const activeJobsCount = daemonRunning ? Math.max(status?.active_jobs ?? 0, runningFromList) : 0;
  const resolvedTotal = totalRunsCount ?? runs.length;
  const hasRunners = runnerCount > 0;
  const isFirstStart = Boolean(status) && !hasRunners && runs.length === 0 && resolvedTotal === 0;

  return {
    daemonRunning,
    slotSummary,
    runnerCount,
    activeJobsCount,
    totalRunsCount: resolvedTotal,
    hasRunners,
    isFirstStart,
  };
}
