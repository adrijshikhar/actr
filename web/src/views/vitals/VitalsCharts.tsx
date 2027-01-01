import { useMemo } from 'react';
import {
  Area,
  AreaChart,
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { Cpu, HardDrive, MemoryStick, Network } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatBytes, formatClockTime, formatRate } from '@/lib/format';
import { ChartCard } from '@/components/ui/card';
import { axisTickLabel } from '@/components/charts/axisTickLabel';

export interface VitalsChartsProps {
  samples: TelemetrySample[];
  totalMemoryBytes?: number;
  hasActiveJob: boolean;
  isUnauthorized: boolean;
}

interface VitalsChartPoint {
  timeLabel: string;
  cpu?: number;
  memory: number;
  diskWriteRate?: number;
  netRxRate?: number;
  netTxRate?: number;
}

const AXIS_TICK_STYLE = {
  fill: 'var(--actr-chart-axis)',
  fontSize: 11,
  fontFamily: 'Geist, sans-serif',
  whiteSpace: 'nowrap' as const,
};

function ChartTooltipBox({
  title,
  rows,
}: {
  title: string;
  rows: Array<{ label: string; value: string; dotClass?: string }>;
}) {
  return (
    <div className="min-w-[164px] space-y-1 rounded-actr border border-actr-border-strong bg-actr-muted px-2.5 py-1.5 text-[12px] leading-[16px] text-actr-fg">
      <div className="font-sans tabular-nums text-[11px] text-actr-muted-text">{title}</div>
      {rows.map((row) => (
        <div key={row.label} className="flex items-center justify-between gap-4 tabular-nums">
          <span className="inline-flex items-center gap-1.5 text-actr-muted-text">
            {row.dotClass && <span className={`h-2 w-2 rounded-full ${row.dotClass}`} />}
            <span>{row.label}</span>
          </span>
          <span className="font-medium text-actr-heading">{row.value}</span>
        </div>
      ))}
    </div>
  );
}

function CpuChartTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: Array<{ payload: VitalsChartPoint }>;
}) {
  const pt = active && payload?.[0]?.payload;
  if (!pt) return null;
  return <ChartTooltipBox title={pt.timeLabel} rows={[{ label: 'CPU', value: pt.cpu == null ? '—' : `${pt.cpu.toFixed(1)}%` }]} />;
}

function MemoryChartTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: Array<{ payload: VitalsChartPoint }>;
}) {
  const pt = active && payload?.[0]?.payload;
  if (!pt) return null;
  return <ChartTooltipBox title={pt.timeLabel} rows={[{ label: 'Memory', value: formatBytes(pt.memory) }]} />;
}

function DiskChartTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: Array<{ payload: VitalsChartPoint }>;
}) {
  const pt = active && payload?.[0]?.payload;
  if (!pt) return null;
  return (
    <ChartTooltipBox
      title={pt.timeLabel}
      rows={[{ label: 'Disk write', value: pt.diskWriteRate == null ? '—' : formatRate(pt.diskWriteRate, 1) }]}
    />
  );
}

function NetworkChartTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: Array<{ payload: VitalsChartPoint }>;
}) {
  const pt = active && payload?.[0]?.payload;
  if (!pt) return null;
  return (
    <ChartTooltipBox
      title={pt.timeLabel}
      rows={[
        { label: 'RX', value: pt.netRxRate == null ? '—' : formatRate(pt.netRxRate, 1), dotClass: 'bg-actr-ok' },
        { label: 'TX', value: pt.netTxRate == null ? '—' : formatRate(pt.netTxRate, 1), dotClass: 'bg-actr-chart-net' },
      ]}
    />
  );
}

