import * as React from 'react';
import { ArrowRight, CircleX, GitBranch, Info } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Tooltip } from './tooltip';
import { StatusBadge } from './badge';
import { SlotsRing } from './SlotGauge';

export const Card = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div
      ref={ref}
      className={cn('rounded-actr border border-actr-border bg-actr-surface p-4', className)}
      {...props}
    />
  )
);
Card.displayName = 'Card';

export interface ActionLinkProps {
  label: string;
  onClick?: () => void;
  className?: string;
}

export function ActionLink({ label, onClick, className }: ActionLinkProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'inline-flex items-center gap-1 text-[12px] leading-[16px] font-medium text-actr-accent-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface rounded-actr-sm cursor-pointer',
        className
      )}
    >
      <span>{label}</span>
      <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
    </button>
  );
}

const PROGRESS_TONE_CLASS = {
  accent: 'bg-actr-accent-text',
  ok: 'bg-actr-ok',
  warn: 'bg-actr-warn-solid',
  err: 'bg-actr-err-solid',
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

function MetricCardHeader({
  title,
  infoTooltip,
  link,
  icon,
}: Pick<MetricCardProps, 'title' | 'infoTooltip' | 'link' | 'icon'>) {
  return (
    <div className="flex items-center justify-between gap-2">
      <div className="flex items-center gap-1.5 min-w-0">
        <span className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">
          {title}
        </span>
        {infoTooltip && (
          <Tooltip content={infoTooltip} mode="explanation">
            <button
              type="button"
              aria-label={`${title} info`}
              className="hidden md:inline-flex h-4 w-4 items-center justify-center rounded-full text-actr-muted-text hover:text-actr-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent"
            >
              <Info className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </Tooltip>
        )}
      </div>
      <div className="flex items-center gap-2 flex-shrink-0">
        {link && <ActionLink label={link.label} onClick={link.onClick} />}
        {!link && icon && <span className="text-actr-muted-text">{icon}</span>}
      </div>
    </div>
  );
}

function MetricCardProgress({ progress }: { progress: NonNullable<MetricCardProps['progress']> }) {
  const rawPct = Number.isFinite(progress.percent) ? progress.percent : 0;
  const clampedPct = Math.max(0, Math.min(100, rawPct));
  return (
    <div className="h-1.5 w-full overflow-hidden rounded-actr-sm bg-actr-muted">
      <div
        className={cn('h-full rounded-actr-sm transition-all duration-300', PROGRESS_TONE_CLASS[progress.tone ?? 'accent'])}
        style={{ width: `${clampedPct}%` }}
      />
    </div>
  );
}

function MetricCardBody({
  figure,
  unit,
  caption,
  progress,
  footLeft,
  footLink,
}: Pick<MetricCardProps, 'figure' | 'unit' | 'caption' | 'progress' | 'footLeft' | 'footLink'>) {
  return (
    <div className="flex flex-1 flex-col justify-between gap-2">
      <div>
        {figure !== undefined && (
          <div className="flex items-baseline gap-1.5 tabular-nums">
            <span className="text-[30px] leading-[36px] font-semibold tracking-tight text-actr-heading">{figure}</span>
            {unit && <span className="text-[15px] leading-[22px] font-medium text-actr-muted-text">{unit}</span>}
          </div>
        )}
        {caption && <p className="mt-0.5 text-[12px] leading-[18px] text-actr-muted-text truncate">{caption}</p>}
      </div>
      {progress && <MetricCardProgress progress={progress} />}
      {(footLeft !== undefined || footLink) && (
        <div className="flex items-center justify-between gap-2 text-[12px] leading-[18px] text-actr-muted-text">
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
  const heightClass =
    size === 'small'
      ? 'min-h-[112px]'
      : size === 'compact'
        ? 'min-h-[136px]'
        : size === 'phone'
          ? 'min-h-[164px]'
          : 'min-h-[176px]';

  return (
    <Card className={cn('flex flex-col justify-between gap-2', heightClass, className)}>
      <MetricCardHeader title={title} infoTooltip={infoTooltip} link={link} icon={icon} />
      {loading ? (
        <div className="space-y-2.5 py-1" aria-busy="true">
          <div className="h-8 w-24 rounded-actr-sm bg-actr-muted animate-pulse" />
          <div className="h-3.5 w-32 rounded-actr-sm bg-actr-muted animate-pulse" />
          {size === 'default' && <div className="h-3.5 w-20 rounded-actr-sm bg-actr-muted animate-pulse" />}
        </div>
      ) : (
        children ?? <MetricCardBody {...bodyProps} />
      )}
    </Card>
  );
}

export interface CountTileProps {
  label: string;
  figure: React.ReactNode;
  icon: React.ReactNode;
  highlightError?: boolean;
  loading?: boolean;
  onClick?: () => void;
  className?: string;
}

export function CountTile({
  label,
  figure,
  icon,
  highlightError = false,
  loading = false,
  onClick,
  className,
}: CountTileProps) {
  const Tag = onClick ? 'button' : 'div';
  return (
    <Tag
      type={onClick ? 'button' : undefined}
      disabled={onClick ? loading : undefined}
      onClick={onClick}
      className={cn(
        'flex w-full items-center justify-between rounded-actr border border-actr-border bg-actr-surface px-4 py-3 text-left min-h-[62px] md:min-h-[70px]',
        onClick &&
          'cursor-pointer hover:bg-actr-secondary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-bg',
        className
      )}
    >
      <div className="min-w-0">
        <div className="text-[12px] leading-[16px] text-actr-muted-text truncate">{label}</div>
        {loading ? (
          <div className="mt-1.5 h-6 w-12 rounded-actr-sm bg-actr-muted animate-pulse" />
        ) : (
          <div
            className={cn(
              'mt-0.5 text-[20px] leading-[26px] font-semibold tabular-nums',
              highlightError ? 'text-actr-err' : 'text-actr-heading'
            )}
          >
            {figure}
          </div>
        )}
      </div>
      <span
        className={cn('flex-shrink-0', highlightError ? 'text-actr-err-solid' : 'text-actr-muted-text')}
        aria-hidden="true"
      >
        {highlightError ? <CircleX className="h-4 w-4" /> : icon}
      </span>
    </Tag>
  );
}

export interface RunnerCardProps {
  name: string;
  repo: string;
  usedSlots: number;
  maxSlots: number;
  freeSlots: number;
  status: 'busy' | 'idle';
  className?: string;
}

export function RunnerCard({
  name,
  repo,
  usedSlots,
  maxSlots,
  freeSlots,
  status,
  className,
}: RunnerCardProps) {
  return (
    <Card className={cn('flex min-h-[156px] flex-col justify-between gap-3', className)}>
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="text-[13px] leading-[20px] font-semibold text-actr-heading truncate" title={name}>
            {name}
          </div>
          <div className="flex min-w-0 items-center gap-1 text-[12px] leading-[16px] text-actr-muted-text" title={repo}>
            <GitBranch className="h-3 w-3 shrink-0" aria-hidden="true" />
            <span className="truncate">{repo}</span>
          </div>
        </div>
        <StatusBadge status={status} />
      </div>
      <div className="flex items-center gap-4">
        <SlotsRing used={usedSlots} max={maxSlots} size={72} unknown={maxSlots <= 0} />
        <div className="min-w-0">
          <div className="text-[18px] leading-[24px] font-semibold tabular-nums text-actr-heading">
            {maxSlots > 0 ? `${freeSlots} free` : '—'}
          </div>
          <div className="text-[12px] leading-[16px] text-actr-muted-text tabular-nums">
            {maxSlots > 0 ? `of ${maxSlots} ${maxSlots === 1 ? 'slot' : 'slots'}` : '—'}
          </div>
        </div>
      </div>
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
        <div className="flex items-center gap-2 min-w-0">
          {icon && <span className="text-actr-muted-text flex-shrink-0">{icon}</span>}
          <h3 className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">{title}</h3>
        </div>
        {headerRight && <div className="flex items-center gap-3 flex-shrink-0">{headerRight}</div>}
      </div>
      {subtitle && <div className="text-[12px] leading-[16px] text-actr-muted-text">{subtitle}</div>}
      {empty ? (
        <div className="flex min-h-[214px] items-center justify-center text-[13px] leading-[20px] text-actr-muted-text">
          {emptyText}
        </div>
      ) : (
        children
      )}
    </Card>
  );
}
