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
import { formatBytes, formatRate } from '@/lib/utils';
import { useTheme, readThemeColors } from '@/lib/theme';
import { useTelemetrySeries, type BaseTelemetryPoint } from '@/hooks/useTelemetrySeries';
import {
  TelemetryChartCard,
  ChartTooltipBox,
  type TelemetrySourceMode,
} from './TelemetryChartCard';

export interface DiskAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
  dataSource?: TelemetrySourceMode;
  unavailableReason?: string | null;
}

interface ProcessedDiskPoint extends BaseTelemetryPoint {
  writeRate: number;
  usedBytes: number;
}

interface CustomTooltipProps {
  active?: boolean;
  payload?: Array<{
    value: number;
    payload: ProcessedDiskPoint;
  }>;
}

function DiskTooltip({ active, payload }: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <ChartTooltipBox className="min-w-[200px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-border text-muted-foreground text-[10px]">
        <span className="text-foreground font-semibold flex items-center gap-1.5">
          <span className="w-1.5 h-1.5 rounded-full bg-chart-disk" />
          Disk I/O
        </span>
        <span>{point.timeFormatted}</span>
      </div>
      <div className="flex items-center justify-between text-xs">
        <span className="text-foreground-secondary">Write Rate</span>
        <span className="font-semibold text-foreground">{formatRate(point.writeRate)}</span>
      </div>
      {point.usedBytes > 0 && (
        <div className="flex items-center justify-between text-[11px] text-muted-foreground">
          <span>Storage Used</span>
          <span>{formatBytes(point.usedBytes)}</span>
        </div>
      )}
    </ChartTooltipBox>
  );
}

export function DiskAreaChart({
  data,
  height = 220,
  className,
  title = 'Disk Write Activity',
  description = 'Storage controller commit rate over time',
  showCard = true,
  dataSource,
  unavailableReason,
}: DiskAreaChartProps) {
  const reactId = useId().replace(/:/g, '');
  const gradientId = `disk-grad-${reactId}`;
  const { resolvedTheme } = useTheme();
  const colors = useMemo(() => readThemeColors(), [resolvedTheme]);

  const mapSample = useCallback(
    (d: TelemetrySample, base: BaseTelemetryPoint): ProcessedDiskPoint => ({
      ...base,
      writeRate: d.disk_write_rate || 0,
      usedBytes: d.disk_used_bytes || 0,
    }),
    []
  );

  const { points: chartData, hasElapsed } = useTelemetrySeries(data, mapSample);
  const latestSample = chartData[chartData.length - 1];

  return (
    <TelemetryChartCard
      title={title}
      description={description}
      icon={<HardDrive className="w-3.5 h-3.5 text-chart-disk flex-shrink-0" />}
      dataSource={dataSource}
      unavailableReason={unavailableReason}
      isEmpty={chartData.length === 0}
      emptyIcon={<HardDrive className="w-6 h-6 text-muted-foreground mb-2 opacity-60" />}
      emptyTitle="No disk I/O recorded"
      emptyDescription="Metrics stream every second via SSE"
      height={height}
      showCard={showCard}
      className={className}
      headerRight={
        latestSample ? (
          <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
            <span className="w-1.5 h-1.5 rounded-full bg-chart-disk animate-pulse flex-shrink-0" />
            <span className="text-muted-foreground">Write:</span>
            <span className="text-foreground font-medium">
              {formatRate(latestSample.writeRate)}
            </span>
          </span>
        ) : null
      }
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 8, right: 24, left: 0, bottom: 0 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={colors.chartDisk} stopOpacity={0.32} />
              <stop offset="95%" stopColor={colors.chartDisk} stopOpacity={0.0} />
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
            domain={[
              0,
              (dataMax: number) => (dataMax > 0 ? Math.ceil(dataMax * 1.2) : 1024 * 1024),
            ]}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickFormatter={(v: number) => formatRate(v, 0)}
            tickLine={false}
            axisLine={{ stroke: colors.border }}
            width={52}
          />

          <Tooltip content={<DiskTooltip />} />

          <Area
            type="monotone"
            dataKey="writeRate"
            name="Disk Write"
            stroke={colors.chartDisk}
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
