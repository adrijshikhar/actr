import type { ReactNode } from 'react';
import { Clock, Cpu, Lock, MemoryStick, type LucideIcon } from 'lucide-react';
import { Skeleton } from '@/components/ui/controls';
import { RollingCount } from '@/components/ui/rolling-count';
import { useAppContext } from '@/context/AppContext';
import { formatClockTime, formatDuration } from '@/lib/format';
import { cn } from '@/lib/utils';
import { useShellState, type DaemonState } from './useShellState';

const BAR = 'label-12 @container flex h-8 shrink-0 items-center gap-4 overflow-hidden whitespace-nowrap border-t px-4 pt-px text-gray-900 tabular-nums select-none';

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

function Item({ icon: Icon, text, className }: { icon: LucideIcon; text: string; className?: string }) {
  return (
    <span className={cn('inline-flex min-w-0 items-center gap-1.5', className)}>
      <Icon className="h-4 w-4 shrink-0" aria-hidden="true" />
      <span className="truncate">{text}</span>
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
  const { status, isLoading, isUnauthorized, serverProblem, lastRefreshed } = useAppContext();
  const { daemon, activeJobs } = useShellState();

  if (serverProblem === 'no_answer') {
    return (
      <footer className={BAR}>
        <span className="inline-flex shrink-0 items-center gap-1.5">
          <span className="h-2 w-2 rounded-full bg-red-700" aria-hidden="true" />
          <span>No answer</span>
        </span>
      </footer>
    );
  }
  if (isUnauthorized) {
    return <footer className={BAR}><Item icon={Lock} text="Not authorized" /></footer>;
  }
  if (isLoading) return <LoadingBar />;

  const up = daemon === 'running' || daemon === 'stopping';
  const cpu = Number.isFinite(status?.host_cpu) ? `${status?.host_cpu?.toFixed(1)}%` : '--';

  return (
    <footer className={BAR}>
      <span className="inline-flex shrink-0 items-center gap-1.5">
        <span className={cn('h-2 w-2 rounded-full', DAEMON[daemon].dot)} aria-hidden="true" />
        <span>{DAEMON[daemon].label}</span>
      </span>
      {up && <Item icon={Clock} className="shrink-0 @max-[600px]:hidden" text={`Up ${status?.uptime_seconds ? formatDuration(status.uptime_seconds) : '--'}`} />}
      <Item icon={Cpu} text={`CPU ${cpu}`} />
      <Item icon={MemoryStick} text={`Memory ${memoryText(status?.host_mem_used, status?.host_mem_total)}`} />
      <div className="flex-1" />
      {up && <span className="shrink-0">{jobsText(activeJobs)}</span>}
      <span className="shrink-0 @max-[720px]:hidden">Refreshed {lastRefreshed ? formatClockTime(lastRefreshed, 'local') : '--'}</span>
    </footer>
  );
}
