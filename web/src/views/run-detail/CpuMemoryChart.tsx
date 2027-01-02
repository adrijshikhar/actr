import { useMemo } from 'react';
import { CartesianGrid, Line, LineChart, Tooltip, XAxis, YAxis } from 'recharts';
import type { TelemetrySample } from '@/lib/api';
import { formatBytes, type LogTimeMode } from '@/lib/format';
import { axisTickLabel } from '@/components/charts/axisTickLabel';
import { ChartTooltipBox } from '@/components/charts/ChartTooltipBox';
import { computeFourStepTicks, computeRunMemoryDomain, extractCpuCoreCount, normalizeStepCpu } from './metrics';
import { AXIS_PROPS, LINE_PROPS, RunChartCard, tipRows, type ChartSeries } from './RunChartCard';
import { buildTimeline, type TimedPoint } from './chartTimeline';

interface Point extends TimedPoint {
  cpu: number;
  memory: number;
}

function series(point: Point | undefined, memoryName: string): ChartSeries[] {
  return [
    { name: 'CPU', value: point ? `${point.cpu.toFixed(1)}%` : '--', color: 'var(--ds-blue-700)' },
    { name: memoryName, value: formatBytes(point?.memory), color: 'var(--ds-green-700)' },
  ];
}

function CpuMemoryTooltip({ active, payload }: { active?: boolean; payload?: Array<{ payload: Point }> }) {
  const point = active ? payload?.[0]?.payload : undefined;
  if (!point) return null;
  const rows = series(point, 'RSS');
  const workingSet = point.raw.step_working_set_bytes;
  const all = workingSet ? [...rows, { name: 'Working set', value: formatBytes(workingSet), color: 'var(--ds-gray-700)' }] : rows;
  return <ChartTooltipBox title={`${point.raw.active_step_name || 'Run process'} · ${point.time}`} rows={tipRows(all)} />;
}

export interface CpuMemoryChartProps {
  data: TelemetrySample[];
  cpuCores?: number;
  logTimes?: LogTimeMode;
  isPhone?: boolean;
}

export function CpuMemoryChart({ data, cpuCores, logTimes = 'utc', isPhone = false }: CpuMemoryChartProps) {
  const cores = cpuCores ?? extractCpuCoreCount(null, data);
  const { points, xKey } = useMemo(() => {
    const timeline = buildTimeline(data, logTimes);
    return {
      xKey: timeline.xKey,
      points: timeline.points.map((point): Point => ({
        ...point,
        cpu: Number(normalizeStepCpu(point.raw.step_cpu ?? 0, cores).toFixed(1)),
        memory: Math.max(0, point.raw.step_rss_bytes ?? 0),
      })),
    };
  }, [data, cores, logTimes]);
  const memDomain = computeRunMemoryDomain(points.reduce((peak, point) => Math.max(peak, point.memory), 0));
  const memTicks = computeFourStepTicks(memDomain[1]);
  // The phone plot is low: every second tick.
  const halves = (ticks: number[]) => (isPhone ? ticks.filter((_, i) => i % 2 === 0) : ticks);

  return (
    <RunChartCard title="CPU and memory" isPhone={isPhone}
      series={series(points[points.length - 1], isPhone ? 'Memory' : 'RSS')}
      emptyText={points.length === 0 ? 'No telemetry samples recorded' : undefined}>
      <LineChart data={points} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
        <CartesianGrid stroke="var(--ds-gray-400)" vertical={false} />
        <XAxis {...AXIS_PROPS} dataKey={xKey} minTickGap={50} />
        <YAxis {...AXIS_PROPS} yAxisId="cpu" width={44} domain={[0, 100]} ticks={halves([0, 25, 50, 75, 100])} tickFormatter={(v: number) => `${Math.round(v)}%`} />
        <YAxis {...AXIS_PROPS} yAxisId="mem" orientation="right" width={56} domain={memDomain} ticks={halves(memTicks)} tickFormatter={(v: number) => axisTickLabel(formatBytes(v, 0))} />
        <Tooltip content={<CpuMemoryTooltip />} isAnimationActive={false} />
        <Line {...LINE_PROPS} yAxisId="cpu" dataKey="cpu" name="CPU %" stroke="var(--ds-blue-700)" />
        <Line {...LINE_PROPS} yAxisId="mem" dataKey="memory" name="RSS" stroke="var(--ds-green-700)" />
      </LineChart>
    </RunChartCard>
  );
}
