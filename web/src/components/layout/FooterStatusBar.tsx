import { Clock, Cpu, HardDrive } from 'lucide-react';
import type { StatusResponse } from '@/lib/api';
import { cn, formatBytes, formatDuration } from '@/lib/utils';

export interface FooterStatusBarProps {
  status: StatusResponse | null;
  lastRefreshed: Date;
}

export function FooterStatusBar({ status, lastRefreshed }: FooterStatusBarProps) {
  const connected = Boolean(status?.daemon_connected);
  const activeJobs = status?.active_jobs ?? 0;

  return (
    <footer className="h-8 px-3 sm:px-4 border-t border-border bg-surface-1 flex items-center justify-between gap-2 text-[11px] font-mono tabular-nums text-muted-foreground select-none flex-shrink-0 overflow-hidden">
      <div className="flex items-center gap-3 min-w-0">
        <div className="flex items-center gap-1.5 flex-shrink-0">
          <span
            className={cn(
              'w-2 h-2 rounded-full flex-shrink-0',
              connected ? 'bg-status-ok' : 'bg-status-err'
            )}
          />
          <span className="text-foreground whitespace-nowrap">
            {connected ? 'Connected' : 'Disconnected'}
          </span>
        </div>

        <div className="hidden sm:block h-3 w-px bg-border" />

        <div className="hidden sm:flex items-center gap-1 whitespace-nowrap">
          <Clock className="w-3 h-3" />
          <span>Uptime {formatDuration(status?.uptime_seconds || 0)}</span>
        </div>

        <div className="hidden md:block h-3 w-px bg-border" />

        <div className="hidden md:flex items-center gap-1 whitespace-nowrap">
          <Cpu className="w-3 h-3" />
          <span>CPU {status?.host_cpu?.toFixed(1) ?? '0.0'}%</span>
        </div>

        <div className="hidden lg:block h-3 w-px bg-border" />

        <div className="hidden lg:flex items-center gap-1 whitespace-nowrap">
          <HardDrive className="w-3 h-3" />
          <span>
            Mem {formatBytes(status?.host_mem_used || 0)} /{' '}
            {formatBytes(status?.host_mem_total || 0)}
          </span>
        </div>
      </div>

      <div className="flex items-center gap-2.5 flex-shrink-0">
        <span className="whitespace-nowrap">{activeJobs} active</span>
        <span className="hidden sm:inline text-border">|</span>
        <span className="hidden sm:inline whitespace-nowrap">
          {lastRefreshed.toLocaleTimeString([], { hour12: false })}
        </span>
      </div>
    </footer>
  );
}
