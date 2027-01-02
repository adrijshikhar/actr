import { useMemo } from 'react';
import { ComposedChart, Line, XAxis, YAxis, CartesianGrid, Tooltip } from 'recharts';
import type { TelemetrySample } from '@/lib/api';
import type { LogTimeMode } from '@/lib/format';
import { formatRate } from '@/lib/utils';
import { AXIS_PROPS, LINE_PROPS, RunChartCard, tipRows, type ChartSeries } from '@/views/run-detail/RunChartCard';
import { buildTimeline, type TimedPoint } from '@/views/run-detail/chartTimeline';
import { axisTickLabel } from './axisTickLabel';
import { ChartTooltipBox } from './ChartTooltipBox';

export interface ThroughputChartProps {
  data?: TelemetrySample[];
  logTimes?: LogTimeMode;
}

interface Point extends TimedPoint {
  diskWriteRate: number;
  netRxRate: number;
  netTxRate: number;
}

function series(point: Point | undefined): ChartSeries[] {
  return [
    { name: 'Disk', value: formatRate(point?.diskWriteRate), color: 'var(--ds-amber-900)' },
    { name: 'RX', value: formatRate(point?.netRxRate), color: 'var(--ds-green-700)' },
    { name: 'TX', value: formatRate(point?.netTxRate), color: 'var(--ds-purple-700)' },
  ];
}

function ThroughputTooltip({ active, payload }: { active?: boolean; payload?: Array<{ payload: Point }> }) {
  const point = active ? payload?.[0]?.payload : undefined;
  if (!point) return null;
  return <ChartTooltipBox title={`${point.raw.active_step_name || 'Host computer'} · ${point.time}`} rows={tipRows(series(point))} />;
}

const padDomain = (max: number) => (max > 0 ? Math.ceil(max * 1.15) : 1024 * 1024);

export function ThroughputChart({ data, logTimes = 'utc' }: ThroughputChartProps) {
  const { points, xKey } = useMemo(() => {
    const timeline = buildTimeline(data ?? [], logTimes);
    return {
      xKey: timeline.xKey,
      points: timeline.points.map((point): Point => ({
        ...point,
        diskWriteRate: point.raw.disk_write_rate || 0,
        netRxRate: point.raw.net_rx_rate || 0,
        netTxRate: point.raw.net_tx_rate || 0,
      })),
    };
  }, [data, logTimes]);

  return (
    <RunChartCard title="Disk and network" series={series(points[points.length - 1])}
      emptyText={points.length === 0 ? 'No throughput data recorded' : undefined}>
      <ComposedChart data={points} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
        <CartesianGrid stroke="var(--ds-gray-400)" vertical={false} />
        <XAxis {...AXIS_PROPS} dataKey={xKey} minTickGap={50} />
        <YAxis {...AXIS_PROPS} interval={0} width={72} domain={[0, padDomain]} tickFormatter={(v: number) => axisTickLabel(formatRate(v, 0))} />
        <Tooltip content={<ThroughputTooltip />} isAnimationActive={false} />
        <Line {...LINE_PROPS} dataKey="diskWriteRate" name="Disk" stroke="var(--ds-amber-900)" />
        <Line {...LINE_PROPS} dataKey="netRxRate" name="RX" stroke="var(--ds-green-700)" />
        <Line {...LINE_PROPS} dataKey="netTxRate" name="TX" stroke="var(--ds-purple-700)" />
      </ComposedChart>
    </RunChartCard>
  );
}
