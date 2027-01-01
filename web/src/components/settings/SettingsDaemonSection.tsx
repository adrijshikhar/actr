import * as React from 'react';
import { CircleX, Power, RotateCw } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { CommandCopy } from '@/components/ui/controls';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import {
  type RunnerInfo,
  type RunRecord,
  type ServiceStatusResponse,
  type StatusResponse,
} from '@/lib/api';
import { daemonFailureMessage, getDaemonFailure, isStoppedServiceState, runDaemonAction, startCommandFailure, type DaemonActionOptions, type DaemonFailure } from '@/lib/daemon';
import { formatAppVersion } from '@/lib/format';
import { isRunningStatus } from '@/lib/status';
import type { ToastItemInput } from '@/lib/toast-queue';
import { cn } from '@/lib/utils';

export interface SettingsDaemonSectionProps {
  serviceStatus: ServiceStatusResponse | null;
  status: StatusResponse | null;
  runners: RunnerInfo[];
  runs: RunRecord[];
  handleStartDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  handleStopDaemon: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  serviceActionPending: boolean;
  setStopModalOpen: (open: boolean) => void;
  isPhone: boolean;
  pushToast: (toast: ToastItemInput) => void;
  onRestartDaemon?: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  onRefreshAll?: () => Promise<void>;
  startErrorMessage?: string | null;
}

type LocalAction = 'idle' | 'starting' | 'stopping' | 'restarting';

interface DaemonViewState {
  dotClass: string;
  label: string;
  caption: string;
  mode: 'running' | 'stopping' | 'terminal' | 'not-installed' | 'stopped' | 'unknown';
}

function getDaemonViewState(opts: {
  isStopping: boolean;
  isRunningInTerminal: boolean;
  isServiceRunning: boolean;
  isNotInstalled: boolean;
  isUnknown: boolean;
  activeJobs: number;
  busyRunners: number;
  totalRunners: number;
}): DaemonViewState {
  if (opts.isStopping) {
    return { dotClass: 'bg-actr-warn-solid', label: 'Stopping', caption: 'This can take up to 30 seconds.', mode: 'stopping' };
  }
  if (opts.isRunningInTerminal) {
    return { dotClass: 'bg-actr-ok-solid', label: 'Running', caption: 'Stop it there with Ctrl C.', mode: 'terminal' };
  }
  if (opts.isServiceRunning) {
    const jobWord = opts.activeJobs === 1 ? 'job' : 'jobs';
    const runnerWord = opts.totalRunners === 1 ? 'runner' : 'runners';
    const caption =
      opts.totalRunners > 0
        ? `${opts.activeJobs} ${jobWord} running on ${opts.busyRunners} of ${opts.totalRunners} ${runnerWord}`
        : `${opts.activeJobs} ${jobWord} running`;
    return { dotClass: 'bg-actr-ok-solid', label: 'Running', caption, mode: 'running' };
  }
  if (opts.isUnknown) {
    return { dotClass: 'bg-actr-muted', label: 'Service status unavailable', caption: '', mode: 'unknown' };
  }
  if (opts.isNotInstalled) {
    return { dotClass: 'bg-actr-err-solid', label: 'Stopped', caption: 'Jobs will not run.', mode: 'not-installed' };
  }
  return { dotClass: 'bg-actr-err-solid', label: 'Stopped', caption: 'Jobs will not run.', mode: 'stopped' };
}

