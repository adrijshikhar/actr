import { Clock, Pause, Play, RefreshCw } from 'lucide-react';
import { IconButton } from '@/components/ui/button';
import { Select } from '@/components/ui/select';
import { REFRESH_INTERVALS, TIME_WINDOWS, type RefreshCadence } from './vitalsUtils';

export interface VitalsToolbarProps {
  timeWindow: number;
  refreshCadence: RefreshCadence;
  isPaused: boolean;
  isPhone: boolean;
  onTimeWindowChange: (seconds: number) => void;
  onCadenceChange: (cadence: RefreshCadence) => void;
  onTogglePause: () => void;
}

export function VitalsToolbar(props: VitalsToolbarProps) {
  const { timeWindow, refreshCadence, isPaused, isPhone } = props;
  return (
    <div className={isPhone ? 'flex items-center gap-2' : 'flex items-center gap-3'}>
      <div className={isPhone ? 'min-w-0 flex-1' : 'w-[180px]'}>
        <Select
          aria-label="Time window range"
          sizeVariant={isPhone ? 'large' : 'small'}
          value={timeWindow}
          onChange={(e) => props.onTimeWindowChange(Number(e.target.value))}
          leadingIcon={isPhone ? undefined : <Clock size={16} strokeWidth={1.5} aria-hidden="true" />}
        >
          {TIME_WINDOWS.map((w) => (
            <option key={w.value} value={w.value}>
              {w.label}
            </option>
          ))}
        </Select>
      </div>
      {!isPhone && (
        <div className="w-[92px]">
          <Select
            aria-label="Auto-refresh interval"
            sizeVariant="small"
            className="pr-7"
            value={refreshCadence}
            onChange={(e) => props.onCadenceChange(e.target.value as RefreshCadence)}
            leadingIcon={<RefreshCw size={16} strokeWidth={1.5} aria-hidden="true" />}
          >
            {REFRESH_INTERVALS.map((r) => (
              <option key={r.value} value={r.value}>
                {r.label}
              </option>
            ))}
          </Select>
        </div>
      )}
      <IconButton
        label={isPaused ? 'Resume live metrics stream' : 'Pause metrics stream'}
        icon={isPaused ? Play : Pause}
        size={isPhone ? 'phone' : 'default'}
        onClick={props.onTogglePause}
      />
    </div>
  );
}
