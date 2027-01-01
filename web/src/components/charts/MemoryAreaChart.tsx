import { useMemo, useId } from 'react';
import {
  ResponsiveContainer,
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
} from 'recharts';
import { MemoryStick } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatClockTime } from '@/lib/format';
import { cn, formatBytes } from '@/lib/utils';
import { formatElapsed } from './VitalsAreaChart';

export interface MemoryAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  totalMemoryBytes?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
}

interface ProcessedMemoryPoint {
  elapsedSec: number;
  elapsedLabel: string;
  timeFormatted: string;
  memory: number;
  total: number;
  raw: TelemetrySample;
}

function MemoryTooltip({ active, payload }: { active?: boolean; payload?: Array<{ value: number; payload: ProcessedMemoryPoint }> }) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;
  const percent = point.total > 0 ? Math.round((point.memory / point.total) * 100) : 0;
  const free = Math.max(point.total - point.memory, 0);

  return (
    <div className="rounded-actr bg-actr-muted border border-actr-border-strong p-3 text-[12px] leading-[16px] text-actr-fg space-y-1.5 min-w-[200px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-actr-border text-actr-muted-text text-[11px]">
        <span className="text-actr-heading font-medium flex items-center gap-1.5"><span className="w-2 h-2 rounded-full bg-actr-ok-solid" />Host memory</span>
        <span className="tabular-nums">{point.timeFormatted}</span>
      </div>
      <div className="flex items-center justify-between tabular-nums">
        <span className="text-actr-muted-text">In use</span>
        <span className="font-semibold text-actr-heading">{formatBytes(point.memory)}</span>
      </div>
      {point.total > 0 && (
        <>
          <div className="flex items-center justify-between text-[11px] text-actr-muted-text tabular-nums"><span>Used</span><span>{percent}%</span></div>
          <div className="flex items-center justify-between text-[11px] text-actr-muted-text tabular-nums"><span>Free</span><span>{formatBytes(free)}</span></div>
        </>
      )}
    </div>
  );
}

function buildMemoryPoints(data: TelemetrySample[] | undefined, hasElapsed: boolean, totalMem: number | undefined): ProcessedMemoryPoint[] {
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
      timeFormatted: d.timestamp ? formatClockTime(d.timestamp, 'local') : `T+${elapsedSec}s`,
      memory: d.host_mem_used > 0 ? d.host_mem_used : (d.step_rss_bytes ?? 0),
      total: d.host_mem_total > 0 ? d.host_mem_total : (totalMem ?? 0),
      raw: d,
    };
  });
}

function MemoryPlot({ chartData, hasElapsed, gradientId, heightClass, totalMem }: { chartData: ProcessedMemoryPoint[]; hasElapsed: boolean; gradientId: string; heightClass: string; totalMem?: number }) {
  if (chartData.length === 0) {
    return (
      <div className={cn('w-full flex flex-col items-center justify-center text-center rounded-actr bg-actr-bg border border-actr-border select-none', heightClass)}>
        <p className="text-[13px] leading-[20px] text-actr-muted-text">No memory samples recorded</p>
      </div>
    );
  }
  return (
    <div className={cn('w-full', heightClass)}>
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 8, right: 16, left: -8, bottom: 0 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="var(--actr-ok-bg)" stopOpacity={0.95} />
              <stop offset="95%" stopColor="var(--actr-ok-bg)" stopOpacity={0.2} />
            </linearGradient>
          </defs>
          <CartesianGrid stroke="var(--actr-border)" vertical={false} />
          <XAxis dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickLine={false} axisLine={{ stroke: 'var(--actr-border)' }} minTickGap={45} />
          <YAxis domain={totalMem ? [0, totalMem] : [0, 'auto']} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => formatBytes(v, 0)} tickLine={false} axisLine={false} width={52} />
          <Tooltip content={<MemoryTooltip />} />
          <Area type="monotone" dataKey="memory" name="Memory" stroke="var(--actr-ok-solid)" strokeWidth={1.5} fillOpacity={1} fill={`url(#${gradientId})`} isAnimationActive={false} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function MemoryAreaChart({ data, height = 220, totalMemoryBytes, className, title = 'Memory over time', description, showCard = true }: MemoryAreaChartProps) {
  const gradientId = `mem-grad-${useId().replace(/:/g, '')}`;
  const heightClass = height <= 200 ? 'h-48' : height <= 240 ? 'h-56' : 'h-64';
  const hasElapsed = useMemo(() => Boolean(data && data.some((d) => (d.step_elapsed_sec ?? 0) > 0)), [data]);
  const totalMem = useMemo(() => {
    if (totalMemoryBytes && totalMemoryBytes > 0) return totalMemoryBytes;
    const fromSample = data?.find((d) => (d.host_mem_total ?? 0) > 0)?.host_mem_total;
    return fromSample && fromSample > 0 ? fromSample : undefined;
  }, [data, totalMemoryBytes]);
  const chartData = useMemo(() => buildMemoryPoints(data, hasElapsed, totalMem), [data, hasElapsed, totalMem]);
  const latestSample = chartData[chartData.length - 1];

  const content = (
    <>
      <div className="flex items-center justify-between gap-2 mb-3 min-w-0">
        <div className="min-w-0 pr-2">
          <div className="flex items-center gap-2">
            <MemoryStick className="w-4 h-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
            <h3 className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">{title}</h3>
          </div>
          {description && <p className="text-[12px] leading-[16px] text-actr-muted-text truncate mt-0.5">{description}</p>}
        </div>
        {latestSample && <span className="text-[12px] leading-[16px] font-medium text-actr-heading tabular-nums">{formatBytes(latestSample.memory)}</span>}
      </div>
      <MemoryPlot chartData={chartData} hasElapsed={hasElapsed} gradientId={gradientId} heightClass={heightClass} totalMem={totalMem} />
    </>
  );

  if (!showCard) return <div className={className}>{content}</div>;
  return <div className={cn('rounded-actr bg-actr-surface border border-actr-border p-4 flex flex-col', className)}>{content}</div>;
}
