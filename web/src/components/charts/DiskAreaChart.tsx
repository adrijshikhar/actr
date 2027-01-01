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
import { HardDrive } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatClockTime } from '@/lib/format';
import { cn, formatBytes, formatRate } from '@/lib/utils';
import { formatElapsed } from './VitalsAreaChart';

export interface DiskAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
}

interface ProcessedDiskPoint {
  elapsedSec: number;
  elapsedLabel: string;
  timeFormatted: string;
  writeRate: number;
  usedBytes: number;
  raw: TelemetrySample;
}

function DiskTooltip({ active, payload }: { active?: boolean; payload?: Array<{ value: number; payload: ProcessedDiskPoint }> }) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <div className="rounded-actr bg-actr-muted border border-actr-border-strong p-3 text-[12px] leading-[16px] text-actr-fg space-y-1.5 min-w-[200px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-actr-border text-actr-muted-text text-[11px]">
        <span className="text-actr-heading font-medium flex items-center gap-1.5"><span className="w-2 h-2 rounded-full bg-actr-warn-solid" />Disk write</span>
        <span className="tabular-nums">{point.timeFormatted}</span>
      </div>
      <div className="flex items-center justify-between tabular-nums">
        <span className="text-actr-muted-text">Write rate</span>
        <span className="font-semibold text-actr-heading">{formatRate(point.writeRate)}</span>
      </div>
      {point.usedBytes > 0 && (
        <div className="flex items-center justify-between text-[11px] text-actr-muted-text tabular-nums">
          <span>Disk used</span>
          <span>{formatBytes(point.usedBytes)}</span>
        </div>
      )}
    </div>
  );
}

function buildDiskPoints(data: TelemetrySample[] | undefined, hasElapsed: boolean): ProcessedDiskPoint[] {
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
      writeRate: d.disk_write_rate || 0,
      usedBytes: d.disk_used_bytes || 0,
      raw: d,
    };
  });
}

function DiskPlot({ chartData, hasElapsed, gradientId, heightClass }: { chartData: ProcessedDiskPoint[]; hasElapsed: boolean; gradientId: string; heightClass: string }) {
  if (chartData.length === 0) {
    return (
      <div className={cn('w-full flex flex-col items-center justify-center text-center rounded-actr bg-actr-bg border border-actr-border select-none', heightClass)}>
        <p className="text-[13px] leading-[20px] text-actr-muted-text">Measured while a job runs</p>
      </div>
    );
  }
  return (
    <div className={cn('w-full', heightClass)}>
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 8, right: 16, left: -8, bottom: 0 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor="var(--actr-warn-bg)" stopOpacity={0.95} />
              <stop offset="95%" stopColor="var(--actr-warn-bg)" stopOpacity={0.2} />
            </linearGradient>
          </defs>
          <CartesianGrid stroke="var(--actr-border)" vertical={false} />
          <XAxis dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickLine={false} axisLine={{ stroke: 'var(--actr-border)' }} minTickGap={45} />
          <YAxis domain={[0, (max: number) => (max > 0 ? Math.ceil(max * 1.2) : 1024 * 1024)]} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => formatRate(v, 0)} tickLine={false} axisLine={false} width={56} />
          <Tooltip content={<DiskTooltip />} />
          <Area type="monotone" dataKey="writeRate" name="Disk write" stroke="var(--actr-warn-solid)" strokeWidth={1.5} fillOpacity={1} fill={`url(#${gradientId})`} isAnimationActive={false} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export function DiskAreaChart({ data, height = 220, className, title = 'Disk writes over time', description, showCard = true }: DiskAreaChartProps) {
  const gradientId = `disk-grad-${useId().replace(/:/g, '')}`;
  const heightClass = height <= 200 ? 'h-48' : height <= 240 ? 'h-56' : 'h-64';
  const hasElapsed = useMemo(() => Boolean(data && data.some((d) => (d.step_elapsed_sec ?? 0) > 0)), [data]);
  const chartData = useMemo(() => buildDiskPoints(data, hasElapsed), [data, hasElapsed]);
  const latestSample = chartData[chartData.length - 1];

  const content = (
    <>
      <div className="flex items-center justify-between gap-2 mb-3 min-w-0">
        <div className="min-w-0 pr-2">
          <div className="flex items-center gap-2">
            <HardDrive className="w-4 h-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
            <h3 className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">{title}</h3>
          </div>
          {description && <p className="text-[12px] leading-[16px] text-actr-muted-text truncate mt-0.5">{description}</p>}
        </div>
        {latestSample && <span className="text-[12px] leading-[16px] font-medium text-actr-heading tabular-nums">{formatRate(latestSample.writeRate)}</span>}
      </div>
      <DiskPlot chartData={chartData} hasElapsed={hasElapsed} gradientId={gradientId} heightClass={heightClass} />
    </>
  );

  if (!showCard) return <div className={className}>{content}</div>;
  return <div className={cn('rounded-actr bg-actr-surface border border-actr-border p-4 flex flex-col', className)}>{content}</div>;
}
