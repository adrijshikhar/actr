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
    <div ref={ref} className={cn('rounded-md border bg-background-100 p-4 md:p-6', className)} {...props} />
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
    <div className={cn('flex h-12 items-center justify-between gap-4 border-b px-4 md:h-14 md:px-6', className)}>
      <h3 className="heading-16 truncate text-gray-1000">{title}</h3>
      {right && <div className="flex flex-shrink-0 items-center gap-4">{right}</div>}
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
        'label-14 hit-44 inline-flex cursor-pointer items-center gap-1 rounded font-medium text-blue-900 hover:underline',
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
  default: 'min-h-[204px]',
  compact: 'min-h-[176px]',
  small: 'min-h-[152px]',
  phone: 'p-4 md:p-4',
} as const;

function MetricCardHeader({ title, infoTooltip, link, icon }: Pick<MetricCardProps, 'title' | 'infoTooltip' | 'link' | 'icon'>) {
  return (
    <div className="flex h-5 items-center justify-between gap-2">
      <div className="flex min-w-0 items-center gap-1.5">
        <span className="label-14 truncate text-gray-900">{title}</span>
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
      <div className="flex flex-shrink-0 items-center gap-2">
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
        <div className={cn('flex items-baseline gap-1.5 tabular-nums', phone ? 'mt-1' : 'mt-4')}>
          <span className={cn('text-gray-1000', phone ? 'heading-24' : 'heading-32')}>{figure}</span>
          {unit && <span className="label-14 text-gray-900">{unit}</span>}
        </div>
      )}
      {caption && <p className={cn('mt-1 truncate text-gray-900', phone ? 'label-12' : 'copy-14')}>{caption}</p>}
      <div className="flex-1" />
      {progress && <MetricCardProgress progress={progress} />}
      {(footLeft !== undefined || footLink) && (
        <div className="label-12 mt-3 flex h-5 items-center justify-between gap-2 text-gray-900">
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
      <MetricCardHeader title={title} infoTooltip={infoTooltip} link={link} icon={icon} />
      {loading ? (
        <div className={cn('space-y-2', size === 'phone' ? 'mt-1' : 'mt-4')} aria-busy="true">
          <Skeleton className="h-8 w-24" />
          <Skeleton className="h-5 w-32" />
        </div>
      ) : (
        children ?? <MetricCardBody phone={size === 'phone'} {...bodyProps} />
      )}
    </Card>
  );
}

export interface ChartCardProps {
  title: string;
  icon?: React.ReactNode;
  headerRight?: React.ReactNode;
  subtitle?: React.ReactNode;
  empty?: boolean;
  emptyText?: string;
  children?: React.ReactNode;
  className?: string;
}

export function ChartCard({
  title,
  icon,
  headerRight,
  subtitle,
  empty = false,
  emptyText = 'Measured while a job runs',
  children,
  className,
}: ChartCardProps) {
  return (
    <Card className={cn('flex flex-col gap-3', className)}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          {icon && <span className="flex-shrink-0 text-gray-900">{icon}</span>}
          <h3 className="heading-14 truncate text-gray-1000">{title}</h3>
        </div>
        {headerRight && <div className="flex flex-shrink-0 items-center gap-3">{headerRight}</div>}
      </div>
      {subtitle && <div className="label-12 text-gray-900">{subtitle}</div>}
      {empty ? (
        <div className="copy-14 flex min-h-[214px] items-center justify-center text-gray-900">{emptyText}</div>
      ) : (
        children
      )}
    </Card>
  );
}
