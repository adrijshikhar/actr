import { AlertTriangle, Layers, Terminal } from 'lucide-react';
import type { StepMetadata } from '@/lib/api';
import { formatDuration } from '@/lib/format';
import { cn } from '@/lib/utils';
import { ChipBadge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { StatusIcon } from '@/components/ui/status-icon';
import { isStepFailed } from './metrics';

export interface StepsPanelProps {
  steps: StepMetadata[];
  selectedStepId: string | null;
  onSelectStep: (stepId: string | null) => void;
  isPhone: boolean;
  className?: string;
}

function StepRow({ step, index, selected, isPhone, onSelect }: {
  step: StepMetadata; index: number; selected: boolean; isPhone: boolean; onSelect: () => void;
}) {
  const visualStatus = isStepFailed(step) ? 'failed' : step.status;
  const label = step.name || `Step ${step.number || index + 1}`;
  const durationText = typeof step.duration_sec === 'number' && step.duration_sec > 0 ? formatDuration(step.duration_sec) : '—';
  const rowState = selected
    ? 'bg-actr-secondary border-actr-border text-actr-heading'
    : 'bg-transparent border-transparent text-actr-muted-text hover:bg-actr-secondary hover:text-actr-fg';

  return (
    <button
      type="button"
      aria-pressed={selected}
      onClick={onSelect}
      className={cn(
        'w-full flex items-center justify-between gap-2 px-3 rounded-actr border text-left transition-colors duration-150 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent',
        isPhone ? 'min-h-[44px] py-2' : 'min-h-[38px] py-1.5',
        rowState
      )}
    >
      <div className="flex items-center gap-2.5 min-w-0">
        <StatusIcon status={visualStatus} size={14} decorative />
        <div className="min-w-0">
          <div className="text-[12px] leading-[16px] font-medium truncate" title={label}>{label}</div>
          {step.oom_killed && (
            <span className="inline-flex items-center gap-1 text-[11px] leading-[15px] text-actr-err">
              <AlertTriangle className="h-3 w-3" aria-hidden="true" />
              <span>OOM killed</span>
            </span>
          )}
        </div>
      </div>
      <span className="text-[11px] leading-[16px] text-actr-muted-text tabular-nums flex-shrink-0">{durationText}</span>
    </button>
  );
}

function StepsHeader({ count }: { count: number }) {
  return (
    <div className="flex items-center justify-between gap-2 pb-3 mb-2 border-b border-actr-border flex-shrink-0">
      <div className="flex items-center gap-2 min-w-0">
        <Layers className="h-4 w-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
        <h3 className="text-[15px] leading-[22px] font-semibold text-actr-heading">Steps</h3>
      </div>
      <ChipBadge kind="steps">{count} {count === 1 ? 'step' : 'steps'}</ChipBadge>
    </div>
  );
}

export function StepsPanel({ steps, selectedStepId, onSelectStep, isPhone, className }: StepsPanelProps) {
  const allBtnClass = cn(
    'w-full flex items-center gap-2.5 px-3 rounded-actr border text-left transition-colors duration-150 mb-1 flex-shrink-0 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent',
    isPhone ? 'h-11' : 'h-[34px]',
    selectedStepId === null
      ? 'bg-actr-secondary border-actr-border text-actr-heading'
      : 'bg-transparent border-transparent text-actr-muted-text hover:bg-actr-secondary hover:text-actr-fg'
  );

  return (
    <Card className={cn('flex flex-col min-h-0 overflow-hidden', className)}>
      <StepsHeader count={steps.length} />
      <button type="button" aria-pressed={selectedStepId === null} onClick={() => onSelectStep(null)} className={allBtnClass}>
        <Terminal className="h-3.5 w-3.5 flex-shrink-0" aria-hidden="true" />
        <span className="text-[12px] leading-[16px] font-medium">All steps</span>
      </button>
      <div className="space-y-1 flex-1 min-h-0 overflow-y-auto">
        {steps.length === 0 ? (
          <div className="p-6 text-center text-[12px] leading-[18px] text-actr-muted-text">No step metadata reported yet.</div>
        ) : (
          steps.map((step, idx) => (
            <StepRow key={step.id || idx} step={step} index={idx} selected={selectedStepId === step.id} isPhone={isPhone} onSelect={() => onSelectStep(step.id)} />
          ))
        )}
      </div>
    </Card>
  );
}
