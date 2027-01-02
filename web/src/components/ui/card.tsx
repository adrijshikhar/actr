import * as React from 'react';
import * as ProgressPrimitive from '@animate-ui/react/primitives/radix-ui/progress';
import { AnimateIcon } from '@animate-ui/react/icons';
import { ArrowRight } from '@/components/animate-ui/icons/arrow-right';
import { Info } from '@/components/animate-ui/icons/info';
import { cn } from '@/lib/utils';
import { Tooltip } from './tooltip';
import { Skeleton } from './controls';

export { CountTile, RunnerCard, type CountTileProps, type RunnerCardProps } from './card-tiles';

export const Card = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn('rounded-md border bg-background-100 p-4', className)} {...props} />
  )
);
Card.displayName = 'Card';

export interface CardHeadProps {
  title: React.ReactNode;
  right?: React.ReactNode;
  className?: string;
}

/** Head of a Card that has `p-0`. */
export function CardHead({ title, right, className }: CardHeadProps) {
  return (
    <div className={cn('flex h-11 shrink-0 items-center justify-between gap-4 border-b px-4 pt-px md:h-12', className)}>
      <h3 className="heading-14 truncate text-gray-1000">{title}</h3>
      {right && <div className="flex shrink-0 items-center gap-3">{right}</div>}
    </div>
  );
}

export interface ActionLinkProps {
  label: string;
  onClick?: () => void;
  className?: string;
}

export function ActionLink({ label, onClick, className }: ActionLinkProps) {
  return (
    <AnimateIcon animateOnHover asChild>
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'link-label hit-44 inline-flex cursor-pointer items-center gap-1 rounded-sm font-medium text-blue-900 hover:underline',
        className
      )}
    >
      <span>{label}</span>
      <ArrowRight size={16} strokeWidth={1.5} aria-hidden="true" />
    </button>
    </AnimateIcon>
  );
}

const PROGRESS_TONE_CLASS = {
  accent: 'bg-blue-700',
  ok: 'bg-green-700',
  warn: 'bg-amber-900',
  err: 'bg-red-700',
} as const;

export interface MetricCardProps {
  title: string;
  size?: 'default' | 'phone' | 'compact' | 'small';
  icon?: React.ReactNode;
  infoTooltip?: string;
  link?: ActionLinkProps;
  figure?: React.ReactNode;
  unit?: string;
  caption?: React.ReactNode;
  progress?: { percent: number; tone?: keyof typeof PROGRESS_TONE_CLASS };
  footLeft?: React.ReactNode;
  footLink?: ActionLinkProps;
  loading?: boolean;
  children?: React.ReactNode;
  className?: string;
}

const METRIC_CARD_CLASS = {
  default: 'min-h-[150px]',
  compact: 'min-h-[128px]',
  small: 'min-h-[112px]',
  phone: 'px-4 py-3',
} as const;

function MetricCardHeader({ title, infoTooltip, link, icon, phone }: Pick<MetricCardProps, 'title' | 'infoTooltip' | 'link' | 'icon'> & { phone: boolean }) {
  return (
    <div className={cn('flex items-center justify-between gap-2', phone ? 'h-4' : 'h-5')}>
      <div className="flex min-w-0 items-center gap-1.5">
        <span className={cn('truncate text-gray-900', phone ? 'label-13' : 'label-14')}>{title}</span>
        {infoTooltip && (
          <Tooltip content={infoTooltip} mode="explanation">
            <button
              type="button"
              aria-label={`${title} info`}
              className="hidden h-4 w-4 items-center justify-center rounded-full text-gray-900 hover:text-gray-1000 md:inline-flex"
            >
              <Info size={16} strokeWidth={1.5} aria-hidden="true" />
            </button>
          </Tooltip>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-2">
        {link && <ActionLink label={link.label} onClick={link.onClick} />}
        {!link && icon && <span className="text-gray-900">{icon}</span>}
      </div>
    </div>
  );
}

function MetricCardProgress({ progress }: { progress: NonNullable<MetricCardProps['progress']> }) {
  const rawPct = Number.isFinite(progress.percent) ? progress.percent : 0;
  const percent = Math.max(0, Math.min(100, rawPct));
  return (
    <ProgressPrimitive.Root value={percent} className="h-1 w-full overflow-hidden rounded-md bg-gray-200">
      <ProgressPrimitive.Indicator
        className={cn('h-full w-full rounded-md', PROGRESS_TONE_CLASS[progress.tone ?? 'accent'])}
        style={{ transform: `translateX(-${100 - percent}%)` }}
      />
    </ProgressPrimitive.Root>
  );
}

type MetricBodyProps = Pick<MetricCardProps, 'figure' | 'unit' | 'caption' | 'progress' | 'footLeft' | 'footLink'>;

function MetricCardBody({ phone, figure, unit, caption, progress, footLeft, footLink }: MetricBodyProps & { phone: boolean }) {
  return (
    <div className="flex flex-1 flex-col">
      {figure !== undefined && (
        <div className={cn('flex items-baseline gap-1.5 tabular-nums', !phone && 'mt-2')}>
          <span className="heading-24 text-gray-1000">{figure}</span>
          {unit && <span className="label-14 text-gray-900">{unit}</span>}
        </div>
      )}
      {caption && <p className={cn('truncate text-gray-900', phone ? 'label-12' : 'label-13')}>{caption}</p>}
      <div className={cn('flex-1', progress && 'min-h-2')} />
      {progress && <MetricCardProgress progress={progress} />}
      {(footLeft !== undefined || footLink) && (
        <div className="label-12 mt-2 flex h-5 items-center justify-between gap-2 text-gray-900">
          <span className="truncate tabular-nums">{footLeft}</span>
          {footLink && <ActionLink label={footLink.label} onClick={footLink.onClick} />}
        </div>
      )}
    </div>
  );
}

export function MetricCard({
  title,
  size = 'default',
  icon,
  infoTooltip,
  link,
  loading = false,
  children,
  className,
  ...bodyProps
}: MetricCardProps) {
  return (
    <Card className={cn('flex flex-col', METRIC_CARD_CLASS[size], className)}>
      <MetricCardHeader title={title} infoTooltip={infoTooltip} link={link} icon={icon} phone={size === 'phone'} />
      {loading ? (
        <div className={cn('space-y-1', size !== 'phone' && 'mt-2')} aria-busy="true">
          <Skeleton className="h-8 w-24" />
          <Skeleton className="h-4 w-32" />
        </div>
      ) : (
        children ?? <MetricCardBody phone={size === 'phone'} {...bodyProps} />
      )}
    </Card>
  );
}
