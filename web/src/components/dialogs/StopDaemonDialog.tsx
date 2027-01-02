import * as React from 'react';
import { LoaderCircle } from 'lucide-react';
import { daemonFailureMessage, getDaemonFailure, runDaemonAction, type DaemonActionOptions, type DaemonFailure } from '@/lib/daemon';
import { isRunningStatus } from '@/lib/status';
import { useOptionalAppContext } from '@/views/secrets/helpers';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { Button } from '@/components/ui/button';
import { CancelButton } from './CancelButton';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { ServerTitle, useAskedServer } from '@/components/ui/server-title';

export interface StopDaemonDialogProps {
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  activeJobs?: number;
  onStopSuccess?: () => void | Promise<void>;
  pollIntervalMs?: number;
  timeoutMs?: number;
  isPhone?: boolean;
}

/** With several servers a stop always asks, so that it cannot hit the wrong one. */
export function shouldConfirmStop(activeJobs: number, severalServers = false): boolean {
  return severalServers || (Number.isFinite(activeJobs) && activeJobs > 0);
}

function formatInterruptedJobsLine(activeJobs: number): string | null {
  if (!shouldConfirmStop(activeJobs)) return null;
  return activeJobs === 1
    ? '1 running job will be interrupted.'
    : `${activeJobs} running jobs will be interrupted.`;
}

function useStopDaemonAction(opts: {
  open: boolean;
  pollIntervalMs: number;
  timeoutMs: number;
  onSuccess: () => Promise<void>;
  stop?: (options: DaemonActionOptions) => Promise<DaemonFailure | undefined>;
}) {
  const [stopping, setStopping] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const active = React.useRef<symbol | null>(null);

  React.useLayoutEffect(() => {
    if (!opts.open) {
      setStopping(false);
      setError(null);
    }
    return () => { active.current = null; };
  }, [opts.open]);

  const confirmStop = async () => {
    if (active.current) return;
    const action = Symbol();
    active.current = action;
    const visible = () => active.current === action;
    setStopping(true);
    setError(null);
    const options = { showFailureInline: visible, pollIntervalMs: opts.pollIntervalMs, timeoutMs: opts.timeoutMs };
    try {
      if (opts.stop) {
        const failure = await opts.stop(options);
        if (!visible()) return;
        if (failure) { setError(daemonFailureMessage(failure)); return; }
      } else {
        await runDaemonAction('stop', options);
      }
      if (visible()) await opts.onSuccess();
    } catch (error) {
      if (visible()) setError(daemonFailureMessage(getDaemonFailure(error)));
    } finally {
      if (visible()) {
        active.current = null;
        setStopping(false);
      }
    }
  };

  return { stopping, error, confirmStop };
}

function StopDialogBody({ activeJobs, server, stopping, error }: { activeJobs: number; server: string; stopping: boolean; error: string | null }) {
  const jobsLine = formatInterruptedJobsLine(activeJobs);
  return (
    <div className="copy-14 flex flex-col gap-2 text-gray-900">
      {jobsLine && <p className="font-medium text-gray-1000">{jobsLine}</p>}
      <p>{server && !jobsLine ? 'Jobs will not run until you start it.' : 'Live log streams will disconnect.'}</p>
      {stopping && (
        <div>
          <p className="flex items-center gap-2 font-medium text-gray-1000">
            <LoaderCircle className="h-4 w-4 animate-spin text-gray-900" aria-hidden="true" />
            <span>Stopping</span>
          </p>
          <p className="copy-13">This can take up to 30 seconds.</p>
        </div>
      )}
      {error && <p role="alert" className="copy-13 text-red-900">{error}</p>}
    </div>
  );
}

function useResolvedActiveJobs(activeJobsProp?: number) {
  const ctx = useOptionalAppContext();
  return React.useMemo(() => {
    if (activeJobsProp !== undefined) return activeJobsProp;
    const statusJobs = ctx?.status?.active_jobs ?? 0;
    const runningCount = (ctx?.runs ?? []).filter((r) => isRunningStatus(r.status)).length;
    return Math.max(statusJobs, runningCount);
  }, [activeJobsProp, ctx?.status?.active_jobs, ctx?.runs]);
}

export function StopDaemonDialog({
  open: openProp,
  onOpenChange: onOpenChangeProp,
  activeJobs: activeJobsProp,
  onStopSuccess,
  pollIntervalMs = 1000,
  timeoutMs = 30000,
  isPhone: isPhoneProp,
}: StopDaemonDialogProps) {
  const ctx = useOptionalAppContext();
  const admin = useRole() === 'admin';
  const open = openProp ?? ctx?.stopModalOpen ?? false;
  const setOpen = onOpenChangeProp ?? ctx?.setStopModalOpen;
  const isPhone = isPhoneProp ?? ctx?.isPhone ?? false;
  const activeJobs = useResolvedActiveJobs(activeJobsProp);
  const server = useAskedServer();

  const onSuccess = async () => {
    setOpen?.(false);
    await onStopSuccess?.();
  };
  const { stopping, error, confirmStop } = useStopDaemonAction({ open, pollIntervalMs, timeoutMs, onSuccess, stop: ctx?.handleStopDaemon });
  const handleOpenChange = (next: boolean) => { if (!next && stopping) return; setOpen?.(next); };
  const size = isPhone ? 'large' : 'medium';

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={open}
      onOpenChange={handleOpenChange}
      title={<ServerTitle server={server} isPhone={isPhone}>Stop the daemon</ServerTitle>}
      footer={
        <>
          <CancelButton size={size} disabled={stopping} onClick={() => handleOpenChange(false)} />
          <AdminOnly allowed={admin}>
            <Button variant="error" size={size} pending={stopping} pendingLabel="Stopping…" onClick={() => void confirmStop()}>
              Stop daemon
            </Button>
          </AdminOnly>
        </>
      }
    >
      <StopDialogBody activeJobs={activeJobs} server={server} stopping={stopping} error={error} />
    </ResponsiveDialog>
  );
}
