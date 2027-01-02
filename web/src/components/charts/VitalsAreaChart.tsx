import { useMemo } from 'react';
import {
  ResponsiveContainer,
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
} from 'recharts';
import type { TelemetrySample } from '@/lib/api';
import { formatClockTime, type LogTimeMode } from '@/lib/format';
import { cn, formatBytes } from '@/lib/utils';
import {
  computeFourStepTicks,
  computeRunMemoryDomain,
  extractCpuCoreCount,
  normalizeStepCpu,
} from '@/views/run-detail/metrics';
import { axisTickLabel } from './axisTickLabel';

export function formatElapsed(seconds: number): string {
  if (!seconds || seconds <= 0) return '00:00';
  const hours = Math.floor(seconds / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  const secs = Math.floor(seconds % 60);
  if (hours > 0) {
    return `${String(hours).padStart(2, '0')}:${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
  }
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
}

export interface VitalsAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showLegend?: boolean;
  showCard?: boolean;
  cpuCores?: number;
  logTimes?: LogTimeMode;
}

interface ProcessedDataPoint {
  elapsedSec: number;
  elapsedLabel: string;
  timeFormatted: string;
  cpu: number;
  memory: number;
  stepName?: string;
  raw: TelemetrySample;
}

interface CustomTooltipProps {
  active?: boolean;
  payload?: Array<{ value: number; payload: ProcessedDataPoint }>;
}

/** The inverted look of the shared Tooltip, for every chart. */
export function ChartTooltipBox({
  title,
  rows,
}: {
  title: string;
  rows: Array<{ label: string; value: string; color?: string }>;
}) {
  return (
    <div className="label-13 min-w-[164px] space-y-1 rounded-md bg-gray-1000 px-3 py-2 tabular-nums text-background-100">
      <div>{title}</div>
      {rows.map((row) => (
        <div key={row.label} className="flex items-center justify-between gap-4">
          <span className="inline-flex items-center gap-1.5">
            {row.color && <span className="h-2 w-2 rounded-full" style={{ background: row.color }} />}
            <span>{row.label}</span>
          </span>
          <span className="font-medium">{row.value}</span>
        </div>
      ))}
    </div>
  );
}

function VitalsTooltip({ active, payload }: CustomTooltipProps) {
  const point = active ? payload?.[0]?.payload : undefined;
  if (!point) return null;
  const workingSet = point.raw.step_working_set_bytes;
  const rows = [
    { label: 'CPU', value: `${point.cpu.toFixed(1)}%`, color: 'var(--ds-blue-700)' },
    { label: 'RSS', value: formatBytes(point.memory), color: 'var(--ds-green-700)' },
    ...(workingSet ? [{ label: 'Working set', value: formatBytes(workingSet) }] : []),
  ];
  const title = `${point.stepName || 'Run process'} · ${point.elapsedLabel} · ${point.timeFormatted}`;
  return <ChartTooltipBox title={title} rows={rows} />;
}

function buildVitalsPoints(
  data: TelemetrySample[] | undefined,
  hasElapsed: boolean,
  cores: number | undefined,
  logTimes: LogTimeMode
): ProcessedDataPoint[] {
  if (!data || data.length === 0) return [];
  const startMs = data[0]?.timestamp ? new Date(data[0].timestamp).getTime() : 0;

  return data.map((d) => {
    let elapsedSec = d.step_elapsed_sec ?? 0;
    if (!hasElapsed && startMs > 0 && d.timestamp) {
      elapsedSec = Math.max(0, Math.floor((new Date(d.timestamp).getTime() - startMs) / 1000));
    }
    const cpu = normalizeStepCpu(d.step_cpu ?? 0, cores);
    return {
      elapsedSec,
      elapsedLabel: formatElapsed(elapsedSec),
      timeFormatted: d.timestamp ? formatClockTime(d.timestamp, logTimes) : `T+${elapsedSec}s`,
      cpu: Number(cpu.toFixed(1)),
      memory: Math.max(0, d.step_rss_bytes ?? 0),
      stepName: d.active_step_name || undefined,
      raw: d,
    };
  });
}

function VitalsHeader({
  title,
  description,
  latestSample,
  showLegend,
}: {
  title: string;
  description?: string;
  latestSample?: ProcessedDataPoint;
  showLegend: boolean;
}) {
  const legend = latestSample && [
    { label: 'CPU', value: `${latestSample.cpu.toFixed(1)}%`, dot: 'bg-blue-700' },
    { label: 'RSS', value: formatBytes(latestSample.memory), dot: 'bg-green-700' },
  ];
  return (
    <div className="mb-3 flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
      <h3 className="heading-14 truncate text-gray-1000">{title}</h3>
      {description && <p className="label-12 order-last w-full text-gray-900">{description}</p>}
      {showLegend && legend && (
        <div className="label-13 flex flex-wrap items-center gap-4 tabular-nums">
          {legend.map((item) => (
            <span key={item.label} className="inline-flex items-center gap-1.5">
              <span className={cn('h-2 w-2 rounded-full', item.dot)} aria-hidden="true" />
              <span className="text-gray-900">{item.label}</span>
              <span className="text-gray-1000">{item.value}</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

function VitalsPlot({
  chartData,
  hasElapsed,
  memDomain,
  memTicks,
  plotHeight,
}: {
  chartData: ProcessedDataPoint[];
  hasElapsed: boolean;
  memDomain: [number, number];
  memTicks: number[];
  plotHeight: number;
}) {
  if (chartData.length === 0) {
    return (
      <div style={{ minHeight: plotHeight }} className="label-14 flex w-full flex-1 select-none items-center justify-center text-center text-gray-900">
        No telemetry samples recorded
      </div>
    );
  }
  const tick = { fill: 'var(--ds-gray-900)', fontSize: 12 };
  const axis = { tick, tickLine: false, axisLine: false };
  const line = { type: 'monotone', strokeWidth: 1.5, dot: false, isAnimationActive: false } as const;
  return (
    <div style={{ height: plotHeight }} className="min-h-0 w-full flex-1">
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <LineChart data={chartData} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
          <CartesianGrid stroke="var(--ds-gray-400)" vertical={false} />
          <XAxis {...axis} dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'} minTickGap={50} />
          <YAxis {...axis} yAxisId="cpu" orientation="left" width={48} domain={[0, 100]} ticks={[0, 25, 50, 75, 100]} tickFormatter={(v: number) => `${Math.round(v)}%`} />
          <YAxis {...axis} yAxisId="mem" orientation="right" width={64} domain={memDomain} ticks={memTicks} tickFormatter={(v: number) => axisTickLabel(v === 0 ? '0 MB' : formatBytes(v, 0))} />
          <Tooltip content={<VitalsTooltip />} />
          <Line {...line} yAxisId="cpu" dataKey="cpu" name="CPU %" stroke="var(--ds-blue-700)" />
          <Line {...line} yAxisId="mem" dataKey="memory" name="RSS" stroke="var(--ds-green-700)" />
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
}

export function VitalsAreaChart({
  data, height = 260, className, title = 'CPU and memory', description,
  showLegend = true, showCard = true, cpuCores, logTimes = 'utc',
}: VitalsAreaChartProps) {
  const hasElapsed = useMemo(() => Boolean(data && data.some((d) => (d.step_elapsed_sec ?? 0) > 0)), [data]);
  const cores = useMemo(() => cpuCores ?? extractCpuCoreCount(null, data), [cpuCores, data]);
  const chartData = useMemo(() => buildVitalsPoints(data, hasElapsed, cores, logTimes), [data, hasElapsed, cores, logTimes]);
  const peakRss = useMemo(() => chartData.reduce((m, pt) => Math.max(m, pt.memory), 0), [chartData]);
  const memDomain = useMemo(() => computeRunMemoryDomain(peakRss), [peakRss]);
  const memTicks = useMemo(() => computeFourStepTicks(memDomain[1]), [memDomain]);
  const plotHeight = Math.max(180, height - 88);

  const content = (
    <div className="flex flex-1 flex-col min-h-0">
      <VitalsHeader title={title} description={description} latestSample={chartData[chartData.length - 1]} showLegend={showLegend} />
      <VitalsPlot chartData={chartData} hasElapsed={hasElapsed} memDomain={memDomain} memTicks={memTicks} plotHeight={plotHeight} />
    </div>
  );

  if (!showCard) return <div className={className}>{content}</div>;
  return (
    <div style={height >= 360 ? { minHeight: height } : undefined} className={cn('flex flex-col rounded-md border bg-background-100 px-4 py-3 md:p-4', className)}>
      {content}
    </div>
  );
}
