import * as React from 'react';
import { LoaderCircle } from 'lucide-react';
import {
  fetchServiceStatus,
  isUnauthorizedError,
  stopService,
  type ServiceStatusResponse,
} from '@/lib/api';
import { isRunningStatus } from '@/lib/status';
import { useOptionalAppContext } from '@/views/secrets/helpers';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';

export interface StopDaemonDialogProps {
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  activeJobs?: number;
  serviceStatus?: ServiceStatusResponse | null;
  onStopSuccess?: () => void | Promise<void>;
  pollIntervalMs?: number;
  timeoutMs?: number;
}

export function shouldConfirmStop(activeJobs: number): boolean {
  return Number.isFinite(activeJobs) && activeJobs > 0;
}

function isStoppedServiceState(status?: string | null): boolean {
  return status === 'stopped' || status === 'installed/stopped';
}

function formatInterruptedJobsLine(activeJobs: number): string | null {
  if (!shouldConfirmStop(activeJobs)) return null;
  return activeJobs === 1
    ? '1 running job will be interrupted.'
    : `${activeJobs} running jobs will be interrupted.`;
}

function sleepWithAbort(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) { reject(new DOMException('Aborted', 'AbortError')); return; }
    const onAbort = () => { clearTimeout(timer); reject(new DOMException('Aborted', 'AbortError')); };
    const timer = setTimeout(() => { signal.removeEventListener('abort', onAbort); resolve(); }, ms);
    signal.addEventListener('abort', onAbort, { once: true });
  });
}

async function pollUntilStopped(signal: AbortSignal, pollIntervalMs: number, timeoutMs: number): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  while (!signal.aborted) {
    const svc = await fetchServiceStatus(signal);
    if (isStoppedServiceState(svc.status)) return true;
    if (Date.now() >= deadline) return false;
    await sleepWithAbort(pollIntervalMs, signal);
  }
  return false;
}

async function runStopSequence(opts: {
  signal: AbortSignal;
  pollIntervalMs: number;
  timeoutMs: number;
  onSuccess: () => Promise<void>;
  onUnauthorized: () => Promise<void>;
  setError: (msg: string | null) => void;
}) {
  try {
    await stopService();
    const stopped = await pollUntilStopped(opts.signal, opts.pollIntervalMs, opts.timeoutMs);
    if (opts.signal.aborted) return;
    if (stopped) await opts.onSuccess();
    else opts.setError('Could not stop daemon. The daemon is still running.');
  } catch (err) {
    if (opts.signal.aborted) return;
    if (isUnauthorizedError(err)) { await opts.onUnauthorized(); return; }
    opts.setError(err instanceof Error && err.message ? err.message : 'Could not stop daemon.');
  }
}

function useStopDaemonAction(opts: {
  open: boolean;
  pollIntervalMs: number;
  timeoutMs: number;
  onSuccess: () => Promise<void>;
  onUnauthorized: () => Promise<void>;
}) {
  const [stopping, setStopping] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const abortRef = React.useRef<AbortController | null>(null);

  React.useEffect(() => {
    if (opts.open) return;
    abortRef.current?.abort();
    abortRef.current = null;
    setStopping(false);
    setError(null);
  }, [opts.open]);

  React.useEffect(() => () => abortRef.current?.abort(), []);

  const confirmStop = async () => {
    abortRef.current?.abort();
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    setStopping(true);
    setError(null);
    await runStopSequence({ ...opts, signal: ctrl.signal, setError });
    if (!ctrl.signal.aborted) setStopping(false);
  };

  return { stopping, error, confirmStop };
}

function StopDialogBody({ activeJobs, stopping, error }: { activeJobs: number; stopping: boolean; error: string | null }) {
  const jobsLine = formatInterruptedJobsLine(activeJobs);
  return (
    <DialogDescription asChild>
      <div className="space-y-2 pt-1">
        <div className="space-y-1">
          {jobsLine && <p className="text-[13px] leading-[20px] font-semibold text-actr-heading">{jobsLine}</p>}
          <p className="text-[13px] leading-[20px] text-actr-muted-text">Live log streams will disconnect.</p>
        </div>
        {stopping && (
          <div className="space-y-1 pt-1">
            <div className="flex items-center gap-2 text-[13px] leading-[20px] font-medium text-actr-heading">
              <LoaderCircle className="h-4 w-4 animate-spin text-actr-muted-text" aria-hidden="true" />
              <span>Stopping</span>
            </div>
            <p className="text-[12px] leading-[16px] text-actr-muted-text">This can take up to 30 seconds.</p>
          </div>
        )}
        {error && <p role="alert" className="text-[12px] leading-[16px] text-actr-err">{error}</p>}
      </div>
    </DialogDescription>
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
}: StopDaemonDialogProps) {
  const ctx = useOptionalAppContext();
  const open = openProp ?? ctx?.stopModalOpen ?? false;
  const setOpen = onOpenChangeProp ?? ctx?.setStopModalOpen;
  const isPhone = ctx?.isPhone ?? false;
  const cancelBtnRef = React.useRef<HTMLButtonElement | null>(null);
  const activeJobs = useResolvedActiveJobs(activeJobsProp);

  const onSuccess = async () => {
    await ctx?.refreshAll();
    ctx?.pushToast({ id: `daemon-stopped-${Date.now()}`, kind: 'success', title: 'Daemon stopped' });
    await onStopSuccess?.();
    setOpen?.(false);
  };
  const onUnauthorized = async () => { await ctx?.refreshAll(); setOpen?.(false); };
  const { stopping, error, confirmStop } = useStopDaemonAction({ open, pollIntervalMs, timeoutMs, onSuccess, onUnauthorized });
  const handleOpenChange = (next: boolean) => { if (!next && stopping) return; setOpen?.(next); };
  const btnSize = isPhone ? 'phone' : 'default';

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        onOpenAutoFocus={(e) => { e.preventDefault(); cancelBtnRef.current?.focus(); }}
        onEscapeKeyDown={(e) => { if (stopping) e.preventDefault(); }}
        onPointerDownOutside={(e) => { if (stopping) e.preventDefault(); }}
      >
        <DialogHeader>
          <DialogTitle>Stop the daemon?</DialogTitle>
          <StopDialogBody activeJobs={activeJobs} stopping={stopping} error={error} />
        </DialogHeader>
        <DialogFooter>
          <Button ref={cancelBtnRef} type="button" variant="outline" size={btnSize} disabled={stopping} onClick={() => handleOpenChange(false)}>
            Cancel
          </Button>
          <Button type="button" variant="danger" size={btnSize} pending={stopping} disabled={stopping} onClick={() => void confirmStop()}>
            Stop daemon
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
