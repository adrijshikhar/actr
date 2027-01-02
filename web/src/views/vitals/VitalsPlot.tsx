import { Area, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { ChartTooltipBox } from '@/components/charts/ChartTooltipBox';
import type { Axis } from './vitalsScale';

export interface VitalsPoint {
  index: number;
  time: string;
  cpu?: number;
  memory: number;
  disk?: number;
  rx?: number;
  tx?: number;
  net?: number;
}

export interface VitalsSeries {
  key: 'cpu' | 'memory' | 'disk' | 'rx' | 'tx' | 'net';
  label: string;
  color: string;
  fill?: string;
  format: (value: number) => string;
}

export interface VitalsPlotProps {
  points: VitalsPoint[];
  series: VitalsSeries[];
  axis: Axis;
  phone: boolean;
}

const TICK_TEXT = { fontSize: 12, fill: 'var(--ds-gray-900)' };

interface TickProps {
  x?: number;
  y?: number;
  payload?: { value: number };
}

function timeIndexes(length: number, count: number): number[] {
  const all = Array.from({ length: count }, (_, i) => Math.round((i * (length - 1)) / (count - 1)));
  return [...new Set(all)];
}

function TimeTick({ x, y, payload, points }: TickProps & { points: VitalsPoint[] }) {
  const index = payload?.value ?? 0;
  const anchor = index === 0 ? 'start' : index === points.length - 1 ? 'end' : 'middle';
  return (
    <text x={x} y={y} dy={12} textAnchor={anchor} {...TICK_TEXT} className="tabular-nums">
      {points[index]?.time}
    </text>
  );
}

function PointTooltip({
  active,
  payload,
  series,
}: {
  active?: boolean;
  payload?: Array<{ payload: VitalsPoint }>;
  series: VitalsSeries[];
}) {
  const point = active ? payload?.[0]?.payload : undefined;
  if (!point) return null;
  const rows = series.map((s) => {
    const value = point[s.key];
    return { label: s.label, value: value == null ? '--' : s.format(value), color: s.color };
  });
  return <ChartTooltipBox title={point.time} rows={rows} />;
}

const LINE_PROPS = { type: 'monotone', strokeWidth: 1.5, dot: false, isAnimationActive: false } as const;

function yAxisProps(axis: Axis, phone: boolean) {
  const top = axis.ticks[axis.ticks.length - 1];
  const ticks = phone ? [0, top / 2, top] : axis.ticks;
  const label = (v: number) => (phone && v === 0 ? axis.phoneZero : axis.format(v));
  return {
    domain: [0, top] as [number, number],
    ticks,
    interval: 0 as const,
    // 56 px as drawn; wider only when a label would not fit.
    width: Math.max(56, ...ticks.map((v) => label(v).length * 7 + 6)),
    tickLine: false,
    axisLine: false,
    tick: ({ y, payload }: TickProps) => (
      <text x={0} y={y} dy={4} {...TICK_TEXT} className="tabular-nums">
        {label(payload?.value ?? 0)}
      </text>
    ),
  };
}

export function VitalsPlot({ points, series, axis, phone }: VitalsPlotProps) {
  return (
    <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
      <ComposedChart data={points} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
        <CartesianGrid stroke="var(--ds-gray-400)" vertical={false} />
        <XAxis
          dataKey="index"
          type="number"
          domain={['dataMin', 'dataMax']}
          ticks={timeIndexes(points.length, phone ? 3 : 5)}
          tick={<TimeTick points={points} />}
          tickLine={false}
          axisLine={false}
          interval="preserveStartEnd"
          height={24}
        />
        <YAxis {...yAxisProps(axis, phone)} />
        <Tooltip content={<PointTooltip series={series} />} isAnimationActive={false} />
        {series.map((s) =>
          s.fill ? (
            <Area key={s.key} {...LINE_PROPS} dataKey={s.key} stroke={s.color} fill={s.fill} fillOpacity={1} />
          ) : (
            <Line key={s.key} {...LINE_PROPS} dataKey={s.key} stroke={s.color} />
          )
        )}
      </ComposedChart>
    </ResponsiveContainer>
  );
}
