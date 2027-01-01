import { useMemo, useId, useCallback } from 'react';
import {
  ResponsiveContainer,
  AreaChart,
  Area,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
} from 'recharts';
import { HardDrive, ArrowDown, ArrowUp } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatRate } from '@/lib/utils';
import { useTheme, readThemeColors } from '@/lib/theme';
import { useTelemetrySeries, type BaseTelemetryPoint } from '@/hooks/useTelemetrySeries';
import {
  TelemetryChartCard,
  ChartTooltipBox,
  type TelemetrySourceMode,
} from './TelemetryChartCard';

export interface ThroughputChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showLegend?: boolean;
  showCard?: boolean;
  dataSource?: TelemetrySourceMode;
  unavailableReason?: string | null;
}

interface ProcessedThroughputPoint extends BaseTelemetryPoint {
  diskWriteRate: number;
  netRxRate: number;
  netTxRate: number;
  stepName?: string;
}

interface CustomTooltipProps {
  active?: boolean;
  payload?: Array<{
    value: number;
    payload: ProcessedThroughputPoint;
    dataKey: string;
    color: string;
  }>;
  label?: string;
}

function ThroughputTooltip({ active, payload }: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <ChartTooltipBox className="min-w-[210px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-border">
        <div className="flex items-center gap-1.5 truncate max-w-[130px]">
          <span className="w-1.5 h-1.5 rounded-full bg-chart-disk flex-shrink-0" />
          <span className="font-semibold text-foreground truncate text-[11px]">
            {point.stepName || 'Host Node'}
          </span>
        </div>
        <div className="text-[10px] text-muted-foreground flex items-center gap-1">
          <span>{point.elapsedLabel}</span>
          <span>•</span>
          <span>{point.timeFormatted}</span>
        </div>
      </div>

      <div className="space-y-1.5">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 text-foreground-secondary">
            <span className="w-2 h-2 rounded-full bg-chart-disk" />
            <span>Disk Write</span>
          </div>
          <span className="font-semibold text-foreground">{formatRate(point.diskWriteRate)}</span>
        </div>

        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 text-foreground-secondary">
            <span className="w-2 h-2 rounded-full bg-chart-mem" />
            <div className="flex items-center gap-0.5">
              <span>Net RX</span>
              <ArrowDown className="w-3 h-3 text-chart-mem" />
            </div>
          </div>
          <span className="font-semibold text-foreground">{formatRate(point.netRxRate)}</span>
        </div>

        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 text-foreground-secondary">
            <span className="w-2 h-2 rounded-full bg-chart-net" />
            <div className="flex items-center gap-0.5">
              <span>Net TX</span>
              <ArrowUp className="w-3 h-3 text-chart-net" />
            </div>
          </div>
          <span className="font-semibold text-foreground">{formatRate(point.netTxRate)}</span>
        </div>
      </div>
    </ChartTooltipBox>
  );
}

export function ThroughputChart({
  data,
  height = 260,
  className,
  title = 'I/O & Network Throughput',
  description,
  showLegend = true,
  showCard = true,
  dataSource,
  unavailableReason,
}: ThroughputChartProps) {
  const reactId = useId().replace(/:/g, '');
  const diskGradientId = `throughput-disk-${reactId}`;
  const netGradientId = `throughput-net-${reactId}`;
  const { resolvedTheme } = useTheme();
  const colors = useMemo(() => readThemeColors(), [resolvedTheme]);

  const mapSample = useCallback(
    (d: TelemetrySample, base: BaseTelemetryPoint): ProcessedThroughputPoint => ({
      ...base,
      diskWriteRate: d.disk_write_rate || 0,
      netRxRate: d.net_rx_rate || 0,
      netTxRate: d.net_tx_rate || 0,
      stepName: d.active_step_name || undefined,
    }),
    []
  );

  const { points: chartData, hasElapsed } = useTelemetrySeries(data, mapSample);
  const latestSample = chartData[chartData.length - 1];

  return (
    <TelemetryChartCard
      title={title}
      description={description}
      icon={<HardDrive className="w-4 h-4 text-chart-disk flex-shrink-0" />}
      dataSource={dataSource}
      unavailableReason={unavailableReason}
      isEmpty={chartData.length === 0}
      emptyIcon={<HardDrive className="w-7 h-7 text-muted-foreground mb-2 opacity-60" />}
      emptyTitle="No throughput data recorded"
      emptyDescription="Disk and network I/O rates will appear here during runner execution"
      height={height}
      showCard={showCard}
      className={className}
      headerRight={
        latestSample ? (
          <div className="flex items-center gap-3 text-xs font-mono">
            <div className="flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-chart-disk" />
              <span className="text-foreground-secondary">Disk:</span>
              <span className="text-foreground font-medium">
                {formatRate(latestSample.diskWriteRate)}
              </span>
            </div>
            <div className="flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-chart-mem" />
              <span className="text-foreground-secondary">RX:</span>
              <span className="text-foreground font-medium">
                {formatRate(latestSample.netRxRate)}
              </span>
            </div>
            <div className="flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-chart-net" />
              <span className="text-foreground-secondary">TX:</span>
              <span className="text-foreground font-medium">
                {formatRate(latestSample.netTxRate)}
              </span>
            </div>
          </div>
        ) : null
      }
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 10, right: 10, left: -10, bottom: 0 }}>
          <defs>
            <linearGradient id={diskGradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={colors.chartDisk} stopOpacity={0.25} />
              <stop offset="95%" stopColor={colors.chartDisk} stopOpacity={0.0} />
            </linearGradient>
            <linearGradient id={netGradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={colors.chartMem} stopOpacity={0.25} />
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
            minTickGap={50}
          />

          <YAxis
            yAxisId="disk"
            orientation="left"
            domain={[
              0,
              (dataMax: number) => (dataMax > 0 ? Math.ceil(dataMax * 1.15) : 1024 * 1024),
            ]}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickFormatter={(v: number) => formatRate(v, 0)}
            tickLine={false}
            axisLine={{ stroke: colors.border }}
          />

          <YAxis
            yAxisId="net"
            orientation="right"
            domain={[
              0,
              (dataMax: number) => (dataMax > 0 ? Math.ceil(dataMax * 1.15) : 1024 * 1024),
            ]}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickFormatter={(v: number) => formatRate(v, 0)}
            tickLine={false}
            axisLine={{ stroke: colors.border }}
          />

          <Tooltip content={<ThroughputTooltip />} />

          {showLegend && (
            <Legend
              verticalAlign="top"
              align="right"
              className="pb-2 text-[11px] font-mono"
              formatter={(value) => (
                <span className="text-foreground-secondary text-[11px]">{value}</span>
              )}
            />
          )}

          <Area
            yAxisId="disk"
            type="monotone"
            dataKey="diskWriteRate"
            name="Disk Write"
            stroke={colors.chartDisk}
            strokeWidth={1.75}
            fillOpacity={1}
            fill={`url(#${diskGradientId})`}
            isAnimationActive={false}
          />

          <Area
            yAxisId="net"
            type="monotone"
            dataKey="netRxRate"
            name="Net RX"
            stroke={colors.chartMem}
            strokeWidth={1.75}
            fillOpacity={1}
            fill={`url(#${netGradientId})`}
            isAnimationActive={false}
          />

          <Line
            yAxisId="net"
            type="monotone"
            dataKey="netTxRate"
            name="Net TX"
            stroke={colors.chartNet}
            strokeWidth={1.75}
            dot={false}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </TelemetryChartCard>
  );
}
