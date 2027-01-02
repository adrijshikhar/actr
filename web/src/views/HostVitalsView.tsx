import * as React from 'react';
import type { RunnerInfo, StatusResponse } from '@/lib/api';
import { useAppContext } from '@/context/AppContext';
import { TopBarActions } from '@/components/shell/TopBarSlots';
import { Note } from '@/components/ui/note';
import { VitalsCards } from './vitals/VitalsCards';
import { VitalsCharts } from './vitals/VitalsCharts';
import { VitalsToolbar } from './vitals/VitalsToolbar';
import { useMetricsFeed } from './vitals/useMetricsFeed';
import { buildReadings } from './vitals/vitalsReadings';
import {
  DEFAULT_TIME_WINDOW_SEC,
  hasRunningJobs,
  type RefreshCadence,
} from './vitals/vitalsUtils';

export interface HostVitalsViewProps {
  status?: StatusResponse | null;
  runners?: RunnerInfo[];
  isLoading?: boolean;
  isUnauthorized?: boolean;
  isPhone?: boolean;
  onRefresh?: () => void;
}

function useOptionalAppContext() {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

function useVitalsToolbarState(
  status: StatusResponse | null,
  isUnauthorized: boolean,
  refreshHandlerRef?: React.MutableRefObject<(() => void | Promise<void>) | null>
) {
  const [timeWindow, setTimeWindow] = React.useState<number>(DEFAULT_TIME_WINDOW_SEC);
  const [refreshCadence, setRefreshCadence] = React.useState<RefreshCadence>('5');
  const [isPaused, setIsPaused] = React.useState<boolean>(false);
  const feed = useMetricsFeed({ isUnauthorized, timeWindow, refreshCadence, isPaused, status });

  React.useEffect(() => {
    if (!refreshHandlerRef) return;
    const handler = async () => {
      await feed.loadHistory();
      feed.lastRenderRef.current = Date.now();
      feed.syncVisible();
    };
    refreshHandlerRef.current = handler;
    return () => { if (refreshHandlerRef.current === handler) refreshHandlerRef.current = null; };
  }, [refreshHandlerRef, feed.loadHistory, feed.syncVisible, feed.lastRenderRef]);

  const handleTogglePause = () => {
    const nextPaused = !isPaused;
    setIsPaused(nextPaused);
    setRefreshCadence(nextPaused ? 'off' : '5');
    if (!nextPaused) { feed.lastRenderRef.current = Date.now(); feed.syncVisible(); }
  };

  const handleCadenceChange = (val: RefreshCadence) => {
    setRefreshCadence(val);
    const paused = val === 'off';
    setIsPaused(paused);
    if (!paused) { feed.lastRenderRef.current = Date.now(); feed.syncVisible(); }
  };

  return { timeWindow, setTimeWindow, refreshCadence, isPaused, visibleMetrics: feed.visibleMetrics, disconnected: feed.disconnected, handleTogglePause, handleCadenceChange };
}

export function HostVitalsView(props: HostVitalsViewProps) {
  const ctx = useOptionalAppContext();
  const status = props.status ?? ctx?.status ?? null;
  const isLoading = props.isLoading ?? ctx?.isLoading ?? false;
  const isUnauthorized = props.isUnauthorized ?? ctx?.isUnauthorized ?? false;
  const isPhone = props.isPhone ?? ctx?.isPhone ?? false;
  const state = useVitalsToolbarState(status, isUnauthorized, ctx?.refreshHandlerRef);
  const latest = state.visibleMetrics[state.visibleMetrics.length - 1];
  const hasActiveJob = hasRunningJobs(status);
  const readings = buildReadings({ status, latest, hasActiveJob, isUnauthorized });

  const toolbar = (
    <VitalsToolbar
      timeWindow={state.timeWindow}
      refreshCadence={state.refreshCadence}
      isPaused={state.isPaused}
      isPhone={isPhone}
      onTimeWindowChange={state.setTimeWindow}
      onCadenceChange={state.handleCadenceChange}
      onTogglePause={state.handleTogglePause}
    />
  );

  return (
    <div className={isPhone ? 'flex flex-col gap-3' : 'flex flex-1 flex-col gap-4'}>
      {isPhone ? toolbar : <TopBarActions>{toolbar}</TopBarActions>}
      {state.disconnected && !isUnauthorized && (
        <Note tone="amber">Live values stopped. Trying again. The figures may be old.</Note>
      )}
      {!isPhone && <VitalsCards readings={readings} isLoading={isLoading} />}
      <VitalsCharts
        samples={state.visibleMetrics}
        readings={readings}
        totalMemoryBytes={status?.host_mem_total}
        hasActiveJob={hasActiveJob}
        isUnauthorized={isUnauthorized}
        isPhone={isPhone}
        isLoading={isLoading}
      />
    </div>
  );
}
