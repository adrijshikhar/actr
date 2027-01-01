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
import { Activity } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { formatBytes } from '@/lib/utils';
import { useTheme, readThemeColors } from '@/lib/theme';
import {
  useTelemetrySeries,
  formatElapsed,
  type BaseTelemetryPoint,
} from '@/hooks/useTelemetrySeries';
import {
  TelemetryChartCard,
  ChartTooltipBox,
  type TelemetrySourceMode,
} from './TelemetryChartCard';

export { formatElapsed };

export interface VitalsAreaChartProps {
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

interface ProcessedDataPoint extends BaseTelemetryPoint {
  cpu: number;
  memory: number;
  stepName?: string;
}

interface CustomTooltipProps {
  active?: boolean;
  payload?: Array<{
    value: number;
    payload: ProcessedDataPoint;
    dataKey: string;
    color: string;
  }>;
  label?: string;
}

function VitalsTooltip({ active, payload }: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <ChartTooltipBox className="min-w-[200px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-border">
        <div className="flex items-center gap-1.5 truncate max-w-[130px]">
          <span className="w-1.5 h-1.5 rounded-full bg-chart-cpu flex-shrink-0" />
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
            <span className="w-2 h-2 rounded-full bg-chart-cpu" />
            <span>CPU</span>
          </div>
          <span className="font-semibold text-foreground">{point.cpu.toFixed(1)}%</span>
        </div>

        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 text-foreground-secondary">
            <span className="w-2 h-2 rounded-full bg-chart-mem" />
            <span>Memory (RSS)</span>
          </div>
          <span className="font-semibold text-foreground">{formatBytes(point.memory)}</span>
        </div>

        {point.raw.step_working_set_bytes ? (
          <div className="flex items-center justify-between text-[11px] text-muted-foreground pt-0.5">
            <span>Working Set</span>
            <span>{formatBytes(point.raw.step_working_set_bytes)}</span>
          </div>
        ) : null}

        {point.raw.host_cpu !== undefined && point.raw.host_cpu !== point.cpu ? (
          <div className="flex items-center justify-between text-[11px] text-muted-foreground">
            <span>Host Node CPU</span>
            <span>{point.raw.host_cpu.toFixed(1)}%</span>
          </div>
        ) : null}
      </div>
    </ChartTooltipBox>
  );
}

export function VitalsAreaChart({
  data,
  height = 260,
  className,
  title = 'Telemetry Vitals',
  description,
  showLegend = true,
  showCard = true,
  dataSource,
  unavailableReason,
}: VitalsAreaChartProps) {
  const reactId = useId().replace(/:/g, '');
  const cpuGradientId = `vitals-cpu-${reactId}`;
  const memGradientId = `vitals-mem-${reactId}`;
  const { resolvedTheme } = useTheme();
  const colors = useMemo(() => readThemeColors(), [resolvedTheme]);

  const hostMemTotal = useMemo(() => {
    const total = data?.find((d) => (d.host_mem_total ?? 0) > 0)?.host_mem_total;
    return total && total > 0 ? total : undefined;
  }, [data]);

  const mapSample = useCallback((d: TelemetrySample, base: BaseTelemetryPoint): ProcessedDataPoint => {
    const cpu = d.step_cpu > 0 ? d.step_cpu : (d.host_cpu ?? 0);
    const memory = d.step_rss_bytes > 0 ? d.step_rss_bytes : (d.host_mem_used ?? 0);
    return {
      ...base,
      cpu: Number(cpu.toFixed(1)),
      memory,
      stepName: d.active_step_name || undefined,
    };
  }, []);

  const { points: chartData, hasElapsed } = useTelemetrySeries(data, mapSample);
  const latestSample = chartData[chartData.length - 1];

  return (
    <TelemetryChartCard
      title={title}
      description={description}
      icon={<Activity className="w-4 h-4 text-chart-cpu flex-shrink-0" />}
      dataSource={dataSource}
      unavailableReason={unavailableReason}
      isEmpty={chartData.length === 0}
      emptyIcon={<Activity className="w-7 h-7 text-muted-foreground mb-2 opacity-60" />}
      emptyTitle="No telemetry samples recorded"
      emptyDescription="CPU & memory metrics will stream in real time during execution"
      height={height}
      showCard={showCard}
      className={className}
      headerRight={
        latestSample ? (
          <div className="flex items-center gap-3 text-xs font-mono">
            <div className="flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-chart-cpu" />
              <span className="text-foreground-secondary">CPU:</span>
              <span className="text-foreground font-medium">{latestSample.cpu.toFixed(1)}%</span>
            </div>
            <div className="flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-chart-mem" />
              <span className="text-foreground-secondary">RSS:</span>
              <span className="text-foreground font-medium">{formatBytes(latestSample.memory)}</span>
            </div>
          </div>
        ) : null
      }
    >
      <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={0}>
        <AreaChart data={chartData} margin={{ top: 10, right: 24, left: -10, bottom: 0 }}>
          <defs>
            <linearGradient id={cpuGradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={colors.chartCpu} stopOpacity={0.32} />
              <stop offset="95%" stopColor={colors.chartCpu} stopOpacity={0.0} />
            </linearGradient>
            <linearGradient id={memGradientId} x1="0" y1="0" x2="0" y2="1">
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
            minTickGap={50}
          />

          <YAxis
            yAxisId="cpu"
            orientation="left"
            domain={[0, 100]}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickFormatter={(v: number) => `${Math.round(v)}%`}
            tickLine={false}
            axisLine={{ stroke: colors.border }}
          />

          <YAxis
            yAxisId="mem"
            orientation="right"
            domain={hostMemTotal ? [0, hostMemTotal] : [0, 'auto']}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickFormatter={(v: number) => formatBytes(v, 0)}
            tickLine={false}
            axisLine={{ stroke: colors.border }}
          />

          <Tooltip content={<VitalsTooltip />} />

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
            yAxisId="cpu"
            type="monotone"
            dataKey="cpu"
            name="CPU %"
            stroke={colors.chartCpu}
            strokeWidth={1.75}
            fillOpacity={1}
            fill={`url(#${cpuGradientId})`}
            isAnimationActive={false}
          />

          <Area
            yAxisId="mem"
            type="monotone"
            dataKey="memory"
            name="Memory RSS"
            stroke={colors.chartMem}
            strokeWidth={1.75}
            fillOpacity={1}
            fill={`url(#${memGradientId})`}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </TelemetryChartCard>
  );
}
