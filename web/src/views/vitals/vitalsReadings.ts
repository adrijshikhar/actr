import type { StatusResponse, TelemetrySample } from '@/lib/api';
import { formatBytes, formatRate } from '@/lib/format';
import { splitValueUnit } from '../dashboard/dashboardUtils';

export const NO_JOB_TEXT = 'Measured while a job runs';

export interface ReadingsInput {
  status: StatusResponse | null;
  latest?: TelemetrySample;
  hasActiveJob: boolean;
  isUnauthorized: boolean;
}

/** One metric as the desktop card, the phone card and the chart head write it. */
export interface Reading {
  value: string;
  unit?: string;
  phoneUnit?: string;
  caption?: string;
  phoneCaption?: string;
  head: string;
  percent?: number;
}

const MISSING: Reading = { value: '--', head: '--' };

function cpuReading({ status, latest, isUnauthorized }: ReadingsInput): Reading {
  const cpu = latest?.host_cpu ?? status?.host_cpu;
  if (isUnauthorized || cpu == null || !Number.isFinite(cpu)) return MISSING;
  const percent = Math.max(0, Math.min(100, cpu));
  const load = latest?.host_load_1m;
  const caption = load != null ? `Load ${load.toFixed(2)} over 1 minute` : undefined;
  const value = percent.toFixed(1);
  return { value, unit: '%', phoneUnit: '%', caption, phoneCaption: caption, head: `${value}%`, percent };
}

function memoryReading({ status, latest, isUnauthorized }: ReadingsInput): Reading {
  const used = latest?.host_mem_used ?? status?.host_mem_used ?? 0;
  const total = latest?.host_mem_total ?? status?.host_mem_total ?? 0;
  if (isUnauthorized || total <= 0) return MISSING;
  const parts = splitValueUnit(formatBytes(used));
  const totalText = formatBytes(total);
  const free = `${formatBytes(Math.max(0, total - used))} free`;
  return {
    value: parts.value,
    unit: `${parts.unit} of ${totalText}`,
    phoneUnit: parts.unit,
    caption: free,
    phoneCaption: `${free} of ${totalText}`,
    head: formatBytes(used),
    percent: Math.min(100, Math.round((used / total) * 100)),
  };
}

/** Disk and network are measured only while a job runs. */
function jobReading(input: ReadingsInput, rate: number | undefined): Reading {
  if (input.isUnauthorized) return MISSING;
  if (!input.hasActiveJob) return { ...MISSING, caption: NO_JOB_TEXT };
  if (rate == null) return MISSING;
  const head = formatRate(rate);
  const parts = splitValueUnit(head);
  return { value: parts.value, unit: parts.unit, phoneUnit: parts.unit, head };
}

function diskCaptions(latest?: TelemetrySample): Pick<Reading, 'caption' | 'phoneCaption'> {
  const used = latest?.disk_used_bytes ?? 0;
  const total = latest?.disk_total_bytes ?? 0;
  if (total > 0) {
    const usedText = formatBytes(used, 0);
    const totalText = formatBytes(total, 0);
    const [value, unit] = usedText.split(' ');
    const short = totalText.endsWith(` ${unit}`) ? value : usedText;
    return { caption: `${usedText} of ${totalText} used on disk`, phoneCaption: `${short} of ${totalText} used` };
  }
  const text = used > 0 ? `${formatBytes(used, 0)} used on disk` : 'Writing to disk';
  return { caption: text, phoneCaption: text };
}

function networkCaptions(rx: number, tx: number): Pick<Reading, 'caption' | 'phoneCaption'> {
  const rxText = formatRate(rx);
  const txText = formatRate(tx);
  const [value, unit] = rxText.split(' ');
  const short = txText.endsWith(` ${unit}`) ? value : rxText;
  return { caption: `RX ${rxText} · TX ${txText}`, phoneCaption: `RX ${short} · TX ${txText}` };
}

export function buildReadings(input: ReadingsInput) {
  const { latest } = input;
  const rx = latest?.net_rx_rate;
  const tx = latest?.net_tx_rate;
  const disk = jobReading(input, latest?.disk_write_rate);
  const network = jobReading(input, rx != null && tx != null ? rx + tx : undefined);
  return {
    cpu: cpuReading(input),
    memory: memoryReading(input),
    disk: disk.unit ? { ...disk, ...diskCaptions(latest) } : disk,
    network: network.unit ? { ...network, ...networkCaptions(rx ?? 0, tx ?? 0) } : network,
  };
}

export type Readings = ReturnType<typeof buildReadings>;
