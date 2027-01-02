import * as React from 'react';
import { FadeIn } from '@/components/ui/motion';
import { ToastProvider, ToastStack } from '@/components/ui/toast';
import { TooltipProvider } from '@/components/ui/tooltip';
import { useAppContext, type AppShellSlots } from '@/context/AppContext';
import { BottomBar } from './BottomBar';
import { PageBoundary } from './PageBoundary';
import { PhoneTopBar } from './PhoneTopBar';
import { ServerNotes } from './ServerNotes';
import { ShellBanners } from './ShellBanners';
import { Sidebar } from './Sidebar';
import { StatusBar } from './StatusBar';
import { TopBar } from './TopBar';
import { TopBarProvider } from './TopBarSlots';

export interface AppShellProps {
  children: React.ReactNode;
  slots?: AppShellSlots;
}

function useHelpShortcut(openSettings: (section?: 'help') => void) {
  React.useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.key !== '?' || e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target?.isContentEditable) {
        return;
      }
      e.preventDefault();
      openSettings('help');
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [openSettings]);
}

// The bar, its 1 px line and the home indicator. Floating buttons and toasts sit above it.
const PHONE_BOTTOM_BAR = 'calc(57px + env(safe-area-inset-bottom))';

export function AppShell({ children, slots }: AppShellProps) {
  const { openSettings, visibleToasts, dismissToast, isPhone, activeTab, activeRunId } = useAppContext();
  useHelpShortcut(openSettings);
  // The runner log is the same view as Runners: a new key there would remount it.
  const page = activeTab === 'runner-log' ? 'runners' : activeTab;
  const frameStyle = { '--bottom-bar': isPhone ? PHONE_BOTTOM_BAR : '0px' } as React.CSSProperties;

  return (
    <TooltipProvider delayDuration={200}>
      <ToastProvider swipeDirection="right">
        <TopBarProvider>
          <div style={frameStyle} className="flex h-dvh w-full overflow-hidden bg-background-200 font-sans text-gray-1000">
            {!isPhone && <Sidebar />}
            <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
              {isPhone ? <PhoneTopBar /> : <TopBar />}
              <main className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4 md:gap-4">
                <ServerNotes />
                <ShellBanners />
                <FadeIn key={page} className="flex flex-1 flex-col gap-3 md:gap-4">
                  <PageBoundary resetKey={`${activeTab} ${activeRunId}`}>{children}</PageBoundary>
                </FadeIn>
              </main>
              {isPhone ? <BottomBar /> : <StatusBar />}
            </div>
            {slots?.renderSettingsDialog?.()}
            {slots?.renderStopDialog?.()}
            {slots?.renderDaemonLog?.()}
            {slots?.renderToastViewport ? (
              slots.renderToastViewport()
            ) : (
              <ToastStack items={visibleToasts} onDismiss={dismissToast} />
            )}
          </div>
        </TopBarProvider>
      </ToastProvider>
    </TooltipProvider>
  );
}
