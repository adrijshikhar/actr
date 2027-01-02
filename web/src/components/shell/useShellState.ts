import { useAppContext } from '@/context/AppContext';
import { isStoppedServiceState } from '@/lib/daemon';
import { isRunningStatus } from '@/lib/status';

export type DaemonState = 'running' | 'stopping' | 'stopped' | 'unknown';

function resolveDaemonState(connected?: boolean, service?: string): DaemonState {
  if (service === 'stopping') return 'stopping';
  if (connected || service === 'running') return 'running';
  return isStoppedServiceState(service) ? 'stopped' : 'unknown';
}

/** What the sidebar, bottom bar and status bar all read. */
export function useShellState() {
  const { status, serviceStatus, runs, isLoading, isUnauthorized } = useAppContext();
  const daemon = resolveDaemonState(status?.daemon_connected, serviceStatus?.status);
  const activeJobs = Math.max(
    status?.active_jobs ?? 0,
    runs.filter((r) => isRunningStatus(r.status)).length
  );
  const showMarks = !isLoading && !isUnauthorized;
  return { daemon, activeJobs, showMarks, jobsRunning: showMarks && daemon === 'running' && activeJobs > 0 };
}
