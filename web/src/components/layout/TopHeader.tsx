import React from 'react';
import { Menu, RefreshCw, Power } from 'lucide-react';
import type { StatusResponse } from '@/lib/api';
import type { NavTab } from '@/lib/router';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { ThemeSwitcher } from '@/components/ui/ThemeSwitcher';

export interface TopHeaderProps {
  activeTab: NavTab;
  activeRunId: string | null;
  status: StatusResponse | null;
  statusLoading: boolean;
  serviceActionLoading: boolean;
  onOpenMobileNav: () => void;
  onRefresh: () => void;
  onStartService: () => void;
  onRequestStopService: () => void;
  mobileMenuBtnRef?: React.RefObject<HTMLButtonElement | null>;
}

function getViewTitle(tab: NavTab, runId: string | null): string {
  switch (tab) {
    case 'dashboard':
      return 'Overview';
    case 'vitals':
      return 'Host Vitals';
    case 'runners':
      return 'Runners';
    case 'history':
      return 'Run History';
    case 'secrets':
      return 'Secrets Vault';
    case 'run-detail':
      return runId ? `Run Detail (${runId.slice(0, 8)})` : 'Run Detail';
  }
}

export function TopHeader({
  activeTab,
  activeRunId,
  status,
  statusLoading,
  serviceActionLoading,
  onOpenMobileNav,
  onRefresh,
  onStartService,
  onRequestStopService,
  mobileMenuBtnRef,
}: TopHeaderProps) {
  const connected = Boolean(status?.daemon_connected);
  const title = getViewTitle(activeTab, activeRunId);

  return (
    <header className="h-12 flex items-center justify-between gap-2 px-3 sm:px-5 border-b border-border bg-surface-1/80 backdrop-blur select-none flex-shrink-0">
      <div className="flex items-center gap-2.5 min-w-0">
        <Button
          ref={mobileMenuBtnRef}
          type="button"
          variant="ghost"
          size="icon"
          onClick={onOpenMobileNav}
          aria-label="Open navigation menu"
          className="md:hidden h-8 w-8 flex-shrink-0"
        >
          <Menu className="w-4 h-4" />
        </Button>

        <h1 className="text-[14px] font-semibold tracking-tight text-foreground truncate">
          {title}
        </h1>

        <Badge
          variant={connected ? 'ok' : 'err'}
          className="hidden sm:inline-flex font-mono text-[11px] flex-shrink-0"
        >
          <span
            className={cn(
              'w-1.5 h-1.5 rounded-full',
              connected ? 'bg-status-ok animate-pulse' : 'bg-status-err'
            )}
          />
          <span>{connected ? 'Daemon Online' : 'Daemon Offline'}</span>
        </Badge>
      </div>

      <div className="flex items-center gap-1.5 flex-shrink-0">
        <ThemeSwitcher compact showDensity={false} className="hidden sm:flex" />

        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={connected ? onRequestStopService : onStartService}
          disabled={serviceActionLoading || !status}
          className="hidden sm:inline-flex"
          aria-label={connected ? 'Stop daemon' : 'Start daemon'}
        >
          <Power className="w-3.5 h-3.5" />
          <span>{connected ? 'Stop' : 'Start'}</span>
        </Button>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={onRefresh}
          disabled={statusLoading}
          aria-label="Refresh status"
        >
          <RefreshCw className={cn('w-3.5 h-3.5', statusLoading && 'animate-spin')} />
          <span className="hidden sm:inline">Refresh</span>
        </Button>
      </div>
    </header>
  );
}
