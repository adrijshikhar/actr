import { Cpu, HardDrive, MemoryStick, Network } from 'lucide-react';
import type { StatusResponse, TelemetrySample } from '@/lib/api';
import { formatBytes, formatRate } from '@/lib/format';
import { MetricCard } from '@/components/ui/card';
import { splitValueUnit } from '../dashboard/dashboardUtils';

export interface VitalsCardsProps {
  status?: StatusResponse | null;
  latest?: TelemetrySample;
  hasActiveJob: boolean;
  isLoading: boolean;
  isUnauthorized: boolean;
}

function buildDiskCaption(latest?: TelemetrySample): string {
  const used = latest?.disk_used_bytes ?? 0;
  const total = latest?.disk_total_bytes ?? 0;
  if (total > 0) return `${formatBytes(used, 0)} of ${formatBytes(total, 0)} used on disk`;
  if (used > 0) return `${formatBytes(used, 0)} used on disk`;
  return 'Writing to disk';
}

function CpuVitalCard({
  cpu,
  load1m,
  hasData,
  isLoading,
}: {
  cpu: number;
  load1m?: number;
  hasData: boolean;
  isLoading: boolean;
}) {
  return (
    <MetricCard
      title="Host CPU"
      size="compact"
      loading={isLoading}
      icon={<Cpu className="h-4 w-4" aria-hidden="true" />}
      figure={hasData ? cpu.toFixed(1) : '—'}
      unit={hasData ? '%' : undefined}
      caption={hasData && load1m != null ? `Load ${load1m.toFixed(2)} over 1 minute` : undefined}
      progress={hasData ? { percent: cpu, tone: 'accent' } : undefined}
    />
  );
}

function MemoryVitalCard({
  used,
  total,
  hasData,
  isLoading,
}: {
  used: number;
  total: number;
  hasData: boolean;
  isLoading: boolean;
}) {
  const usedParts = hasData ? splitValueUnit(formatBytes(used)) : null;
  const totalText = hasData ? formatBytes(total) : '';
  const freeText = hasData ? formatBytes(Math.max(0, total - used)) : '';
  const pct = hasData ? Math.min(100, Math.round((used / total) * 100)) : 0;

  return (
    <MetricCard
      title="Host memory"
      size="compact"
      loading={isLoading}
      icon={<MemoryStick className="h-4 w-4" aria-hidden="true" />}
      figure={usedParts ? usedParts.value : '—'}
      unit={usedParts ? `${usedParts.unit} of ${totalText}`.trim() : undefined}
      caption={hasData ? `${freeText} free` : undefined}
      progress={hasData ? { percent: pct, tone: 'ok' } : undefined}
    />
  );
}

function DiskVitalCard({
  latest,
  hasActiveJob,
  isLoading,
  isUnauthorized,
}: {
  latest?: TelemetrySample;
  hasActiveJob: boolean;
  isLoading: boolean;
  isUnauthorized: boolean;
}) {
  const active = hasActiveJob && !isUnauthorized;
  const rateParts = active && latest?.disk_write_rate != null ? splitValueUnit(formatRate(latest.disk_write_rate, 1)) : null;

  return (
    <MetricCard
      title="Disk write"
      size="compact"
      loading={isLoading}
      icon={<HardDrive className="h-4 w-4" aria-hidden="true" />}
      figure={rateParts ? rateParts.value : '—'}
      unit={rateParts ? rateParts.unit : undefined}
      caption={isUnauthorized ? undefined : active ? (rateParts ? buildDiskCaption(latest) : undefined) : 'Measured while a job runs'}
    />
  );
}

function NetworkVitalCard({
  latest,
  hasActiveJob,
  isLoading,
  isUnauthorized,
}: {
  latest?: TelemetrySample;
  hasActiveJob: boolean;
  isLoading: boolean;
  isUnauthorized: boolean;
}) {
  const active = hasActiveJob && !isUnauthorized;
  const rx = latest?.net_rx_rate ?? 0;
  const tx = latest?.net_tx_rate ?? 0;
  const rateParts = active && latest?.net_rx_rate != null && latest?.net_tx_rate != null ? splitValueUnit(formatRate(rx + tx, 1)) : null;

  return (
    <MetricCard
      title="Network"
      size="compact"
      loading={isLoading}
      icon={<Network className="h-4 w-4" aria-hidden="true" />}
      figure={rateParts ? rateParts.value : '—'}
      unit={rateParts ? rateParts.unit : undefined}
      caption={isUnauthorized ? undefined : active ? (rateParts ? `RX ${formatRate(rx, 1)} · TX ${formatRate(tx, 1)}` : undefined) : 'Measured while a job runs'}
    />
  );
}

export function VitalsCards({
  status,
  latest,
  hasActiveJob,
  isLoading,
  isUnauthorized,
}: VitalsCardsProps) {
  const cpuVal = latest?.host_cpu ?? status?.host_cpu;
  const hasCpu = !isUnauthorized && cpuVal !== undefined && Number.isFinite(cpuVal) && (Boolean(status) || Boolean(latest));
  const memUsed = latest?.host_mem_used ?? status?.host_mem_used ?? 0;
  const memTotal = latest?.host_mem_total ?? status?.host_mem_total ?? 0;
  const hasMem = !isUnauthorized && memTotal > 0;

  return (
    <div className="grid grid-cols-2 xl:grid-cols-4 gap-3 md:gap-4">
      <CpuVitalCard
        cpu={Math.max(0, Math.min(100, cpuVal ?? 0))}
        load1m={latest?.host_load_1m}
        hasData={hasCpu}
        isLoading={isLoading}
      />
      <MemoryVitalCard used={memUsed} total={memTotal} hasData={hasMem} isLoading={isLoading} />
      <DiskVitalCard
        latest={latest}
        hasActiveJob={hasActiveJob}
        isLoading={isLoading}
        isUnauthorized={isUnauthorized}
      />
      <NetworkVitalCard
        latest={latest}
        hasActiveJob={hasActiveJob}
        isLoading={isLoading}
        isUnauthorized={isUnauthorized}
      />
    </div>
  );
}
