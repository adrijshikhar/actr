import { Cpu, MemoryStick, Power } from 'lucide-react';
import type { StatusResponse } from '@/lib/api';
import { formatAppVersion, formatBytes, formatDuration } from '@/lib/format';
import type { SlotSummary } from '@/lib/slots';
import { cn } from '@/lib/utils';
import { MetricCard } from '@/components/ui/card';
import { SlotsRing } from '@/components/ui/SlotGauge';
import { splitValueUnit } from './dashboardUtils';

export interface DashboardMetricGridProps {
  status: StatusResponse | null;
  slotSummary: SlotSummary;
  runnerCount: number;
  daemonRunning: boolean;
  isLoading: boolean;
  isUnauthorized: boolean;
  isPhone: boolean;
  onOpenRunners: () => void;
  onOpenVitals: () => void;
  onOpenDaemonSettings: () => void;
}

const SLOTS_TOOLTIP =
  'One slot runs one job. The config file sets the slots for each runner and a limit for all of them.';

function SlotsSummaryDetails({
  slotSummary,
  runnerCount,
  isPhone,
}: {
  slotSummary: SlotSummary;
  runnerCount: number;
  isPhone: boolean;
}) {
  const runnerLabel = `on ${runnerCount} ${runnerCount === 1 ? 'runner' : 'runners'}`;
  return (
    <div className="flex min-w-0 flex-1 flex-col justify-between self-stretch py-0.5">
      <div>
        <div
          className={cn(
            'font-semibold tabular-nums text-actr-heading',
            isPhone ? 'text-[20px] leading-[26px]' : 'text-[24px] leading-[36px]'
          )}
        >
          {slotSummary.freeSlots} free
        </div>
        <div className="text-[12px] leading-[18px] text-actr-muted-text tabular-nums">
          {runnerLabel}
        </div>
      </div>
      {!isPhone && (
        <div className="text-[12px] leading-[18px] text-actr-muted-text tabular-nums">
          {slotSummary.busyRunners} busy · {slotSummary.idleRunners} idle
        </div>
      )}
    </div>
  );
}

function SlotsCardBody({
  status,
  slotSummary,
  runnerCount,
  daemonRunning,
  isUnauthorized,
  isPhone,
}: Pick<
  DashboardMetricGridProps,
  'status' | 'slotSummary' | 'runnerCount' | 'daemonRunning' | 'isUnauthorized' | 'isPhone'
>) {
  const ringSize = isPhone ? 72 : 104;
  if (isUnauthorized || !status || !daemonRunning) {
    return (
      <div className="flex flex-1 items-center">
        <SlotsRing used={0} max={0} size={ringSize} unknown />
      </div>
    );
  }
  if (!slotSummary.hasRunners) {
    return (
      <div className={cn('flex flex-1', isPhone ? 'flex-col items-start gap-2' : 'items-center gap-4')}>
        <SlotsRing used={0} max={0} size={ringSize} unknown />
        <span className="text-[13px] leading-[20px] font-medium text-actr-heading">No runners</span>
      </div>
    );
  }
  return (
    <div className={cn('flex flex-1', isPhone ? 'flex-col items-start gap-1.5' : 'items-center gap-4')}>
      <SlotsRing used={slotSummary.usedSlots} max={slotSummary.totalSlots} size={ringSize} />
      <SlotsSummaryDetails slotSummary={slotSummary} runnerCount={runnerCount} isPhone={isPhone} />
    </div>
  );
}

function DaemonMetricCard({
  status,
  daemonRunning,
  isLoading,
  isUnauthorized,
  isPhone,
  onOpenDaemonSettings,
}: Pick<
  DashboardMetricGridProps,
  'status' | 'daemonRunning' | 'isLoading' | 'isUnauthorized' | 'isPhone' | 'onOpenDaemonSettings'
>) {
  const showData = !isUnauthorized && status !== null;
  const dotClass = daemonRunning ? 'bg-actr-ok-solid' : 'bg-actr-err-solid';

  return (
    <MetricCard
      title="Daemon"
      size={isPhone ? 'phone' : 'default'}
      loading={isLoading}
      icon={<Power className="h-3.5 w-3.5" aria-hidden="true" />}
      figure={
        showData ? (
          <span className="inline-flex items-center gap-2">
            <span className={cn('h-2.5 w-2.5 rounded-full flex-shrink-0', dotClass)} aria-hidden="true" />
            <span>{daemonRunning ? 'Running' : 'Stopped'}</span>
          </span>
        ) : (
          '—'
        )
      }
      caption={showData ? `actr ${formatAppVersion(status.version).display}` : undefined}
      footLeft={
        showData && daemonRunning
          ? `Up ${formatDuration(status.uptime_seconds, { allowZero: true })}`
          : undefined
      }
      footLink={
        showData && !isPhone
          ? { label: 'Manage', onClick: onOpenDaemonSettings }
          : undefined
      }
    />
  );
}

