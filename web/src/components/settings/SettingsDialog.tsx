import * as React from 'react';
import { CircleHelp, Keyboard, Power, SlidersHorizontal, X } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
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
import { SettingsShortcutsSection } from './SettingsShortcutsSection';

export type VisibleSettingsSection = 'general' | 'daemon' | 'shortcuts' | 'help';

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
  isPhone?: boolean;
  pushToast?: (toast: ToastItemInput) => void;
  setStopModalOpen?: (open: boolean) => void;
  setActiveTab?: (tab: NavTab) => void;
  onRestartDaemon?: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  onRefreshAll?: () => Promise<void>;
  startErrorMessage?: string | null;
}

interface SectionDef {
  id: VisibleSettingsSection;
  label: string;
  icon: React.ReactNode;
}

const DESKTOP_SECTIONS: SectionDef[] = [
  { id: 'general', label: 'General', icon: <SlidersHorizontal className="h-4 w-4" aria-hidden="true" /> },
  { id: 'daemon', label: 'Daemon', icon: <Power className="h-4 w-4" aria-hidden="true" /> },
  { id: 'shortcuts', label: 'Shortcuts', icon: <Keyboard className="h-4 w-4" aria-hidden="true" /> },
  { id: 'help', label: 'Help', icon: <CircleHelp className="h-4 w-4" aria-hidden="true" /> },
];

const PHONE_SECTIONS: SectionDef[] = DESKTOP_SECTIONS.filter((s) => s.id !== 'shortcuts');

