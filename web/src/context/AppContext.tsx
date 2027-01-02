import * as React from 'react';
import {
  isUnauthorizedError,
  type RunnerInfo,
  type RunRecord,
  type SecretMetadata,
  type ServiceStatusResponse,
  type StatusResponse,
} from '@/lib/api';
import { getDaemonFailure, runDaemonAction, type DaemonAction, type DaemonActionOptions, type DaemonFailure } from '@/lib/daemon';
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
  runsSnapshotReady: boolean;
  runsSnapshotAt: number | null;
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
  historyInitialEndedSince: string | null;
  openHistoryWithStatus: (statusFilter: string | null, endedSince?: string) => void;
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
  handleStartDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | undefined>;
  handleStopDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | undefined>;
  handleRestartDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | undefined>;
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

const SERVICE_SUCCESS: Record<DaemonAction, string> = {
  start: 'Daemon started', stop: 'Daemon stopped', restart: 'Daemon restarted',
};

function useServiceActions(
  pollGlobal: () => Promise<boolean>,
  setServiceStatus: (s: ServiceStatusResponse | null) => void,
  pushToast: (t: ToastItemInput) => void
) {
  const [serviceActionPending, setPending] = React.useState(false);
  const busy = React.useRef(false);
  const perform = React.useCallback(async function performAction(action: DaemonAction, options?: DaemonActionOptions) {
    if (busy.current) return { title: 'Another daemon action is in progress' };
    busy.current = true;
    setPending(true);
    try {
      const service = await runDaemonAction(action, options);
      if (options?.signal?.aborted) return;
      setServiceStatus(service);
      void pollGlobal();
      pushToast({ id: `daemon-${action}-${Date.now()}`, kind: 'success', title: SERVICE_SUCCESS[action] });
    } catch (error) {
      if (options?.signal?.aborted) return;
      void pollGlobal();
      const unauthorized = isUnauthorizedError(error);
      const failure = unauthorized ? { title: 'Access token needed' } : getDaemonFailure(error);
      if (!options?.showFailureInline?.()) {
        pushToast({
          id: `daemon-${action}-error-${Date.now()}`, kind: 'error', ...failure,
          action: unauthorized ? undefined : { label: 'Try again', onClick: () => void performAction(action) },
        });
      }
      return failure;
    } finally {
      busy.current = false;
      setPending(false);
    }
  }, [pollGlobal, pushToast, setServiceStatus]);

  return {
    serviceActionPending,
    handleStartDaemon: (options?: DaemonActionOptions) => perform('start', options),
    handleStopDaemon: (options?: DaemonActionOptions) => perform('stop', options),
    handleRestartDaemon: (options?: DaemonActionOptions) => perform('restart', options),
  };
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
  const [historyInitialEndedSince, setHistoryInitialEndedSince] = React.useState<string | null>(null);
  const [settingsSection, setSettingsSection] = React.useState<SettingsSection | null>(null);
  const [stopModalOpen, setStopModalOpen] = React.useState(false);
  const [externalDialogOpen, setExternalDialogOpen] = React.useState(false);
  const [updateAvailable, setUpdateAvailable] = React.useState(false);

  const openRunDetail = React.useCallback((runId: string) => {
    setActiveRunId(runId);
    setActiveTab('run-detail');
  }, []);

  const openHistoryWithStatus = React.useCallback((statusFilter: string | null, endedSince?: string) => {
    setHistoryInitialStatus(statusFilter);
    setHistoryInitialEndedSince(endedSince ?? null);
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
    historyInitialStatus, historyInitialEndedSince, openHistoryWithStatus,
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
