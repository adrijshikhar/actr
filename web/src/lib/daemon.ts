import { fetchServiceStatus, isUnauthorizedError, startService, stopService, type ServiceStatusResponse } from './api';

export type DaemonAction = 'start' | 'stop' | 'restart';
export type DaemonFailure = { title: string; description?: string };
export type DaemonActionOptions = {
  signal?: AbortSignal;
  showFailureInline?: () => boolean;
  pollIntervalMs?: number;
  timeoutMs?: number;
};

export const startCommandFailure: DaemonFailure = {
  title: 'The start command failed',
  description: 'The cause is in ~/.actr/web.log',
};

export function isStoppedServiceState(status?: string): boolean {
  return status === 'stopped' || status === 'installed/stopped' || status === 'not installed';
}

export function daemonFailureMessage(failure: DaemonFailure): string {
  return failure.description ? `${failure.title}. ${failure.description}` : failure.title;
}

export function getDaemonFailure(error: unknown): DaemonFailure {
  if (error instanceof DaemonActionError) return error.failure;
  return { title: error instanceof Error ? error.message : 'Daemon status unavailable' };
}

class DaemonActionError extends Error {
  constructor(readonly failure: DaemonFailure) {
    super(daemonFailureMessage(failure));
  }
}

function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) { resolve(); return; }
    const finish = () => {
      clearTimeout(timer);
      signal.removeEventListener('abort', finish);
      resolve();
    };
    const timer = setTimeout(finish, ms);
    signal.addEventListener('abort', finish, { once: true });
  });
}

async function waitForService(
  done: (status: string) => boolean,
  { signal, timeoutMs = 30000, pollIntervalMs = 500 }: DaemonActionOptions,
): Promise<ServiceStatusResponse | undefined> {
  const controller = new AbortController();
  const abort = () => controller.abort();
  signal?.addEventListener('abort', abort, { once: true });
  if (signal?.aborted) abort();
  const timer = setTimeout(abort, timeoutMs);
  try {
    while (!controller.signal.aborted) {
      try {
        const status = await fetchServiceStatus(controller.signal);
        if (done(status.status)) return status;
      } catch (error) {
        if (isUnauthorizedError(error)) throw error;
      }
      await pause(pollIntervalMs, controller.signal);
    }
    signal?.throwIfAborted();
    return undefined;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abort);
  }
}

export async function runDaemonAction(
  action: DaemonAction,
  options: DaemonActionOptions = {},
): Promise<ServiceStatusResponse> {
  const { signal } = options;
  if (action !== 'start') {
    await stopService(signal);
    const stopped = await waitForService(isStoppedServiceState, options);
    if (!stopped) {
      throw new DaemonActionError({
        title: 'Could not stop daemon',
        description: 'Shutdown has not been confirmed. Check the daemon status before trying again.',
      });
    }
    if (action === 'stop') return stopped;
  }
  signal?.throwIfAborted();
  try {
    await startService(signal);
  } catch (error) {
    if (signal?.aborted || isUnauthorizedError(error)) throw error;
    throw new DaemonActionError(startCommandFailure);
  }
  const isStarting = (status: string) => status === 'starting' || status === 'activating';
  let service: ServiceStatusResponse | undefined = await fetchServiceStatus(signal);
  if (isStarting(service.status)) {
    service = await waitForService((status) => !isStarting(status), { ...options, timeoutMs: 10000 });
  }
  if (service?.status === 'running') return service;
  if (isStoppedServiceState(service?.status)) {
    throw new DaemonActionError({
      title: 'It started and then stopped',
      description: 'The cause is in ~/.actr/daemon.log',
    });
  }
  throw new DaemonActionError({
    title: 'Could not confirm daemon startup',
    description: 'Check the daemon status before trying again.',
  });
}
