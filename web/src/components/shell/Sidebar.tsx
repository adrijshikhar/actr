import * as React from 'react';
import {
  Activity,
  ChevronRight,
  CircleHelp,
  History,
  KeyRound,
  LayoutDashboard,
  Server,
  Settings,
  Terminal,
} from 'lucide-react';
import { ActrLogo } from '@/components/ui/ActrLogo';
import { SkeletonBlock } from '@/components/ui/empty-state';
import { useAppContext, type NavTab } from '@/context/AppContext';
import { formatAppVersion } from '@/lib/format';
import { cn } from '@/lib/utils';

interface SidebarProps {
  mobileOpen: boolean;
  onCloseMobile: () => void;
}

interface NavButtonProps {
  icon: React.ReactNode;
  label: string;
  active?: boolean;
  trailing?: React.ReactNode;
  onClick: () => void;
  buttonRef?: React.Ref<HTMLButtonElement>;
}

function NavButton({ icon, label, active = false, trailing, onClick, buttonRef }: NavButtonProps) {
  return (
    <button
      ref={buttonRef}
      type="button"
      aria-current={active ? 'page' : undefined}
      onClick={onClick}
      className={cn(
        'flex w-full items-center justify-between rounded-actr border px-3 transition-colors duration-150 cursor-pointer',
        'h-11 text-[13px] leading-[20px] md:h-[34px] md:text-[12px] md:leading-[16px] font-medium',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
        active
          ? 'border-actr-border bg-actr-secondary text-actr-heading'
          : 'border-transparent text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg'
      )}
    >
      <span className="flex items-center gap-2.5 min-w-0">
        <span className="flex-shrink-0">{icon}</span>
        <span className="truncate">{label}</span>
      </span>
      {trailing && <span className="flex-shrink-0 ml-2">{trailing}</span>}
    </button>
  );
}

function DotBadge({ colorClass, srLabel }: { colorClass: string; srLabel: string }) {
  return (
    <span className="inline-flex items-center">
      <span className={cn('block rounded-full', colorClass)} aria-hidden="true" />
      <span className="sr-only">{srLabel}</span>
    </span>
  );
}

function SidebarHeader() {
  const { status, isLoading, isUnauthorized } = useAppContext();
  const versionInfo = formatAppVersion(status?.version);

  return (
    <div className="flex h-14 items-center justify-between border-b border-actr-border px-4">
      <ActrLogo kind="lockup" size={28} />
      {isLoading ? (
        <SkeletonBlock className="h-5 w-12 rounded-full" />
      ) : !isUnauthorized && status?.version ? (
        <span
          title={versionInfo.full}
          className="rounded-full border border-actr-border px-2 py-0.5 font-mono text-[11px] leading-[16px] text-actr-muted-text whitespace-nowrap"
        >
          {versionInfo.display}
        </span>
      ) : null}
    </div>
  );
}

function buildNavItems(opts: {
  showBadges: boolean;
  daemonRunning: boolean;
  totalRunners: number;
  activeJobs: number;
  activeRunId: string | null;
}) {
  const items: Array<{ tab: NavTab; label: string; icon: React.ReactNode; trailing?: React.ReactNode }> = [
    { tab: 'dashboard', label: 'Dashboard', icon: <LayoutDashboard className="h-4 w-4" aria-hidden="true" /> },
    {
      tab: 'vitals',
      label: 'Host vitals',
      icon: <Activity className="h-4 w-4" aria-hidden="true" />,
      trailing: opts.showBadges && opts.daemonRunning ? <DotBadge colorClass="h-1.5 w-1.5 bg-actr-ok-solid" srLabel="Connected" /> : undefined,
    },
    {
      tab: 'runners',
      label: 'Runners',
      icon: <Server className="h-4 w-4" aria-hidden="true" />,
      trailing: opts.showBadges && opts.totalRunners > 0 ? <span className="text-[10px] leading-[15px] tabular-nums text-actr-chart-axis">{opts.totalRunners}</span> : undefined,
    },
    {
      tab: 'history',
      label: 'History',
      icon: <History className="h-4 w-4" aria-hidden="true" />,
      trailing: opts.showBadges && opts.daemonRunning && opts.activeJobs > 0 ? <DotBadge colorClass="h-2 w-2 bg-actr-accent" srLabel={`${opts.activeJobs} active`} /> : undefined,
    },
    { tab: 'secrets', label: 'Secrets', icon: <KeyRound className="h-4 w-4" aria-hidden="true" /> },
  ];
  if (opts.activeRunId) {
    items.push({
      tab: 'run-detail',
      label: 'Run detail',
      icon: <Terminal className="h-4 w-4" aria-hidden="true" />,
      trailing: <ChevronRight className="h-3.5 w-3.5 text-actr-muted-text" aria-hidden="true" />,
    });
  }
  return items;
}