function CpuOverTimeChart({ points, emptyText }: { points: VitalsChartPoint[]; emptyText?: string }) {
  return (
    <ChartCard
      title="CPU over time"
      icon={<Cpu className="h-4 w-4" aria-hidden="true" />}
      empty={Boolean(emptyText)}
      emptyText={emptyText}
      className="min-h-[276px]"
    >
      <div className="h-[214px] w-full">
        <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
          <AreaChart data={points} margin={{ top: 16, right: 28, left: 0, bottom: 0 }}>
            <CartesianGrid stroke="var(--actr-border)" vertical={false} />
            <XAxis
              dataKey="timeLabel"
              tick={AXIS_TICK_STYLE}
              tickLine={false}
              axisLine={{ stroke: 'var(--actr-border)' }}
              minTickGap={45}
            />
            <YAxis
              domain={[0, 100]}
              tick={AXIS_TICK_STYLE}
              tickFormatter={(v: number) => `${Math.round(v)}%`}
              tickLine={false}
              axisLine={{ stroke: 'var(--actr-border)' }}
              width={40}
            />
            <Tooltip content={<CpuChartTooltip />} />
            <Area
              type="monotone"
              dataKey="cpu"
              stroke="var(--actr-accent)"
              strokeWidth={1.5}
              fill="var(--actr-selection)"
              fillOpacity={1}
              isAnimationActive={false}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </ChartCard>
  );
}

const TIME_X_AXIS_PROPS = {
  dataKey: 'timeLabel',
  tick: AXIS_TICK_STYLE,
  tickLine: false,
  axisLine: { stroke: 'var(--actr-border)' },
  minTickGap: 45,
} as const;

function MemoryOverTimeChart({
  points,
  memTotal,
  emptyText,
}: {
  points: VitalsChartPoint[];
  memTotal?: number;
  emptyText?: string;
}) {
  return (
    <ChartCard
      title="Memory over time"
      icon={<MemoryStick className="h-4 w-4" aria-hidden="true" />}
      empty={Boolean(emptyText)}
      emptyText={emptyText}
      className="min-h-[276px]"
    >
      <div className="h-[214px] w-full">
        <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
          <AreaChart data={points} margin={{ top: 16, right: 28, left: 0, bottom: 0 }}>
            <CartesianGrid stroke="var(--actr-border)" vertical={false} />
            <XAxis {...TIME_X_AXIS_PROPS} />
            <YAxis
              domain={memTotal && memTotal > 0 ? [0, memTotal] : [0, 'auto']}
              tick={AXIS_TICK_STYLE}
              tickFormatter={(v: number) => axisTickLabel(formatBytes(v, 0))}
              tickLine={false}
              axisLine={{ stroke: 'var(--actr-border)' }}
              width={48}
            />
            <Tooltip content={<MemoryChartTooltip />} />
            <Area
              type="monotone"
              dataKey="memory"
              stroke="var(--actr-ok-solid)"
              strokeWidth={1.5}
              fill="var(--actr-ok-bg)"
              fillOpacity={1}
              isAnimationActive={false}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </ChartCard>
  );
}

function DiskOverTimeChart({ points, emptyText }: { points: VitalsChartPoint[]; emptyText?: string }) {
  return (
    <ChartCard
      title="Disk writes over time"
      icon={<HardDrive className="h-4 w-4" aria-hidden="true" />}
      empty={Boolean(emptyText)}
      emptyText={emptyText}
      className="min-h-[276px]"
    >
      <div className="h-[214px] w-full">
        <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
          <AreaChart data={points} margin={{ top: 16, right: 28, left: 0, bottom: 0 }}>
            <CartesianGrid stroke="var(--actr-border)" vertical={false} />
            <XAxis
              dataKey="timeLabel"
              tick={AXIS_TICK_STYLE}
              tickLine={false}
              axisLine={{ stroke: 'var(--actr-border)' }}
              minTickGap={45}
            />
            <YAxis
              domain={[0, (max: number) => (max > 0 ? Math.ceil(max * 1.2) : 1024 * 1024)]}
              tick={AXIS_TICK_STYLE}
              tickFormatter={(v: number) => axisTickLabel(formatRate(v, 0))}
              tickLine={false}
              axisLine={{ stroke: 'var(--actr-border)' }}
              width={54}
            />
            <Tooltip content={<DiskChartTooltip />} />
            <Area
              type="monotone"
              dataKey="diskWriteRate"
              stroke="var(--actr-warn-solid)"
              strokeWidth={1.5}
              fill="var(--actr-warn-bg)"
              fillOpacity={1}
              isAnimationActive={false}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </ChartCard>
  );
}

