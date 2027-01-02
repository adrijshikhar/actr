import * as React from 'react';
import {
  isUnauthorizedError,
  type RunnerInfo,
  type RunRecord,
  type SecretMetadata,
  type ServerProblem,
  type ServiceStatusResponse,
  type StatusResponse,
} from '@/lib/api';
import { getDaemonFailure, runDaemonAction, type DaemonAction, type DaemonActionOptions, type DaemonFailure } from '@/lib/daemon';
import { isRunningStatus } from '@/lib/status';
import { getStoredLogTimes, setStoredLogTimes, type LogTimeMode } from '@/lib/format';
import {
  applyTheme,
  getStoredTheme,
  setThemePreference,
  subscribeSystemTheme,
  type ThemePreference,
} from '@/lib/theme';
import type { UpdatePolicy, UpdateStatus } from '@/lib/settings-api';
import type { UpdateAway } from './useUpdate';
import type { ToastItem, ToastItemInput } from '@/lib/toast-queue';
import { useDashboardData } from './useDashboardData';
import { useIsPhone, useToastController } from './useToastController';
import { useUpdate } from './useUpdate';
import { usePlace } from './usePlace';
import { secretsAccess, useServers, type ServersState } from './useServers';

export type NavTab = 'dashboard' | 'vitals' | 'runners' | 'runner-log' | 'history' | 'secrets' | 'run-detail';
export type SettingsSection = 'general' | 'servers' | 'daemon' | 'updates' | 'storage' | 'keys' | 'shortcuts' | 'help';

/** A new access key while it is on screen. */
export interface ShownKey {
  name: string;
  key: string;
  saving?: boolean;
  saveError?: string;
}

export interface AppShellSlots {
  renderSettingsDialog?: () => React.ReactNode;
  renderStopDialog?: () => React.ReactNode;
  renderDaemonLog?: () => React.ReactNode;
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
  serverProblem: ServerProblem;
  connectionLost: boolean;
  requestError: string | null;
  lastRefreshed: Date | null;
  activeTab: NavTab;
  setActiveTab: (tab: NavTab) => void;
  activeRunId: string | null;
  openRunDetail: (runId: string) => void;
  goBackTo: (tab: NavTab) => void;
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
  daemonLogOpen: boolean;
  openDaemonLog: () => void;
  closeDaemonLog: () => void;
  stopModalOpen: boolean;
  setStopModalOpen: (open: boolean) => void;
  serviceActionPending: boolean;
  handleStartDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | undefined>;
  handleStopDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | undefined>;
  handleRestartDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | undefined>;
  updateAvailable: boolean;
  update: UpdateStatus | null;
  updateFailed: boolean;
  updateAway: UpdateAway;
  updateError: string;
  reloadUpdate: () => Promise<void>;
  checkUpdate: () => Promise<boolean>;
  installUpdate: (when: 'now' | 'idle') => Promise<void>;
  cancelUpdate: () => Promise<void>;
  setUpdatePolicy: (policy: UpdatePolicy) => Promise<void>;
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
  servers: ServersState;
  /** While on, a 401 changes no state and the page does not load again. */
  holdAuthErrors: (on: boolean) => void;
  /** On from asking for a key until Done or a failure: one at a time, across layouts. */
  keyLock: React.MutableRefObject<boolean>;
  shownKey: ShownKey | null;
  setShownKey: React.Dispatch<React.SetStateAction<ShownKey | null>>;
}

const AppContext = React.createContext<AppContextValue | null>(null);

function describeFailure(error: unknown): DaemonFailure {
  const failure = getDaemonFailure(error);
  // The toast has a View log button, so the text names the log and not its file.
  return failure.title === STOPPED_AFTER_START
    ? { ...failure, description: 'The daemon log shows the cause.' }
    : failure;
}

const STOPPED_AFTER_START = 'It started and then stopped';

const SERVICE_SUCCESS: Record<DaemonAction, string> = {
  start: 'Daemon started', stop: 'Daemon stopped', restart: 'Daemon restarted',
};

function useServiceActions(
  pollGlobal: () => Promise<boolean>,
  setServiceStatus: (s: ServiceStatusResponse | null) => void,
  pushToast: (t: ToastItemInput) => void,
  openDaemonLog: () => void,
  askAgain: (action: DaemonAction) => boolean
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
      const failure = unauthorized ? { title: 'Access key needed' } : describeFailure(error);
      if (!options?.showFailureInline?.()) {
        const retry = { label: 'Try again', onClick: () => { if (!askAgain(action)) void performAction(action); } };
        pushToast({
          id: `daemon-${action}-error-${Date.now()}`, kind: 'error', ...failure,
          ...(failure.title === STOPPED_AFTER_START
            ? { actions: [{ label: 'View log', onClick: openDaemonLog }, retry] }
            : { action: unauthorized ? undefined : retry }),
        });
      }
      return failure;
    } finally {
      busy.current = false;
      setPending(false);
    }
  }, [pollGlobal, pushToast, setServiceStatus, openDaemonLog, askAgain]);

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

