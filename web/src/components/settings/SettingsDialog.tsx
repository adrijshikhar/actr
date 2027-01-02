import * as React from 'react';
import { CircleHelp, Download, HardDrive, Keyboard, KeyRound, Network, Server, SlidersHorizontal, X, type LucideIcon } from 'lucide-react';
import { AdminOnly, useLocalRole, useRole } from '@/components/ui/admin-only';
import { IconButton } from '@/components/ui/button';
import { Dot } from '@/components/ui/controls';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useAppContext, type NavTab, type SettingsSection } from '@/context/AppContext';
import type { RunnerInfo, RunRecord, ServiceStatusResponse, StatusResponse } from '@/lib/api';
import type { DaemonActionOptions, DaemonFailure } from '@/lib/daemon';
import type { LogTimeMode } from '@/lib/format';
import type { ThemePreference } from '@/lib/theme';
import type { ToastItemInput } from '@/lib/toast-queue';
import { cn } from '@/lib/utils';
import { SettingsDaemonSection } from './SettingsDaemonSection';
import { SettingsGeneralSection } from './SettingsGeneralSection';
import { SettingsHelpSection } from './SettingsHelpSection';
import { SettingsKeysSection } from './SettingsKeysSection';
import { SettingsServersSection } from './SettingsServersSection';
import { SettingsShortcutsSection } from './SettingsShortcutsSection';
import { SettingsStorageSection } from './SettingsStorageSection';
import { SettingsUpdatesSection } from './SettingsUpdatesSection';

export interface SettingsDialogProps {
  settingsSection?: SettingsSection | null;
  closeSettings?: () => void;
  openSettings?: (section?: SettingsSection) => void;
  theme?: ThemePreference;
  setTheme?: (next: ThemePreference) => void;
  logTimes?: LogTimeMode;
  setLogTimes?: (next: LogTimeMode) => void;
  serviceStatus?: ServiceStatusResponse | null;
  status?: StatusResponse | null;
  runners?: RunnerInfo[];
  runs?: RunRecord[];
  handleStartDaemon?: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  handleStopDaemon?: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  serviceActionPending?: boolean;
  updateAvailable?: boolean;
  isPhone?: boolean;
  pushToast?: (toast: ToastItemInput) => void;
  setStopModalOpen?: (open: boolean) => void;
  setActiveTab?: (tab: NavTab) => void;
  openDaemonLog?: () => void;
  onRestartDaemon?: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  onRefreshAll?: () => Promise<void>;
}

interface SectionDef {
  id: SettingsSection;
  label: string;
  icon: LucideIcon;
}

const DESKTOP_SECTIONS: SectionDef[] = [
  { id: 'general', label: 'General', icon: SlidersHorizontal },
  { id: 'servers', label: 'Servers', icon: Network },
  { id: 'daemon', label: 'Daemon', icon: Server },
  { id: 'updates', label: 'Updates', icon: Download },
  { id: 'storage', label: 'Storage', icon: HardDrive },
  { id: 'keys', label: 'Access keys', icon: KeyRound },
  { id: 'shortcuts', label: 'Shortcuts', icon: Keyboard },
  { id: 'help', label: 'Help', icon: CircleHelp },
];

// With several servers these say whose settings they are.
const PER_SERVER: SettingsSection[] = ['daemon', 'updates', 'storage', 'keys'];

const PHONE_SECTIONS: SectionDef[] = DESKTOP_SECTIONS.filter((s) => s.id !== 'shortcuts');

