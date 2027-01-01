import type { RunRecord, TelemetrySample } from '@/lib/api';
import type { LogTimeMode } from '@/lib/format';
import { MetricCard } from '@/components/ui/card';
import { ThroughputChart, VitalsAreaChart } from '@/components/charts';
import {
  computeDiskWritten,
  computeNetworkIo,
  computePeakCpu,
  computePeakRss,
  extractCpuCoreCount,
  formatMetricBytesParts,
} from './metrics';

export interface RunMetricsTabProps {
  run: RunRecord | null;
  metrics: TelemetrySample[];
  isPhone: boolean;
  logTimes: LogTimeMode;
  cpuCores?: number;
}

function RunSummaryCards({ run, metrics, cpuCores }: { run: RunRecord | null; metrics: TelemetrySample[]; cpuCores?: number }) {
  const peakCpu = computePeakCpu(run, metrics, cpuCores);
  const rssParts = formatMetricBytesParts(computePeakRss(run, metrics));
  const isDocker = run?.driver?.toLowerCase() === 'docker';
  const diskParts = isDocker ? { figure: '—' } : formatMetricBytesParts(computeDiskWritten(run, metrics));
  const netParts = formatMetricBytesParts(computeNetworkIo(run, metrics));

  return (
    <div className="grid grid-cols-2 xl:grid-cols-4 gap-3 md:gap-4">
      <MetricCard size="small" title="Peak CPU" figure={peakCpu !== null ? peakCpu.toFixed(1) : '—'} unit={peakCpu !== null ? '%' : undefined} />
      <MetricCard size="small" title="Peak memory" figure={rssParts.figure} unit={rssParts.unit} />
      <MetricCard size="small" title="Disk written" figure={diskParts.figure} unit={diskParts.unit} caption={isDocker ? undefined : 'Whole computer, during this run'} />
      <MetricCard size="small" title="Network" figure={netParts.figure} unit={netParts.unit} caption="Whole computer, during this run" />
    </div>
  );
}

export function RunMetricsTab({ run, metrics, isPhone, cpuCores: statusCores }: RunMetricsTabProps) {
  const cpuCores = extractCpuCoreCount(run, metrics) ?? statusCores;
  const chartHeight = isPhone ? 280 : 504;

  return (
    <div className="space-y-4">
      <RunSummaryCards run={run} metrics={metrics} cpuCores={cpuCores} />
      <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
        <VitalsAreaChart data={metrics} height={chartHeight} title="CPU and memory" cpuCores={cpuCores} logTimes={'local'} />
        <ThroughputChart data={metrics} height={chartHeight} title="Disk and network" logTimes={'local'} />
      </div>
    </div>
  );
}
