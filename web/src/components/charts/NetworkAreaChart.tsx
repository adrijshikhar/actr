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
import { Network } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatClockTime } from '@/lib/format';
import { cn, formatRate } from '@/lib/utils';
import { formatElapsed } from './VitalsAreaChart';

export interface NetworkAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
}

interface ProcessedNetworkPoint {
  elapsedSec: number;
  elapsedLabel: string;
  timeFormatted: string;
  netRxRate: number;
  netTxRate: number;
  raw: TelemetrySample;
}

function NetworkTooltip({ active, payload }: { active?: boolean; payload?: Array<{ value: number; payload: ProcessedNetworkPoint }> }) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <div className="rounded-actr bg-actr-muted border border-actr-border-strong p-3 text-[12px] leading-[16px] text-actr-fg space-y-1.5 min-w-[200px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-actr-border text-actr-muted-text text-[11px]">
        <span className="text-actr-heading font-medium">Network</span>
        <span className="tabular-nums">{point.timeFormatted}</span>
      </div>
      <div className="flex items-center justify-between tabular-nums">
        <span className="flex items-center gap-1.5 text-actr-muted-text"><span className="w-2 h-2 rounded-full bg-actr-ok" />RX</span>
        <span className="font-semibold text-actr-heading">{formatRate(point.netRxRate)}</span>
      </div>
      <div className="flex items-center justify-between tabular-nums">
        <span className="flex items-center gap-1.5 text-actr-muted-text"><span className="w-2 h-2 rounded-full bg-actr-chart-net" />TX</span>
        <span className="font-semibold text-actr-heading">{formatRate(point.netTxRate)}</span>
      </div>
    </div>
  );
}

function buildNetworkPoints(data: TelemetrySample[] | undefined, hasElapsed: boolean): ProcessedNetworkPoint[] {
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
      netRxRate: d.net_rx_rate || 0,
      netTxRate: d.net_tx_rate || 0,
      raw: d,
    };
  });
}

function NetworkPlot({ chartData, hasElapsed, heightClass }: { chartData: ProcessedNetworkPoint[]; hasElapsed: boolean; heightClass: string }) {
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
        <LineChart data={chartData} margin={{ top: 8, right: 16, left: -8, bottom: 0 }}>
          <CartesianGrid stroke="var(--actr-border)" vertical={false} />
          <XAxis dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickLine={false} axisLine={{ stroke: 'var(--actr-border)' }} minTickGap={45} />
          <YAxis domain={[0, (max: number) => (max > 0 ? Math.ceil(max * 1.2) : 1024 * 1024)]} stroke="var(--actr-chart-axis)" tick={{ fill: 'var(--actr-chart-axis)', fontSize: 11 }} tickFormatter={(v: number) => formatRate(v, 0)} tickLine={false} axisLine={false} width={56} />
          <Tooltip content={<NetworkTooltip />} />
          <Line type="monotone" dataKey="netRxRate" name="RX" stroke="var(--actr-ok)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
          <Line type="monotone" dataKey="netTxRate" name="TX" stroke="var(--actr-chart-net)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
}

export function NetworkAreaChart({ data, height = 220, className, title = 'Network over time', description, showCard = true }: NetworkAreaChartProps) {
  const hasElapsed = useMemo(() => Boolean(data && data.some((d) => (d.step_elapsed_sec ?? 0) > 0)), [data]);
  const chartData = useMemo(() => buildNetworkPoints(data, hasElapsed), [data, hasElapsed]);
  const heightClass = height <= 200 ? 'h-48' : height <= 240 ? 'h-56' : 'h-64';

  const content = (
    <>
      <div className="flex items-center justify-between gap-2 mb-3 min-w-0">
        <div className="min-w-0 pr-2">
          <div className="flex items-center gap-2">
            <Network className="w-4 h-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
            <h3 className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">{title}</h3>
          </div>
          {description && <p className="text-[12px] leading-[16px] text-actr-muted-text truncate mt-0.5">{description}</p>}
        </div>
        <div className="flex items-center gap-3 text-[12px] leading-[16px] flex-shrink-0 text-actr-muted-text">
          <span className="inline-flex items-center gap-1.5"><span className="w-2 h-2 rounded-full bg-actr-ok" aria-hidden="true" />RX</span>
          <span className="inline-flex items-center gap-1.5"><span className="w-2 h-2 rounded-full bg-actr-chart-net" aria-hidden="true" />TX</span>
        </div>
      </div>
      <NetworkPlot chartData={chartData} hasElapsed={hasElapsed} heightClass={heightClass} />
    </>
  );

  if (!showCard) return <div className={className}>{content}</div>;
  return <div className={cn('rounded-actr bg-actr-surface border border-actr-border p-4 flex flex-col', className)}>{content}</div>;
}
