import { AppShell } from '@/components/shell/AppShell';
import { AppProvider, useAppContext, type AppShellSlots, type NavTab } from '@/context/AppContext';
import {
  DashboardView,
  HistoryView,
  HostVitalsView,
  RunDetailView,
  RunnersView,
  SecretsView,
} from '@/views';

function ActiveView() {
  const ctx = useAppContext();
  const { status, runs, runners, secrets, activeTab, setActiveTab, activeRunId, openRunDetail } = ctx;

  switch (activeTab) {
    case 'dashboard':
      return (
        <DashboardView
          status={status}
          runs={runs}
          runners={runners}
          onSelectRun={openRunDetail}
          onNavigateTab={(tab) => setActiveTab(tab as NavTab)}
          onToggleService={() =>
            status?.daemon_connected ? ctx.handleStopDaemon() : ctx.handleStartDaemon()
          }
          serviceActionLoading={ctx.serviceActionPending}
          onRefresh={ctx.refreshAll}
        />
      );
    case 'vitals':
      return <HostVitalsView status={status} runners={runners} onRefresh={ctx.refreshAll} />;
    case 'runners':
      return <RunnersView runners={runners} onRefresh={ctx.refreshRunners} />;
    case 'history':
      return <HistoryView runs={runs} onSelectRun={openRunDetail} onRefresh={ctx.refreshRuns} />;
    case 'secrets':
      return <SecretsView secrets={secrets} onRefresh={ctx.refreshSecrets} />;
    case 'run-detail':
      return <RunDetailView runId={activeRunId} onBack={() => setActiveTab('history')} />;
  }
}

export default function App() {
  return (
    <AppProvider>
      <AppShell>
        <ActiveView />
      </AppShell>
    </AppProvider>
  );
}

export type { AppShellSlots };
