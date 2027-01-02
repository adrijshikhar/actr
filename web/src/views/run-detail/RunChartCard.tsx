import type * as React from 'react';
import { ResponsiveContainer } from 'recharts';
import { Card } from '@/components/ui/card';
import { cn } from '@/lib/utils';

export interface ChartSeries {
  name: string;
  value: string;
  /** CSS colour of the line, the legend dot and the tooltip dot. */
  color: string;
}

export const AXIS_PROPS = {
  stroke: 'var(--ds-gray-900)',
  tick: { fill: 'var(--ds-gray-900)', fontSize: 12 },
  tickLine: false,
  axisLine: false,
} as const;

export const LINE_PROPS = { type: 'linear', strokeWidth: 1.5, dot: false, isAnimationActive: false } as const;

function Key({ name, value, color, isPhone }: ChartSeries & { isPhone: boolean }) {
  return (
    <span className={cn('inline-flex items-center', isPhone ? 'label-12 gap-2' : 'label-13 gap-1.5')}>
      <span className="h-2 w-2 flex-shrink-0 rounded-full" style={{ background: color }} aria-hidden="true" />
      <span className="text-gray-900">{name}</span>
      <span className={cn('tabular-nums', isPhone ? 'text-gray-900' : 'text-gray-1000')}>{value}</span>
    </span>
  );
}

export function RunChartCard({ title, series, emptyText, isPhone = false, children }: {
  title: string;
  series: ChartSeries[];
  emptyText?: string;
  isPhone?: boolean;
  children: React.ReactElement;
}) {
  return (
    <Card className={cn('flex flex-col gap-4', isPhone ? 'flex-none' : 'min-h-[220px]')}>
      <div className="flex flex-none flex-col gap-2">
        <h3 className={cn('text-gray-1000', isPhone ? 'heading-16' : 'heading-14')}>{title}</h3>
        {!emptyText && <div className="flex flex-wrap items-center gap-4">{series.map((s) => <Key key={s.name} {...s} isPhone={isPhone} />)}</div>}
      </div>
      {emptyText ? (
        <div className="copy-14 flex min-h-[144px] flex-1 items-center justify-center text-gray-900">{emptyText}</div>
      ) : (
        <div className={cn('relative', isPhone ? 'h-36' : 'min-h-0 flex-1')}>
          <div className="absolute inset-0">
            <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>{children}</ResponsiveContainer>
          </div>
        </div>
      )}
    </Card>
  );
}

export const tipRows = (series: ChartSeries[]) => series.map(({ name, value, color }) => ({ label: name, value, color }));
