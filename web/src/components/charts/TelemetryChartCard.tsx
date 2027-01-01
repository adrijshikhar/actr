import React from 'react';
import { ShieldAlert } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Badge } from '@/components/ui/badge';

export type TelemetrySourceMode = 'live' | 'historical' | 'mixed';

export interface TelemetryChartCardProps {
  title: string;
  description?: string;
  icon?: React.ReactNode;
  headerRight?: React.ReactNode;
  dataSource?: TelemetrySourceMode;
  unavailableReason?: string | null;
  isEmpty?: boolean;
  emptyIcon?: React.ReactNode;
  emptyTitle?: string;
  emptyDescription?: string;
  height?: number;
  showCard?: boolean;
  className?: string;
  children: React.ReactNode;
}

const SOURCE_BADGE_MAP: Record<
  TelemetrySourceMode,
  { label: string; variant: 'ok' | 'info' | 'warn' }
> = {
  live: { label: 'Live SSE', variant: 'ok' },
  historical: { label: 'Historical', variant: 'info' },
  mixed: { label: 'Live + History', variant: 'warn' },
};

export function ChartTooltipBox({
  children,
  className,
}: {
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        'rounded-geist bg-surface-1/95 backdrop-blur-md border border-border-strong p-3 shadow-2xl text-xs font-mono tabular-nums space-y-1.5 min-w-[200px]',
        className
      )}
    >
      {children}
    </div>
  );
}

export function TelemetryChartCard({
  title,
  description,
  icon,
  headerRight,
  dataSource,
  unavailableReason,
  isEmpty = false,
  emptyIcon,
  emptyTitle = 'No telemetry samples recorded',
  emptyDescription = 'Metrics stream every second via SSE',
  height = 220,
  showCard = true,
  className,
  children,
}: TelemetryChartCardProps) {
  const heightClass = height <= 200 ? 'h-48' : height <= 240 ? 'h-56' : 'h-64';
  const sourceMeta = dataSource ? SOURCE_BADGE_MAP[dataSource] : null;

  const content = (
    <>
      <div className="flex items-center justify-between gap-2 mb-3 min-w-0">
        <div className="min-w-0 pr-2">
          <div className="flex items-center gap-1.5 min-w-0">
            {icon}
            <h3 className="text-[13px] font-semibold text-foreground tracking-tight truncate">
              {title}
            </h3>
            {sourceMeta && (
              <Badge variant={sourceMeta.variant} className="text-[10px] px-1.5 py-0 ml-1">
                {sourceMeta.label}
              </Badge>
            )}
          </div>
          {description && (
            <p className="text-[11px] text-muted-foreground truncate mt-0.5">{description}</p>
          )}
        </div>

        {headerRight && (
          <div className="flex items-center gap-2 text-[11px] font-mono tabular-nums tracking-tight whitespace-nowrap flex-shrink-0">
            {headerRight}
          </div>
        )}
      </div>

      {unavailableReason ? (
        <div
          className={cn(
            'w-full flex flex-col items-center justify-center text-center rounded-geist bg-surface-2 border border-border px-4 select-none',
            heightClass
          )}
        >
          <ShieldAlert className="w-6 h-6 text-status-warn mb-2" />
          <p className="text-xs font-medium text-foreground">{unavailableReason}</p>
          <p className="text-[11px] text-muted-foreground mt-0.5">
            Host kernel restricted access to this metric
          </p>
        </div>
      ) : isEmpty ? (
        <div
          className={cn(
            'w-full flex flex-col items-center justify-center text-center rounded-geist bg-surface-2 border border-border px-4 select-none',
            heightClass
          )}
        >
          {emptyIcon}
          <p className="text-xs font-medium text-foreground-secondary">{emptyTitle}</p>
          <p className="text-[11px] text-muted-foreground mt-0.5">{emptyDescription}</p>
        </div>
      ) : (
        <div className={cn('w-full', heightClass)}>{children}</div>
      )}
    </>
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
