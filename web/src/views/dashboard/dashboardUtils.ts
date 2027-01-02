import type { RunRecord, RunnerInfo, ServiceStatusResponse, StatusResponse } from '@/lib/api';
import { formatBytes } from '@/lib/format';
import { calculateSlotSummary, type SlotSummary } from '@/lib/slots';
import { isRunningStatus } from '@/lib/status';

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
  return serviceStatus?.status === 'running' || Boolean(status?.daemon_connected);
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
  /** false until the server has answered with the history. */
  runsKnown?: boolean;
}): DashboardDerivedState {
  const { status, runs, runners, serviceStatus, totalRunsCount, runsKnown = true } = params;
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
  const isFirstStart = runsKnown && Boolean(status) && !hasRunners && runs.length === 0 && resolvedTotal === 0;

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

/** The four counts of desktop and phone; null shows as `--`. */
export interface DashboardCounts {
  active: number | null;
  failed: number | null;
  runners: number | null;
  total: number | null;
}

export function deriveCounts(
  derived: DashboardDerivedState,
  failed: number | undefined,
  hasData: boolean,
  runsKnown = true
): DashboardCounts {
  if (!hasData) return { active: null, failed: null, runners: null, total: null };
  return {
    active: derived.daemonRunning ? derived.activeJobsCount : null,
    failed: failed ?? null,
    runners: derived.runnerCount,
    total: runsKnown ? derived.totalRunsCount : null,
  };
}

export function cpuPercent(status: StatusResponse | null): number | null {
  const cpu = status?.host_cpu;
  return typeof cpu === 'number' && Number.isFinite(cpu) ? Math.max(0, Math.min(100, cpu)) : null;
}

export function memoryUse(status: StatusResponse | null) {
  if (!status || !Number.isFinite(status.host_mem_total) || status.host_mem_total <= 0) return null;
  const used = splitValueUnit(formatBytes(status.host_mem_used));
  return {
    ...used,
    total: formatBytes(status.host_mem_total),
    percent: Math.min(100, Math.round((status.host_mem_used / status.host_mem_total) * 100)),
  };
}
