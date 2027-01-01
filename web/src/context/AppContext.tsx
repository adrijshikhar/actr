import * as React from 'react';
import {
  fetchServiceStatus,
  isUnauthorizedError,
  startService,
  stopService,
  type RunnerInfo,
  type RunRecord,
  type SecretMetadata,
  type ServiceStatusResponse,
  type StatusResponse,
} from '@/lib/api';
import { getStoredLogTimes, setStoredLogTimes, type LogTimeMode } from '@/lib/format';
import {
  applyTheme,
  getStoredTheme,
  setThemePreference,
  subscribeSystemTheme,
  type ThemePreference,
} from '@/lib/theme';
import type { ToastItem, ToastItemInput } from '@/lib/toast-queue';
import { useDashboardData } from './useDashboardData';
import { useIsPhone, useToastController } from './useToastController';

export type NavTab = 'dashboard' | 'vitals' | 'runners' | 'history' | 'secrets' | 'run-detail';
export type SettingsSection = 'general' | 'daemon' | 'updates' | 'storage' | 'shortcuts' | 'help';

export interface AppShellSlots {
  renderSettingsDialog?: () => React.ReactNode;
  renderStopDialog?: () => React.ReactNode;
  renderToastViewport?: () => React.ReactNode;
}

export interface AppContextValue {
  status: StatusResponse | null;
  runs: RunRecord[];
  totalRunsCount: number;
  runners: RunnerInfo[];
  secrets: SecretMetadata[];
  serviceStatus: ServiceStatusResponse | null;
  isLoading: boolean;
  isRefreshing: boolean;
  isUnauthorized: boolean;
  connectionLost: boolean;
  requestError: string | null;
  lastRefreshed: Date | null;
  activeTab: NavTab;
  setActiveTab: (tab: NavTab) => void;
  activeRunId: string | null;
  openRunDetail: (runId: string) => void;
  historyInitialStatus: string | null;
  openHistoryWithStatus: (statusFilter: string | null) => void;
  refreshHandlerRef: React.MutableRefObject<(() => void | Promise<void>) | null>;
  refreshAll: () => Promise<void>;
  refreshRunners: () => Promise<void>;
  refreshRuns: () => Promise<void>;
  refreshSecrets: () => Promise<void>;
  settingsSection: SettingsSection | null;
  openSettings: (section?: SettingsSection) => void;
  closeSettings: () => void;
  stopModalOpen: boolean;
  setStopModalOpen: (open: boolean) => void;
  serviceActionPending: boolean;
  handleStartDaemon: () => Promise<void>;
  handleStopDaemon: () => Promise<void>;
  updateAvailable: boolean;
  setUpdateAvailable: (available: boolean) => void;
  theme: ThemePreference;
  setTheme: (next: ThemePreference) => void;
  logTimes: LogTimeMode;
  setLogTimes: (next: LogTimeMode) => void;
  visibleToasts: ToastItem[];
  pushToast: (toast: ToastItemInput) => void;
  dismissToast: (id: string) => void;
  setExternalDialogOpen: (open: boolean) => void;
  anyDialogOpen: boolean;
  isPhone: boolean;
}

const AppContext = React.createContext<AppContextValue | null>(null);

async function runStartConfirmation(
  setServiceStatus: (s: ServiceStatusResponse | null) => void,
  pollGlobal: () => Promise<boolean>,
  pushToast: (t: ToastItemInput) => void,
  retry: () => void
) {
  const ok = await pollGlobal();
  if (!ok) return;
  const svc = await fetchServiceStatus();
  setServiceStatus(svc);
  if (svc.status === 'running') {
    pushToast({ id: `daemon-started-${Date.now()}`, kind: 'success', title: 'Daemon started' });
  } else {
    pushToast({
      id: `daemon-start-stopped-${Date.now()}`,
      kind: 'error',
      title: 'It started and then stopped',
      description: 'The cause is in ~/.actr/daemon.log',
      action: { label: 'Try again', onClick: retry },
    });
  }
}