function useNavigationState(stopping: React.RefObject<boolean>) {
  const [historyInitialStatus, setHistoryInitialStatus] = React.useState<string | null>(null);
  const [historyInitialEndedSince, setHistoryInitialEndedSince] = React.useState<string | null>(null);
  const [settingsSection, setSettingsSection] = React.useState<SettingsSection | null>(null);
  const [stopModalOpen, setStopModalOpen] = React.useState(false);
  const [daemonLogOpen, setDaemonLogOpen] = React.useState(false);
  const openDaemonLog = React.useCallback(() => setDaemonLogOpen(true), []);
  const closeDaemonLog = React.useCallback(() => setDaemonLogOpen(false), []);
  const [externalDialogOpen, setExternalDialogOpen] = React.useState(false);

  const closeOverlays = React.useCallback(() => {
    setSettingsSection(null);
    setDaemonLogOpen(false);
    if (!stopping.current) setStopModalOpen(false);
  }, [stopping]);
  const { activeTab, activeRunId, setActiveTab, openRunDetail, goBackTo } = usePlace(closeOverlays);

  const openHistoryWithStatus = React.useCallback((statusFilter: string | null, endedSince?: string) => {
    setHistoryInitialStatus(statusFilter);
    setHistoryInitialEndedSince(endedSince ?? null);
    setActiveTab('history');
  }, [setActiveTab]);

  const openSettings = React.useCallback((section: SettingsSection = 'general') => {
    setSettingsSection(section);
  }, []);

  const closeSettings = React.useCallback(() => {
    setSettingsSection(null);
  }, []);

  return {
    activeTab, setActiveTab, activeRunId, openRunDetail, goBackTo,
    historyInitialStatus, historyInitialEndedSince, openHistoryWithStatus,
    settingsSection, openSettings, closeSettings,
    daemonLogOpen, openDaemonLog, closeDaemonLog,
    stopModalOpen, setStopModalOpen, externalDialogOpen, setExternalDialogOpen,
  };
}

export function AppProvider({ children }: { children: React.ReactNode }) {
  const serviceBusy = React.useRef(false);
  const nav = useNavigationState(serviceBusy);
  const [isRefreshing, setIsRefreshing] = React.useState(false);
  const refreshHandlerRef = React.useRef<(() => void | Promise<void>) | null>(null);
  const isPhone = useIsPhone();
  const [shownKey, setShownKey] = React.useState<ShownKey | null>(null);
  const keyLock = React.useRef(false);
  const authHeld = React.useRef(false);
  const holdAuthErrors = React.useCallback((on: boolean) => { authHeld.current = on; }, []);
  const anyDialogOpen = Boolean(nav.settingsSection) || nav.stopModalOpen || nav.externalDialogOpen || shownKey !== null;
  const { visibleToasts, pushToast, dismissToast } = useToastController(anyDialogOpen, isPhone);
  const { pushDataToast, ...updates } = useUpdate(pushToast, nav.openSettings, authHeld);
  const data = useDashboardData(pushDataToast, authHeld);
  // A retry comes later, so it counts the jobs of that moment and confirms like the first click.
  const activeJobs = React.useRef(0);
  activeJobs.current = Math.max(data.status?.active_jobs ?? 0, data.runs.filter((r) => isRunningStatus(r.status)).length);
  const { setStopModalOpen, openSettings } = nav;
  const severalServers = React.useRef(false);
  const askAgain = React.useCallback((action: DaemonAction) => {
    if (action === 'start' || (activeJobs.current === 0 && !severalServers.current)) return false;
    if (action === 'stop') setStopModalOpen(true);
    else openSettings('daemon'); // the restart confirmation lives there
    return true;
  }, [setStopModalOpen, openSettings]);
  const service = useServiceActions(data.pollGlobal, data.setServiceStatus, pushToast, nav.openDaemonLog, askAgain);
  serviceBusy.current = service.serviceActionPending;
  const prefs = useThemeState();
  const servers = useServers();

  // Adding a server loads the page again; this says afterwards that it worked.
  React.useEffect(() => {
    let added: string | null = null;
    try {
      added = sessionStorage.getItem('actr.added');
      sessionStorage.removeItem('actr.added');
    } catch {
      // A browser without storage only misses the toast.
    }
    if (!added) return;
    pushToast({ id: `server-added-${added}`, kind: 'success', title: `${added} was added` });
  }, [pushToast]);

  const { refreshRunners, refreshRuns, refreshSecrets, pollGlobal } = data;
  React.useEffect(() => {
    if (data.isUnauthorized) return;
    if (nav.activeTab === 'runners') void refreshRunners();
    if (nav.activeTab === 'history') void refreshRuns();
  }, [nav.activeTab, data.isUnauthorized, refreshRunners, refreshRuns]);

  const secrets = secretsAccess(servers);
  React.useEffect(() => {
    if (!data.isUnauthorized && nav.activeTab === 'secrets' && secrets === 'yes') void refreshSecrets();
  }, [nav.activeTab, data.isUnauthorized, secrets, refreshSecrets]);

  React.useLayoutEffect(() => { severalServers.current = servers.others; }, [servers.others]);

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
    ...data, ...service, ...prefs, ...nav, ...updates,
    isRefreshing, refreshHandlerRef, refreshAll,
    visibleToasts, pushToast, dismissToast, anyDialogOpen, isPhone, servers,
    holdAuthErrors, keyLock, shownKey, setShownKey,
  };

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useAppContext(): AppContextValue {
  const ctx = React.useContext(AppContext);
  if (!ctx) throw new Error('useAppContext must be used inside AppProvider');
  return ctx;
}
