import * as React from 'react';
import { AccessTokenBanner, Banner, DaemonStoppedBanner } from '@/components/ui/banner';
import { ToastProvider, ToastStack } from '@/components/ui/toast';
import { TooltipProvider } from '@/components/ui/tooltip';
import { useAppContext, type AppShellSlots } from '@/context/AppContext';
import { isStoppedServiceState } from '@/lib/daemon';
import { Sidebar } from './Sidebar';
import { StatusBar } from './StatusBar';
import { TopBar } from './TopBar';

export interface AppShellProps {
  children: React.ReactNode;
  slots?: AppShellSlots;
}

function useMobileDrawer(hasOpenModal: boolean) {
  const [mobileNavOpen, setMobileNavOpen] = React.useState(false);
  const mobileMenuBtnRef = React.useRef<HTMLButtonElement | null>(null);
  const wasOpenRef = React.useRef(false);

  React.useEffect(() => {
    if (mobileNavOpen) {
      wasOpenRef.current = true;
      const onKeyDown = (e: KeyboardEvent) => {
        if (e.key === 'Escape' && !hasOpenModal) setMobileNavOpen(false);
      };
      window.addEventListener('keydown', onKeyDown);
      return () => window.removeEventListener('keydown', onKeyDown);
    }
    if (wasOpenRef.current) {
      wasOpenRef.current = false;
      if (!hasOpenModal) {
        mobileMenuBtnRef.current?.focus();
      }
    }
  }, [mobileNavOpen, hasOpenModal]);

  return { mobileNavOpen, setMobileNavOpen, mobileMenuBtnRef };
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

function ShellBanners() {
  const {
    runners,
    status,
    runsSnapshotReady,
    totalRunsCount,
    serviceStatus,
    isLoading,
    isUnauthorized,
    requestError,
    serviceActionPending,
    handleStartDaemon,
  } = useAppContext();
  const isFirstStart =
    runsSnapshotReady && status?.total_runners === 0 && runners.length === 0 && totalRunsCount === 0 && !isLoading && !isUnauthorized;
  const showStopped =
    !isLoading &&
    !isUnauthorized &&
    !isFirstStart &&
    !serviceActionPending &&
    !status?.daemon_connected &&
    isStoppedServiceState(serviceStatus?.status) && serviceStatus?.status !== 'not installed';

  return (
    <>
      {isUnauthorized && <AccessTokenBanner />}
      {!isUnauthorized && showStopped && (
        <DaemonStoppedBanner onStartDaemon={() => void handleStartDaemon()} starting={serviceActionPending} />
      )}
      {!isUnauthorized && requestError && (
        <Banner kind="error">Failed to communicate with actr daemon: {requestError}</Banner>
      )}
    </>
  );
}

export function AppShell({ children, slots }: AppShellProps) {
  const { openSettings, visibleToasts, dismissToast, anyDialogOpen, isPhone } = useAppContext();
  const { mobileNavOpen, setMobileNavOpen, mobileMenuBtnRef } = useMobileDrawer(anyDialogOpen);
  const drawerInertsBackground = isPhone && mobileNavOpen;
  useHelpShortcut(openSettings);

  return (
    <TooltipProvider delayDuration={200}>
      <ToastProvider swipeDirection="right">
        <div className="flex h-screen w-screen overflow-hidden bg-actr-bg text-actr-fg font-sans">
          {mobileNavOpen && (
            <div
              onClick={() => setMobileNavOpen(false)}
              className="fixed inset-0 z-30 bg-actr-backdrop md:hidden"
              aria-hidden="true"
            />
          )}
          <Sidebar mobileOpen={mobileNavOpen} onCloseMobile={() => setMobileNavOpen(false)} />
          <div
            aria-hidden={drawerInertsBackground || undefined}
            inert={drawerInertsBackground ? true : undefined}
            className="flex min-w-0 flex-1 flex-col overflow-hidden"
          >
            <TopBar onOpenMobileMenu={() => setMobileNavOpen(true)} menuButtonRef={mobileMenuBtnRef} />
            <main className="flex-1 overflow-y-auto p-4 md:p-6 space-y-6">
              <ShellBanners />
              {children}
            </main>
            <StatusBar />
          </div>
          {slots?.renderSettingsDialog?.()}
          {slots?.renderStopDialog?.()}
          {slots?.renderToastViewport ? (
            slots.renderToastViewport()
          ) : (
            <ToastStack items={visibleToasts} onDismiss={dismissToast} />
          )}
        </div>
      </ToastProvider>
    </TooltipProvider>
  );
}
