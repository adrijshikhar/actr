import { memo } from 'react';
import type { RunRecord, TelemetrySample } from '@/lib/api';
import { formatBytes, type LogTimeMode } from '@/lib/format';
import { MetricCard } from '@/components/ui/card';
import { ThroughputChart } from '@/components/charts/ThroughputChart';
import { CpuMemoryChart } from './CpuMemoryChart';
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
  hostMemTotal?: number;
}

function RunSummaryCards({ run, metrics, isPhone, cpuCores, hostMemTotal }: Omit<RunMetricsTabProps, 'logTimes'>) {
  const peakCpu = computePeakCpu(run, metrics, cpuCores);
  const rss = formatMetricBytesParts(computePeakRss(run, metrics));
  const disk = formatMetricBytesParts(computeDiskWritten(run, metrics));
  const net = formatMetricBytesParts(computeNetworkIo(run, metrics));
  const total = metrics[metrics.length - 1]?.host_mem_total || hostMemTotal;
  const cards = [
    { title: 'Peak CPU', figure: peakCpu !== null ? peakCpu.toFixed(1) : '--', unit: peakCpu !== null ? '%' : undefined, caption: 'All cores' },
    { title: 'Peak memory', ...rss, caption: total ? `of ${formatBytes(total, 0)}` : undefined },
    { title: 'Disk written', ...disk, caption: 'Whole computer' },
    { title: 'Network', ...net, caption: 'Whole computer' },
  ];
  return (
    <div className={isPhone ? 'grid flex-none grid-cols-2 gap-3' : 'grid flex-none grid-cols-2 gap-4 xl:grid-cols-4'}>
      {cards.map((card) => <MetricCard key={card.title} size={isPhone ? 'phone' : 'small'} {...card} />)}
    </div>
  );
}

/** Memo: a live run renders its page for every log line, and the charts are slow to draw. */
export const RunMetricsTab = memo(function RunMetricsTab({ run, metrics, isPhone, logTimes, cpuCores, hostMemTotal }: RunMetricsTabProps) {
  const cores = extractCpuCoreCount(run, metrics) ?? cpuCores;
  const cards = <RunSummaryCards run={run} metrics={metrics} isPhone={isPhone} cpuCores={cores} hostMemTotal={hostMemTotal} />;
  const cpu = <CpuMemoryChart data={metrics} cpuCores={cores} logTimes={logTimes} isPhone={isPhone} />;

  if (isPhone) // As high as the panel, so that the chart takes the rest of the screen.
  if (isPhone) return <div className="flex h-full min-h-0 flex-col gap-3 p-4">{cards}{cpu}</div>;
  return (
    <>
      {cards}
      <div className="grid flex-1 auto-rows-fr gap-4">
        {cpu}
        <ThroughputChart data={metrics} logTimes={logTimes} />
      </div>
    </>
  );
});
