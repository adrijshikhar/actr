import { useMemo, useId, useCallback } from 'react';
import {
  ResponsiveContainer,
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
} from 'recharts';
import { Network } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatRate } from '@/lib/utils';
import { useTheme, readThemeColors } from '@/lib/theme';
import { useTelemetrySeries, type BaseTelemetryPoint } from '@/hooks/useTelemetrySeries';
import {
  TelemetryChartCard,
  ChartTooltipBox,
  type TelemetrySourceMode,
} from './TelemetryChartCard';

export interface NetworkAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
  dataSource?: TelemetrySourceMode;
  unavailableReason?: string | null;
}

interface ProcessedNetworkPoint extends BaseTelemetryPoint {
  netRxRate: number;
  netTxRate: number;
}

interface CustomTooltipProps {
  active?: boolean;
  payload?: Array<{
    value: number;
    payload: ProcessedNetworkPoint;
    dataKey: string;
    color: string;
  }>;
}

function NetworkTooltip({ active, payload }: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  const total = point.netRxRate + point.netTxRate;

  return (
    <ChartTooltipBox className="min-w-[210px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-border text-muted-foreground text-[10px]">
        <span className="text-foreground font-semibold flex items-center gap-1.5">
          <span className="w-1.5 h-1.5 rounded-full bg-chart-net" />
          Network Socket I/O
        </span>
        <span>{point.timeFormatted}</span>
      </div>

      <div className="flex items-center justify-between text-xs">
        <div className="flex items-center gap-1.5 text-foreground-secondary">
          <span className="w-2 h-2 rounded-full bg-chart-mem" />
          <span>Ingress (RX)</span>
        </div>
        <span className="font-semibold text-foreground">{formatRate(point.netRxRate)}</span>
      </div>

      <div className="flex items-center justify-between text-xs">
        <div className="flex items-center gap-1.5 text-foreground-secondary">
          <span className="w-2 h-2 rounded-full bg-chart-net" />
          <span>Egress (TX)</span>
        </div>
        <span className="font-semibold text-foreground">{formatRate(point.netTxRate)}</span>
      </div>

      <div className="flex items-center justify-between text-[11px] text-muted-foreground pt-1 border-t border-border">
        <span>Aggregate Traffic</span>
        <span className="font-semibold text-foreground">{formatRate(total)}</span>
      </div>
    </ChartTooltipBox>
  );
}

export function NetworkAreaChart({
  data,
  height = 220,
  className,
  title = 'Network Bandwidth',
  description = 'Network interface socket throughput (RX / TX)',
  showCard = true,
  dataSource,
  unavailableReason,
}: NetworkAreaChartProps) {
  const reactId = useId().replace(/:/g, '');
  const rxGradientId = `net-rx-${reactId}`;
  const txGradientId = `net-tx-${reactId}`;
  const { resolvedTheme } = useTheme();
  const colors = useMemo(() => readThemeColors(), [resolvedTheme]);

  const mapSample = useCallback(
    (d: TelemetrySample, base: BaseTelemetryPoint): ProcessedNetworkPoint => ({
      ...base,
      netRxRate: d.net_rx_rate || 0,
      netTxRate: d.net_tx_rate || 0,
    }),
    []
  );

  const { points: chartData, hasElapsed } = useTelemetrySeries(data, mapSample);
  const latestSample = chartData[chartData.length - 1];
  const totalLatestRate = latestSample ? latestSample.netRxRate + latestSample.netTxRate : 0;

  return (
    <TelemetryChartCard
      title={title}
      description={description}
      icon={<Network className="w-3.5 h-3.5 text-chart-net flex-shrink-0" />}
      dataSource={dataSource}
      unavailableReason={unavailableReason}
      isEmpty={chartData.length === 0}
      emptyIcon={<Network className="w-6 h-6 text-muted-foreground mb-2 opacity-60" />}
      emptyTitle="No network traffic recorded"
      emptyDescription="Metrics stream every second via SSE"
      height={height}
      showCard={showCard}
      className={className}
      headerRight={
        latestSample ? (
          <>
            <span className="inline-flex items-center gap-1 whitespace-nowrap">
              <span className="w-1.5 h-1.5 rounded-full bg-chart-mem flex-shrink-0" />
              <span className="text-muted-foreground">RX:</span>
              <span className="text-foreground font-medium">
                {formatRate(latestSample.netRxRate)}
              </span>
            </span>
            <span className="inline-flex items-center gap-1 whitespace-nowrap">
              <span className="w-1.5 h-1.5 rounded-full bg-chart-net flex-shrink-0" />
              <span className="text-muted-foreground">TX:</span>
              <span className="text-foreground font-medium">
                {formatRate(latestSample.netTxRate)}
              </span>
            </span>
            <span className="text-muted-foreground text-[10px] hidden sm:inline whitespace-nowrap">
              ({formatRate(totalLatestRate)})
            </span>
          </>
        ) : null
      }
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 8, right: 24, left: 0, bottom: 0 }}>
          <defs>
            <linearGradient id={rxGradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={colors.chartMem} stopOpacity={0.28} />
              <stop offset="95%" stopColor={colors.chartMem} stopOpacity={0.0} />
            </linearGradient>
            <linearGradient id={txGradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={colors.chartNet} stopOpacity={0.24} />
              <stop offset="95%" stopColor={colors.chartNet} stopOpacity={0.0} />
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

          <Tooltip content={<NetworkTooltip />} />

          <Legend
            verticalAlign="top"
            align="right"
            className="pb-2 text-[11px] font-mono"
            formatter={(value) => (
              <span className="text-foreground-secondary text-[11px]">{value}</span>
            )}
          />

          <Area
            type="monotone"
            dataKey="netRxRate"
            name="RX Ingress"
            stroke={colors.chartMem}
            strokeWidth={1.75}
            fillOpacity={1}
            fill={`url(#${rxGradientId})`}
            isAnimationActive={false}
          />

          <Area
            type="monotone"
            dataKey="netTxRate"
            name="TX Egress"
            stroke={colors.chartNet}
            strokeWidth={1.75}
            fillOpacity={1}
            fill={`url(#${txGradientId})`}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </TelemetryChartCard>
  );
}
