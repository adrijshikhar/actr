import type { RunRecord, StepMetadata } from '@/lib/api';
import { formatRunDuration } from '@/lib/format';
import { StatusBadge } from '@/components/ui/badge';
import { Dot } from '@/components/ui/controls';
import { Note } from '@/components/ui/note';
import { isRunningStatus } from '@/lib/status';
import { cn } from '@/lib/utils';
import { formatFailedStepSummary } from './metrics';

export function LiveMark({ className = 'label-14' }: { className?: string }) {
  return (
    <span className={cn('inline-flex flex-none items-center gap-2 text-gray-900', className)}>
      <Dot />
      Live
    </span>
  );
}

/** A failed run says why; every other run has its badge. The facts are in the top bar. */
export function PhoneRunHead({ run, steps, isLive }: { run: RunRecord | null; steps: StepMetadata[]; isLive: boolean }) {
  const failed = formatFailedStepSummary(run?.status, steps);
  return (
    <div className="flex flex-none flex-col px-4 pb-2 pt-3">
      {failed ? <Note tone="red" filled>{failed}</Note> : (
        <div className="flex items-center gap-3">
          <StatusBadge status={run?.status} />
          {isLive && <LiveMark />}
          {run && isRunningStatus(run.status) && <span className="label-14 ml-auto tabular-nums text-gray-1000">{formatRunDuration(run)}</span>}
        </div>
      )}
    </div>
  );
}
