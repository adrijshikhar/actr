import * as React from 'react';
import { AnimateIcon } from '@animate-ui/react/icons';
import { CircleQuestionMark } from '@/components/animate-ui/icons/circle-question-mark';
import { Settings } from '@/components/animate-ui/icons/settings';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { ActrLogo } from '@/components/ui/ActrLogo';
import type { ButtonIcon } from '@/components/ui/button';
import { Dot } from '@/components/ui/controls';
import { RollingCount } from '@/components/ui/rolling-count';
import { Highlight, HighlightItem } from '@/components/ui/motion';
import { useAppContext } from '@/context/AppContext';
import { cn } from '@/lib/utils';
import { activeSection, NAV_ITEMS } from './navItems';
import { ServerSwitch } from './ServerSwitch';
import { useShellState } from './useShellState';

interface NavButtonProps {
  icon: ButtonIcon;
  label: string;
  active?: boolean;
  mark?: React.ReactNode;
  allowed?: boolean;
  onClick: () => void;
}

function NavButton({ icon: Icon, label, active = false, mark, allowed = true, onClick }: NavButtonProps) {
  return (
    <AnimateIcon animateOnHover asChild>
      <AdminOnly allowed={allowed} side="right">
        <button
          type="button"
          aria-current={active ? 'page' : undefined}
          onClick={onClick}
          className={cn(
            // relative z-[1]: above the gliding fill of the active item.
            'relative z-1 flex h-10 w-full shrink-0 cursor-pointer items-center gap-3 rounded-md px-3 text-left',
            'focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-700',
            active ? 'text-gray-1000' : 'text-gray-900 hover:bg-gray-100',
            'data-[needs-admin]:opacity-65!'
          )}
        >
          <Icon size={16} strokeWidth={2.25} className="shrink-0" aria-hidden="true" />
          <span className="label-14 min-w-0 flex-1 truncate">{label}</span>
          {mark}
        </button>
      </AdminOnly>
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

function SidebarNav() {
  const { status, runners, activeTab, setActiveTab } = useAppContext();
  const { showMarks, jobsRunning, activeJobs } = useShellState();
  const section = activeSection(activeTab);
  const admin = useRole() === 'admin';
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
              allowed={tab !== 'secrets' || admin}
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
      <div className="flex h-14 shrink-0 items-center gap-3 border-b pl-6 pr-3 pt-px">
        <ActrLogo kind="lockup" size={15} />
        <ServerSwitch />
      </div>
      <SidebarNav />
      <SidebarFoot />
    </aside>
  );
}
