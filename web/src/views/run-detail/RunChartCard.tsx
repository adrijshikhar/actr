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
      <span className="h-2 w-2 shrink-0 rounded-full" style={{ background: color }} aria-hidden="true" />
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
    <Card className={cn('flex min-h-[220px] flex-col', isPhone ? 'shrink gap-3 px-4 py-3 md:px-4 md:py-3' : 'gap-4')}>
      <div className={cn('flex flex-none', isPhone ? 'flex-wrap items-center gap-x-4 gap-y-1' : 'flex-col gap-2')}>
        <h3 className="heading-14 text-gray-1000">{title}</h3>
        {!emptyText && <div className="flex flex-wrap items-center gap-4">{series.map((s) => <Key key={s.name} {...s} isPhone={isPhone} />)}</div>}
      </div>
      {emptyText ? (
        <div className="copy-14 flex min-h-[144px] flex-1 items-center justify-center text-gray-900">{emptyText}</div>
      ) : (
        <div className={cn('relative', isPhone ? 'min-h-36 shrink basis-60' : 'min-h-0 flex-1')}>
          <div className="absolute inset-0">
            <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>{children}</ResponsiveContainer>
          </div>
        </div>
      )}
    </Card>
  );
}

export const tipRows = (series: ChartSeries[]) => series.map(({ name, value, color }) => ({ label: name, value, color }));
