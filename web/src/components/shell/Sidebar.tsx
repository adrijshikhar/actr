import * as React from 'react';
import { AnimateIcon } from '@animate-ui/react/icons';
import { CircleQuestionMark } from '@/components/animate-ui/icons/circle-question-mark';
import { Settings } from '@/components/animate-ui/icons/settings';
import { ActrLogo } from '@/components/ui/ActrLogo';
import type { ButtonIcon } from '@/components/ui/button';
import { Dot, Skeleton } from '@/components/ui/controls';
import { RollingCount } from '@/components/ui/rolling-count';
import { Highlight, HighlightItem } from '@/components/ui/motion';
import { useAppContext } from '@/context/AppContext';
import { formatAppVersion } from '@/lib/format';
import { cn } from '@/lib/utils';
import { activeSection, NAV_ITEMS } from './navItems';
import { useShellState } from './useShellState';

interface NavButtonProps {
  icon: ButtonIcon;
  label: string;
  active?: boolean;
  mark?: React.ReactNode;
  onClick: () => void;
}

function NavButton({ icon: Icon, label, active = false, mark, onClick }: NavButtonProps) {
  return (
    <AnimateIcon animateOnHover asChild>
      <button
        type="button"
        aria-current={active ? 'page' : undefined}
        onClick={onClick}
        className={cn(
          // relative z-[1]: above the gliding fill of the active item.
          'relative z-1 flex h-10 w-full shrink-0 cursor-pointer items-center gap-3 rounded-md px-3 text-left',
          'focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-700',
          active ? 'text-gray-1000' : 'text-gray-900 hover:bg-gray-100'
        )}
      >
        <Icon size={16} strokeWidth={2.25} className="shrink-0" aria-hidden="true" />
        <span className="label-14 min-w-0 flex-1 truncate">{label}</span>
        {mark}
      </button>
    </AnimateIcon>
  );
}

function DotMark({ label }: { label: string }) {
  return (
    <span className="h-2 w-2 shrink-0 rounded-full bg-blue-700">
      <span className="sr-only">{label}</span>
    </span>
  );
}

function SidebarVersion() {
  const { status, isLoading, isUnauthorized } = useAppContext();
  if (isLoading) return <Skeleton className="h-3 w-12" />;
  if (isUnauthorized || !status?.version) return null;
  const version = formatAppVersion(status.version);
  return (
    <span title={version.full} className="label-12-mono whitespace-nowrap text-gray-900">
      {version.display}
    </span>
  );
}

function SidebarNav() {
  const { status, runners, activeTab, setActiveTab } = useAppContext();
  const { showMarks, jobsRunning, activeJobs } = useShellState();
  const section = activeSection(activeTab);
  const marks: Partial<Record<string, React.ReactNode>> = {
    runners: showMarks && status && (
      <span className="label-12 tabular-nums text-gray-900"><RollingCount value={runners.length || status.total_runners || 0} /></span>
    ),
    history: jobsRunning && <DotMark label={`${activeJobs} active`} />,
  };

  return (
    <nav aria-label="Primary navigation" className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto px-3 py-4">
      <Highlight controlledItems value={section} className="inset-0 rounded-md bg-gray-200">
        {NAV_ITEMS.map(({ tab, label, icon }) => (
          <HighlightItem key={tab} value={tab}>
            <NavButton icon={icon} label={label} active={section === tab} mark={marks[tab]}
              onClick={() => setActiveTab(tab)} />
          </HighlightItem>
        ))}
      </Highlight>
    </nav>
  );
}

function SidebarFoot() {
  const { openSettings, updateAvailable } = useAppContext();
  const { showMarks } = useShellState();
  return (
    <div className="flex flex-col gap-1 border-t p-3">
      <NavButton icon={CircleQuestionMark} label="Help" onClick={() => openSettings('help')} />
      <NavButton icon={Settings} label="Settings" onClick={() => openSettings('general')}
        mark={showMarks && updateAvailable && <><Dot tone="blue" /><span className="sr-only">, update available</span></>} />
    </div>
  );
}

export function Sidebar() {
  return (
    <aside className="flex w-64 shrink-0 flex-col border-r bg-background-200 select-none">
      <div className="flex h-14 shrink-0 items-center justify-between gap-2 border-b px-6 pt-px">
        <ActrLogo kind="lockup" size={15} />
        <SidebarVersion />
      </div>
      <SidebarNav />
      <SidebarFoot />
    </aside>
  );
}
