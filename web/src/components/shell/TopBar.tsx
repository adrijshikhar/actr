import * as React from 'react';
import { Menu, RefreshCw } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { useAppContext, type NavTab } from '@/context/AppContext';
import { cn } from '@/lib/utils';

const PAGE_TITLES: Record<NavTab, string> = {
  dashboard: 'Dashboard',
  vitals: 'Host vitals',
  runners: 'Runners',
  history: 'History',
  secrets: 'Secrets',
  'run-detail': 'Run detail',
};

interface TopBarProps {
  onOpenMobileMenu: () => void;
  menuButtonRef: React.RefObject<HTMLButtonElement | null>;
}

export function TopBar({ onOpenMobileMenu, menuButtonRef }: TopBarProps) {
  const { activeTab, isLoading, isRefreshing, isPhone, refreshAll } = useAppContext();

  return (
    <header className="flex h-14 flex-shrink-0 items-center justify-between border-b border-actr-border bg-actr-surface px-4 md:px-6 select-none">
      <div className="flex items-center gap-2 min-w-0">
        <button
          ref={menuButtonRef}
          type="button"
          onClick={onOpenMobileMenu}
          aria-label="Open navigation menu"
          className="inline-flex h-11 w-11 -ml-2 items-center justify-center rounded-actr text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface md:hidden cursor-pointer"
        >
          <Menu className="h-5 w-5" aria-hidden="true" />
        </button>
        <h1 className="text-[18px] leading-[24px] font-semibold text-actr-heading truncate">
          {PAGE_TITLES[activeTab]}
        </h1>
      </div>

      <Button
        variant="ghost"
        size={isPhone ? 'phone' : 'default'}
        onClick={() => void refreshAll()}
        disabled={isLoading || isRefreshing}
        aria-label="Refresh"
      >
        <RefreshCw className={cn('h-3.5 w-3.5', isRefreshing && 'animate-spin')} aria-hidden="true" />
        <span>Refresh</span>
      </Button>
    </header>
  );
}