function NetworkLegend() {
  return (
    <div className="flex items-center gap-3 text-[11px] leading-[15px] text-actr-muted-text">
      <span className="inline-flex items-center gap-1.5">
        <span className="h-2 w-2 rounded-full bg-actr-ok" aria-hidden="true" />
        <span>RX</span>
      </span>
      <span className="inline-flex items-center gap-1.5">
        <span className="h-2 w-2 rounded-full bg-actr-chart-net" aria-hidden="true" />
        <span>TX</span>
      </span>
    </div>
  );
}

function NetworkOverTimeChart({ points, emptyText }: { points: VitalsChartPoint[]; emptyText?: string }) {
  return (
    <ChartCard
      title="Network over time"
      icon={<Network className="h-4 w-4" aria-hidden="true" />}
      headerRight={emptyText ? undefined : <NetworkLegend />}
      empty={Boolean(emptyText)}
      emptyText={emptyText}
      className="min-h-[276px]"
    >
      <div className="h-[214px] w-full">
        <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
          <ComposedChart data={points} margin={{ top: 16, right: 28, left: 0, bottom: 0 }}>
            <CartesianGrid stroke="var(--actr-border)" vertical={false} />
            <XAxis {...TIME_X_AXIS_PROPS} />
            <YAxis
              domain={[0, (max: number) => (max > 0 ? Math.ceil(max * 1.2) : 1024 * 1024)]}
              tick={AXIS_TICK_STYLE}
              tickFormatter={(v: number) => axisTickLabel(formatRate(v, 0))}
              tickLine={false}
              axisLine={{ stroke: 'var(--actr-border)' }}
              width={54}
            />
            <Tooltip content={<NetworkChartTooltip />} />
            <Line type="monotone" dataKey="netRxRate" name="RX" stroke="var(--actr-ok)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
            <Line type="monotone" dataKey="netTxRate" name="TX" stroke="var(--actr-chart-net)" strokeWidth={1.5} dot={false} isAnimationActive={false} />
          </ComposedChart>
        </ResponsiveContainer>
      </div>
    </ChartCard>
  );
}

export function VitalsCharts({
  samples,
  totalMemoryBytes,
  hasActiveJob,
  isUnauthorized,
}: VitalsChartsProps) {
  const points = useMemo<VitalsChartPoint[]>(
    () =>
      samples.map((s) => ({
        timeLabel: formatClockTime(s.timestamp, 'local'),
        cpu: s.host_cpu,
        memory: s.host_mem_used,
        diskWriteRate: s.disk_write_rate,
        netRxRate: s.net_rx_rate,
        netTxRate: s.net_tx_rate,
      })),
    [samples]
  );

  const memTotal = useMemo(() => {
    if (totalMemoryBytes && totalMemoryBytes > 0) return totalMemoryBytes;
    return samples.find((s) => s.host_mem_total > 0)?.host_mem_total;
  }, [samples, totalMemoryBytes]);

  const hostEmpty = isUnauthorized ? '—' : points.length === 0 ? 'Waiting for samples' : undefined;
  const jobEmpty =
    isUnauthorized ? '—' : !hasActiveJob
      ? 'Measured while a job runs'
      : points.length === 0
        ? 'Waiting for samples'
        : undefined;

  return (
    <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
      <CpuOverTimeChart points={points} emptyText={hostEmpty} />
      <MemoryOverTimeChart points={points} memTotal={memTotal} emptyText={hostEmpty} />
      <DiskOverTimeChart points={points} emptyText={jobEmpty} />
      <NetworkOverTimeChart points={points} emptyText={jobEmpty} />
    </div>
  );
}