function SidebarNav({
  onNavigate,
  firstButtonRef,
}: {
  onNavigate: (tab: NavTab) => void;
  firstButtonRef: React.RefObject<HTMLButtonElement | null>;
}) {
  const { status, serviceStatus, runners, runs, isLoading, isUnauthorized, activeTab, activeRunId } =
    useAppContext();
  const activeJobs = Math.max(
    status?.active_jobs || 0,
    runs.filter((r) => r.status === 'running' || r.status === 'in_progress').length
  );
  const items = buildNavItems({
    showBadges: !isLoading && !isUnauthorized,
    daemonRunning: serviceStatus?.status !== 'stopping' && (serviceStatus?.status === 'running' || Boolean(status?.daemon_connected)),
    totalRunners: runners.length || status?.total_runners || 0,
    activeJobs,
    activeRunId,
  });

  return (
    <nav className="p-3 space-y-1">
      {items.map((item, idx) => (
        <NavButton
          key={item.tab}
          buttonRef={idx === 0 ? firstButtonRef : undefined}
          icon={item.icon}
          label={item.label}
          active={activeTab === item.tab}
          trailing={item.trailing}
          onClick={() => onNavigate(item.tab)}
        />
      ))}
    </nav>
  );
}

function SidebarFooter({ onCloseMobile }: { onCloseMobile: () => void }) {
  const { isLoading, isUnauthorized, openSettings, updateAvailable } = useAppContext();
  const showDot = !isLoading && !isUnauthorized && updateAvailable;

  return (
    <div className="border-t border-actr-border p-3 space-y-1">
      <NavButton
        icon={<CircleHelp className="h-4 w-4" aria-hidden="true" />}
        label="Help"
        onClick={() => { openSettings('help'); onCloseMobile(); }}
      />
      <NavButton
        icon={<Settings className="h-4 w-4" aria-hidden="true" />}
        label="Settings"
        onClick={() => { openSettings('general'); onCloseMobile(); }}
        trailing={showDot ? <DotBadge colorClass="h-2 w-2 bg-actr-accent" srLabel="Update available" /> : undefined}
      />
    </div>
  );
}

function useDrawerFocusTrap(
  asideRef: React.RefObject<HTMLElement | null>,
  active: boolean
) {
  React.useEffect(() => {
    if (!active) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Tab' || !asideRef.current) return;
      const focusables = Array.from(
        asideRef.current.querySelectorAll<HTMLElement>(
          'button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])'
        )
      );
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [asideRef, active]);
}

export function Sidebar({ mobileOpen, onCloseMobile }: SidebarProps) {
  const { setActiveTab, isPhone } = useAppContext();
  const asideRef = React.useRef<HTMLElement | null>(null);
  const firstNavBtnRef = React.useRef<HTMLButtonElement | null>(null);
  const openOnMobile = isPhone && mobileOpen;

  React.useEffect(() => {
    if (openOnMobile) firstNavBtnRef.current?.focus();
  }, [openOnMobile]);

  useDrawerFocusTrap(asideRef, openOnMobile);

  const navigate = (tab: NavTab) => {
    setActiveTab(tab);
    onCloseMobile();
  };

  const closedOnMobile = isPhone && !mobileOpen;

  return (
    <aside
      ref={asideRef}
      aria-label="Primary navigation"
      role={openOnMobile ? 'dialog' : undefined}
      aria-modal={openOnMobile ? true : undefined}
      aria-hidden={closedOnMobile || undefined}
      inert={closedOnMobile ? true : undefined}
      className={cn(
        'fixed inset-y-0 left-0 z-40 flex w-64 flex-shrink-0 flex-col justify-between border-r border-actr-border bg-actr-surface select-none transition-transform duration-200 ease-out md:relative md:translate-x-0 md:visible',
        mobileOpen ? 'translate-x-0 visible' : '-translate-x-full invisible'
      )}
    >
      <div>
        <SidebarHeader />
        <SidebarNav onNavigate={navigate} firstButtonRef={firstNavBtnRef} />
      </div>
      <SidebarFooter onCloseMobile={onCloseMobile} />
    </aside>
  );
}
