import { ChevronDown, Clock, Pause, Play } from 'lucide-react';
import { Select } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { REFRESH_INTERVALS, TIME_WINDOWS, type RefreshCadence } from './vitalsUtils';

export interface VitalsToolbarProps {
  timeWindow: number;
  refreshCadence: RefreshCadence;
  isPaused: boolean;
  onTimeWindowChange: (seconds: number) => void;
  onCadenceChange: (cadence: RefreshCadence) => void;
  onTogglePause: () => void;
}

function RefreshCadenceControl({
  refreshCadence,
  isPaused,
  onCadenceChange,
  onTogglePause,
}: Pick<VitalsToolbarProps, 'refreshCadence' | 'isPaused' | 'onCadenceChange' | 'onTogglePause'>) {
  return (
    <div className="inline-flex h-11 md:h-8 items-center rounded-actr border border-actr-input bg-actr-secondary overflow-hidden">
      <button
        type="button"
        onClick={onTogglePause}
        aria-label={isPaused ? 'Resume live metrics stream' : 'Pause metrics stream'}
        title={isPaused ? 'Resume live stream' : 'Pause live stream'}
        className={cn(
          'inline-flex h-11 w-11 md:h-8 md:w-8 items-center justify-center border-r border-actr-border transition-colors cursor-pointer',
          'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-actr-accent',
          isPaused ? 'bg-actr-warn-bg text-actr-warn' : 'text-actr-fg hover:bg-actr-muted'
        )}
      >
        {isPaused ? (
          <Play className="h-3.5 w-3.5 fill-current" aria-hidden="true" />
        ) : (
          <Pause className="h-3.5 w-3.5" aria-hidden="true" />
        )}
      </button>

      <div className="relative flex h-11 md:h-8 items-center focus-within:ring-2 focus-within:ring-actr-accent">
        <select
          aria-label="Auto-refresh interval"
          value={refreshCadence}
          onChange={(e) => onCadenceChange(e.target.value as RefreshCadence)}
          className={cn(
            'h-11 md:h-8 appearance-none bg-transparent pl-2.5 pr-7 text-[13px] leading-[20px] font-normal cursor-pointer focus-visible:outline-none',
            isPaused ? 'text-actr-warn font-medium' : 'text-actr-fg'
          )}
        >
          {REFRESH_INTERVALS.map((r) => (
            <option key={r.value} value={r.value}>
              {r.label}
            </option>
          ))}
        </select>
        <ChevronDown
          className="pointer-events-none absolute right-2 h-3.5 w-3.5 text-actr-muted-text"
          aria-hidden="true"
        />
      </div>
    </div>
  );
}

export function VitalsToolbar({
  timeWindow,
  refreshCadence,
  isPaused,
  onTimeWindowChange,
  onCadenceChange,
  onTogglePause,
}: VitalsToolbarProps) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div className="w-[140px]">
        <Select
          aria-label="Time window range"
          value={timeWindow}
          onChange={(e) => onTimeWindowChange(Number(e.target.value))}
          leadingIcon={<Clock className="h-3.5 w-3.5" aria-hidden="true" />}
        >
          {TIME_WINDOWS.map((w) => (
            <option key={w.value} value={w.value}>
              {w.label}
            </option>
          ))}
        </Select>
      </div>
      <RefreshCadenceControl
        refreshCadence={refreshCadence}
        isPaused={isPaused}
        onCadenceChange={onCadenceChange}
        onTogglePause={onTogglePause}
      />
    </div>
  );
}
