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
import { Activity } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatClockTime, type LogTimeMode } from '@/lib/format';
import { cn, formatBytes } from '@/lib/utils';
import {
  computeFourStepTicks,
  computeRunMemoryDomain,
  extractCpuCoreCount,
  normalizeStepCpu,
} from '@/views/run-detail/metrics';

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
import { axisTickLabel } from './axisTickLabel';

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

function VitalsTooltip({ active, payload }: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <div className="rounded-actr bg-actr-muted border border-actr-border-strong p-3 text-[12px] leading-[16px] text-actr-fg space-y-2 min-w-[200px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-actr-border">
        <span className="font-medium text-actr-heading truncate max-w-[130px]">{point.stepName || 'Run process'}</span>
        <span className="text-[11px] text-actr-muted-text tabular-nums">{point.elapsedLabel} · {point.timeFormatted}</span>
      </div>
      <div className="space-y-1.5 tabular-nums">
        <div className="flex items-center justify-between">
          <span className="flex items-center gap-1.5 text-actr-muted-text"><span className="w-2 h-2 rounded-full bg-actr-accent" />CPU</span>
          <span className="font-semibold text-actr-heading">{point.cpu.toFixed(1)}%</span>
        </div>
        <div className="flex items-center justify-between">
          <span className="flex items-center gap-1.5 text-actr-muted-text"><span className="w-2 h-2 rounded-full bg-actr-ok-solid" />RSS</span>
          <span className="font-semibold text-actr-heading">{formatBytes(point.memory)}</span>
        </div>
        {point.raw.step_working_set_bytes ? (
          <div className="flex items-center justify-between text-[11px] text-actr-muted-text pt-0.5">
            <span>Working set</span>
            <span>{formatBytes(point.raw.step_working_set_bytes)}</span>
          </div>
        ) : null}
      </div>
    </div>
  );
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
  return (
    <div className="space-y-1.5 mb-3">
      <div className="flex items-center gap-2 min-w-0">
        <Activity className="w-4 h-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
        <h3 className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">{title}</h3>
      </div>
      {description && <p className="text-[12px] leading-[16px] text-actr-muted-text">{description}</p>}
      {showLegend && latestSample && (
        <div className="flex flex-wrap items-center gap-4 text-[12px] leading-[16px] tabular-nums">
          <span className="inline-flex items-center gap-1.5">
            <span className="w-2 h-2 rounded-full bg-actr-accent" aria-hidden="true" />
            <span className="text-actr-muted-text">CPU:</span>
            <span className="font-medium text-actr-heading">{latestSample.cpu.toFixed(1)}%</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="w-2 h-2 rounded-full bg-actr-ok-solid" aria-hidden="true" />
            <span className="text-actr-muted-text">RSS:</span>
            <span className="font-medium text-actr-heading">{formatBytes(latestSample.memory)}</span>
          </span>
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
      <div style={{ minHeight: plotHeight }} className="flex-1 w-full flex flex-col items-center justify-center text-center rounded-actr border border-actr-border bg-actr-bg select-none">
        <p className="text-[13px] leading-[20px] text-actr-muted-text">No telemetry samples recorded</p>
      </div>
    );
  }
  return (
    <div style={{ height: plotHeight }} className="w-full flex-1 min-h-0">
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <LineChart data={chartData} margin={{ top: 16, right: 24, left: 0, bottom: 0 }}>
          <CartesianGrid stroke="var(--actr-border)" vertical={false} />
          <XAxis dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickLine={false} axisLine={{ stroke: 'var(--actr-border)' }} minTickGap={50} />
          <YAxis yAxisId="cpu" orientation="left" domain={[0, 100]} ticks={[0, 25, 50, 75, 100]} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => `${Math.round(v)}%`} tickLine={false} axisLine={false} />
          <YAxis yAxisId="mem" orientation="right" domain={memDomain} ticks={memTicks} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => axisTickLabel(formatBytes(v, 0))} tickLine={false} axisLine={false} />
          <Tooltip content={<VitalsTooltip />} />
          <Line yAxisId="cpu" type="monotone" dataKey="cpu" name="CPU %" stroke="var(--actr-accent)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
          <Line yAxisId="mem" type="monotone" dataKey="memory" name="RSS" stroke="var(--actr-ok-solid)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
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
    <div style={height >= 360 ? { minHeight: height } : undefined} className={cn('rounded-actr bg-actr-surface border border-actr-border p-4 flex flex-col', className)}>
      {content}
    </div>
  );
}
