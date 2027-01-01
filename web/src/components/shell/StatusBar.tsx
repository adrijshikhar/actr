import { Clock, Cpu, MemoryStick } from 'lucide-react';
import { SkeletonBlock } from '@/components/ui/empty-state';
import { useAppContext } from '@/context/AppContext';
import { isStoppedServiceState } from '@/lib/daemon';
import { formatBytes, formatClockTime, formatDuration } from '@/lib/format';
import { cn } from '@/lib/utils';

type DaemonState = 'running' | 'stopping' | 'stopped' | 'unknown';

function resolveDaemonState(connected?: boolean, service?: string): DaemonState {
  if (service === 'stopping') return 'stopping';
  if (connected || service === 'running') return 'running';
  return isStoppedServiceState(service) ? 'stopped' : 'unknown';
}

function formatStatusMetrics(
  status: ReturnType<typeof useAppContext>['status'],
  daemonState: DaemonState
) {
  const uptimeText = daemonState === 'running' ? formatDuration(status?.uptime_seconds) : '—';
  const cpuText =
    typeof status?.host_cpu === 'number' && Number.isFinite(status.host_cpu)
      ? `${status.host_cpu.toFixed(1)}%`
      : '—';
  const memText =
    status?.host_mem_total && status.host_mem_total > 0
      ? `${formatBytes(status.host_mem_used)} / ${formatBytes(status.host_mem_total)}`
      : '—';
  return { uptimeText, cpuText, memText };
}

function DaemonDotLabel({ state }: { state: DaemonState }) {
  const dotClass =
    state === 'running'
      ? 'bg-actr-ok-solid'
      : state === 'stopped'
        ? 'bg-actr-err-solid'
        : 'bg-actr-muted-text';
  const label =
    state === 'running'
      ? 'Daemon running'
      : state === 'stopped'
        ? 'Daemon stopped'
        : state === 'stopping' ? 'Daemon stopping' : 'Daemon —';
  return (
    <span className="inline-flex items-center gap-1.5 text-actr-fg">
      <span className={cn('h-2 w-2 rounded-full flex-shrink-0', dotClass)} aria-hidden="true" />
      <span>{label}</span>
    </span>
  );
}

function StatusBarLive(props: {
  daemonState: DaemonState;
  uptimeText: string;
  cpuText: string;
  memText: string;
  activeJobsCount: number;
  lastRefreshed: Date | null;
}) {
  return (
    <footer className="flex h-9 flex-shrink-0 items-center justify-between border-t border-actr-border bg-actr-surface px-4 text-[11px] leading-[16px] text-actr-muted-text tabular-nums select-none">
      <div className="flex items-center gap-4 min-w-0">
        <DaemonDotLabel state={props.daemonState} />
        <span className="hidden md:inline-flex items-center gap-1">
          <Clock className="h-3 w-3 text-actr-chart-axis" aria-hidden="true" />
          <span>Uptime: {props.uptimeText}</span>
        </span>
        <span className="hidden md:inline-flex items-center gap-1">
          <Cpu className="h-3 w-3 text-actr-chart-axis" aria-hidden="true" />
          <span>CPU: {props.cpuText}</span>
        </span>
        <span className="hidden md:inline-flex items-center gap-1">
          <MemoryStick className="h-3 w-3 text-actr-chart-axis" aria-hidden="true" />
          <span>Mem: {props.memText}</span>
        </span>
      </div>
      <div className="flex items-center gap-4 flex-shrink-0">
        <span>Jobs: {props.daemonState === 'running' ? `${props.activeJobsCount} active` : '—'}</span>
        <span className="hidden md:inline">Refreshed: {formatClockTime(props.lastRefreshed, 'local')}</span>
      </div>
    </footer>
  );
}

export function StatusBar() {
  const { status, serviceStatus, runs, isLoading, isUnauthorized, lastRefreshed } = useAppContext();

  if (isUnauthorized) {
    return (
      <footer className="flex h-9 flex-shrink-0 items-center border-t border-actr-border bg-actr-surface px-4 text-[11px] leading-[16px] text-actr-muted-text select-none">
        Not authorized
      </footer>
    );
  }
  if (isLoading) {
    return (
      <footer className="flex h-9 flex-shrink-0 items-center justify-between border-t border-actr-border bg-actr-surface px-4 select-none">
        <SkeletonBlock className="h-3.5 w-48" />
        <SkeletonBlock className="h-3.5 w-24" />
      </footer>
    );
  }

  const daemonState = resolveDaemonState(status?.daemon_connected, serviceStatus?.status);
  const activeJobsCount = Math.max(
    status?.active_jobs ?? 0,
    runs.filter((r) => r.status === 'running' || r.status === 'in_progress').length
  );
  const metrics = formatStatusMetrics(status, daemonState);

  return (
    <StatusBarLive
      daemonState={daemonState}
      {...metrics}
      activeJobsCount={activeJobsCount}
      lastRefreshed={lastRefreshed}
    />
  );
}