function CpuMetricCard({
  status,
  isLoading,
  isUnauthorized,
  isPhone,
  onOpenVitals,
}: Pick<DashboardMetricGridProps, 'status' | 'isLoading' | 'isUnauthorized' | 'isPhone' | 'onOpenVitals'>) {
  const hostCpu = status?.host_cpu;
  const showData = !isUnauthorized && typeof hostCpu === 'number' && Number.isFinite(hostCpu);
  const cpu = showData ? Math.max(0, Math.min(100, hostCpu)) : 0;

  return (
    <MetricCard
      title="Host CPU"
      size={isPhone ? 'phone' : 'default'}
      loading={isLoading}
      icon={<Cpu className="h-3.5 w-3.5" aria-hidden="true" />}
      figure={showData ? cpu.toFixed(1) : '—'}
      unit={showData ? '%' : undefined}
      caption={showData ? 'All cores, live' : undefined}
      progress={showData ? { percent: cpu, tone: 'accent' } : undefined}
      footLeft={showData ? `${Math.max(0, 100 - cpu).toFixed(1)}% idle` : undefined}
      footLink={showData && !isPhone ? { label: 'Live graph', onClick: onOpenVitals } : undefined}
    />
  );
}

function MemoryMetricCard({
  status,
  isLoading,
  isUnauthorized,
  isPhone,
  onOpenVitals,
}: Pick<DashboardMetricGridProps, 'status' | 'isLoading' | 'isUnauthorized' | 'isPhone' | 'onOpenVitals'>) {
  const showData =
    !isUnauthorized &&
    status !== null &&
    Number.isFinite(status.host_mem_total) &&
    status.host_mem_total > 0;
  const usedParts = showData ? splitValueUnit(formatBytes(status.host_mem_used)) : null;
  const totalText = showData ? formatBytes(status.host_mem_total) : '';
  const memPct = showData
    ? Math.min(100, Math.round((status.host_mem_used / status.host_mem_total) * 100))
    : 0;

  return (
    <MetricCard
      title="Host memory"
      size={isPhone ? 'phone' : 'default'}
      loading={isLoading}
      icon={<MemoryStick className="h-3.5 w-3.5" aria-hidden="true" />}
      figure={usedParts ? usedParts.value : '—'}
      unit={
        usedParts
          ? isPhone
            ? usedParts.unit
            : `${usedParts.unit} of ${totalText}`.trim()
          : undefined
      }
      caption={showData ? (isPhone ? `In use of ${totalText}` : 'In use now') : undefined}
      progress={showData ? { percent: memPct, tone: 'ok' } : undefined}
      footLeft={showData ? `${memPct}% used` : undefined}
      footLink={showData && !isPhone ? { label: 'Live graph', onClick: onOpenVitals } : undefined}
    />
  );
}

export function DashboardMetricGrid(props: DashboardMetricGridProps) {
  const showSlotsLink = !props.isPhone && !props.isUnauthorized && props.status !== null;

  return (
    <div className="grid grid-cols-2 xl:grid-cols-4 gap-3 md:gap-4">
      <MetricCard
        title="Slots in use"
        size={props.isPhone ? 'phone' : 'default'}
        loading={props.isLoading}
        infoTooltip={SLOTS_TOOLTIP}
        link={showSlotsLink ? { label: 'Runners', onClick: props.onOpenRunners } : undefined}
      >
        <SlotsCardBody
          status={props.status}
          slotSummary={props.slotSummary}
          runnerCount={props.runnerCount}
          daemonRunning={props.daemonRunning}
          isUnauthorized={props.isUnauthorized}
          isPhone={props.isPhone}
        />
      </MetricCard>
      <DaemonMetricCard {...props} />
      <CpuMetricCard {...props} />
      <MemoryMetricCard {...props} />
    </div>
  );
}
