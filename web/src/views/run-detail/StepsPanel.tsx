import { useState } from 'react';
import { ChevronDown, Layers } from 'lucide-react';
import type { RunRecord, StepMetadata } from '@/lib/api';
import { formatRunDuration } from '@/lib/format';
import { cn } from '@/lib/utils';
import { Card } from '@/components/ui/card';
import { Drawer } from '@/components/ui/drawer';
import { StatusIcon } from '@/components/ui/status-icon';
import { getStatusMeta } from '@/lib/status';
import { stepDuration, stepName, stepStatus } from './runText';

export interface StepsProps {
  steps: StepMetadata[];
  selectedStepId: string | null;
  onSelectStep: (stepId: string | null) => void;
}

interface StepRowProps {
  icon: React.ReactNode;
  status?: string;
  name: string;
  duration?: string;
  selected: boolean;
  isPhone: boolean;
  oomKilled?: boolean;
  onClick: () => void;
}

function StepRow({ icon, status, name, duration, selected, isPhone, oomKilled, onClick }: StepRowProps) {
  return (
    <button
      type="button"
      aria-pressed={selected}
      onClick={onClick}
      className={cn(
        'flex w-full flex-none cursor-pointer items-center gap-3 text-left focus-visible:-outline-offset-2',
        isPhone ? 'h-[52px] border-t px-4' : 'h-10 rounded-md px-2',
        selected ? (isPhone ? 'bg-gray-100' : 'bg-gray-200') : 'hover:bg-gray-100'
      )}
    >
      {icon}
      {status && <span className="sr-only">{getStatusMeta(status).accessibleLabel}</span>}
      <span className={cn('min-w-0 flex-1 truncate text-gray-1000', isPhone ? 'label-16 font-medium' : 'label-14')} title={name}>{name}</span>
      {oomKilled && <span className="label-12 flex-shrink-0 text-red-900">OOM killed</span>}
      {duration && <span className={cn('flex-shrink-0 tabular-nums text-gray-900', isPhone ? 'label-14' : 'label-13')}>{duration}</span>}
    </button>
  );
}

const ALL_ICON = <Layers className="h-4 w-4 flex-shrink-0 text-gray-900" strokeWidth={1.5} aria-hidden="true" />;

function StepRows({ steps, selectedStepId, onSelectStep, isPhone, total }: StepsProps & { isPhone: boolean; total?: string }) {
  return (
    <>
      <StepRow icon={ALL_ICON} name="All steps" duration={total} isPhone={isPhone}
        selected={selectedStepId === null} onClick={() => onSelectStep(null)} />
      {steps.map((step, index) => (
        <StepRow key={step.id || index} icon={<StatusIcon status={stepStatus(step)} decorative />}
          status={stepStatus(step)} name={stepName(step, index)} duration={stepDuration(step)} oomKilled={step.oom_killed}
          isPhone={isPhone} selected={selectedStepId === step.id} onClick={() => onSelectStep(step.id)} />
      ))}
      {steps.length === 0 && <p className="copy-14 p-4 text-center text-gray-900">No step metadata reported yet.</p>}
    </>
  );
}

export function StepsPanel(props: StepsProps) {
  return (
    <Card className="flex max-h-[240px] flex-col overflow-hidden p-0 md:p-0 lg:max-h-none lg:min-h-0 lg:flex-1">
      <h3 className="heading-14 flex h-12 flex-none items-center border-b px-4 text-gray-1000">Steps</h3>
      <div className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto p-2">
        <StepRows {...props} isPhone={false} />
      </div>
    </Card>
  );
}

/** Phone: a bar with the chosen step that opens the list in a drawer. */
export function StepBar({ run, steps, selectedStepId, onSelectStep }: StepsProps & { run: RunRecord | null }) {
  const [open, setOpen] = useState(false);
  const index = steps.findIndex((step) => step.id === selectedStepId);
  const chosen = index < 0 ? null : steps[index];
  const total = run ? formatRunDuration(run) : '--';
  const select = (stepId: string | null) => { onSelectStep(stepId); setOpen(false); };
  return (
    <>
      <button type="button" aria-haspopup="dialog" onClick={() => setOpen(true)}
        className="flex h-[52px] flex-none cursor-pointer items-center gap-3 border-b px-4 text-left focus-visible:-outline-offset-2">
        {chosen ? <StatusIcon status={stepStatus(chosen)} decorative /> : ALL_ICON}
        {chosen && <span className="sr-only">{getStatusMeta(stepStatus(chosen)).accessibleLabel}</span>}
        <span className="label-14 min-w-0 flex-1 truncate font-medium text-gray-1000">{chosen ? stepName(chosen, index) : 'All steps'}</span>
        <span className="label-14 tabular-nums text-gray-900">{chosen ? stepDuration(chosen) : total}</span>
        <ChevronDown className="h-4 w-4 flex-shrink-0 text-gray-900" aria-hidden="true" />
      </button>
      <Drawer open={open} onOpenChange={setOpen} title="Steps">
        <div className="-mx-4 -mb-3 flex flex-col">
          <StepRows steps={steps} selectedStepId={selectedStepId} onSelectStep={select} isPhone total={total} />
        </div>
      </Drawer>
    </>
  );
}
