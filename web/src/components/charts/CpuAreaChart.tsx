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
import { Activity } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatClockTime } from '@/lib/format';
import { cn } from '@/lib/utils';
import { formatElapsed } from './VitalsAreaChart';

export interface CpuAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
}

interface ProcessedCpuPoint {
  elapsedSec: number;
  elapsedLabel: string;
  timeFormatted: string;
  cpu: number;
  load1m: number;
  raw: TelemetrySample;
}

function CpuTooltip({ active, payload }: { active?: boolean; payload?: Array<{ value: number; payload: ProcessedCpuPoint }> }) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <div className="rounded-actr bg-actr-muted border border-actr-border-strong p-3 text-[12px] leading-[16px] text-actr-fg space-y-1.5 min-w-[190px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-actr-border text-actr-muted-text text-[11px]">
        <span className="text-actr-heading font-medium flex items-center gap-1.5"><span className="w-2 h-2 rounded-full bg-actr-accent" />Host CPU</span>
        <span className="tabular-nums">{point.timeFormatted}</span>
      </div>
      <div className="flex items-center justify-between tabular-nums">
        <span className="text-actr-muted-text">Usage</span>
        <span className="font-semibold text-actr-heading">{point.cpu.toFixed(1)}%</span>
      </div>
      {point.load1m > 0 && (
        <div className="flex items-center justify-between text-[11px] text-actr-muted-text tabular-nums">
          <span>Load 1m</span>
          <span>{point.load1m.toFixed(2)}</span>
        </div>
      )}
    </div>
  );
}

function buildCpuPoints(data: TelemetrySample[] | undefined, hasElapsed: boolean): ProcessedCpuPoint[] {
  if (!data || data.length === 0) return [];
  const startMs = data[0]?.timestamp ? new Date(data[0].timestamp).getTime() : 0;
  return data.map((d) => {
    let elapsedSec = d.step_elapsed_sec ?? 0;
    if (!hasElapsed && startMs > 0 && d.timestamp) {
      elapsedSec = Math.max(0, Math.floor((new Date(d.timestamp).getTime() - startMs) / 1000));
    }
    const cpu = d.host_cpu > 0 ? d.host_cpu : (d.step_cpu ?? 0);
    return {
      elapsedSec,
      elapsedLabel: formatElapsed(elapsedSec),
      timeFormatted: d.timestamp ? formatClockTime(d.timestamp, 'local') : `T+${elapsedSec}s`,
      cpu: Number(cpu.toFixed(1)),
      load1m: d.host_load_1m || 0,
      raw: d,
    };
  });
}

function CpuPlot({ chartData, hasElapsed, gradientId, heightClass }: { chartData: ProcessedCpuPoint[]; hasElapsed: boolean; gradientId: string; heightClass: string }) {
  if (chartData.length === 0) {
    return (
      <div className={cn('w-full flex flex-col items-center justify-center text-center rounded-actr bg-actr-bg border border-actr-border select-none', heightClass)}>
        <p className="text-[13px] leading-[20px] text-actr-muted-text">No CPU samples recorded</p>
      </div>
    );
  }
  return (
    <div className={cn('w-full', heightClass)}>
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 8, right: 16, left: -12, bottom: 0 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="var(--actr-selection)" stopOpacity={0.9} />
              <stop offset="95%" stopColor="var(--actr-selection)" stopOpacity={0.15} />
            </linearGradient>
          </defs>
          <CartesianGrid stroke="var(--actr-border)" vertical={false} />
          <XAxis dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickLine={false} axisLine={{ stroke: 'var(--actr-border)' }} minTickGap={45} />
          <YAxis domain={[0, 100]} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => `${Math.round(v)}%`} tickLine={false} axisLine={false} width={44} />
          <Tooltip content={<CpuTooltip />} />
          <Area type="monotone" dataKey="cpu" name="CPU %" stroke="var(--actr-accent)" strokeWidth={1.5} fillOpacity={1} fill={`url(#${gradientId})`} isAnimationActive={false} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function CpuAreaChart({ data, height = 220, className, title = 'CPU over time', description, showCard = true }: CpuAreaChartProps) {
  const gradientId = `cpu-grad-${useId().replace(/:/g, '')}`;
  const heightClass = height <= 200 ? 'h-48' : height <= 240 ? 'h-56' : 'h-64';
  const hasElapsed = useMemo(() => Boolean(data && data.some((d) => (d.step_elapsed_sec ?? 0) > 0)), [data]);
  const chartData = useMemo(() => buildCpuPoints(data, hasElapsed), [data, hasElapsed]);
  const latestSample = chartData[chartData.length - 1];

  const content = (
    <>
      <div className="flex items-center justify-between gap-2 mb-3 min-w-0">
        <div className="min-w-0 pr-2">
          <div className="flex items-center gap-2">
            <Activity className="w-4 h-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
            <h3 className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">{title}</h3>
          </div>
          {description && <p className="text-[12px] leading-[16px] text-actr-muted-text truncate mt-0.5">{description}</p>}
        </div>
        {latestSample && <span className="text-[12px] leading-[16px] font-medium text-actr-heading tabular-nums">{latestSample.cpu.toFixed(1)}%</span>}
      </div>
      <CpuPlot chartData={chartData} hasElapsed={hasElapsed} gradientId={gradientId} heightClass={heightClass} />
    </>
  );

  if (!showCard) return <div className={className}>{content}</div>;
  return <div className={cn('rounded-actr bg-actr-surface border border-actr-border p-4 flex flex-col', className)}>{content}</div>;
}
