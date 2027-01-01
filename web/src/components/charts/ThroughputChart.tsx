import { useMemo } from 'react';
import {
  ResponsiveContainer,
  ComposedChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
} from 'recharts';
import { HardDrive } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatClockTime, type LogTimeMode } from '@/lib/format';
import { cn, formatRate } from '@/lib/utils';
import { formatElapsed } from './VitalsAreaChart';
import { axisTickLabel } from './axisTickLabel';

export interface ThroughputChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showLegend?: boolean;
  showCard?: boolean;
  logTimes?: LogTimeMode;
}

interface ProcessedThroughputPoint {
  elapsedSec: number;
  elapsedLabel: string;
  timeFormatted: string;
  diskWriteRate: number;
  netRxRate: number;
  netTxRate: number;
  stepName?: string;
  raw: TelemetrySample;
}

function ThroughputTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: Array<{ value: number; payload: ProcessedThroughputPoint }>;
}) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <div className="rounded-actr bg-actr-muted border border-actr-border-strong p-3 text-[12px] leading-[16px] text-actr-fg space-y-2 min-w-[210px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-actr-border">
        <span className="font-medium text-actr-heading truncate max-w-[130px]">{point.stepName || 'Host computer'}</span>
        <span className="text-[11px] text-actr-muted-text tabular-nums">{point.elapsedLabel} · {point.timeFormatted}</span>
      </div>
      <div className="space-y-1.5 tabular-nums">
        <div className="flex items-center justify-between">
          <span className="flex items-center gap-1.5 text-actr-muted-text"><span className="w-2 h-2 rounded-full bg-actr-warn-solid" />Disk</span>
          <span className="font-semibold text-actr-heading">{formatRate(point.diskWriteRate)}</span>
        </div>
        <div className="flex items-center justify-between">
          <span className="flex items-center gap-1.5 text-actr-muted-text"><span className="w-2 h-2 rounded-full bg-actr-ok" />RX</span>
          <span className="font-semibold text-actr-heading">{formatRate(point.netRxRate)}</span>
        </div>
        <div className="flex items-center justify-between">
          <span className="flex items-center gap-1.5 text-actr-muted-text"><span className="w-2 h-2 rounded-full bg-actr-chart-net" />TX</span>
          <span className="font-semibold text-actr-heading">{formatRate(point.netTxRate)}</span>
        </div>
      </div>
    </div>
  );
}

function buildThroughputPoints(
  data: TelemetrySample[] | undefined,
  hasElapsed: boolean,
  logTimes: LogTimeMode
): ProcessedThroughputPoint[] {
  if (!data || data.length === 0) return [];
  const startMs = data[0]?.timestamp ? new Date(data[0].timestamp).getTime() : 0;

  return data.map((d) => {
    let elapsedSec = d.step_elapsed_sec ?? 0;
    if (!hasElapsed && startMs > 0 && d.timestamp) {
      elapsedSec = Math.max(0, Math.floor((new Date(d.timestamp).getTime() - startMs) / 1000));
    }
    return {
      elapsedSec,
      elapsedLabel: formatElapsed(elapsedSec),
      timeFormatted: d.timestamp ? formatClockTime(d.timestamp, logTimes) : `T+${elapsedSec}s`,
      diskWriteRate: d.disk_write_rate || 0,
      netRxRate: d.net_rx_rate || 0,
      netTxRate: d.net_tx_rate || 0,
      stepName: d.active_step_name || undefined,
      raw: d,
    };
  });
}

