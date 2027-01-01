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
import { Cpu } from 'lucide-react';
import type { TelemetrySample } from '@/lib/api';
import { useTheme, readThemeColors } from '@/lib/theme';
import { useTelemetrySeries, type BaseTelemetryPoint } from '@/hooks/useTelemetrySeries';
import {
  TelemetryChartCard,
  ChartTooltipBox,
  type TelemetrySourceMode,
} from './TelemetryChartCard';

export interface CpuAreaChartProps {
  data?: TelemetrySample[];
  height?: number;
  className?: string;
  title?: string;
  description?: string;
  showCard?: boolean;
  dataSource?: TelemetrySourceMode;
  unavailableReason?: string | null;
}

interface ProcessedCpuPoint extends BaseTelemetryPoint {
  cpu: number;
  load1m: number;
}

interface CustomTooltipProps {
  active?: boolean;
  payload?: Array<{
    value: number;
    payload: ProcessedCpuPoint;
  }>;
}

function CpuTooltip({ active, payload }: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null;
  const point = payload[0]?.payload;
  if (!point) return null;

  return (
    <ChartTooltipBox className="min-w-[190px]">
      <div className="flex items-center justify-between pb-1.5 border-b border-border text-muted-foreground text-[10px]">
        <span className="text-foreground font-semibold flex items-center gap-1.5">
          <span className="w-1.5 h-1.5 rounded-full bg-chart-cpu" />
          CPU Core
        </span>
        <span>{point.timeFormatted}</span>
      </div>
      <div className="flex items-center justify-between text-xs">
        <span className="text-foreground-secondary">Utilization</span>
        <span className="font-semibold text-foreground">{point.cpu.toFixed(1)}%</span>
      </div>
      {point.load1m > 0 && (
        <div className="flex items-center justify-between text-[11px] text-muted-foreground">
          <span>Load 1m</span>
          <span>{point.load1m.toFixed(2)}</span>
        </div>
      )}
    </ChartTooltipBox>
  );
}

export function CpuAreaChart({
  data,
  height = 220,
  className,
  title = 'CPU Utilization',
  description = 'Physical processor core execution load over time',
  showCard = true,
  dataSource,
  unavailableReason,
}: CpuAreaChartProps) {
  const reactId = useId().replace(/:/g, '');
  const gradientId = `cpu-grad-${reactId}`;
  const { resolvedTheme } = useTheme();
  const colors = useMemo(() => readThemeColors(), [resolvedTheme]);

  const mapSample = useCallback((d: TelemetrySample, base: BaseTelemetryPoint): ProcessedCpuPoint => {
    const cpu = d.host_cpu > 0 ? d.host_cpu : (d.step_cpu ?? 0);
    return {
      ...base,
      cpu: Number(cpu.toFixed(1)),
      load1m: d.host_load_1m || 0,
    };
  }, []);

  const { points: chartData, hasElapsed } = useTelemetrySeries(data, mapSample);
  const latestSample = chartData[chartData.length - 1];

  return (
    <TelemetryChartCard
      title={title}
      description={description}
      icon={<Cpu className="w-3.5 h-3.5 text-chart-cpu flex-shrink-0" />}
      dataSource={dataSource}
      unavailableReason={unavailableReason}
      isEmpty={chartData.length === 0}
      emptyIcon={<Cpu className="w-6 h-6 text-muted-foreground mb-2 opacity-60" />}
      emptyTitle="No CPU samples recorded"
      emptyDescription="Metrics stream every second via SSE"
      height={height}
      showCard={showCard}
      className={className}
      headerRight={
        latestSample ? (
          <>
            <span className="inline-flex items-center gap-1 whitespace-nowrap">
              <span className="w-1.5 h-1.5 rounded-full bg-chart-cpu animate-pulse flex-shrink-0" />
              <span className="text-muted-foreground">Active:</span>
              <span className="text-foreground font-medium">{latestSample.cpu.toFixed(1)}%</span>
            </span>
            {latestSample.load1m > 0 && (
              <span className="text-muted-foreground text-[10px] hidden sm:inline whitespace-nowrap">
                (Load: {latestSample.load1m.toFixed(2)})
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
              <stop offset="5%" stopColor={colors.chartCpu} stopOpacity={0.32} />
              <stop offset="95%" stopColor={colors.chartCpu} stopOpacity={0.0} />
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
            domain={[0, 100]}
            stroke={colors.chartAxis}
            fontSize={11}
            fontFamily="IBM Plex Mono, monospace"
            tickFormatter={(v: number) => `${Math.round(v)}%`}
            tickLine={false}
            axisLine={{ stroke: colors.border }}
            width={38}
          />

          <Tooltip content={<CpuTooltip />} />

          <Area
            type="monotone"
            dataKey="cpu"
            name="CPU %"
            stroke={colors.chartCpu}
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
