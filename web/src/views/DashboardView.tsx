import * as React from 'react';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { Button } from '@/components/ui/button';
import { Note } from '@/components/ui/note';
import { fetchName, type RunnerInfo, type RunRecord, type ServiceStatusResponse, type StatusResponse } from '@/lib/api';
import { useAppContext, type SettingsSection } from '@/context/AppContext';
import { FadeIn } from '@/components/ui/motion';
import { DashboardCountTiles } from './dashboard/DashboardCountTiles';
import { DashboardMetricGrid } from './dashboard/DashboardMetricCards';
import { DashboardPhone } from './dashboard/DashboardPhone';
import { DashboardRecentRuns } from './dashboard/DashboardRecentRuns';
import { deriveCounts, deriveDashboardState } from './dashboard/dashboardUtils';
import { useFailedRuns24h } from './dashboard/useFailedRuns24h';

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

/** Data of the page: props first (tests), the context behind them. */
function useDashboardModel(props: DashboardViewProps, ctx: ReturnType<typeof useOptionalAppContext>) {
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

  const runsKnown = ctx?.runsSnapshotReady ?? true;
  const derived = deriveDashboardState({
    status, runs, runners, serviceStatus, runsKnown,
    totalRunsCount: resolvedTotalRuns,
  });
  const shownStatus = isUnauthorized ? null : status;
  const counts = deriveCounts(derived, failedRuns?.total, shownStatus !== null, runsKnown);
  const shared = {
    status: shownStatus, slotSummary: derived.slotSummary, runnerCount: derived.runnerCount,
    daemonRunning: derived.daemonRunning, isLoading,
  };
  const reloadRuns = async () => {
    await Promise.all([(ctx?.refreshRuns ?? props.onRefresh)?.(), refreshFailedRuns()]);
  };
  return { runs, runsUnknown: !runsKnown, isLoading, isUnauthorized, derived, counts, shared, failedRuns, reloadRuns };
}

function UpdateWaitingNote() {
  const ctx = useOptionalAppContext();
  const update = ctx?.update;
  const admin = useRole() === 'admin';
  if (!ctx || update?.state !== 'waiting') return null;
  const jobs = update.jobs_running;
  const when = jobs === 0 ? 'It starts in a moment.' : `It starts when ${jobs} running ${jobs === 1 ? 'job finishes' : 'jobs finish'}.`;
  return (
    <Note
      tone="blue"
      title={`Update to v${update.latest} is waiting`}
      action={
        <AdminOnly allowed={admin}>
          <Button variant="secondary" size={ctx.isPhone ? 'large' : 'small'} onClick={() => void ctx.cancelUpdate()}>
            Cancel update
          </Button>
        </AdminOnly>
      }
    >
      {`${when} New jobs wait.`}
    </Note>
  );
}

function useUnencrypted(enabled: boolean): boolean {
  const [unencrypted, setUnencrypted] = React.useState(false);
  React.useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    fetchName(controller.signal).then(
      (info) => setUnencrypted(info.unencrypted === true),
      () => {} // No answer, no note.
    );
    return () => controller.abort();
  }, [enabled]);
  return unencrypted;
}

function UnencryptedNote() {
  return (
    <Note tone="amber" title="This connection is not encrypted">
      Others in this network can read your access key. Use an HTTPS address, or set allow_http in web.yaml if you trust the network.
    </Note>
  );
}

export function DashboardView(props: DashboardViewProps) {
  const ctx = useOptionalAppContext();
  const { runs, runsUnknown, isLoading, isUnauthorized, derived, counts, shared, failedRuns, reloadRuns } =
    useDashboardModel(props, ctx);
  const nav = useDashboardNavigation(props, ctx);
  const unencrypted = useUnencrypted(!isUnauthorized);
  const actions = {
    onSelectRun: props.onSelectRun,
    onOpenRunners: () => nav.openTab('runners'),
    onViewAll: () => nav.openTab('history'),
    onGetStarted: () => nav.openSettings('help'),
    onOpenFailed: () => { if (failedRuns) nav.openFailedHistory(failedRuns.endedSince); },
  };
  // The key makes the content fade in once, when the skeletons go.
  const fadeKey = isLoading ? 'loading' : 'content';

  if (ctx?.isPhone) {
    // Not signed in: the note of the shell is the whole page.
    if (isUnauthorized) return null;
    return (
      <FadeIn key={fadeKey} className="flex shrink-0 flex-col gap-3">
        {unencrypted && <UnencryptedNote />}
        <UpdateWaitingNote />
        <DashboardPhone
          {...shared} {...actions} runs={runs} counts={counts}
          isFirstStart={derived.isFirstStart} runsUnknown={runsUnknown} lastRefreshed={ctx.lastRefreshed}
        />
      </FadeIn>
    );
  }

  return (
    <FadeIn key={fadeKey} className="flex flex-1 flex-col gap-4">
      {!isUnauthorized && unencrypted && <UnencryptedNote />}
      {!isUnauthorized && <UpdateWaitingNote />}
      <DashboardMetricGrid
        {...shared} onOpenRunners={actions.onOpenRunners}
        onOpenVitals={() => nav.openTab('vitals')} onOpenDaemonSettings={() => nav.openSettings('daemon')}
      />
      <DashboardCountTiles counts={counts} isLoading={isLoading} onOpenFailed={actions.onOpenFailed} />
      <DashboardRecentRuns
        runs={runs} isLoading={isLoading} isUnauthorized={isUnauthorized}
        isFirstStart={derived.isFirstStart} runsUnknown={runsUnknown} onSelectRun={actions.onSelectRun}
        onViewAll={actions.onViewAll} onGetStarted={actions.onGetStarted} onReload={reloadRuns}
      />
    </FadeIn>
  );
}
