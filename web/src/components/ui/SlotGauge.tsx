import { motion, useReducedMotion } from 'motion/react';
import { cn } from '@/lib/utils';

export interface SlotsRingProps {
  used: number;
  max: number;
  unknown?: boolean;
  /** 40 px without the number, for a place that says it in words. */
  small?: boolean;
  className?: string;
}

const STROKE = 10;
const RADIUS = 50 - STROKE / 2;
const GAP = 18 / 360;
// A whole circle, clockwise from 12 o'clock, so that an arc is a part of its length.
const CIRCLE = `M50 ${50 - RADIUS}A${RADIUS} ${RADIUS} 0 1 1 49.99 ${50 - RADIUS}`;

function getArcs(used: number, max: number) {
  const part = max > 0 ? Math.min(1, Math.max(0, used / max)) : 0;
  const full = part >= 1;
  const rest = part <= 0 ? 1 : 1 - part - 2 * GAP;
  return {
    track: { pathLength: Math.max(0, rest), pathOffset: part <= 0 ? 0 : part + GAP, opacity: full || rest <= 0.003 ? 0 : 1 },
    value: { pathLength: part, pathOffset: 0, opacity: part > 0 ? 1 : 0 },
    color: full ? 'var(--ds-amber-700)' : 'var(--ds-green-700)',
  };
}

export function SlotsRing({ used, max, unknown = false, small = false, className }: SlotsRingProps) {
  const isUnknown = unknown || max <= 0 || used < 0 || !Number.isFinite(max) || !Number.isFinite(used);
  const { track, value, color } = getArcs(isUnknown ? 0 : used, isUnknown ? 0 : max);
  const transition = { duration: useReducedMotion() ? 0 : 0.3 };
  return (
    <div
      className={cn('relative shrink-0', small ? 'size-10' : 'size-16', className)}
      role="img"
      aria-label={isUnknown ? 'Slots unknown' : `${used} of ${max} slots in use`}
    >
      <svg viewBox="0 0 100 100" fill="none" strokeWidth={STROKE} strokeLinecap="round" className="h-full w-full">
        <motion.path d={CIRCLE} stroke="var(--ds-gray-400)" initial={false} animate={track} transition={transition} />
        <motion.path d={CIRCLE} stroke={color} initial={false} animate={value} transition={transition} />
      </svg>
      {!small && (
        <span className="label-18 absolute inset-0 flex select-none items-center justify-center font-medium tabular-nums text-gray-1000">
          {isUnknown ? '--' : `${used}/${max}`}
        </span>
      )}
    </div>
  );
}
