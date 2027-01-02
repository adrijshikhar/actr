import * as React from 'react';
import { CircleMinus, CircleSlash } from 'lucide-react';
import { CircleCheck } from '@/components/animate-ui/icons/circle-check';
import { CircleX } from '@/components/animate-ui/icons/circle-x';
import { Clock } from '@/components/animate-ui/icons/clock';
import { LoaderCircle } from '@/components/animate-ui/icons/loader-circle';
import { Radio } from '@/components/animate-ui/icons/radio';
import { WifiOff } from '@/components/animate-ui/icons/wifi-off';
import { getStatusMeta, type StatusIconName, type StatusTone } from '@/lib/status';
import { cn } from '@/lib/utils';
import { Tooltip } from './tooltip';

const TONE_CLASS: Record<StatusTone, string> = {
  ok: 'text-green-900',
  accentText: 'text-blue-900',
  warn: 'text-amber-900',
  err: 'text-red-900',
  mutedText: 'text-gray-900',
};

const ICONS: Record<StatusIconName, React.ElementType> = {
  clock: Clock,
  'loader-circle': LoaderCircle,
  'circle-check': CircleCheck,
  'circle-x': CircleX,
  'circle-slash': CircleSlash,
  'circle-minus': CircleMinus,
  radio: Radio,
  'wifi-off': WifiOff,
};

// The waves pulse every 2 s; the middle dot has no pulse and stays.
const LIVE_PROPS: Partial<Record<StatusIconName, object>> = {
  'loader-circle': { animate: true, loop: true },
  radio: { animate: true, loop: true, loopDelay: 1350, animation: 'pulse' },
};

// A run that ends while on screen draws its new icon once.
function useDrawOnce(canonical: string): boolean {
  const [first] = React.useState(canonical);
  return first === 'running' && (canonical === 'success' || canonical === 'failed');
}

const SIZE_CLASS = { 14: 'h-3.5 w-3.5', 16: 'h-4 w-4', 20: 'h-5 w-5' } as const;

export interface StatusIconProps {
  status?: string | null;
  size?: 14 | 16 | 20;
  /** Beside the status word: no name and no tooltip. */
  decorative?: boolean;
  className?: string;
}

export function StatusIcon({ status, size = 16, decorative = false, className }: StatusIconProps) {
  const meta = getStatusMeta(status);
  const drawOnce = useDrawOnce(meta.canonical);
  if (!meta.iconName) return null;

  const Icon = ICONS[meta.iconName];
  const motionProps = LIVE_PROPS[meta.iconName] ?? (drawOnce ? { animate: true } : {});
  const icon = (
    <Icon
      key={meta.canonical}
      {...motionProps}
      aria-hidden="true"
      size={size}
      // 1.5 px line at every size
      strokeWidth={36 / size}
      className={cn(SIZE_CLASS[size], 'flex-shrink-0', TONE_CLASS[meta.tone], className)}
    />
  );
  if (decorative) return icon;

  return (
    <Tooltip content={meta.label}>
      <span role="img" aria-label={meta.accessibleLabel} className="inline-flex flex-shrink-0 align-middle">
        {icon}
      </span>
    </Tooltip>
  );
}
