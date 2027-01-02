import type * as React from 'react';
import { ChevronRight } from '@/components/animate-ui/icons/chevron-right';
import { CircleX } from '@/components/animate-ui/icons/circle-x';
import { Info } from '@/components/animate-ui/icons/info';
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
  /** A chevron in place of the icon: the phone tile that opens a list. */
  chevron?: boolean;
  loading?: boolean;
  onClick?: () => void;
  className?: string;
}

function CountTileIcon({ icon, highlightError, chevron }: Pick<CountTileProps, 'icon' | 'highlightError' | 'chevron'>) {
  if (chevron) return <ChevronRight size={16} strokeWidth={1.5} className="text-gray-900" />;
  if (highlightError) return <CircleX size={16} strokeWidth={1.5} className="text-red-900" />;
  return <span className="text-gray-900">{icon ?? <Info size={16} strokeWidth={1.5} />}</span>;
}

export function CountTile({
  label,
  figure,
  icon,
  highlightError = false,
  chevron = false,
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
        'block w-full rounded-md border bg-background-100 px-4 py-3 text-left md:px-6 md:py-4',
        onClick && 'cursor-pointer hover:bg-gray-100',
        className
      )}
    >
      <span className="label-14 block truncate text-gray-900">{label}</span>
      <span className="mt-1 flex h-8 items-center justify-between gap-2">
        {loading ? (
          <Skeleton className="h-6 w-12" />
        ) : (
          <span className={cn('heading-24 tabular-nums', highlightError ? 'text-red-900' : 'text-gray-1000')}>
            {figure}
          </span>
        )}
        <span className="shrink-0" aria-hidden="true">
          <CountTileIcon icon={icon} highlightError={highlightError} chevron={chevron} />
        </span>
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
  status: 'busy' | 'idle' | 'offline';
  isPhone?: boolean;
  className?: string;
}

const slotWord = (count: number) => (count === 1 ? 'slot' : 'slots');

function PhoneRunnerCard({ name, usedSlots, maxSlots, freeSlots, status, className }: RunnerCardProps) {
  const known = maxSlots > 0;
  return (
    <Card className={cn('flex items-center gap-4', className)}>
      <SlotsRing used={usedSlots} max={maxSlots} unknown={!known} />
      <div className="min-w-0 flex-1">
        <div className="label-16 truncate font-medium text-gray-1000" title={name}>{name}</div>
        <div className="label-14 mt-1 tabular-nums text-gray-900">
          {known ? <><RollingCount value={freeSlots} /> free of {maxSlots} {slotWord(maxSlots)}</> : '--'}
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
    <Card className={cn('flex flex-col gap-4', className)}>
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <div className="heading-14 truncate text-gray-1000" title={name}>{name}</div>
          <div className="label-13 mt-1 truncate text-gray-900" title={repo}>{repo}</div>
        </div>
        <StatusIcon status={status} />
      </div>
      <div className="flex items-center gap-4">
        <SlotsRing used={usedSlots} max={maxSlots} unknown={!known} />
        <div className="min-w-0">
          <div className="heading-20 tabular-nums text-gray-1000">{known ? `${freeSlots} free` : '--'}</div>
          <div className="label-13 mt-1 tabular-nums text-gray-900">
            {known ? `of ${maxSlots} ${slotWord(maxSlots)}` : '--'}
          </div>
        </div>
      </div>
    </Card>
  );
}