function ThroughputHeader({
  title,
  description,
  latestSample,
  showLegend,
}: {
  title: string;
  description?: string;
  latestSample?: ProcessedThroughputPoint;
  showLegend: boolean;
}) {
  return (
    <div className="space-y-1.5 mb-3">
      <div className="flex items-center gap-2 min-w-0">
        <HardDrive className="w-4 h-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
        <h3 className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">{title}</h3>
      </div>
      {description && <p className="text-[12px] leading-[16px] text-actr-muted-text">{description}</p>}
      {showLegend && latestSample && (
        <div className="flex flex-wrap items-center gap-4 text-[12px] leading-[16px] tabular-nums">
          <span className="inline-flex items-center gap-1.5">
            <span className="w-2 h-2 rounded-full bg-actr-warn-solid" aria-hidden="true" />
            <span className="text-actr-muted-text">Disk:</span>
            <span className="font-medium text-actr-heading">{formatRate(latestSample.diskWriteRate)}</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="w-2 h-2 rounded-full bg-actr-ok" aria-hidden="true" />
            <span className="text-actr-muted-text">RX:</span>
            <span className="font-medium text-actr-heading">{formatRate(latestSample.netRxRate)}</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="w-2 h-2 rounded-full bg-actr-chart-net" aria-hidden="true" />
            <span className="text-actr-muted-text">TX:</span>
            <span className="font-medium text-actr-heading">{formatRate(latestSample.netTxRate)}</span>
          </span>
        </div>
      )}
    </div>
  );
}

function ThroughputPlot({
  chartData,
  hasElapsed,
  plotHeight,
}: {
  chartData: ProcessedThroughputPoint[];
  hasElapsed: boolean;
  plotHeight: number;
}) {
  if (chartData.length === 0) {
    return (
      <div style={{ minHeight: plotHeight }} className="flex-1 w-full flex flex-col items-center justify-center text-center rounded-actr border border-actr-border bg-actr-bg select-none">
        <p className="text-[13px] leading-[20px] text-actr-muted-text">No throughput data recorded</p>
      </div>
    );
  }
  const padDomain = (max: number) => (max > 0 ? Math.ceil(max * 1.15) : 1024 * 1024);
  return (
    <div style={{ height: plotHeight }} className="w-full flex-1 min-h-0">
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <ComposedChart data={chartData} margin={{ top: 16, right: 24, left: 0, bottom: 0 }}>
          <CartesianGrid stroke="var(--actr-border)" vertical={false} />
          <XAxis dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickLine={false} axisLine={{ stroke: 'var(--actr-border)' }} minTickGap={50} />
          <YAxis yAxisId="disk" orientation="left" domain={[0, padDomain]} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => axisTickLabel(formatRate(v, 0))} tickLine={false} axisLine={false} />
          <YAxis yAxisId="net" orientation="right" domain={[0, padDomain]} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => axisTickLabel(formatRate(v, 0))} tickLine={false} axisLine={false} />
          <Tooltip content={<ThroughputTooltip />} />
          <Line yAxisId="disk" type="stepAfter" dataKey="diskWriteRate" name="Disk" stroke="var(--actr-warn-solid)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
          <Line yAxisId="net" type="stepAfter" dataKey="netRxRate" name="RX" stroke="var(--actr-ok)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
          <Line yAxisId="net" type="stepAfter" dataKey="netTxRate" name="TX" stroke="var(--actr-chart-net)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  );
}

export function ThroughputChart({
  data, height = 260, className, title = 'Disk and network', description,
  showLegend = true, showCard = true, logTimes = 'utc',
}: ThroughputChartProps) {
  const hasElapsed = useMemo(() => Boolean(data && data.some((d) => (d.step_elapsed_sec ?? 0) > 0)), [data]);
  const chartData = useMemo(() => buildThroughputPoints(data, hasElapsed, logTimes), [data, hasElapsed, logTimes]);
  const plotHeight = Math.max(180, height - 88);

  const content = (
    <div className="flex flex-1 flex-col min-h-0">
      <ThroughputHeader title={title} description={description} latestSample={chartData[chartData.length - 1]} showLegend={showLegend} />
      <ThroughputPlot chartData={chartData} hasElapsed={hasElapsed} plotHeight={plotHeight} />
    </div>
  );

  if (!showCard) return <div className={className}>{content}</div>;
  return (
    <div style={height >= 360 ? { minHeight: height } : undefined} className={cn('rounded-actr bg-actr-surface border border-actr-border p-4 flex flex-col', className)}>
      {content}
    </div>
  );
}
