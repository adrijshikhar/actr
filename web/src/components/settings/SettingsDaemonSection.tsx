import * as React from 'react';
import { Power, RotateCw } from 'lucide-react';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { CancelButton } from '@/components/dialogs/CancelButton';
import { shouldConfirmStop } from '@/components/dialogs/StopDaemonDialog';
import { Button } from '@/components/ui/button';
import { ActionLink } from '@/components/ui/card';
import { CommandBox, Dot } from '@/components/ui/controls';
import { Note } from '@/components/ui/note';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { ServerTitle, useAskedServer, useOtherServer } from '@/components/ui/server-title';
import { Tooltip } from '@/components/ui/tooltip';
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
import { Group, Row } from './SettingsRows';
import { useOptionalAppContext } from './useOptionalAppContext';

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
  openDaemonLog: () => void;
  onOpenRunners: () => void;
  onRestartDaemon?: (options?: DaemonActionOptions) => Promise<DaemonFailure | void>;
  onRefreshAll?: () => Promise<void>;
}

const STOPPED_AFTER_START = 'It started and then stopped';

type LocalAction = 'idle' | 'starting' | 'stopping' | 'restarting';

interface DaemonViewState {
  tone: 'green' | 'amber' | 'red' | 'gray';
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
    return { tone: 'amber', label: 'Stopping', caption: 'This can take up to 30 seconds.', mode: 'stopping' };
  }
  if (opts.isRunningInTerminal) {
    return { tone: 'green', label: 'Running', caption: 'Stop it there with Ctrl C.', mode: 'terminal' };
  }
  if (opts.isServiceRunning) {
    const jobWord = opts.activeJobs === 1 ? 'job' : 'jobs';
    const runnerWord = opts.totalRunners === 1 ? 'runner' : 'runners';
    const caption =
      opts.totalRunners > 0
        ? `${opts.activeJobs} ${jobWord} running on ${opts.busyRunners} of ${opts.totalRunners} ${runnerWord}`
        : `${opts.activeJobs} ${jobWord} running`;
    return { tone: 'green', label: 'Running', caption, mode: 'running' };
  }
  if (opts.isUnknown) {
    return { tone: 'gray', label: 'Service status unavailable', caption: '', mode: 'unknown' };
  }
  const mode = opts.isNotInstalled ? 'not-installed' : 'stopped';
  return { tone: 'red', label: 'Stopped', caption: 'Jobs will not run.', mode };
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
  const size = isPhone ? 'large' : 'medium';
  const admin = useRole() === 'admin';
  const confirm = () => { onOpenChange(false); onConfirm(); };
  const server = useAskedServer();

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={open}
      onOpenChange={onOpenChange}
      title={<ServerTitle server={server} isPhone={isPhone}>Restart the daemon</ServerTitle>}
      footer={
        <>
          <CancelButton size={size} onClick={() => onOpenChange(false)} />
          <AdminOnly allowed={admin}><Button variant="error" size={size} onClick={confirm}>Restart</Button></AdminOnly>
        </>
      }
    >
      <div className="copy-14 flex flex-col gap-2 text-gray-900">
        {server && activeJobs === 0 ? (
          <p>New jobs wait until it is back.</p>
        ) : (
          <>
            <p className="font-medium text-gray-1000">
              {activeJobs} running {activeJobs === 1 ? 'job' : 'jobs'} will be interrupted.
            </p>
            <p>Live log streams will disconnect.</p>
          </>
        )}
      </div>
    </ResponsiveDialog>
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
  const admin = useRole() === 'admin';
  const size = isPhone ? 'large' : 'small';
  const other = useOtherServer();
  if (view.mode === 'terminal' || view.mode === 'unknown') return null;
  if (view.mode === 'not-installed') {
    const install = <CommandBox command="actr service install" size={isPhone ? 'default' : 'small'} className={isPhone ? 'w-full' : 'w-[260px]'} />;
    if (!other) return install;
    return (
      <div className="flex flex-col gap-2">
        <p className="copy-13 text-gray-900">Run this on {other}:</p>
        {install}
      </div>
    );
  }
  if (view.mode === 'stopped') {
    return (
      <AdminOnly allowed={admin}>
        <Button size={size} className={isPhone ? 'w-full' : undefined} pending={isStarting} pendingLabel="Starting…" onClick={onStartClick}>
          <Power className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />
          <span>{hasStartError ? 'Try again' : 'Start daemon'}</span>
        </Button>
      </AdminOnly>
    );
  }
  const disabled = view.mode === 'stopping';
  return (
    <div className="flex gap-2 *:flex-1">
      <AdminOnly allowed={admin}>
        <Button variant="secondary" size={size} disabled={disabled} onClick={onRestartClick}>
          <RotateCw className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />
          <span>Restart</span>
        </Button>
      </AdminOnly>
      <AdminOnly allowed={admin}>
        <Button variant="secondary" size={size} disabled={disabled} onClick={onStopClick}>
          <Power className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />
          <span>Stop daemon</span>
        </Button>
      </AdminOnly>
    </div>
  );
}

