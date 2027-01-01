import { Cpu } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Badge } from '@/components/ui/badge';

export interface SlotGaugeProps {
  active?: number;
  activeSlots?: number;
  max?: number;
  maxConcurrency?: number;
  label?: string;
  sublabel?: string;
  size?: number;
  strokeWidth?: number;
  className?: string;
  showCard?: boolean;
  unavailableReason?: string | null;
}

export function SlotGauge({
  active,
  activeSlots,
  max,
  maxConcurrency,
  label = 'Concurrency Capacity',
  sublabel,
  size = 140,
  strokeWidth = 10,
  className,
  showCard = true,
  unavailableReason,
}: SlotGaugeProps) {
  const currentActive = active ?? activeSlots ?? 0;
  const configuredMax = max ?? maxConcurrency ?? 1;
  const safeMax = Math.max(configuredMax, 1);
  const rawPct = (currentActive / safeMax) * 100;
  const percentage = Number.isFinite(rawPct)
    ? Math.min(Math.max(Math.round(rawPct), 0), 100)
    : 0;

  let statusColorVar = 'var(--status-ok)';
  let statusText = 'Available';
  let badgeVariant: 'ok' | 'warn' | 'err' = 'ok';

  if (percentage >= 100) {
    statusColorVar = 'var(--status-err)';
    statusText = 'At Capacity';
    badgeVariant = 'err';
  } else if (percentage >= 75) {
    statusColorVar = 'var(--status-warn)';
    statusText = 'Near Limit';
    badgeVariant = 'warn';
  }

  const center = size / 2;
  const radius = (size - strokeWidth) / 2;
  const circumference = 2 * Math.PI * radius;
  const strokeDashoffset = circumference - (percentage / 100) * circumference;

  const content = (
    <div className="flex flex-col items-center justify-center text-center">
      {label && (
        <div className="flex items-center gap-1.5 text-[13px] font-semibold text-foreground mb-3">
          <Cpu className="w-3.5 h-3.5 text-muted-foreground" />
          <span>{label}</span>
        </div>
      )}

      {unavailableReason ? (
        <div className="py-6 px-3 text-center">
          <p className="text-xs font-medium text-status-warn">{unavailableReason}</p>
        </div>
      ) : (
        <>
          <div className="w-32 h-32 relative flex items-center justify-center">
            <svg
              width={size}
              height={size}
              viewBox={`0 0 ${size} ${size}`}
              className="transform -rotate-90"
            >
              <circle
                cx={center}
                cy={center}
                r={radius}
                stroke="var(--surface-2)"
                strokeWidth={strokeWidth}
                fill="transparent"
              />
              <circle
                cx={center}
                cy={center}
                r={radius}
                stroke={statusColorVar}
                strokeWidth={strokeWidth}
                fill="transparent"
                strokeDasharray={circumference}
                strokeDashoffset={strokeDashoffset}
                strokeLinecap="round"
                className="transition-all duration-300 ease-out"
              />
            </svg>

            <div className="absolute inset-0 flex flex-col items-center justify-center pointer-events-none select-none tabular-nums">
              <div className="flex items-baseline gap-0.5">
                <span className="text-2xl font-semibold font-mono tracking-tight text-foreground">
                  {currentActive}
                </span>
                <span className="text-sm font-mono text-muted-foreground">/</span>
                <span className="text-sm font-mono text-foreground-secondary">
                  {configuredMax}
                </span>
              </div>
              <span className="text-[10px] uppercase font-mono tracking-wider text-muted-foreground">
                slots
              </span>
              <span
                className={cn(
                  'text-[11px] font-mono font-medium mt-0.5 transition-colors duration-200',
                  percentage >= 100
                    ? 'text-status-err'
                    : percentage >= 75
                    ? 'text-status-warn'
                    : 'text-status-ok'
                )}
              >
                {percentage}%
              </span>
            </div>
          </div>

          <div className="mt-3 flex flex-col items-center gap-1">
            <Badge variant={badgeVariant} className="text-[11px] px-2 py-0.5 gap-1.5 font-sans">
              <span
                className={cn(
                  'w-1.5 h-1.5 rounded-full',
                  percentage >= 100
                    ? 'bg-status-err animate-ping'
                    : percentage >= 75
                    ? 'bg-status-warn'
                    : 'bg-status-ok'
                )}
              />
              {statusText}
            </Badge>

            <p className="text-[11px] text-muted-foreground font-mono tabular-nums mt-0.5">
              {sublabel ||
                (currentActive === 0
                  ? 'All slots available'
                  : `${Math.max(configuredMax - currentActive, 0)} free slot${
                      configuredMax - currentActive === 1 ? '' : 's'
                    }`)}
            </p>
          </div>
        </>
      )}
    </div>
  );

  if (!showCard) {
    return <div className={className}>{content}</div>;
  }

  return (
    <div
      className={cn(
        'rounded-geist bg-surface-1 border border-border card-pad flex flex-col',
        className
      )}
    >
      {content}
    </div>
  );
}
