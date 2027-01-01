import { cn } from '@/lib/utils';

export interface SlotsRingProps {
  used: number;
  max: number;
  size?: 104 | 72 | number;
  unknown?: boolean;
  className?: string;
}

function getRingGeometry(used: number, max: number, size: number, unknown: boolean) {
  const strokeWidth = Number((size * 0.077).toFixed(2));
  const center = size / 2;
  const radius = (size - strokeWidth) / 2;
  const circumference = 2 * Math.PI * radius;
  const isUnknown =
    unknown || max <= 0 || used < 0 || !Number.isFinite(max) || !Number.isFinite(used);
  const clamped = isUnknown ? 0 : Math.max(0, Math.min(used, max));
  const ratio = isUnknown ? 0 : clamped / max;
  const isFull = !isUnknown && clamped >= max;
  return {
    strokeWidth,
    center,
    radius,
    circumference,
    isUnknown,
    ratio,
    isFull,
    dashOffset: circumference - ratio * circumference,
  };
}

export function SlotsRing({
  used,
  max,
  size = 104,
  unknown = false,
  className,
}: SlotsRingProps) {
  const g = getRingGeometry(used, max, size, unknown);
  const textClass =
    size >= 96 ? 'text-[28px] leading-[36px] font-semibold' : 'text-[20px] leading-[28px] font-semibold';

  return (
    <div
      className={cn('relative inline-flex items-center justify-center flex-shrink-0', className)}
      style={{ width: size, height: size }}
      role="img"
      aria-label={g.isUnknown ? 'Slots unknown' : `${used} of ${max} slots in use`}
    >
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="-rotate-90">
        <circle
          cx={g.center}
          cy={g.center}
          r={g.radius}
          stroke={g.isFull ? 'var(--actr-warn-solid)' : 'var(--actr-muted)'}
          strokeWidth={g.strokeWidth}
          fill="transparent"
        />
        {!g.isUnknown && g.ratio > 0 && (
          <circle
            cx={g.center}
            cy={g.center}
            r={g.radius}
            stroke={g.isFull ? 'var(--actr-warn-solid)' : 'var(--actr-ok-solid)'}
            strokeWidth={g.strokeWidth}
            fill="transparent"
            strokeDasharray={g.circumference}
            strokeDashoffset={g.dashOffset}
            strokeLinecap="round"
            className="transition-all duration-300 ease-out"
          />
        )}
      </svg>
      <span className={cn('absolute inset-0 flex items-center justify-center tabular-nums tracking-tight text-actr-heading select-none', textClass)}>
        {g.isUnknown ? '—' : `${used}/${max}`}
      </span>
    </div>
  );
}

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
}

export function SlotGauge({
  active,
  activeSlots,
  max,
  maxConcurrency,
  label,
  sublabel,
  size = 104,
  className,
  showCard = false,
}: SlotGaugeProps) {
  const used = active ?? activeSlots ?? 0;
  const total = max ?? maxConcurrency ?? 0;
  const ringSize = size <= 84 ? 72 : 104;

  const inner = (
    <div className="flex flex-col items-center justify-center gap-2 text-center">
      {label && <span className="text-[13px] leading-[20px] font-medium text-actr-heading">{label}</span>}
      <SlotsRing used={used} max={total} size={ringSize} unknown={total <= 0} />
      {sublabel && <span className="text-[12px] leading-[16px] text-actr-muted-text">{sublabel}</span>}
    </div>
  );

  if (!showCard) return <div className={className}>{inner}</div>;
  return (
    <div className={cn('rounded-actr border border-actr-border bg-actr-surface p-4', className)}>
      {inner}
    </div>
  );
}
