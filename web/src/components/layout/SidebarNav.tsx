import React from 'react';
import {
  LayoutDashboard,
  Activity,
  Server,
  History,
  KeyRound,
  Terminal,
  ChevronRight,
  PanelLeftClose,
  PanelLeftOpen,
  Power,
  X,
} from 'lucide-react';
import type { StatusResponse } from '@/lib/api';
import { buildHashUrl, type NavTab } from '@/lib/router';
import { cn, formatAppVersion } from '@/lib/utils';
import { ActrLogo } from '@/components/ui/ActrLogo';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { ThemeSwitcher } from '@/components/ui/ThemeSwitcher';

export interface SidebarNavProps {
  activeTab: NavTab;
  activeRunId: string | null;
  status: StatusResponse | null;
  collapsed: boolean;
  onToggleCollapse: () => void;
  mobileOpen: boolean;
  onCloseMobile: () => void;
  onNavigate: (hash: string) => void;
  onStartService: () => void;
  onRequestStopService: () => void;
  serviceActionLoading: boolean;
  stopDaemonBtnRef?: React.RefObject<HTMLButtonElement | null>;
}

interface NavItem {
  tab: NavTab;
  label: string;
  href: string;
  icon: React.ComponentType<{ className?: string }>;
}

const NAV_ITEMS: NavItem[] = [
  { tab: 'dashboard', label: 'Overview', href: '#/', icon: LayoutDashboard },
  { tab: 'vitals', label: 'Host Vitals', href: '#/vitals', icon: Activity },
  { tab: 'runners', label: 'Runners', href: '#/runners', icon: Server },
  { tab: 'history', label: 'Run History', href: '#/history', icon: History },
  { tab: 'secrets', label: 'Secrets Vault', href: '#/secrets', icon: KeyRound },
];

