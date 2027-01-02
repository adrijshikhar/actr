import * as React from 'react';
import { AnimateUIProvider } from '@animate-ui/react/provider';
import { AppShell } from '@/components/shell/AppShell';
import { StopDaemonDialog, shouldConfirmStop } from '@/components/dialogs/StopDaemonDialog';
import { ShownKeyDialog } from '@/components/settings/KeyDialogs';
import { SettingsDialog } from '@/components/settings/SettingsDialog';
import { AppToastViewport } from '@/components/toasts/AppToastViewport';
import { AppProvider, useAppContext, type AppShellSlots, type NavTab } from '@/context/AppContext';
import { isRunningStatus } from '@/lib/status';
import { DaemonLogView } from '@/views/DaemonLogView';
import {
  DashboardView,
  HistoryView,
  HostVitalsView,
  RunDetailView,
  RunnersView,
  SecretsView,
} from '@/views';
import { LoginPage } from '@/views/LoginPage';

function ActiveView() {
  const ctx = useAppContext();
  const { status, runs, runners, secrets, activeTab, setActiveTab, activeRunId, openRunDetail, goBackTo } = ctx;
  const activeJobs = Math.max(
    status?.active_jobs ?? 0,
    runs.filter((r) => isRunningStatus(r.status)).length
  );

  switch (activeTab) {
    case 'dashboard':
      return (
        <DashboardView
          status={status}
          runs={runs}
          runners={runners}
          onSelectRun={openRunDetail}
          onNavigateTab={(tab) => setActiveTab(tab as NavTab)}
          onToggleService={() => {
            if (status?.daemon_connected) {
              if (shouldConfirmStop(activeJobs, ctx.servers.others)) {
                ctx.setStopModalOpen(true);
              } else {
                void ctx.handleStopDaemon();
              }
            } else {
              void ctx.handleStartDaemon();
            }
          }}
          serviceActionLoading={ctx.serviceActionPending}
          onRefresh={ctx.refreshAll}
        />
      );
    case 'vitals':
      return <HostVitalsView status={status} runners={runners} onRefresh={ctx.refreshAll} />;
    case 'runners':
    case 'runner-log':
      return <RunnersView runners={runners} onRefresh={ctx.refreshRunners} />;
    case 'history':
      return <HistoryView runs={runs} onSelectRun={openRunDetail} onRefresh={ctx.refreshRuns} />;
    case 'secrets':
      return <SecretsView secrets={secrets} onRefresh={ctx.refreshSecrets} />;
    case 'run-detail':
      return <RunDetailView runId={activeRunId} onBack={() => goBackTo('history')} />;
  }
}

const APP_SLOTS: AppShellSlots = {
  renderSettingsDialog: () => <SettingsDialog />,
  renderStopDialog: () => <StopDaemonDialog />,
  renderToastViewport: () => <AppToastViewport />,
  renderDaemonLog: () => <DaemonLogView />,
};

function Gate({ onLogin }: { onLogin: () => void }) {
  const { isUnauthorized, serverProblem } = useAppContext();
  if (isUnauthorized && !serverProblem) return <LoginPage onDone={onLogin} />;
  return (
    <AppShell slots={APP_SLOTS}>
      <ActiveView />
    </AppShell>
  );
}

export default function App() {
  // A login starts the data afresh; a reload would lose a proof that the browser could not store.
  const [login, setLogin] = React.useState(0);
  return (
    <AnimateUIProvider tempo={0.8} reducedMotion="user" checkAnimation="draw">
      <AppProvider key={login}>
        <Gate onLogin={() => setLogin((n) => n + 1)} />
        <ShownKeyDialog />
      </AppProvider>
    </AnimateUIProvider>
  );
}

export type { AppShellSlots };
