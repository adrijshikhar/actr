import type { RunRecord, StepMetadata } from '@/lib/api';
import { formatDuration, formatRunDuration } from '@/lib/format';
import { normalizeStatus } from '@/lib/status';
import { isStepFailed } from './metrics';

export function runRepo(run: RunRecord | null): string {
  return run?.repo_alias || run?.repo || '--';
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