async function runStopConfirmation(
  setServiceStatus: (s: ServiceStatusResponse | null) => void,
  pollGlobal: () => Promise<boolean>,
  pushToast: (t: ToastItemInput) => void,
  retry: () => void
) {
  const ok = await pollGlobal();
  if (!ok) return;
  const svc = await fetchServiceStatus();
  setServiceStatus(svc);
  if (svc.status === 'stopped' || svc.status === 'installed/stopped') {
    pushToast({ id: `daemon-stopped-${Date.now()}`, kind: 'success', title: 'Daemon stopped' });
  } else {
    pushToast({
      id: `daemon-stop-err-${Date.now()}`,
      kind: 'error',
      title: 'Could not stop daemon',
      description: 'The daemon is still running.',
      action: { label: 'Try again', onClick: retry },
    });
  }
}

function makeToast(idPrefix: string, title: string, description: string, retry: () => void): ToastItemInput {
  return {
    id: `${idPrefix}-${Date.now()}`,
    kind: 'error',
    title,
    description,
    action: { label: 'Try again', onClick: retry },
  };
}

function useStartDaemonAction(
  inFlightRef: React.MutableRefObject<boolean>,
  setPending: (v: boolean) => void,
  pollGlobal: () => Promise<boolean>,
  setServiceStatus: (s: ServiceStatusResponse | null) => void,
  pushToast: (t: ToastItemInput) => void
) {
  const startDaemon = React.useCallback(async () => {
    if (inFlightRef.current) return;
    inFlightRef.current = true;
    setPending(true);
    try {
      try {
        await startService();
      } catch (err) {
        if (isUnauthorizedError(err)) { await pollGlobal(); return; }
        pushToast(makeToast('daemon-start-err', 'The start command failed', 'The cause is in ~/.actr/web.log', () => void startDaemon()));
        return;
      }
      try {
        await runStartConfirmation(setServiceStatus, pollGlobal, pushToast, () => void startDaemon());
      } catch (err) {
        if (isUnauthorizedError(err)) { await pollGlobal(); return; }
        pushToast(makeToast('daemon-start-stopped', 'It started and then stopped', 'The cause is in ~/.actr/daemon.log', () => void startDaemon()));
      }
    } finally {
      inFlightRef.current = false;
      setPending(false);
    }
  }, [inFlightRef, setPending, pollGlobal, pushToast, setServiceStatus]);
  return startDaemon;
}

function useStopDaemonAction(
  inFlightRef: React.MutableRefObject<boolean>,
  setPending: (v: boolean) => void,
  pollGlobal: () => Promise<boolean>,
  setServiceStatus: (s: ServiceStatusResponse | null) => void,
  pushToast: (t: ToastItemInput) => void
) {
  const stopDaemon = React.useCallback(async () => {
    if (inFlightRef.current) return;
    inFlightRef.current = true;
    setPending(true);
    try {
      await stopService();
      await runStopConfirmation(setServiceStatus, pollGlobal, pushToast, () => void stopDaemon());
    } catch (err) {
      if (isUnauthorizedError(err)) { await pollGlobal(); return; }
      const desc = err instanceof Error ? err.message : 'Unable to stop daemon';
      pushToast(makeToast('daemon-stop-err', 'Could not stop daemon', desc, () => void stopDaemon()));
    } finally {
      inFlightRef.current = false;
      setPending(false);
    }
  }, [inFlightRef, setPending, pollGlobal, pushToast, setServiceStatus]);
  return stopDaemon;
}

function useServiceActions(
  pollGlobal: () => Promise<boolean>,
  setServiceStatus: (s: ServiceStatusResponse | null) => void,
  pushToast: (t: ToastItemInput) => void
) {
  const [serviceActionPending, setServiceActionPending] = React.useState(false);
  const inFlightRef = React.useRef(false);
  const handleStartDaemon = useStartDaemonAction(inFlightRef, setServiceActionPending, pollGlobal, setServiceStatus, pushToast);
  const handleStopDaemon = useStopDaemonAction(inFlightRef, setServiceActionPending, pollGlobal, setServiceStatus, pushToast);
  return { serviceActionPending, handleStartDaemon, handleStopDaemon };
}

