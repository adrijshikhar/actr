import type { RunRecord, StepMetadata } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';
import { StatusBadge } from '@/components/ui/badge';
import { Dot } from '@/components/ui/controls';
import { Note } from '@/components/ui/note';
import { cn } from '@/lib/utils';
import { formatFailedStepSummary } from './metrics';
import { runRepo } from './runText';

export function LiveMark({ className = 'label-14' }: { className?: string }) {
  return (
    <span className={cn('inline-flex flex-none items-center gap-2 text-gray-900', className)}>
      <Dot />
      Live
    </span>
  );
}

/** A failed run says why first; every other run has its badge. */
export function PhoneRunHead({ run, steps, isLive }: { run: RunRecord | null; steps: StepMetadata[]; isLive: boolean }) {
  const failed = formatFailedStepSummary(run?.status, steps);
  const duration = run ? formatRunDuration(run) : '--';
  const where = [runRepo(run), run?.driver || '--'];
  const started = formatRelativeTime(run?.started_at);
  const facts = failed ? [...where, duration, started] : [...where, `started ${started}`];
  return (
    <div className="flex flex-none flex-col gap-2 p-4">
      {failed ? <Note tone="red" filled>{failed}</Note> : (
        <div className="flex items-center gap-3">
          <StatusBadge status={run?.status} />
          {isLive && <LiveMark />}
          <span className="label-14 ml-auto tabular-nums text-gray-1000">{duration}</span>
        </div>
      )}
      <p className="label-14 truncate text-gray-900">{facts.join(' · ')}</p>
    </div>
  );
}
