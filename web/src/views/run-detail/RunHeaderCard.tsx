import { ArrowLeft } from 'lucide-react';
import type { RunRecord, StepMetadata } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';
import { Button } from '@/components/ui/button';
import { StatusBadge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { formatFailedStepSummary } from './metrics';

export interface RunHeaderCardProps {
  runId: string;
  run: RunRecord | null;
  steps: StepMetadata[];
  isPhone: boolean;
  onBack: () => void;
}

interface HeaderViewModel {
  workflowTitle: string;
  shortId: string;
  failedSummary: string | null;
  repo: string;
  driver: string;
  duration: string;
  started: string;
  status?: string;
}

function buildHeaderModel(runId: string, run: RunRecord | null, steps: StepMetadata[]): HeaderViewModel {
  return {
    workflowTitle: run?.workflow || run?.name || runId.slice(0, 8),
    shortId: (run?.id || runId).slice(0, 8),
    failedSummary: formatFailedStepSummary(run?.status, steps),
    repo: run?.repo_alias || run?.repo || '—',
    driver: run?.driver || '—',
    duration: run ? formatRunDuration({ status: run.status, duration_sec: run.duration_sec, started_at: run.started_at }) : '—',
    started: formatRelativeTime(run?.started_at),
    status: run?.status,
  };
}

function RunFact({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <div className="text-[12px] leading-[16px] text-actr-muted-text">{label}</div>
      <div className="mt-0.5 text-[12px] leading-[16px] font-medium text-actr-heading truncate tabular-nums" title={value}>{value}</div>
    </div>
  );
}

function PhoneRunHeader({ vm, onBack }: { vm: HeaderViewModel; onBack: () => void }) {
  return (
    <Card className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <Button variant="outline" size="phone" onClick={onBack} className="gap-1.5">
          <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          <span>Back</span>
        </Button>
        <StatusBadge status={vm.status} showIcon />
      </div>
      <div className="space-y-1 min-w-0">
        <div className="flex flex-wrap items-baseline gap-2 min-w-0">
          <h2 className="text-[15px] leading-[22px] font-semibold text-actr-heading truncate" title={vm.workflowTitle}>{vm.workflowTitle}</h2>
          <span className="font-mono text-[12px] leading-[16px] text-actr-chart-axis flex-shrink-0">{vm.shortId}</span>
        </div>
        {vm.failedSummary && <p className="text-[12px] leading-[16px] font-medium text-actr-err">{vm.failedSummary}</p>}
      </div>
      <div className="grid grid-cols-4 gap-2 pt-1">
        <RunFact label="Repository" value={vm.repo} />
        <RunFact label="Driver" value={vm.driver} />
        <RunFact label="Duration" value={vm.duration} />
        <RunFact label="Started" value={vm.started} />
      </div>
    </Card>
  );
}

function DesktopRunHeader({ vm, onBack }: { vm: HeaderViewModel; onBack: () => void }) {
  return (
    <Card className="min-h-[72px] flex flex-col justify-center xl:flex-row xl:items-center xl:justify-between gap-4">
      <div className="flex items-center gap-3 min-w-0">
        <Button variant="outline" size="default" onClick={onBack} className="flex-shrink-0">
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Back</span>
        </Button>
        <div className="min-w-0 space-y-1">
          <div className="flex items-center gap-2.5 min-w-0 flex-wrap">
            <h2 className="text-[15px] leading-[22px] font-semibold text-actr-heading truncate" title={vm.workflowTitle}>{vm.workflowTitle}</h2>
            <span className="font-mono text-[12px] leading-[16px] text-actr-chart-axis flex-shrink-0">{vm.shortId}</span>
            <StatusBadge status={vm.status} showIcon />
          </div>
          {vm.failedSummary && <p className="text-[12px] leading-[16px] font-medium text-actr-err">{vm.failedSummary}</p>}
        </div>
      </div>
      <div className="grid grid-cols-4 gap-4 min-w-0 xl:flex xl:gap-8 xl:flex-shrink-0">
        <RunFact label="Repository" value={vm.repo} />
        <RunFact label="Driver" value={vm.driver} />
        <RunFact label="Duration" value={vm.duration} />
        <RunFact label="Started" value={vm.started} />
      </div>
    </Card>
  );
}

export function RunHeaderCard({ runId, run, steps, isPhone, onBack }: RunHeaderCardProps) {
  const vm = buildHeaderModel(runId, run, steps);
  return isPhone ? <PhoneRunHeader vm={vm} onBack={onBack} /> : <DesktopRunHeader vm={vm} onBack={onBack} />;
}
