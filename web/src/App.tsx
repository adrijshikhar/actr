import { useEffect, useState, useRef, useCallback } from 'react';
import { Power } from 'lucide-react';
import type { StatusResponse } from '@/lib/api';
import { useHashRoute, buildHashUrl } from '@/lib/router';
import { useDaemonStatus } from '@/hooks/useDaemonStatus';
import { AuthGate } from '@/components/AuthGate';
import { SidebarNav } from '@/components/layout/SidebarNav';
import { TopHeader } from '@/components/layout/TopHeader';
import { FooterStatusBar } from '@/components/layout/FooterStatusBar';
import { ErrorBoundary } from '@/components/ui/ErrorBoundary';
import { ModalDialog } from '@/components/ui/ModalDialog';
import { StateBanner } from '@/components/ui/StateBanner';
import { Button } from '@/components/ui/button';
import {
  DashboardView,
  HostVitalsView,
  RunnersView,
  HistoryView,
  SecretsView,
  RunDetailView,
} from '@/views';

export default function App() {
  const { route, navigate } = useHashRoute();
  const [authRequired, setAuthRequired] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [showStopModal, setShowStopModal] = useState(false);

  const mobileMenuBtnRef = useRef<HTMLButtonElement | null>(null);
  const stopDaemonBtnRef = useRef<HTMLButtonElement | null>(null);

  const handleAuthRequired = useCallback(() => {
    setAuthRequired(true);
  }, []);

  const {
    status,
    statusLoading,
    statusError,
    lastRefreshed,
    refreshStatus,
    serviceActionLoading,
    serviceError,
    clearServiceError,
    handleStartService,
    handleStopService,
    applyAuthenticatedStatus,
  } = useDaemonStatus({
    paused: authRequired,
    onAuthRequired: handleAuthRequired,
  });

  // Close mobile drawer automatically when viewport reaches md (>= 768px)
  useEffect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return;
    const mq = window.matchMedia('(min-width: 768px)');
    const onChange = (e: MediaQueryListEvent) => {
      if (e.matches) {
        setMobileNavOpen(false);
      }
    };
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  // Close mobile drawer on Escape
  useEffect(() => {
    if (!mobileNavOpen) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setMobileNavOpen(false);
        mobileMenuBtnRef.current?.focus();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [mobileNavOpen]);

  const handleAuthenticated = useCallback(
    (nextStatus: StatusResponse) => {
      applyAuthenticatedStatus(nextStatus);
      setAuthRequired(false);
    },
    [applyAuthenticatedStatus]
  );

  if (authRequired) {
    return <AuthGate onAuthenticated={handleAuthenticated} />;
  }

  const routeKey = `${route.tab}:${route.runId || ''}:${route.detailTab}`;

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-background text-foreground font-sans">
      <a href="#main-content" className="skip-link">
        Skip to content
      </a>

      <SidebarNav
        activeTab={route.tab}
        activeRunId={route.runId}
        status={status}
        collapsed={sidebarCollapsed}
        onToggleCollapse={() => setSidebarCollapsed((prev) => !prev)}
        mobileOpen={mobileNavOpen}
        onCloseMobile={() => setMobileNavOpen(false)}
        onNavigate={(hash) => navigate(hash)}
        onStartService={handleStartService}
        onRequestStopService={() => setShowStopModal(true)}
        serviceActionLoading={serviceActionLoading}
        stopDaemonBtnRef={stopDaemonBtnRef}
      />

      <div className="flex-1 flex flex-col min-w-0 bg-background overflow-hidden">
        <TopHeader
          activeTab={route.tab}
          activeRunId={route.runId}
          status={status}
          statusLoading={statusLoading}
          serviceActionLoading={serviceActionLoading}
          onOpenMobileNav={() => setMobileNavOpen(true)}
          onRefresh={() => refreshStatus(true)}
          onStartService={handleStartService}
          onRequestStopService={() => setShowStopModal(true)}
          mobileMenuBtnRef={mobileMenuBtnRef}
        />

        <main id="main-content" className="flex-1 overflow-y-auto p-4 sm:p-6 space-y-5">
          {statusError && (
            <StateBanner
              variant="error"
              title="Daemon communication error"
              message={statusError}
              onRetry={() => refreshStatus(true)}
            />
          )}

          {serviceError && (
            <StateBanner
              variant="error"
              title="Service action failed"
              message={serviceError}
              onDismiss={clearServiceError}
            />
          )}

          <ErrorBoundary
            key={routeKey}
            onNavigateHome={() => navigate({ tab: 'dashboard' })}
          >
            {route.tab === 'dashboard' && (
              <DashboardView
                status={status}
                onSelectRun={(runId) => navigate({ tab: 'run-detail', runId })}
                onNavigateTab={(tab) => navigate({ tab })}
                onStartService={handleStartService}
                onRequestStopService={() => setShowStopModal(true)}
                serviceActionLoading={serviceActionLoading}
                onAuthRequired={handleAuthRequired}
              />
            )}

            {route.tab === 'vitals' && (
              <HostVitalsView
                status={status}
                onRefresh={() => refreshStatus(true)}
                onAuthRequired={handleAuthRequired}
              />
            )}

            {route.tab === 'runners' && (
              <RunnersView
                onNavigateHistory={(repo) =>
                  navigate({ tab: 'history', historyFilters: { repo } })
                }
                onAuthRequired={handleAuthRequired}
              />
            )}

            {route.tab === 'history' && (
              <HistoryView
                initialFilters={route.historyFilters}
                onFiltersChange={(filters) => {
                  const target = buildHashUrl({ tab: 'history', historyFilters: filters });
                  if (typeof window !== 'undefined' && window.location.hash !== target) {
                    window.history.replaceState(null, '', target);
                  }
                }}
                onSelectRun={(runId) => navigate({ tab: 'run-detail', runId })}
                onAuthRequired={handleAuthRequired}
              />
            )}

            {route.tab === 'secrets' && (
              <SecretsView onAuthRequired={handleAuthRequired} />
            )}

            {route.tab === 'run-detail' && (
              <RunDetailView
                runId={route.runId}
                initialTab={route.detailTab}
                onTabChange={(detailTab) => {
                  if (!route.runId) return;
                  const target = buildHashUrl({
                    tab: 'run-detail',
                    runId: route.runId,
                    detailTab,
                  });
                  if (typeof window !== 'undefined' && window.location.hash !== target) {
                    window.history.replaceState(null, '', target);
                  }
                }}
                onBack={() => navigate({ tab: 'history' })}
                onAuthRequired={handleAuthRequired}
              />
            )}
          </ErrorBoundary>
        </main>

        <FooterStatusBar status={status} lastRefreshed={lastRefreshed} />
      </div>

      <ModalDialog
        open={showStopModal}
        onClose={() => {
          if (!serviceActionLoading) setShowStopModal(false);
        }}
        closeDisabled={serviceActionLoading}
        title="Stop actr Daemon?"
        footer={
          <>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setShowStopModal(false)}
              disabled={serviceActionLoading}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              disabled={serviceActionLoading}
              onClick={async () => {
                setShowStopModal(false);
                await handleStopService();
              }}
            >
              <Power className="w-3.5 h-3.5" />
              <span>Stop Service</span>
            </Button>
          </>
        }
      >
        <p className="text-[13px] leading-5 text-foreground-secondary">
          This will stop the local actr daemon service. Any active runner jobs and live log streams will be interrupted.
        </p>
      </ModalDialog>
    </div>
  );
}
