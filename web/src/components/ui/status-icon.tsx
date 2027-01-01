import {
  CircleCheck,
  CircleMinus,
  CircleSlash,
  CircleX,
  Clock,
  LoaderCircle,
} from 'lucide-react';
import { getStatusMeta, type StatusTone } from '@/lib/status';
import { cn } from '@/lib/utils';

const TONE_CLASS: Record<StatusTone, string> = {
  ok: 'text-actr-ok',
  accentText: 'text-actr-accent-text',
  warn: 'text-actr-warn',
  err: 'text-actr-err',
  mutedText: 'text-actr-muted-text',
};

export interface StatusIconProps {
  status?: string | null;
  size?: 14 | 16;
  decorative?: boolean;
  className?: string;
}

export function StatusIcon({
  status,
  size = 16,
  decorative = false,
  className,
}: StatusIconProps) {
  const meta = getStatusMeta(status);
  if (!meta.iconName) return null;

  const sizeClass = size === 14 ? 'h-3.5 w-3.5' : 'h-4 w-4';
  const iconClass = cn(
    sizeClass,
    'flex-shrink-0',
    TONE_CLASS[meta.tone],
    meta.spin && 'animate-spin',
    className
  );

  const a11yProps = decorative
    ? { 'aria-hidden': true as const }
    : { role: 'img' as const, 'aria-label': meta.accessibleLabel };

  switch (meta.iconName) {
    case 'clock':
      return <Clock className={iconClass} {...a11yProps} />;
    case 'loader-circle':
      return <LoaderCircle className={iconClass} {...a11yProps} />;
    case 'circle-check':
      return <CircleCheck className={iconClass} {...a11yProps} />;
    case 'circle-x':
      return <CircleX className={iconClass} {...a11yProps} />;
    case 'circle-slash':
      return <CircleSlash className={iconClass} {...a11yProps} />;
    case 'circle-minus':
      return <CircleMinus className={iconClass} {...a11yProps} />;
  }
}
