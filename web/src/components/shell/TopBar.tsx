import { ArrowLeft } from '@/components/animate-ui/icons/arrow-left';
import { IconButton } from '@/components/ui/button';
import { useAppContext, type NavTab } from '@/context/AppContext';
import { useTopBarSlots } from './TopBarSlots';

export const PAGE_TITLES: Record<NavTab, string> = {
  dashboard: 'Dashboard',
  vitals: 'Host vitals',
  runners: 'Runners',
  'runner-log': 'Runner log',
  history: 'History',
  secrets: 'Secrets',
  'run-detail': 'Run detail',
};

export function TopBar() {
  const { activeTab } = useAppContext();
  const { options, setExtraEl, setActionsEl } = useTopBarSlots();

  return (
    <header className="flex h-14 shrink-0 items-center gap-3 border-b px-4 pt-px select-none">
      {options.onBack && (
        <IconButton label="Back" icon={ArrowLeft} onClick={options.onBack} />
      )}
      <div className="flex min-w-0 flex-1 items-center gap-3">
        <h1 className="heading-16 truncate text-gray-1000">{options.title ?? PAGE_TITLES[activeTab]}</h1>
        <div ref={setExtraEl} className="flex items-center gap-3 empty:hidden" />
      </div>
      <div ref={setActionsEl} className="flex shrink-0 items-center gap-3 empty:hidden" />
    </header>
  );
}
