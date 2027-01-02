import type { RunRecord } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';
import { Card } from '@/components/ui/card';
import { cn } from '@/lib/utils';
import { runRepo } from './runText';

function Row({ label, value, mono, title }: { label: string; value: string; mono?: boolean; title?: string }) {
  return (
    <div className="flex h-8 items-center justify-between gap-4">
      <span className="label-13 flex-shrink-0 text-gray-900">{label}</span>
      <span className={cn('truncate tabular-nums text-gray-1000', mono ? 'label-13-mono' : 'label-13')} title={title ?? value}>{value}</span>
    </div>
  );
}

export function DetailsCard({ runId, run }: { runId: string; run: RunRecord | null }) {
  return (
    <Card role="group" aria-label="Run details" className="flex-none px-[15px] py-[7px] md:px-[15px] md:py-[7px]">
      <Row label="Duration" value={run ? formatRunDuration(run) : '--'} />
      <Row label="Started" value={formatRelativeTime(run?.started_at)} />
      <Row label="Repository" value={runRepo(run)} />
      <Row label="Driver" value={run?.driver || '--'} />
      <Row label="Run ID" value={runId.slice(0, 8)} title={runId} mono />
    </Card>
  );
}