function useOptionalAppContext() {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

function normalizeSection(section: SettingsSection | null | undefined, isPhone: boolean): VisibleSettingsSection | null {
  if (!section) return null;
  if (section === 'daemon' || section === 'help' || section === 'general') return section;
  if (section === 'shortcuts' && !isPhone) return 'shortcuts';
  return 'general';
}

function PhoneSettingsTabs({
  sections,
  active,
  onSelect,
}: {
  sections: SectionDef[];
  active: VisibleSettingsSection;
  onSelect: (id: VisibleSettingsSection) => void;
}) {
  const move = (event: React.KeyboardEvent<HTMLButtonElement>) => {
    const index = sections.findIndex((section) => section.id === active);
    const next = {
      ArrowRight: (index + 1) % sections.length,
      ArrowLeft: (index + sections.length - 1) % sections.length,
      Home: 0,
      End: sections.length - 1,
    }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    onSelect(sections[next].id);
    event.currentTarget.parentElement?.querySelectorAll('button')[next]?.focus();
  };
  return (
    <div role="tablist" aria-label="Settings sections" className="flex shrink-0 items-center gap-1 overflow-x-auto border-b border-actr-border px-4 py-2">
      {sections.map((sec) => {
        const selected = sec.id === active;
        return (
          <button
            key={sec.id}
            type="button"
            role="tab"
            aria-selected={selected}
            tabIndex={selected ? 0 : -1}
            onKeyDown={move}
            onClick={() => onSelect(sec.id)}
            className={cn(
              'inline-flex h-11 shrink-0 items-center gap-2 rounded-actr border px-3 text-[13px] leading-[20px] font-medium transition-colors cursor-pointer',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
              selected ? 'border-actr-border bg-actr-secondary text-actr-heading' : 'border-transparent text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg'
            )}
          >
            {sec.icon}
            <span>{sec.label}</span>
          </button>
        );
      })}
    </div>
  );
}

function DesktopSettingsNav({
  sections,
  active,
  onSelect,
}: {
  sections: SectionDef[];
  active: VisibleSettingsSection;
  onSelect: (id: VisibleSettingsSection) => void;
}) {
  return (
    <nav aria-label="Settings sections" className="w-[200px] shrink-0 border-r border-actr-border p-3 space-y-1">
      {sections.map((sec) => {
        const selected = sec.id === active;
        return (
          <button
            key={sec.id}
            type="button"
            aria-current={selected ? 'page' : undefined}
            onClick={() => onSelect(sec.id)}
            className={cn(
              'flex h-[34px] w-full items-center gap-2.5 rounded-actr border px-3 text-[13px] leading-[20px] font-medium transition-colors cursor-pointer',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
              selected ? 'border-actr-border bg-actr-secondary text-actr-heading' : 'border-transparent text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg'
            )}
          >
            <span className="flex-shrink-0">{sec.icon}</span>
            <span className="truncate">{sec.label}</span>
          </button>
        );
      })}
    </nav>
  );
}

function resolveDialogBindings(props: SettingsDialogProps) {
  const ctx = useOptionalAppContext();
  const isPhone = props.isPhone ?? ctx?.isPhone ?? false;
  return {
    isPhone,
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
    pushToast: props.pushToast ?? ctx?.pushToast ?? (() => {}),
    setStopModalOpen: props.setStopModalOpen ?? ctx?.setStopModalOpen ?? (() => {}),
    setActiveTab: props.setActiveTab ?? ctx?.setActiveTab ?? (() => {}),
    onRefreshAll: props.onRefreshAll ?? ctx?.refreshAll,
    onRestartDaemon: props.onRestartDaemon ?? ctx?.handleRestartDaemon,
  };
}

function SettingsPane({
  b,
  activeSection,
  onRestartDaemon,
  startErrorMessage,
}: {
  b: ReturnType<typeof resolveDialogBindings>;
  activeSection: VisibleSettingsSection;
  onRestartDaemon?: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  startErrorMessage?: string | null;
}) {
  return (
    <div className="flex-1 overflow-y-auto p-4 md:p-6">
      {activeSection === 'general' && (
        <SettingsGeneralSection theme={b.theme} setTheme={b.setTheme} logTimes={b.logTimes} setLogTimes={b.setLogTimes} isPhone={b.isPhone} />
      )}
      {activeSection === 'daemon' && (
        <SettingsDaemonSection
          serviceStatus={b.serviceStatus}
          status={b.status}
          runners={b.runners}
          runs={b.runs}
          handleStartDaemon={b.handleStartDaemon}
          handleStopDaemon={b.handleStopDaemon}
          serviceActionPending={b.serviceActionPending}
          setStopModalOpen={b.setStopModalOpen}
          isPhone={b.isPhone}
          pushToast={b.pushToast}
          onRestartDaemon={onRestartDaemon}
          onRefreshAll={b.onRefreshAll}
          startErrorMessage={startErrorMessage}
        />
      )}
      {activeSection === 'shortcuts' && !b.isPhone && <SettingsShortcutsSection />}
      {activeSection === 'help' && (
        <SettingsHelpSection isPhone={b.isPhone} onOpenRunners={() => { b.setActiveTab('runners'); b.closeSettings(); }} />
      )}
    </div>
  );
}

export function SettingsDialog(props: SettingsDialogProps) {
  const b = resolveDialogBindings(props);
  const trigger = React.useRef<HTMLElement | null>(null);
  if (!b.activeSection) return null;
  const sections = b.isPhone ? PHONE_SECTIONS : DESKTOP_SECTIONS;

  return (
    <Dialog open onOpenChange={(open) => { if (!open) b.closeSettings(); }}>
      <DialogContent
        onOpenAutoFocus={() => {
          const focused = document.activeElement;
          trigger.current = focused instanceof HTMLElement ? focused : null;
        }}
        onCloseAutoFocus={(event) => {
          const target = trigger.current;
          const menu = document.querySelector<HTMLElement>('[aria-label="Open navigation menu"]');
          const restore = target?.isConnected && !target.closest('[inert]') ? target : menu;
          if (!restore) return;
          event.preventDefault();
          restore.focus();
        }}
        className={cn(
          'flex flex-col gap-0 p-0 overflow-hidden bg-actr-surface border-actr-border',
          b.isPhone
            ? 'inset-0 left-0 top-0 translate-x-0 translate-y-0 h-screen w-screen max-w-none rounded-none border-0'
            : 'w-[800px] h-[600px] max-w-[calc(100vw-32px)] max-h-[calc(100vh-32px)] rounded-actr-lg border'
        )}
      >
        <div className="flex h-14 shrink-0 items-center justify-between border-b border-actr-border px-6">
          <DialogTitle className="text-[18px] leading-[24px] font-semibold text-actr-heading">Settings</DialogTitle>
          <DialogDescription className="sr-only">Configure theme, log times, notifications, daemon service, shortcuts, and help.</DialogDescription>
          <DialogClose asChild>
            <Button variant="ghost" size={b.isPhone ? 'icon-phone' : 'icon'} aria-label="Close settings">
              <X className="h-4 w-4" aria-hidden="true" />
            </Button>
          </DialogClose>
        </div>
        <div className={cn('flex min-h-0 flex-1', b.isPhone ? 'flex-col' : 'flex-row')}>
          {b.isPhone
            ? <PhoneSettingsTabs sections={sections} active={b.activeSection} onSelect={(s) => b.openSettings(s)} />
            : <DesktopSettingsNav sections={sections} active={b.activeSection} onSelect={(s) => b.openSettings(s)} />}
          <SettingsPane b={b} activeSection={b.activeSection} onRestartDaemon={b.onRestartDaemon} startErrorMessage={props.startErrorMessage} />
        </div>
      </DialogContent>
    </Dialog>
  );
}
