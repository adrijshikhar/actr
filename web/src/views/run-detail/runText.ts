import type { RunRecord, StepMetadata } from '@/lib/api';
import { formatDuration, formatRelativeTime, formatRunDuration } from '@/lib/format';
import { isRunningStatus, normalizeStatus } from '@/lib/status';
import { isStepFailed } from './metrics';

export function runRepo(run: RunRecord | null): string {
  return run?.repo_alias || run?.repo || '--';
}

/** The second line of the phone top bar: the repository without its owner. */
export function runFacts(run: RunRecord | null): string | undefined {
  if (!run) return undefined;
  const started = formatRelativeTime(run.started_at);
  const when = isRunningStatus(run.status) ? [`started ${started}`] : [formatRunDuration(run), started];
  return [runRepo(run).split('/').pop(), run.driver || '--', ...when].join(' · ');
}

export function stepName(step: StepMetadata, index: number): string {
  return step.name || `Step ${step.number || index + 1}`;
}

/** The server's `queued` step has not started: it reads Waiting. */
export function stepStatus(step: StepMetadata): string {
  if (isStepFailed(step)) return 'failed';
  return normalizeStatus(step.status) === 'queued' ? 'waiting' : step.status;
}

export function stepDuration(step: StepMetadata): string {
  if (normalizeStatus(step.status) === 'running') return formatRunDuration(step);
  return formatDuration(step.duration_sec);
}