function useOptionalAppContext() {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

function normalizeSection(section: SettingsSection | null | undefined, isPhone: boolean): SettingsSection | null {
  if (!section) return null;
  return section === 'shortcuts' && isPhone ? 'general' : section;
}

function resolveDialogBindings(props: SettingsDialogProps) {
  const ctx = useOptionalAppContext();
  const isPhone = props.isPhone ?? ctx?.isPhone ?? false;
  return {
    isPhone,
    serverName: ctx?.servers?.others ? ctx.servers.label : '',
    activeSection: normalizeSection(
      props.settingsSection !== undefined ? props.settingsSection : ctx?.settingsSection,
      isPhone
    ),
    closeSettings: props.closeSettings ?? ctx?.closeSettings ?? (() => {}),
    openSettings: props.openSettings ?? ctx?.openSettings ?? (() => {}),
    theme: props.theme ?? ctx?.theme ?? 'system',
    setTheme: props.setTheme ?? ctx?.setTheme ?? (() => {}),
    logTimes: props.logTimes ?? ctx?.logTimes ?? 'utc',
    setLogTimes: props.setLogTimes ?? ctx?.setLogTimes ?? (() => {}),
    serviceStatus: props.serviceStatus !== undefined ? props.serviceStatus : (ctx?.serviceStatus ?? null),
    status: props.status !== undefined ? props.status : (ctx?.status ?? null),
    runners: props.runners ?? ctx?.runners ?? [],
    runs: props.runs ?? ctx?.runs ?? [],
    handleStartDaemon: props.handleStartDaemon ?? ctx?.handleStartDaemon ?? (async () => {}),
    handleStopDaemon: props.handleStopDaemon ?? ctx?.handleStopDaemon ?? (async () => {}),
    serviceActionPending: props.serviceActionPending ?? ctx?.serviceActionPending ?? false,
    updateAvailable: props.updateAvailable ?? ctx?.updateAvailable ?? false,
    pushToast: props.pushToast ?? ctx?.pushToast ?? (() => {}),
    setStopModalOpen: props.setStopModalOpen ?? ctx?.setStopModalOpen ?? (() => {}),
    setActiveTab: props.setActiveTab ?? ctx?.setActiveTab ?? (() => {}),
    openDaemonLog: props.openDaemonLog ?? ctx?.openDaemonLog ?? (() => {}),
    onRefreshAll: props.onRefreshAll ?? ctx?.refreshAll,
    onRestartDaemon: props.onRestartDaemon ?? ctx?.handleRestartDaemon,
  };
}

type Bindings = ReturnType<typeof resolveDialogBindings>;

/** The two sections that an observer may not open: Servers is about this machine, the keys about the chosen one. */
function useMayOpen(): (section: SettingsSection) => boolean {
  const servers = useLocalRole() === 'admin';
  const keys = useRole() === 'admin';
  return (section) => (section === 'servers' ? servers : section === 'keys' ? keys : true);
}

function SettingsPane({ b, section }: { b: Bindings; section: SettingsSection }) {
  const mayOpen = useMayOpen();
  const openRunners = () => { b.setActiveTab('runners'); b.closeSettings(); };
  // Opened from elsewhere, or the role changed while it was open.
  if (!mayOpen(section)) return <p className="copy-14 text-gray-900">Needs an admin key</p>;
  if (section === 'general') {
    return <SettingsGeneralSection theme={b.theme} setTheme={b.setTheme} logTimes={b.logTimes} setLogTimes={b.setLogTimes} isPhone={b.isPhone} />;
  }
  if (section === 'servers') return <SettingsServersSection isPhone={b.isPhone} />;
  if (section === 'keys') return <SettingsKeysSection isPhone={b.isPhone} />;
  if (section === 'daemon') return <SettingsDaemonSection {...b} onOpenRunners={openRunners} />;
  if (section === 'updates') return <SettingsUpdatesSection isPhone={b.isPhone} />;
  if (section === 'storage') return <SettingsStorageSection isPhone={b.isPhone} />;
  if (section === 'shortcuts') return <SettingsShortcutsSection />;
  return <SettingsHelpSection isPhone={b.isPhone} onOpenRunners={openRunners} />;
}

function UpdateMark({ b, section }: { b: Bindings; section: SettingsSection }) {
  if (section !== 'updates' || !b.updateAvailable) return null;
  return <><Dot tone="blue" className={b.isPhone ? undefined : 'ml-auto'} /><span className="sr-only">, update available</span></>;
}

function CloseButton({ b }: { b: Bindings }) {
  return <IconButton label="Close settings" icon={X} variant="tertiary" size={b.isPhone ? 'phone' : 'default'} onClick={b.closeSettings} />;
}

const PANE = 'flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto';

// A fade at the right edge says that more tabs follow.
function PhoneTabs({ b }: { b: Bindings }) {
  const list = React.useRef<HTMLDivElement>(null);
  const mayOpen = useMayOpen();
  const [more, setMore] = React.useState(false);
  const measure = React.useCallback(() => {
    const el = list.current;
    if (el) setMore(el.scrollWidth - el.clientWidth - el.scrollLeft > 1);
  }, []);
  React.useEffect(() => {
    measure();
    window.addEventListener('resize', measure);
    return () => window.removeEventListener('resize', measure);
  });
  // Sideways only, and clear of the fade. It jumps, so reduced motion needs no case of its own.
  React.useEffect(() => {
    const el = list.current;
    const tab = el?.querySelector('[role="tab"][aria-selected="true"]');
    if (!el || !tab) return;
    const strip = el.getBoundingClientRect();
    const chosen = tab.getBoundingClientRect();
    const past = chosen.right - (strip.right - 24);
    if (past > 0) el.scrollLeft += past;
    else el.scrollLeft += Math.min(0, chosen.left - (strip.left + 16));
  }, [b.activeSection]);
  return (
    <div className="relative shrink-0">
      <TabsList ref={list} onScroll={measure} aria-label="Settings sections" className="gap-4 overflow-x-auto [scrollbar-width:none]">
        {PHONE_SECTIONS.map(({ id, label }) => (
          <AdminOnly key={id} allowed={mayOpen(id)}>
            <TabsTrigger value={id}>{label}<UpdateMark b={b} section={id} /></TabsTrigger>
          </AdminOnly>
        ))}
      </TabsList>
      {more && <div aria-hidden="true" data-testid="tabs-fade" className="pointer-events-none absolute bottom-px right-0 top-0 w-6 bg-linear-to-r from-transparent to-background-100" />}
    </div>
  );
}

function PhoneLayout({ b }: { b: Bindings }) {
  return (
    <>
      <div className="flex h-14 shrink-0 items-center justify-between pl-4 pr-2">
        <DialogTitle className="heading-16">Settings</DialogTitle>
        <CloseButton b={b} />
      </div>
      <PhoneTabs b={b} />
      {PHONE_SECTIONS.map(({ id }) => (
        <TabsContent key={id} value={id} className={cn(PANE, 'px-4 pt-2 pb-[calc(24px+env(safe-area-inset-bottom))]')}>
          {b.serverName && PER_SERVER.includes(id) && <p className="label-14 -mb-6 -mt-2 shrink-0 py-3 text-gray-900">{b.serverName}</p>}
          <SettingsPane b={b} section={id} />
        </TabsContent>
      ))}
    </>
  );
}

function DesktopLayout({ b }: { b: Bindings }) {
  const mayOpen = useMayOpen();
  return (
    <>
      <div className="flex w-[200px] shrink-0 flex-col border-r bg-background-200 px-3">
        <DialogTitle className="heading-16 flex h-16 shrink-0 items-center px-3">Settings</DialogTitle>
        <TabsList aria-label="Settings sections" className="flex-col gap-1 border-b-0 px-0 pt-1 md:px-0">
          {DESKTOP_SECTIONS.map(({ id, label, icon: Icon }) => (
            <AdminOnly key={id} allowed={mayOpen(id)} side="right">
              <TabsTrigger
                value={id}
                className={cn(
                  'h-9 w-full justify-start gap-3 rounded-md border-b-0 px-3 hover:bg-gray-100 md:h-9 data-[state=active]:bg-gray-200',
                  id === 'keys' && 'data-[needs-admin]:opacity-65!'
                )}
              >
                <Icon className="h-4 w-4 shrink-0" strokeWidth={1.5} aria-hidden="true" />
                <span className="truncate">{label}</span>
                <UpdateMark b={b} section={id} />
              </TabsTrigger>
            </AdminOnly>
          ))}
        </TabsList>
      </div>
      {DESKTOP_SECTIONS.map(({ id, label }) => (
        <TabsContent key={id} value={id} className="flex min-w-0 flex-1 flex-col">
          <div className="flex h-16 shrink-0 items-center justify-between gap-4 pl-6 pr-4">
            <div className="flex min-w-0 items-baseline gap-2">
              <h3 className="heading-16 whitespace-nowrap">{label}</h3>
              {b.serverName && PER_SERVER.includes(id) && <span className="label-14 truncate text-gray-900">{b.serverName}</span>}
            </div>
            <CloseButton b={b} />
          </div>
          <div className={cn(PANE, 'px-6 pb-6 pt-2')}>
            <SettingsPane b={b} section={id} />
          </div>
        </TabsContent>
      ))}
    </>
  );
}

// Focus the chosen section, not the close cross (its tooltip would open with the dialog).
function focusChosenSection(event: Event) {
  const content = event.currentTarget as HTMLElement;
  const chosen = content.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]');
  if (!chosen) return;
  event.preventDefault();
  chosen.focus();
}