function RestartConfirmDialog({
  open,
  activeJobs,
  isPhone,
  onOpenChange,
  onConfirm,
}: {
  open: boolean;
  activeJobs: number;
  isPhone: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}) {
  const cancelRef = React.useRef<HTMLButtonElement | null>(null);
  const trigger = React.useRef<HTMLElement | null>(null);
  const jobWord = activeJobs === 1 ? 'job' : 'jobs';
  const focusCancel = (event: Event) => {
    trigger.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    event.preventDefault();
    cancelRef.current?.focus();
  };
  const confirm = () => { onOpenChange(false); onConfirm(); };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent onOpenAutoFocus={focusCancel} onCloseAutoFocus={(event) => {
        event.preventDefault();
        trigger.current?.focus();
      }}>
        <DialogHeader>
          <DialogTitle>Restart the daemon?</DialogTitle>
          <DialogDescription asChild>
            <div className="space-y-1">
              <p className="font-semibold text-actr-heading">{activeJobs} running {jobWord} will be interrupted.</p>
              <p>Live log streams will disconnect.</p>
            </div>
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button ref={cancelRef} size={isPhone ? "phone" : "default"} variant="outline" onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button variant="danger" size={isPhone ? "phone" : "default"} onClick={confirm}>Restart</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function DaemonStatusControls({
  view,
  isPhone,
  isStarting,
  hasStartError,
  onRestartClick,
  onStopClick,
  onStartClick,
}: {
  view: DaemonViewState;
  isPhone: boolean;
  isStarting: boolean;
  hasStartError: boolean;
  onRestartClick: () => void;
  onStopClick: () => void;
  onStartClick: () => void;
}) {
  const btnSize = isPhone ? 'phone' : 'default';
  if (view.mode === 'terminal' || view.mode === 'unknown') return null;
  if (view.mode === 'not-installed') return <CommandCopy command="actr service install" />;
  if (view.mode === 'stopped') {
    return (
      <Button variant="primary" size={btnSize} pending={isStarting} pendingLabel="Starting…" onClick={onStartClick}>
        {hasStartError ? 'Try again' : 'Start daemon'}
      </Button>
    );
  }
  const disabled = view.mode === 'stopping';
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button variant="outline" size={btnSize} disabled={disabled} onClick={onRestartClick}>
        <RotateCw className="h-3.5 w-3.5" aria-hidden="true" />
        <span>Restart</span>
      </Button>
      <Button variant="outline" size={btnSize} disabled={disabled} onClick={onStopClick}>
        <Power className="h-3.5 w-3.5" aria-hidden="true" />
        <span>Stop daemon</span>
      </Button>
    </div>
  );
}

function useDaemonActions(props: SettingsDaemonSectionProps) {
  const [localAction, setLocalAction] = React.useState<LocalAction>('idle');
  const [startError, setStartError] = React.useState(props.startErrorMessage ?? null);
  const controller = React.useRef<AbortController | null>(null);
  React.useEffect(() => () => controller.current?.abort(), []);
  React.useEffect(() => {
    if (props.startErrorMessage !== undefined) setStartError(props.startErrorMessage);
  }, [props.startErrorMessage]);

  const run = async (action: Exclude<LocalAction, 'idle'>) => {
    if (controller.current || props.serviceActionPending) return;
    const operation = new AbortController();
    controller.current = operation;
    const options = { signal: operation.signal, inline: true };
    setLocalAction(action);
    setStartError(null);
    try {
      let failure: DaemonFailure | void = undefined;
      if (action === 'starting') failure = await props.handleStartDaemon(options);
      else if (action === 'stopping') failure = await props.handleStopDaemon(options);
      else if (props.onRestartDaemon) failure = await props.onRestartDaemon(options);
      else {
        await runDaemonAction('restart', options);
        if (operation.signal.aborted) return;
        await props.onRefreshAll?.();
        if (!operation.signal.aborted) {
          props.pushToast({ id: `daemon-restarted-${Date.now()}`, kind: 'success', title: 'Daemon restarted' });
        }
      }
      if (failure && !operation.signal.aborted) setStartError(daemonFailureMessage(failure));
    } catch (error) {
      if (!operation.signal.aborted) {
        setStartError(daemonFailureMessage(action === 'starting' ? startCommandFailure : getDaemonFailure(error)));
      }
    } finally {
      controller.current = null;
      if (!operation.signal.aborted) setLocalAction('idle');
    }
  };

  return { localAction, startError, run };
}

