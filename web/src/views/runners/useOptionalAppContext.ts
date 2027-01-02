import { useAppContext, type AppContextValue } from '@/context/AppContext';
import { resolveDaemonRunning } from '../dashboard/dashboardUtils';

/**
 * Reads AppContext when rendered inside AppProvider and returns null in standalone unit tests.
 */
export function useOptionalAppContext(): AppContextValue | null {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

/** True only once the server said so: while loading, nothing counts as stopped. */
export function isDaemonStopped(context: Pick<AppContextValue, 'status' | 'serviceStatus'> | null) {
  if (!context || (!context.status && !context.serviceStatus)) return false;
  return !resolveDaemonRunning(context.status, context.serviceStatus);
}