export function SettingsDialog(props: SettingsDialogProps) {
  const b = resolveDialogBindings(props);
  // Always here, so that it can fade out: the dialog keeps its last content until it is gone.
  return (
    <Dialog open={b.activeSection !== null} onOpenChange={(open) => { if (!open) b.closeSettings(); }}>
      <DialogContent
        onOpenAutoFocus={focusChosenSection}
        className={cn(
          'gap-0 overflow-hidden p-0',
          b.isPhone
            ? 'left-0 top-0 h-dvh max-h-none w-screen max-w-none translate-x-0 translate-y-0 rounded-none border-0 pt-[env(safe-area-inset-top)]'
            : 'h-[640px] w-[840px] max-w-[calc(100vw-32px)] flex-row'
        )}
      >
        <DialogDescription className="sr-only">Configure theme, log times, notifications, servers, daemon service, updates, storage, access keys, shortcuts, and help.</DialogDescription>
        <Tabs
          value={b.activeSection ?? ''}
          onValueChange={(next) => b.openSettings(next as SettingsSection)}
          orientation={b.isPhone ? 'horizontal' : 'vertical'}
          className={cn('flex min-h-0 min-w-0 flex-1', b.isPhone && 'flex-col')}
        >
          {b.isPhone ? <PhoneLayout b={b} /> : <DesktopLayout b={b} />}
        </Tabs>
      </DialogContent>
    </Dialog>
  );
}
