import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { ChevronDown, Layers } from 'lucide-react';
import type { RunRecord, StepMetadata } from '@/lib/api';
import { formatRunDuration } from '@/lib/format';
import { cn } from '@/lib/utils';
import { Card } from '@/components/ui/card';
import { Drawer } from '@/components/ui/drawer';
import { StatusIcon } from '@/components/ui/status-icon';
import { getStatusMeta, normalizeStatus } from '@/lib/status';
import { stepDuration, stepName, stepStatus } from './runText';

export interface StepsProps {
  steps: StepMetadata[];
  selectedStepId: string | null;
  onSelectStep: (stepId: string | null) => void;
  /** The lines of the whole log as the log shows them; undefined while only its end is loaded. */
  shownLines?: number;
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
        // A focused row paints over the fade at the foot of the list.
        'relative flex w-full flex-none cursor-pointer items-center text-left focus-visible:z-10 focus-visible:-outline-offset-2',
        isPhone ? 'h-11 gap-3 border-t px-4' : 'h-8 gap-2 rounded-md px-2',
        selected ? (isPhone ? 'bg-gray-100' : 'bg-gray-200') : 'hover:bg-gray-100'
      )}
    >
      {icon}
      {status && <span className="sr-only">{getStatusMeta(status).accessibleLabel}</span>}
      <span className={cn('min-w-0 flex-1 truncate text-gray-1000', isPhone ? 'label-14 font-medium' : 'label-13')} title={name}>{name}</span>
      {oomKilled && <span className="label-12 shrink-0 text-red-900">OOM killed</span>}
      {duration && <span className="label-13 shrink-0 tabular-nums text-gray-900">{duration}</span>}
    </button>
  );
}

const count = (n: number, noun: string) => `${n.toLocaleString('en-US')} ${noun}${n === 1 ? '' : 's'}`;

/** The lines of all steps, once no step runs. */
function lineTotal(steps: StepMetadata[], shownLines?: number): string | undefined {
  if (!steps.length || steps.some((step) => ['queued', 'running'].includes(normalizeStatus(step.status)))) return undefined;
  // The saved numbers also count the group ends, which the log does not show.
  return count(shownLines ?? steps.reduce((sum, step) => sum + (step.log_lines || 0), 0), 'line');
}

const ALL_ICON = <Layers className="h-4 w-4 shrink-0 text-gray-900" strokeWidth={1.5} aria-hidden="true" />;

function StepRows({ steps, selectedStepId, onSelectStep, shownLines, isPhone }: StepsProps & { isPhone: boolean }) {
  return (
    <>
      <StepRow icon={ALL_ICON} name="All steps" duration={lineTotal(steps, shownLines)} isPhone={isPhone}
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

/** True while the list can scroll further down. */
function useMoreBelow(content: unknown) {
  const ref = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState(false);
  const measure = () => {
    const el = ref.current;
    if (el) setMore(el.scrollHeight - el.scrollTop - el.clientHeight > 1);
  };
  useLayoutEffect(measure, [content]);
  useEffect(() => {
    if (!ref.current || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(ref.current);
    return () => observer.disconnect();
  }, []);
  return { ref, more, measure };
}

export function StepsPanel(props: StepsProps) {
  const { ref, more, measure } = useMoreBelow(props.steps);
  return (
    <Card className="flex max-h-[240px] flex-col overflow-hidden p-0 md:p-0 lg:max-h-none lg:min-h-0">
      <div className="flex h-10 flex-none items-center justify-between gap-4 border-b px-4 pt-px">
        <h3 className="heading-14 text-gray-1000">Steps</h3>
        {props.steps.length > 0 && <span className="label-13 tabular-nums text-gray-900">{count(props.steps.length, 'step')}</span>}
      </div>
      <div className="relative flex min-h-0 flex-col">
        <div ref={ref} onScroll={measure} className="flex min-h-0 scroll-pb-6 flex-col gap-0.5 overflow-y-auto p-2">
          <StepRows {...props} isPhone={false} />
        </div>
        {more && <div data-testid="more-steps" aria-hidden="true" className="pointer-events-none absolute inset-x-0 bottom-0 h-6 bg-linear-to-t from-background-100 to-transparent" />}
      </div>
    </Card>
  );
}

/** Phone: a bar with the chosen step that opens the list in a drawer. */
export function StepBar({ run, steps, selectedStepId, onSelectStep, shownLines }: StepsProps & { run: RunRecord | null }) {
  const [open, setOpen] = useState(false);
  const index = steps.findIndex((step) => step.id === selectedStepId);
  const chosen = index < 0 ? null : steps[index];
  const total = run ? formatRunDuration(run) : '--';
  const select = (stepId: string | null) => { onSelectStep(stepId); setOpen(false); };
  return (
    <>
      <button type="button" aria-haspopup="dialog" onClick={() => setOpen(true)}
        className="flex h-11 flex-none cursor-pointer items-center gap-3 border-b px-4 pt-px text-left focus-visible:-outline-offset-2">
        {chosen ? <StatusIcon status={stepStatus(chosen)} decorative /> : ALL_ICON}
        {chosen && <span className="sr-only">{getStatusMeta(stepStatus(chosen)).accessibleLabel}</span>}
        <span className="label-14 min-w-0 flex-1 truncate font-medium text-gray-1000">{chosen ? stepName(chosen, index) : 'All steps'}</span>
        <span className="label-13 tabular-nums text-gray-900">{chosen ? stepDuration(chosen) : total}</span>
        <ChevronDown className="h-4 w-4 shrink-0 text-gray-900" aria-hidden="true" />
      </button>
      <Drawer open={open} onOpenChange={setOpen} title={(
        // The count is hidden from the name: the dialog stays `Steps`.
        <>Steps{steps.length > 0 && <span aria-hidden="true" className="label-13 ml-2 text-gray-900">{count(steps.length, 'step')}</span>}</>
      )}>
        <div className="-mx-4 -mb-3 flex flex-col">
          <StepRows steps={steps} selectedStepId={selectedStepId} onSelectStep={select} shownLines={shownLines} isPhone />
        </div>
      </Drawer>
    </>
  );
}
