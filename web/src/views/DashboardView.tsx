import * as React from 'react';
import { Activity, CircleX, History, Server } from 'lucide-react';
import {
  fetchRuns,
  type RunnerInfo,
  type RunRecord,
  type ServiceStatusResponse,
  type StatusResponse,
} from '@/lib/api';
import { useAppContext, type SettingsSection } from '@/context/AppContext';
import { CountTile } from '@/components/ui/card';
import { TooltipProvider } from '@/components/ui/tooltip';
import { DashboardMetricGrid } from './dashboard/DashboardMetricCards';
import { DashboardRecentRuns } from './dashboard/DashboardRecentRuns';
import { deriveDashboardState } from './dashboard/dashboardUtils';

export interface DashboardViewProps {
  status: StatusResponse | null;
  runs: RunRecord[];
  runners: RunnerInfo[];
  totalRunsCount?: number;
  isLoading?: boolean;
  isUnauthorized?: boolean;
  serviceStatus?: ServiceStatusResponse | null;
  onSelectRun: (id: string) => void;
  onNavigateTab?: (tab: string) => void;
  onOpenHistoryWithStatus?: (statusFilter: string, endedSince: string) => void;
  onOpenSettings?: (section?: SettingsSection) => void;
  onStartDaemon?: () => void;
  onToggleService?: () => void;
  serviceActionLoading?: boolean;
  onRefresh?: () => void;
}

const EMPTY_RUNS: RunRecord[] = [];
const EMPTY_RUNNERS: RunnerInfo[] = [];

