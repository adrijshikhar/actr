import type { RunRecord } from '@/lib/api';
import { formatDuration } from '@/lib/format';
import { isRunningStatus, isTerminalFailureStatus, normalizeStatus, type CanonicalStatus } from '@/lib/status';
import type { ToastItemInput } from '@/lib/toast-queue';

function getRunLabel(run: RunRecord): string {
  return run.workflow || run.name || run.id;
}

function getRepoLabel(run: RunRecord): string {
  return run.repo_alias || run.repo || '—';
}

function formatTitleList(runs: RunRecord[]): string {
  const labels = runs.map(getRunLabel);
  if (labels.length === 0) return '';
  if (labels.length === 1) return labels[0];
  if (labels.length === 2) return `${labels[0]} and ${labels[1]}`;
  return `${labels[0]}, ${labels[1]} and ${labels.length - 2} more`;
}

function hasInterruptedRun(runs: RunRecord[]): boolean {
  return runs.some((run) => normalizeStatus(run.status) === 'interrupted');
}

export function buildSingleRunFailureToast(
  run: RunRecord,
  onViewRun: (runId: string) => void
): ToastItemInput {
  const label = getRunLabel(run);
  const repo = getRepoLabel(run);
  const verb = normalizeStatus(run.status) === 'interrupted' ? 'was interrupted' : 'failed';
  const duration = formatDuration(run.duration_sec, { allowZero: true });
  const description = duration !== '—' ? `${repo}, after ${duration}` : repo;

  return {
    id: `run-failed-${run.id}`,
    kind: 'error',
    title: `${label} ${verb}`,
    description,
    action: {
      label: 'View run',
      arrow: true,
      onClick: () => onViewRun(run.id),
    },
  };
}

export function buildMultiRunFailureToast(
  runs: RunRecord[],
  sinceLastVisit: boolean,
  onViewRuns: () => void
): ToastItemInput {
  const verb = hasInterruptedRun(runs) ? 'failed or were interrupted' : 'failed';
  const suffix = sinceLastVisit ? ' since your last visit' : '';
  return {
    id: sinceLastVisit ? 'runs-failed-since-last-visit' : `runs-failed-batch-${Date.now()}`,
    kind: 'error',
    title: `${runs.length} runs ${verb}${suffix}`,
    description: formatTitleList(runs),
    action: {
      label: 'View runs',
      arrow: true,
      onClick: onViewRuns,
    },
  };
}

export function buildFailureNotificationPayload(runs: RunRecord[]): { title: string; body: string } {
  if (runs.length === 1) {
    const run = runs[0];
    const verb = normalizeStatus(run.status) === 'interrupted' ? 'was interrupted' : 'failed';
    const duration = formatDuration(run.duration_sec, { allowZero: true });
    const repo = getRepoLabel(run);
    return {
      title: `${getRunLabel(run)} ${verb}`,
      body: duration !== '—' ? `${repo}, after ${duration}` : repo,
    };
  }
  const verb = hasInterruptedRun(runs) ? 'failed or were interrupted' : 'failed';
  return {
    title: `${runs.length} runs ${verb}`,
    body: formatTitleList(runs),
  };
}

export function collectSinceLastVisitFailures(
  loadedRuns: RunRecord[],
  fetchedFailedRuns: RunRecord[],
  lastVisitMs: number
): RunRecord[] {
  const byId = new Map<string, RunRecord>();
  for (const run of [...fetchedFailedRuns, ...loadedRuns]) {
    if (!byId.has(run.id)) byId.set(run.id, run);
  }
  return Array.from(byId.values()).filter((run) => {
    if (!isTerminalFailureStatus(run.status)) return false;
    const endedMs = Date.parse(run.ended_at);
    return Number.isFinite(endedMs) && endedMs > lastVisitMs;
  });
}

function isNonTerminal(status: CanonicalStatus): boolean {
  return status === 'running' || status === 'queued' || status === 'waiting';
}

export function detectLiveFailureTransitions(
  runs: RunRecord[],
  prevStatuses: Map<string, CanonicalStatus>,
  openedAtMs: number
): RunRecord[] {
  const newlyFailed: RunRecord[] = [];
  for (const run of runs) {
    const next = normalizeStatus(run.status);
    const prev = prevStatuses.get(run.id);
    prevStatuses.set(run.id, next);

    if (!isTerminalFailureStatus(next)) continue;
    if (prev !== undefined) {
      if (isNonTerminal(prev)) newlyFailed.push(run);
      continue;
    }
    const endedMs = run.ended_at ? Date.parse(run.ended_at) : NaN;
    if (!Number.isFinite(endedMs) || endedMs >= openedAtMs) {
      newlyFailed.push(run);
    }
  }
  return newlyFailed;
}

export function seedRunStatuses(runs: RunRecord[], prevStatuses: Map<string, CanonicalStatus>): void {
  for (const run of runs) {
    const status = normalizeStatus(run.status);
    if (!prevStatuses.has(run.id) || isRunningStatus(run.status)) {
      prevStatuses.set(run.id, status);
    }
  }
}
