import type * as React from 'react';
import { CircleX } from '@/components/animate-ui/icons/circle-x';
import { cn } from '@/lib/utils';
import { Card } from './card';
import { Skeleton } from './controls';
import { RollingCount } from './rolling-count';
import { SlotsRing } from './SlotGauge';
import { StatusIcon } from './status-icon';

export interface CountTileProps {
  label: string;
  figure: React.ReactNode;
  icon?: React.ReactNode;
  highlightError?: boolean;
  /** No longer drawn. */
  chevron?: boolean;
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
        'flex h-12 w-full items-center gap-2 rounded-md border bg-background-100 px-4 text-left',
        onClick && 'cursor-pointer hover:bg-gray-100',
        className
      )}
    >
      <span className={cn('flex shrink-0', highlightError ? 'text-red-900' : 'text-gray-900')} aria-hidden="true">
        {highlightError ? <CircleX size={16} strokeWidth={1.5} /> : icon}
      </span>
      <span className="label-13 line-clamp-2 min-w-0 flex-1 text-gray-900 md:line-clamp-1">{label}</span>
      {loading ? (
        <Skeleton className="h-4 w-8" />
      ) : (
        <span className={cn('heading-16 shrink-0 tabular-nums', highlightError ? 'text-red-900' : 'text-gray-1000')}>
          {figure}
        </span>
      )}
    </Tag>
  );
}

export interface RunnerCardProps {
  name: string;
  repo: string;
  usedSlots: number;
  maxSlots: number;
  freeSlots: number;
  status: 'busy' | 'idle' | 'offline';
  isPhone?: boolean;
  className?: string;
}

const slotWord = (count: number) => (count === 1 ? 'slot' : 'slots');
const shortRepo = (repo: string) => repo.split('/').filter(Boolean).pop() ?? repo;

function PhoneRunnerCard({ name, repo, usedSlots, maxSlots, freeSlots, status, className }: RunnerCardProps) {
  const known = maxSlots > 0;
  return (
    <Card className={cn('flex min-h-[66px] items-center gap-4 py-3', className)}>
      <SlotsRing used={usedSlots} max={maxSlots} unknown={!known} small />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="label-14 truncate font-medium text-gray-1000" title={name}>{name}</div>
        <div className="label-13 truncate tabular-nums text-gray-900">
          {known ? <><RollingCount value={freeSlots} /> free of {maxSlots} {slotWord(maxSlots)}</> : '--'}
          {' · '}
          <span title={repo}>{shortRepo(repo)}</span>
        </div>
      </div>
      <StatusIcon status={status} size={20} />
    </Card>
  );
}

export function RunnerCard(props: RunnerCardProps) {
  if (props.isPhone) return <PhoneRunnerCard {...props} />;
  const { name, repo, usedSlots, maxSlots, freeSlots, status, className } = props;
  const known = maxSlots > 0;
  return (
    <Card className={cn('flex min-h-[102px] flex-col gap-2', className)}>
      <div className="flex h-5 items-center gap-2">
        <div className="heading-14 min-w-0 flex-1 truncate text-gray-1000" title={name}>{name}</div>
        <StatusIcon status={status} />
      </div>
      <div className="flex items-center gap-4">
        <SlotsRing used={usedSlots} max={maxSlots} unknown={!known} small />
        <div className="min-w-0">
          <div className="flex items-baseline gap-1.5 whitespace-nowrap tabular-nums">
            <span className="heading-16 text-gray-1000">{known ? `${freeSlots} free` : '--'}</span>
            {known && <span className="label-13 text-gray-900">of {maxSlots} {slotWord(maxSlots)}</span>}
          </div>
          <div className="label-13 truncate text-gray-900" title={repo}>{shortRepo(repo)}</div>
        </div>
      </div>
    </Card>
  );
}
