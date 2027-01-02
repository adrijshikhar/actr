import type { TelemetrySample } from '@/lib/api';
import { formatBytes, formatClockTime, formatRate } from '@/lib/format';
import { NO_JOB_TEXT, type Readings } from './vitalsReadings';
import { buildAxis, CPU_AXIS, memoryAxis, type Axis } from './vitalsScale';
import type { VitalsPoint, VitalsSeries } from './VitalsPlot';

export interface ChartSpec {
  id: keyof Readings;
  title: string;
  phoneTitle: string;
  series: VitalsSeries[];
  axis: Axis;
  /** Text in place of the plot. */
  empty?: string;
}

export interface ChartSpecInput {
  points: VitalsPoint[];
  memTotal: number;
  hasActiveJob: boolean;
  isUnauthorized: boolean;
}

export function toPoints(samples: TelemetrySample[]): VitalsPoint[] {
  return samples.map((s, index) => ({
    index,
    time: formatClockTime(s.timestamp, 'local'),
    cpu: s.host_cpu,
    memory: s.host_mem_used,
    disk: s.disk_write_rate,
    rx: s.net_rx_rate,
    tx: s.net_tx_rate,
    net: s.net_rx_rate != null && s.net_tx_rate != null ? s.net_rx_rate + s.net_tx_rate : undefined,
  }));
}

function series(
  key: VitalsSeries['key'],
  label: string,
  tone: string,
  format: VitalsSeries['format'],
  filled = true
): VitalsSeries {
  const [hue] = tone.split('-');
  return { key, label, color: `var(--ds-${tone})`, fill: filled ? `var(--ds-${hue}-200)` : undefined, format };
}

const peak = (points: VitalsPoint[], keys: VitalsSeries['key'][]) =>
  points.reduce((max, p) => Math.max(max, ...keys.map((k) => p[k] ?? 0)), 0);

const rate = (v: number) => formatRate(v);

function networkSeries(phone: boolean): VitalsSeries[] {
  if (phone) return [series('net', 'RX + TX', 'purple-700', rate)];
  return [series('rx', 'RX', 'green-700', rate, false), series('tx', 'TX', 'purple-700', rate, false)];
}

export function chartSpecs(input: ChartSpecInput, phone: boolean): ChartSpec[] {
  const { points, memTotal, hasActiveJob, isUnauthorized } = input;
  const waiting = points.length === 0 ? 'Waiting for samples' : undefined;
  const hostEmpty = isUnauthorized ? '--' : waiting;
  const jobEmpty = isUnauthorized ? '--' : !hasActiveJob ? NO_JOB_TEXT : waiting;
  const net = networkSeries(phone);
  return [
    {
      id: 'cpu', title: 'CPU over time', phoneTitle: 'CPU', axis: CPU_AXIS, empty: hostEmpty,
      series: [series('cpu', 'CPU', 'blue-700', (v) => `${v.toFixed(1)}%`)],
    },
    {
      id: 'memory', title: 'Memory over time', phoneTitle: 'Memory', empty: hostEmpty,
      axis: memoryAxis(memTotal || peak(points, ['memory'])),
      series: [series('memory', 'Memory', 'green-700', (v) => formatBytes(v))],
    },
    {
      id: 'disk', title: 'Disk writes over time', phoneTitle: 'Disk write', empty: jobEmpty,
      axis: buildAxis(peak(points, ['disk']), '/s'),
      series: [series('disk', 'Disk write', 'amber-900', rate)],
    },
    {
      id: 'network', title: 'Network over time', phoneTitle: 'Network', empty: jobEmpty,
      axis: buildAxis(peak(points, net.map((s) => s.key)), '/s'),
      series: net,
    },
  ];
}