function useOptionalAppContext() {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

const FAILED_WINDOW_MS = 24 * 60 * 60 * 1000;

function useFailedRuns24h(
  enabled: boolean,
  totalRunsCount: number | undefined,
  activeJobs: number | undefined
) {
  const [failedRuns, setFailedRuns] = React.useState<{ total: number; endedSince: string } | null>(null);
  const ctrlRef = React.useRef<AbortController | null>(null);

  const refreshFailedRuns = React.useCallback(async () => {
    if (!enabled) return;
    ctrlRef.current?.abort();
    const ctrl = new AbortController();
    ctrlRef.current = ctrl;
    const endedSince = new Date(Date.now() - FAILED_WINDOW_MS).toISOString();
    try {
      const { total } = await fetchRuns({ limit: 1, status: 'failed', ended_since: endedSince }, ctrl.signal);
      if (!ctrl.signal.aborted) setFailedRuns({ total, endedSince });
    } catch {
      if (!ctrl.signal.aborted) setFailedRuns(null);
    }
  }, [enabled]);

  React.useEffect(() => {
    if (!enabled) {
      setFailedRuns(null);
      return;
    }
    void refreshFailedRuns();
    const timer = setInterval(() => void refreshFailedRuns(), 60_000);
    return () => {
      clearInterval(timer);
      ctrlRef.current?.abort();
    };
  }, [enabled, refreshFailedRuns, totalRunsCount, activeJobs]);

  return { failedRuns, refreshFailedRuns };
}

function DashboardCountsGrid(props: {
  activeJobsCount: number;
  failedIn24h: number | undefined;
  runnerCount: number;
  totalRunsCount: number;
  daemonRunning: boolean;
  hasStatus: boolean;
  isLoading: boolean;
  isUnauthorized: boolean;
  onOpenFailedHistory: () => void;
}) {
  const showFigures = !props.isUnauthorized && props.hasStatus;
  const activeVal = showFigures && props.daemonRunning ? props.activeJobsCount : '—';
  const failedVal = showFigures ? (props.failedIn24h ?? '—') : '—';
  const runnersVal = showFigures ? props.runnerCount : '—';
  const totalVal = showFigures ? props.totalRunsCount : '—';

  return (
    <div className="grid grid-cols-2 xl:grid-cols-4 gap-3 md:gap-4">
      <CountTile
        label="Active jobs"
        figure={activeVal}
        icon={<Activity className="h-4 w-4" />}
        loading={props.isLoading}
      />
      <CountTile
        label="Failed in 24 hours"
        figure={failedVal}
        icon={<CircleX className="h-4 w-4" />}
        highlightError={showFigures && (props.failedIn24h ?? 0) > 0}
        loading={props.isLoading}
        onClick={showFigures && props.failedIn24h !== undefined ? props.onOpenFailedHistory : undefined}
      />
      <CountTile
        label="Runners"
        figure={runnersVal}
        icon={<Server className="h-4 w-4" />}
        loading={props.isLoading}
      />
      <CountTile
        label="Runs in history"
        figure={totalVal}
        icon={<History className="h-4 w-4" />}
        loading={props.isLoading}
      />
    </div>
  );
}

function useDashboardNavigation(
  props: DashboardViewProps,
  ctx: ReturnType<typeof useOptionalAppContext>
) {
  const openTab = (tab: string) => {
    if (props.onNavigateTab) props.onNavigateTab(tab);
    else ctx?.setActiveTab(tab as Parameters<NonNullable<typeof ctx>['setActiveTab']>[0]);
  };
  const openSettings = (section: SettingsSection) => {
    if (props.onOpenSettings) props.onOpenSettings(section);
    else ctx?.openSettings(section);
  };
  const openFailedHistory = (endedSince: string) => {
    if (props.onOpenHistoryWithStatus) props.onOpenHistoryWithStatus('failed', endedSince);
    else if (ctx?.openHistoryWithStatus) ctx.openHistoryWithStatus('failed', endedSince);
    else openTab('history');
  };
  return { openTab, openSettings, openFailedHistory };
}

function useRefreshBinding(
  refreshHandlerRef: React.MutableRefObject<(() => void | Promise<void>) | null> | undefined,
  handler: () => void | Promise<void>
) {
  React.useEffect(() => {
    if (!refreshHandlerRef) return;
    refreshHandlerRef.current = handler;
    return () => {
      if (refreshHandlerRef.current === handler) {
        refreshHandlerRef.current = null;
      }
    };
  }, [refreshHandlerRef, handler]);
}

export function DashboardView(props: DashboardViewProps) {
  const ctx = useOptionalAppContext();
  const status = props.status ?? ctx?.status ?? null;
  const runs = props.runs ?? ctx?.runs ?? EMPTY_RUNS;
  const runners = props.runners ?? ctx?.runners ?? EMPTY_RUNNERS;
  const isLoading = props.isLoading ?? ctx?.isLoading ?? false;
  const isUnauthorized = props.isUnauthorized ?? ctx?.isUnauthorized ?? false;
  const serviceStatus = props.serviceStatus ?? ctx?.serviceStatus ?? null;
  const resolvedTotalRuns = props.totalRunsCount ?? ctx?.totalRunsCount;
  const { failedRuns, refreshFailedRuns } = useFailedRuns24h(
    status !== null && !isUnauthorized,
    resolvedTotalRuns,
    status?.active_jobs
  );
  useRefreshBinding(ctx?.refreshHandlerRef, refreshFailedRuns);

  const derived = deriveDashboardState({
    status, runs, runners, serviceStatus,
    totalRunsCount: resolvedTotalRuns,
  });
  const nav = useDashboardNavigation(props, ctx);
  const isPhone = ctx?.isPhone ?? false;

  return (
    <TooltipProvider delayDuration={200}>
      <div className="space-y-6">
        <DashboardMetricGrid
          status={status} slotSummary={derived.slotSummary} runnerCount={derived.runnerCount}
          daemonRunning={derived.daemonRunning} isLoading={isLoading} isUnauthorized={isUnauthorized}
          isPhone={isPhone} onOpenRunners={() => nav.openTab('runners')}
          onOpenVitals={() => nav.openTab('vitals')} onOpenDaemonSettings={() => nav.openSettings('daemon')}
        />
        <DashboardCountsGrid
          activeJobsCount={derived.activeJobsCount} failedIn24h={failedRuns?.total}
          runnerCount={derived.runnerCount} totalRunsCount={derived.totalRunsCount}
          daemonRunning={derived.daemonRunning} hasStatus={status !== null}
          isLoading={isLoading} isUnauthorized={isUnauthorized}
          onOpenFailedHistory={() => { if (failedRuns) nav.openFailedHistory(failedRuns.endedSince); }}
        />
        <DashboardRecentRuns
          runs={runs} isLoading={isLoading} isUnauthorized={isUnauthorized}
          isFirstStart={derived.isFirstStart} isPhone={isPhone} onSelectRun={props.onSelectRun}
          onViewAll={() => nav.openTab('history')} onGetStarted={() => nav.openSettings('help')}
        />
      </div>
    </TooltipProvider>
  );
}