function useDaemonActions(props: SettingsDaemonSectionProps) {
  const [localAction, setLocalAction] = React.useState<LocalAction>('idle');
  const [failure, setFailure] = React.useState<DaemonFailure | null>(null);
  const pending = React.useRef(false);
  const visible = React.useRef(false);
  React.useLayoutEffect(() => {
    visible.current = true;
    return () => { visible.current = false; };
  }, []);
  const run = async (action: Exclude<LocalAction, 'idle'>) => {
    if (pending.current || props.serviceActionPending) return;
    pending.current = true;
    const options = { showFailureInline: () => visible.current };
    setLocalAction(action);
    setFailure(null);
    try {
      let failure: DaemonFailure | void = undefined;
      if (action === 'starting') failure = await props.handleStartDaemon(options);
      else if (action === 'stopping') failure = await props.handleStopDaemon(options);
      else if (props.onRestartDaemon) failure = await props.onRestartDaemon(options);
      else {
        await runDaemonAction('restart', options);
        await props.onRefreshAll?.();
        props.pushToast({ id: `daemon-restarted-${Date.now()}`, kind: 'success', title: 'Daemon restarted' });
      }
      if (failure && visible.current) setFailure(failure);
    } catch (error) {
      const failure = action === 'starting' ? startCommandFailure : getDaemonFailure(error);
      if (visible.current) setFailure(failure);
      else props.pushToast({ id: `daemon-error-${Date.now()}`, kind: 'error', ...failure });
    } finally {
      pending.current = false;
      if (visible.current) setLocalAction('idle');
    }
  };

  return { localAction, failure, run };
}

function repositoryLine(view: DaemonViewState, runners: RunnerInfo[]): string {
  if (view.mode === 'unknown') return '--';
  if (view.mode === 'stopped' || view.mode === 'not-installed') return 'Not connected';
  const count = new Set(runners.map((r) => r.repo)).size;
  return `${count} ${count === 1 ? 'repository' : 'repositories'}`;
}

function VersionGroup({ version }: { version?: string }) {
  const app = useOptionalAppContext();
  const latest = app?.update?.available ? app.update.latest : '';
  return (
    <Group title="Version">
      <Row name={`actr ${formatAppVersion(version).display}`} caption={latest && `v${latest} is available.`}>
        {latest && <ActionLink label="Updates" onClick={() => app?.openSettings('updates')} />}
      </Row>
    </Group>
  );
}

function ConnectedToAndVersion({ view, props }: { view: DaemonViewState; props: SettingsDaemonSectionProps }) {
  const { isPhone, serviceStatus, status } = props;
  const connected = view.mode === 'running' || view.mode === 'stopping' || view.mode === 'terminal';
  const box = (command: string, width = 'w-[260px]') => (
    <CommandBox command={command} size={isPhone ? 'default' : 'small'} className={isPhone ? 'w-full' : width} />
  );
  const other = useOtherServer();
  const address = useOptionalAppContext()?.servers?.saved.find((s) => s.name === other)?.address;
  return (
    <>
      <Group title="Connected to">
        <Row name="GitHub" caption={repositoryLine(view, props.runners)}>
          {connected && <ActionLink label="Runners" onClick={props.onOpenRunners} />}
        </Row>
        {!other && <Row name="This dashboard" stack={isPhone}>{box(window.location.origin)}</Row>}
        {address && (
          <Row name="Address" stack={isPhone}>
            <Tooltip content={address}><div>{box(address, 'w-[360px]')}</div></Tooltip>
          </Row>
        )}
        {serviceStatus?.daemon_socket && (
          <Row name="Daemon socket" stack={isPhone}>{box(serviceStatus.daemon_socket)}</Row>
        )}
      </Group>
      <VersionGroup version={status?.version} />
    </>
  );
}

function StatusGroup({
  view,
  failure,
  isPhone,
  openDaemonLog,
  controls,
}: {
  view: DaemonViewState;
  failure: DaemonFailure | null;
  isPhone: boolean;
  openDaemonLog: () => void;
  controls: React.ReactNode;
}) {
  // A failed start puts the note where the log row is.
  const replacesLogRow = failure !== null && (view.mode === 'stopped' || view.mode === 'not-installed');
  const viewLog = (
    <Button variant="secondary" size={isPhone ? 'large' : 'small'} onClick={openDaemonLog}>View log</Button>
  );
  return (
    <div className="flex flex-col gap-2">
      <Group>
        <Row name={view.label} caption={view.caption} lead={<Dot tone={view.tone} />} stack={isPhone}>
          {controls}
        </Row>
        {!replacesLogRow && (
          <Row name="Daemon log" caption="What the daemon writes, without the output of jobs.">
            <ActionLink label="View log" onClick={openDaemonLog} />
          </Row>
        )}
      </Group>
      {failure && (
        <Note tone="red" filled action={failure.title === STOPPED_AFTER_START ? viewLog : undefined}>
          {daemonFailureMessage(failure)}
        </Note>
      )}
    </div>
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
  const several = useAskedServer() !== '';
  const { activeJobs, view } = computeDaemonStatusProps(props, actions.localAction);

  const controls = view.mode === 'terminal' || view.mode === 'unknown' ? null : (
    <DaemonStatusControls
      view={view}
      isPhone={props.isPhone}
      isStarting={actions.localAction === 'starting' || (props.serviceActionPending && view.mode === 'stopped')}
      hasStartError={actions.failure !== null}
      onRestartClick={() => (shouldConfirmStop(activeJobs, several) ? setRestartConfirmOpen(true) : void actions.run('restarting'))}
      onStopClick={() => (shouldConfirmStop(activeJobs, several) ? props.setStopModalOpen(true) : void actions.run('stopping'))}
      onStartClick={() => void actions.run('starting')}
    />
  );

  return (
    <>
      <StatusGroup view={view} failure={actions.failure} isPhone={props.isPhone} openDaemonLog={props.openDaemonLog} controls={controls} />
      <ConnectedToAndVersion view={view} props={props} />
      <RestartConfirmDialog
        open={restartConfirmOpen}
        activeJobs={activeJobs}
        isPhone={props.isPhone}
        onOpenChange={setRestartConfirmOpen}
        onConfirm={() => void actions.run('restarting')}
      />
    </>
  );
}
