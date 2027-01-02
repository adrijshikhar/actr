import type { ReactNode } from 'react';
import { Clock, Cpu, Lock, MemoryStick, type LucideIcon } from 'lucide-react';
import { Skeleton } from '@/components/ui/controls';
import { RollingCount } from '@/components/ui/rolling-count';
import { useAppContext } from '@/context/AppContext';
import { formatClockTime, formatDuration } from '@/lib/format';
import { cn } from '@/lib/utils';
import { useShellState, type DaemonState } from './useShellState';

const BAR = 'label-12 flex h-10 shrink-0 items-center gap-6 overflow-hidden whitespace-nowrap border-t px-6 text-gray-900 tabular-nums select-none';

const DAEMON: Record<DaemonState, { dot: string; label: string }> = {
  running: { dot: 'bg-green-700', label: 'Daemon running' },
  stopping: { dot: 'bg-amber-700', label: 'Daemon stopping' },
  stopped: { dot: 'bg-red-700', label: 'Daemon stopped' },
  unknown: { dot: 'bg-gray-700', label: 'Daemon --' },
};

const GIB = 1024 ** 3;

function memoryText(used?: number, total?: number): string {
  if (typeof used !== 'number' || !total) return '--';
  return `${(used / GIB).toFixed(1)} of ${Math.round(total / GIB)} GB`;
}

function jobsText(count: number): ReactNode {
  if (count === 0) return 'No active jobs';
  return <><RollingCount value={count} /> active {count === 1 ? 'job' : 'jobs'}</>;
}

function Item({ icon: Icon, text }: { icon: LucideIcon; text: string }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <Icon className="h-4 w-4" aria-hidden="true" />
      <span>{text}</span>
    </span>
  );
}

function LoadingBar() {
  return (
    <footer className={BAR}>
      {['w-28', 'w-16', 'w-[72px]', 'w-36'].map((width) => <Skeleton key={width} className={cn('h-3', width)} />)}
      <div className="flex-1" />
      <Skeleton className="h-3 w-20" />
      <Skeleton className="h-3 w-[120px]" />
    </footer>
  );
}

export function StatusBar() {
  const { status, isLoading, isUnauthorized, lastRefreshed } = useAppContext();
  const { daemon, activeJobs } = useShellState();

  if (isUnauthorized) {
    return <footer className={BAR}><Item icon={Lock} text="Not authorized" /></footer>;
  }
  if (isLoading) return <LoadingBar />;

  const up = daemon === 'running' || daemon === 'stopping';
  const cpu = Number.isFinite(status?.host_cpu) ? `${status?.host_cpu?.toFixed(1)}%` : '--';

  return (
    <footer className={BAR}>
      <span className="inline-flex items-center gap-1.5">
        <span className={cn('h-2 w-2 rounded-full', DAEMON[daemon].dot)} aria-hidden="true" />
        <span>{DAEMON[daemon].label}</span>
      </span>
      {up && <Item icon={Clock} text={`Up ${status?.uptime_seconds ? formatDuration(status.uptime_seconds) : '--'}`} />}
      <Item icon={Cpu} text={`CPU ${cpu}`} />
      <Item icon={MemoryStick} text={`Memory ${memoryText(status?.host_mem_used, status?.host_mem_total)}`} />
      <div className="flex-1" />
      {up && <span>{jobsText(activeJobs)}</span>}
      <span>Refreshed {lastRefreshed ? formatClockTime(lastRefreshed, 'local') : '--'}</span>
    </footer>
  );
}