export function SidebarNav({
  activeTab,
  activeRunId,
  status,
  collapsed,
  onToggleCollapse,
  mobileOpen,
  onCloseMobile,
  onNavigate,
  onStartService,
  onRequestStopService,
  serviceActionLoading,
  stopDaemonBtnRef,
}: SidebarNavProps) {
  const versionInfo = formatAppVersion(status?.version);
  const totalRunners = status?.total_runners ?? 0;
  const activeJobs = status?.active_jobs ?? 0;
  const connected = Boolean(status?.daemon_connected);

  const handleLinkClick = (e: React.MouseEvent, href: string) => {
    e.preventDefault();
    onNavigate(href);
    onCloseMobile();
  };

  return (
    <>
      {mobileOpen && (
        <div
          onClick={onCloseMobile}
          aria-hidden="true"
          className="fixed inset-0 bg-black/60 z-30 md:hidden backdrop-blur-sm"
        />
      )}

      <aside
        aria-label="Primary navigation"
        className={cn(
          'flex-shrink-0 flex flex-col justify-between border-r border-border bg-surface-1 select-none z-40 transition-all duration-200 ease-in-out',
          'fixed md:relative inset-y-0 left-0',
          collapsed ? 'w-[220px] md:w-[56px]' : 'w-[220px]',
          mobileOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0'
        )}
      >
        {/* Brand Header */}
        <div className="min-w-0">
          <div
            className={cn(
              'h-12 flex items-center border-b border-border px-3',
              collapsed ? 'justify-between md:justify-center' : 'justify-between'
            )}
          >
            <a
              href="#/"
              onClick={(e) => handleLinkClick(e, '#/')}
              className="flex items-center gap-2 min-w-0 focus-visible:outline-2 focus-visible:outline-ring rounded-geist"
              title="actr dashboard"
            >
              <ActrLogo size={26} showGlow={false} />
              <div
                className={cn(
                  'flex items-center gap-1.5 min-w-0',
                  collapsed && 'md:hidden'
                )}
              >
                <span className="font-semibold text-[14px] tracking-tight text-foreground">
                  actr
                </span>
                <Badge
                  variant="neutral"
                  className="font-mono text-[10px] px-1.5 py-0"
                  title={`actr version: ${versionInfo.full}`}
                >
                  {versionInfo.display}
                </Badge>
              </div>
            </a>

            <div className="flex items-center gap-1">
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={onCloseMobile}
                aria-label="Close navigation menu"
                className="md:hidden h-7 w-7"
              >
                <X className="w-4 h-4" />
              </Button>
              {!collapsed && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  onClick={onToggleCollapse}
                  aria-label="Collapse sidebar"
                  title="Collapse sidebar"
                  className="hidden md:inline-flex h-7 w-7"
                >
                  <PanelLeftClose className="w-4 h-4" />
                </Button>
              )}
            </div>
          </div>

          {collapsed && (
            <div className="hidden md:flex justify-center py-2 border-b border-border">
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={onToggleCollapse}
                aria-label="Expand sidebar"
                title="Expand sidebar"
                className="h-7 w-7"
              >
                <PanelLeftOpen className="w-4 h-4" />
              </Button>
            </div>
          )}

          {/* Nav Links */}
          <nav className="p-2 space-y-1">
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon;
              const isActive = activeTab === item.tab;
              return (
                <a
                  key={item.tab}
                  href={item.href}
                  onClick={(e) => handleLinkClick(e, item.href)}
                  aria-current={isActive ? 'page' : undefined}
                  title={collapsed ? item.label : undefined}
                  className={cn(
                    'flex items-center rounded-geist text-[13px] font-medium transition-colors duration-100',
                    collapsed
                      ? 'gap-2.5 px-2.5 py-2 md:justify-center md:px-0 md:h-9'
                      : 'justify-between px-2.5 py-2',
                    isActive
                      ? 'bg-selection text-accent-foreground border border-accent-foreground/25'
                      : 'text-foreground-secondary hover:text-foreground hover:bg-surface-2 border border-transparent'
                  )}
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <Icon className="w-4 h-4 flex-shrink-0" />
                    <span className={cn('truncate', collapsed && 'md:hidden')}>
                      {item.label}
                    </span>
                  </div>

                  {!collapsed && item.tab === 'vitals' && connected && (
                    <span
                      aria-hidden="true"
                      className="w-1.5 h-1.5 rounded-full bg-status-ok animate-pulse flex-shrink-0"
                    />
                  )}
                  {!collapsed && item.tab === 'runners' && totalRunners > 0 && (
                    <span className="font-mono text-[11px] tabular-nums text-muted-foreground">
                      {totalRunners}
                    </span>
                  )}
                  {!collapsed && item.tab === 'history' && activeJobs > 0 && (
                    <span className="font-mono text-[11px] tabular-nums text-status-warn">
                      {activeJobs}
                    </span>
                  )}
                </a>
              );
            })}

            {activeRunId && (
              <a
                href={buildHashUrl({ tab: 'run-detail', runId: activeRunId })}
                onClick={(e) =>
                  handleLinkClick(e, buildHashUrl({ tab: 'run-detail', runId: activeRunId }))
                }
                aria-current={activeTab === 'run-detail' ? 'page' : undefined}
                title={collapsed ? `Run ${activeRunId.slice(0, 8)}` : undefined}
                className={cn(
                  'flex items-center rounded-geist text-[13px] font-medium transition-colors duration-100',
                  collapsed
                    ? 'gap-2.5 px-2.5 py-2 md:justify-center md:px-0 md:h-9'
                    : 'justify-between px-2.5 py-2',
                  activeTab === 'run-detail'
                    ? 'bg-selection text-accent-foreground border border-accent-foreground/25'
                    : 'text-foreground-secondary hover:text-foreground hover:bg-surface-2 border border-transparent'
                )}
              >
                <div className="flex items-center gap-2.5 min-w-0">
                  <Terminal className="w-4 h-4 flex-shrink-0" />
                  <span className={cn('truncate font-mono text-[12px]', collapsed && 'md:hidden')}>
                    Run {activeRunId.slice(0, 8)}
                  </span>
                </div>
                {!collapsed && <ChevronRight className="w-3.5 h-3.5 flex-shrink-0" />}
              </a>
            )}
          </nav>
        </div>

        {/* Footer: ThemeSwitcher + Daemon Control */}
        <div className="p-2 border-t border-border space-y-2">
          <div className={cn('px-1', collapsed && 'md:hidden')}>
            <ThemeSwitcher compact showDensity className="w-full justify-between" />
          </div>

          <div
            className={cn(
              'rounded-geist bg-surface-2 border border-border',
              collapsed ? 'p-2.5 md:p-1.5 md:flex md:justify-center' : 'p-2.5 space-y-2'
            )}
          >
            <div
              className={cn(
                'flex items-center justify-between text-[11px]',
                collapsed && 'md:hidden'
              )}
            >
              <span className="font-medium uppercase tracking-wider text-muted-foreground">
                Daemon
              </span>
              <div className="flex items-center gap-1.5">
                <span
                  className={cn(
                    'w-2 h-2 rounded-full',
                    connected ? 'bg-status-ok animate-pulse' : 'bg-status-err'
                  )}
                />
                <span className="font-medium text-foreground">
                  {connected ? 'Active' : 'Offline'}
                </span>
              </div>
            </div>

            <Button
              ref={stopDaemonBtnRef}
              type="button"
              variant="outline"
              size={collapsed ? 'icon' : 'sm'}
              onClick={connected ? onRequestStopService : onStartService}
              disabled={serviceActionLoading || !status}
              title={connected ? 'Stop Daemon Service' : 'Start Daemon Service'}
              aria-label={connected ? 'Stop Daemon Service' : 'Start Daemon Service'}
              className={cn(
                collapsed ? 'w-full md:w-8 md:h-8' : 'w-full justify-center'
              )}
            >
              <Power className="w-3.5 h-3.5" />
              <span className={cn(collapsed && 'md:hidden')}>
                {connected ? 'Stop Service' : 'Start Service'}
              </span>
            </Button>
          </div>
        </div>
      </aside>
    </>
  );
}