function useThemeState() {
  const [theme, setThemeState] = React.useState<ThemePreference>(() => getStoredTheme());
  const [logTimes, setLogTimesState] = React.useState<LogTimeMode>(() => getStoredLogTimes());

  React.useEffect(() => {
    applyTheme(theme);
    if (theme !== 'system') return;
    return subscribeSystemTheme(() => applyTheme('system'));
  }, [theme]);

  const setTheme = React.useCallback((next: ThemePreference) => {
    setThemePreference(next);
    setThemeState(next);
  }, []);

  const setLogTimes = React.useCallback((next: LogTimeMode) => {
    setStoredLogTimes(next);
    setLogTimesState(next);
  }, []);

  return { theme, setTheme, logTimes, setLogTimes };
}

function useNavigationState() {
  const [activeTab, setActiveTab] = React.useState<NavTab>('dashboard');
  const [activeRunId, setActiveRunId] = React.useState<string | null>(null);
  const [historyInitialStatus, setHistoryInitialStatus] = React.useState<string | null>(null);
  const [settingsSection, setSettingsSection] = React.useState<SettingsSection | null>(null);
  const [stopModalOpen, setStopModalOpen] = React.useState(false);
  const [externalDialogOpen, setExternalDialogOpen] = React.useState(false);
  const [updateAvailable, setUpdateAvailable] = React.useState(false);

  const openRunDetail = React.useCallback((runId: string) => {
    setActiveRunId(runId);
    setActiveTab('run-detail');
  }, []);

  const openHistoryWithStatus = React.useCallback((statusFilter: string | null) => {
    setHistoryInitialStatus(statusFilter);
    setActiveTab('history');
  }, []);

  const openSettings = React.useCallback((section: SettingsSection = 'general') => {
    setSettingsSection(section);
  }, []);

  const closeSettings = React.useCallback(() => {
    setSettingsSection(null);
  }, []);

  return {
    activeTab, setActiveTab, activeRunId, openRunDetail,
    historyInitialStatus, openHistoryWithStatus,
    settingsSection, openSettings, closeSettings,
    stopModalOpen, setStopModalOpen, externalDialogOpen, setExternalDialogOpen,
    updateAvailable, setUpdateAvailable,
  };
}

export function AppProvider({ children }: { children: React.ReactNode }) {
  const nav = useNavigationState();
  const [isRefreshing, setIsRefreshing] = React.useState(false);
  const refreshHandlerRef = React.useRef<(() => void | Promise<void>) | null>(null);
  const isPhone = useIsPhone();
  const anyDialogOpen = Boolean(nav.settingsSection) || nav.stopModalOpen || nav.externalDialogOpen;
  const { visibleToasts, pushToast, dismissToast } = useToastController(anyDialogOpen, isPhone);
  const data = useDashboardData(pushToast);
  const service = useServiceActions(data.pollGlobal, data.setServiceStatus, pushToast);
  const prefs = useThemeState();

  const { refreshRunners, refreshRuns, refreshSecrets, pollGlobal } = data;
  React.useEffect(() => {
    if (data.isUnauthorized) return;
    if (nav.activeTab === 'runners') void refreshRunners();
    if (nav.activeTab === 'history') void refreshRuns();
    if (nav.activeTab === 'secrets') void refreshSecrets();
  }, [nav.activeTab, data.isUnauthorized, refreshRunners, refreshRuns, refreshSecrets]);

  const refreshAll = React.useCallback(async () => {
    setIsRefreshing(true);
    try {
      await Promise.all([
        pollGlobal(),
        refreshHandlerRef.current ? Promise.resolve(refreshHandlerRef.current()) : Promise.resolve(),
      ]);
    } finally {
      setIsRefreshing(false);
    }
  }, [pollGlobal]);

  const value: AppContextValue = {
    ...data, ...service, ...prefs, ...nav,
    isRefreshing, refreshHandlerRef, refreshAll,
    visibleToasts, pushToast, dismissToast, anyDialogOpen, isPhone,
  };

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useAppContext(): AppContextValue {
  const ctx = React.useContext(AppContext);
  if (!ctx) throw new Error('useAppContext must be used inside AppProvider');
  return ctx;
}
