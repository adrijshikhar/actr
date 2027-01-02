import * as React from 'react';
import { ApiError } from '@/lib/api';
import { formatBytes } from '@/lib/format';
import { cleanUpStorage, fetchStorage, saveCaches, type StorageCleanUp, type StorageItemId, type StorageStatus } from '@/lib/settings-api';
import type { ToastItemInput } from '@/lib/toast-queue';

const DEFAULT_CHOICE: StorageItemId[] = ['job_folders'];

/** The toast of a clean-up; the same text stands in the dialog, where toasts wait. */
function endToast(end: StorageCleanUp): ToastItemInput {
  const id = `storage-cleanup-${Date.now()}`;
  if (end.state === 'failed') {
    return { id, kind: 'error', title: 'Clean-up failed', description: end.error || 'Some files could not be deleted.' };
  }
  return { id, kind: 'success', title: `${formatBytes(end.freed_bytes)} freed` };
}

function refusal(error: unknown): ToastItemInput {
  // Only the refusals of the server are sentences for people.
  const known = error instanceof ApiError && (error.status === 409 || error.status === 503);
  return {
    id: `storage-cleanup-${Date.now()}`,
    kind: 'error',
    title: 'Clean-up did not start',
    description: known ? error.message : 'actr did not answer as expected. Try again.',
  };
}

/** The choice of rows, and the end of a clean-up that was seen running. */
function useCleanUpWatch(pushToast: (toast: ToastItemInput) => void) {
  const [status, setStatus] = React.useState<StorageStatus | null>(null);
  const [chosen, setChosen] = React.useState<StorageItemId[]>(DEFAULT_CHOICE);
  const [result, setResult] = React.useState<ToastItemInput | null>(null);
  const [notDeleted, setNotDeleted] = React.useState(0);
  // A clean-up runs and its end is not told yet.
  const watching = React.useRef(false);

  const tell = (toast: ToastItemInput) => {
    setResult(toast);
    pushToast(toast);
  };
  const apply = (next: StorageStatus) => {
    setStatus(next);
    const blocked = next.items.filter((item) => item.blocked).map((item) => item.id);
    setChosen((now) => now.filter((id) => !blocked.includes(id)));
    const end = next.clean_up;
    if (end?.state === 'running') {
      watching.current = true;
      setResult(null);
      setNotDeleted(0);
    } else if (watching.current && end) {
      watching.current = false;
      setNotDeleted(end.failed);
      if (end.state === 'done') setChosen(DEFAULT_CHOICE.filter((id) => !blocked.includes(id)));
      tell(endToast(end));
    }
  };
  const toggle = (id: StorageItemId) =>
    setChosen((now) => (now.includes(id) ? now.filter((other) => other !== id) : [...now, id]));
  return { status, chosen, result, notDeleted, apply, tell, toggle, watching };
}

const isBusy = (status: StorageStatus) => status.state === 'scanning' || status.clean_up?.state === 'running';

/** Polls while mounted; not while a clean-up is being sent, so that no older answer follows it. */
function usePoll(paused: boolean, round: number, apply: (s: StorageStatus) => void, setFailed: (failed: boolean) => void) {
  const latest = React.useRef({ apply, setFailed });
  React.useLayoutEffect(() => { latest.current = { apply, setFailed }; });
  React.useEffect(() => {
    if (paused) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    let delay = 15_000;
    const poll = async () => {
      try {
        const next = await fetchStorage(controller.signal);
        if (controller.signal.aborted) return;
        delay = isBusy(next) ? 2000 : 15_000;
        latest.current.setFailed(false);
        latest.current.apply(next);
      } catch {
        if (controller.signal.aborted) return;
        latest.current.setFailed(true);
      }
      timer = setTimeout(() => void poll(), delay);
    };
    void poll();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [paused, round]);
}

/** The switch shows the wanted value while it is sent; a second press does nothing. */
function useCacheSwitch(apply: (s: StorageStatus) => void) {
  const [wanted, setWanted] = React.useState<boolean | null>(null);
  const [switchFailed, setSwitchFailed] = React.useState(false);
  const busy = React.useRef(false);
  const switchCaches = async (next: boolean): Promise<boolean> => {
    if (busy.current) return false;
    busy.current = true;
    setWanted(next);
    setSwitchFailed(false);
    try {
      apply(await saveCaches(next));
      return true;
    } catch {
      setSwitchFailed(true);
      return false;
    } finally {
      busy.current = false;
      setWanted(null);
    }
  };
  return { wanted, switchFailed, switchCaches };
}

export function useStorage(pushToast: (toast: ToastItemInput) => void) {
  const watch = useCleanUpWatch(pushToast);
  const [failed, setFailed] = React.useState(false);
  const [round, setRound] = React.useState(0);
  const [sending, setSending] = React.useState(false);
  const sendingRef = React.useRef(false);
  const caches = useCacheSwitch(watch.apply);
  usePoll(sending || caches.wanted !== null, round, watch.apply, setFailed);

  const running = sending || watch.status?.clean_up?.state === 'running';
  const selected = (watch.status?.items ?? []).filter(
    (item) => watch.chosen.includes(item.id) && !item.blocked && item.bytes > 0
  );

  const cleanUp = async () => {
    if (sendingRef.current || running || selected.length === 0) return;
    sendingRef.current = true;
    setSending(true);
    try {
      const next = await cleanUpStorage(selected.map((item) => item.id));
      watch.watching.current = true;
      watch.apply(next);
    } catch (error) {
      watch.tell(refusal(error));
    } finally {
      sendingRef.current = false;
      setSending(false);
    }
  };

  return {
    status: watch.status,
    chosen: watch.chosen,
    toggle: watch.toggle,
    result: watch.result,
    notDeleted: watch.notDeleted,
    unavailable: failed && !watch.status,
    retry: () => { setFailed(false); setRound((n) => n + 1); },
    running,
    selected,
    cleanUp,
    separate: caches.wanted ?? watch.status?.separate_caches ?? null,
    switchFailed: caches.switchFailed,
    switchCaches: caches.switchCaches,
  };
}

export type Storage = ReturnType<typeof useStorage>;