function ConnectedToAndVersion({
  dashboardOrigin,
  daemonSocket,
  versionText,
}: {
  dashboardOrigin: string;
  daemonSocket?: string;
  versionText: string;
}) {
  return (
    <>
      <div className="space-y-2">
        <h4 className="text-[13px] leading-[20px] font-semibold text-actr-heading">Connected to</h4>
        <div className="divide-y divide-actr-border rounded-actr border border-actr-border">
          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
            <span className="text-[13px] leading-[20px] font-medium text-actr-heading">This dashboard</span>
            <CommandCopy command={dashboardOrigin} />
          </div>
          {daemonSocket && (
            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
              <span className="text-[13px] leading-[20px] font-medium text-actr-heading">Daemon socket</span>
              <CommandCopy command={daemonSocket} />
            </div>
          )}
        </div>
      </div>
      <div className="space-y-2">
        <h4 className="text-[13px] leading-[20px] font-semibold text-actr-heading">Version</h4>
        <div className="rounded-actr border border-actr-border px-4 py-3">
          <span className="text-[13px] leading-[20px] font-medium text-actr-heading">{versionText}</span>
        </div>
      </div>
    </>
  );
}

function computeDaemonStatusProps(props: SettingsDaemonSectionProps, localAction: LocalAction) {
  const { serviceStatus, status, runners, runs, serviceActionPending } = props;
  const activeJobs = Math.max(status?.active_jobs ?? 0, runs.filter((r) => isRunningStatus(r.status)).length);
  const svcState = serviceStatus?.status ?? '';
  const isServiceRunning = svcState === 'running';
  const isStopping =
    svcState === 'stopping' || localAction === 'stopping' || localAction === 'restarting' || (serviceActionPending && isServiceRunning);
  const view = getDaemonViewState({
    isStopping,
    isRunningInTerminal: Boolean(status?.daemon_connected) && isStoppedServiceState(svcState),
    isServiceRunning,
    isUnknown: !svcState,
    isNotInstalled: svcState === 'not installed',
    activeJobs,
    busyRunners: runners.filter((r) => r.active_slots > 0).length,
    totalRunners: runners.length || status?.total_runners || 0,
  });
  return { activeJobs, view };
}

export function SettingsDaemonSection(props: SettingsDaemonSectionProps) {
  const [restartConfirmOpen, setRestartConfirmOpen] = React.useState(false);
  const actions = useDaemonActions(props);
  const { activeJobs, view } = computeDaemonStatusProps(props, actions.localAction);
  const dashboardOrigin = typeof window !== 'undefined' ? window.location.origin : '';
  const versionText = props.status?.version ? `actr ${formatAppVersion(props.status.version).display}` : 'actr —';

  return (
    <section aria-labelledby="settings-daemon-heading" className="space-y-4">
      <h3 id="settings-daemon-heading" className="text-[15px] leading-[22px] font-semibold text-actr-heading">Daemon</h3>
      <div className="space-y-2">
        <div className="rounded-actr border border-actr-border px-4 py-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="flex items-center gap-2 text-[13px] leading-[20px] font-medium text-actr-heading">
                <span className={cn('h-2 w-2 rounded-full flex-shrink-0', view.dotClass)} aria-hidden="true" />
                <span>{view.label}</span>
              </div>
              <div className="text-[12px] leading-[16px] text-actr-muted-text">{view.caption}</div>
            </div>
            <DaemonStatusControls
              view={view}
              isPhone={props.isPhone}
              isStarting={actions.localAction === 'starting' || (props.serviceActionPending && view.mode === 'stopped')}
              hasStartError={Boolean(actions.startError)}
              onRestartClick={() => (activeJobs > 0 ? setRestartConfirmOpen(true) : void actions.run('restarting'))}
              onStopClick={() => (activeJobs > 0 ? props.setStopModalOpen(true) : void actions.run('stopping'))}
              onStartClick={() => void actions.run('starting')}
            />
          </div>
        </div>
        {actions.startError && (
          <p className="flex items-center gap-1.5 text-[12px] leading-[16px] text-actr-err" role="alert">
            <CircleX className="h-3.5 w-3.5 flex-shrink-0" aria-hidden="true" />
            <span>{actions.startError}</span>
          </p>
        )}
      </div>
      <ConnectedToAndVersion
        dashboardOrigin={dashboardOrigin}
        daemonSocket={props.serviceStatus?.daemon_socket}
        versionText={versionText}
      />
      <RestartConfirmDialog
        open={restartConfirmOpen}
        activeJobs={activeJobs}
        isPhone={props.isPhone}
        onOpenChange={setRestartConfirmOpen}
        onConfirm={() => void actions.run('restarting')}
      />
    </section>
  );
}
