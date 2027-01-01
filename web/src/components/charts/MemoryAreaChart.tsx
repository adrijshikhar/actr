import { useMemo, useId, useCallback } from 'react';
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
import { formatBytes } from '@/lib/utils';
import { useTheme, readThemeColors } from '@/lib/theme';
import { useTelemetrySeries, type BaseTelemetryPoint } from '@/hooks/useTelemetrySeries';
import {
  TelemetryChartCard,
  ChartTooltipBox,
  type TelemetrySourceMode,
} from './TelemetryChartCard';

export interface MemoryAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  totalMemoryBytes?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
  dataSource?: TelemetrySourceMode;
  unavailableReason?: string | null;
}

interface ProcessedMemoryPoint extends BaseTelemetryPoint {
  memory: number;
  total: number;
}

interface CustomTooltipProps {
  active?: boolean;
  payload?: Array<{
    value: number;
    payload: ProcessedMemoryPoint;
  }>;
}

function MemoryTooltip({ active, payload }: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  const percent = point.total > 0 ? Math.round((point.memory / point.total) * 100) : 0;
  const free = Math.max(point.total - point.memory, 0);

  return (
    <ChartTooltipBox className="min-w-[210px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-border text-muted-foreground text-[10px]">
        <span className="text-foreground font-semibold flex items-center gap-1.5">
          <span className="w-1.5 h-1.5 rounded-full bg-chart-mem" />
          Host RAM (RSS)
        </span>
        <span>{point.timeFormatted}</span>
      </div>
      <div className="flex items-center justify-between text-xs">
        <span className="text-foreground-secondary">Used (RSS)</span>
        <span className="font-semibold text-foreground">{formatBytes(point.memory)}</span>
      </div>
      {point.total > 0 && (
        <>
          <div className="flex items-center justify-between text-[11px] text-muted-foreground">
            <span>Utilization</span>
            <span>{percent}%</span>
          </div>
          <div className="flex items-center justify-between text-[11px] text-muted-foreground">
            <span>Available</span>
            <span>{formatBytes(free)}</span>
          </div>
        </>
      )}
    </ChartTooltipBox>
  );
}

export function MemoryAreaChart({
  data,
  height = 220,
  totalMemoryBytes,
  className,
  title = 'Memory Allocation',
  description = 'Physical memory resident set size and host allocation',
  showCard = true,
  dataSource,
  unavailableReason,
}: MemoryAreaChartProps) {
  const reactId = useId().replace(/:/g, '');
  const gradientId = `mem-grad-${reactId}`;
  const { resolvedTheme } = useTheme();
  const colors = useMemo(() => readThemeColors(), [resolvedTheme]);

  const totalMem = useMemo(() => {
    if (totalMemoryBytes && totalMemoryBytes > 0) return totalMemoryBytes;
    const fromSample = data?.find((d) => (d.host_mem_total ?? 0) > 0)?.host_mem_total;
    return fromSample && fromSample > 0 ? fromSample : undefined;
  }, [data, totalMemoryBytes]);

  const mapSample = useCallback(
    (d: TelemetrySample, base: BaseTelemetryPoint): ProcessedMemoryPoint => ({
      ...base,
      memory: d.host_mem_used > 0 ? d.host_mem_used : (d.step_rss_bytes ?? 0),
      total: d.host_mem_total > 0 ? d.host_mem_total : (totalMem ?? 0),
    }),
    [totalMem]
  );

  const { points: chartData, hasElapsed } = useTelemetrySeries(data, mapSample);
  const latestSample = chartData[chartData.length - 1];
  const percentUsed =
    latestSample && latestSample.total > 0
      ? Math.round((latestSample.memory / latestSample.total) * 100)
      : 0;

  return (
    <TelemetryChartCard
      title={title}
      description={description}
      icon={<HardDrive className="w-3.5 h-3.5 text-chart-mem flex-shrink-0" />}
      dataSource={dataSource}
      unavailableReason={unavailableReason}
      isEmpty={chartData.length === 0}
      emptyIcon={<HardDrive className="w-6 h-6 text-muted-foreground mb-2 opacity-60" />}
      emptyTitle="No memory samples recorded"
      emptyDescription="Metrics stream every second via SSE"
      height={height}
      showCard={showCard}
      className={className}
      headerRight={
        latestSample ? (
          <>
            <span className="inline-flex items-center gap-1 whitespace-nowrap">
              <span className="w-1.5 h-1.5 rounded-full bg-chart-mem animate-pulse flex-shrink-0" />
              <span className="text-muted-foreground">Used:</span>
              <span className="text-foreground font-medium">
                {formatBytes(latestSample.memory)}
              </span>
            </span>
            {latestSample.total > 0 && (
              <span className="text-muted-foreground text-[10px] hidden sm:inline whitespace-nowrap">
                ({percentUsed}%)
              </span>
            )}
          </>
        ) : null
      }
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 8, right: 24, left: 0, bottom: 0 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={colors.chartMem} stopOpacity={0.32} />
              <stop offset="95%" stopColor={colors.chartMem} stopOpacity={0.0} />
            </linearGradient>
          </defs>

          <CartesianGrid stroke={colors.border} strokeDasharray="3 3" vertical={false} />

          <XAxis
            dataKey={hasElapsed ? 'elapsedLabel' : 'timeFormatted'}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickLine={false}
            axisLine={{ stroke: colors.border }}
            minTickGap={45}
          />

          <YAxis
            domain={totalMem ? [0, totalMem] : [0, 'auto']}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickFormatter={(v: number) => formatBytes(v, 0)}
            tickLine={false}
            axisLine={{ stroke: colors.border }}
            width={45}
          />

          <Tooltip content={<MemoryTooltip />} />

          <Area
            type="monotone"
            dataKey="memory"
            name="Memory"
            stroke={colors.chartMem}
            strokeWidth={1.75}
            fillOpacity={1}
            fill={`url(#${gradientId})`}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </TelemetryChartCard>
  );
}
