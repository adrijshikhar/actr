import { AnimateIcon } from '@animate-ui/react/icons';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { useAppContext } from '@/context/AppContext';
import { cn } from '@/lib/utils';
import { activeSection, NAV_ITEMS } from './navItems';
import { useShellState } from './useShellState';

export function BottomBar() {
  const { activeTab, setActiveTab, daemonLogOpen } = useAppContext();
  const { jobsRunning, activeJobs } = useShellState();
  const admin = useRole() === 'admin';
  const section = daemonLogOpen ? null : activeSection(activeTab);

  return (
    <nav
      aria-label="Primary navigation"
      className="flex shrink-0 border-t bg-background-200 pb-[env(safe-area-inset-bottom)] select-none"
    >
      {NAV_ITEMS.map(({ tab, label, icon: Icon }) => {
        const active = section === tab;
        return (
          <AnimateIcon key={tab} animateOnHover asChild>
            <AdminOnly allowed={tab !== 'secrets' || admin}>
              <button
                type="button"
                aria-current={active ? 'page' : undefined}
                onClick={() => setActiveTab(tab)}
                className={cn(
                  'relative flex h-14 min-w-0 flex-1 cursor-pointer flex-col items-center justify-center gap-1',
                  'focus-visible:outline-solid focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-blue-700',
                  active ? 'text-gray-1000' : 'text-gray-900',
                  'data-[needs-admin]:opacity-65!'
                )}
              >
                <Icon size={20} strokeWidth={1.8} aria-hidden="true" />
                <span className={cn('label-12 truncate', active && 'font-medium')}>{label}</span>
                {tab === 'history' && jobsRunning && (
                  <span className="absolute left-[calc(50%+8px)] top-1.5 h-2 w-2 rounded-full bg-blue-700">
                    <span className="sr-only">{activeJobs} active</span>
                  </span>
                )}
              </button>
            </AdminOnly>
          </AnimateIcon>
        );
      })}
    </nav>
  );
}
