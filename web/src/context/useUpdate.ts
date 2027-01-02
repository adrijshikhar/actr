import * as React from 'react';
import {
  cancelUpdate as requestCancel,
  checkForUpdate,
  fetchUpdate,
  saveUpdatePolicy,
  startUpdate,
  type UpdatePolicy,
  type UpdateStatus,
} from '@/lib/settings-api';
import { isUnauthorizedError } from '@/lib/api';
import { storageKey } from '@/lib/server';
import type { ToastItemInput } from '@/lib/toast-queue';

/** '' while the server answers; 'away' while it restarts for an update; 'lost' after 2 minutes. */
export type UpdateAway = '' | 'away' | 'lost';

const SLOW_MS = 300_000;
const FAST_MS = 2000;
const GIVE_UP_MS = 120_000;
const REQUEST_LIMIT_MS = 10_000;
const UPDATED_KEY = 'actr-updated';
const SEEN_KEY = 'actr-update-toast';

const runs = (state: UpdateStatus['state']) => state === 'waiting' || state === 'installing' || state === 'restarting';

// Anything else than the status object counts as no answer.
const isStatus = (value: UpdateStatus | null): value is UpdateStatus =>
  typeof value?.current === 'string' && typeof value.state === 'string';

type Push = (toast: ToastItemInput) => void;

// A browser that denies storage throws on every use of it.
function stored<T>(use: () => T): T | null {
  try {
    return use();
  } catch {
    return null;
  }
}

/** Reads the status and reloads the page once when the program behind it changed. */
function useUpdateStatus(held?: React.RefObject<boolean>) {
  const [update, setUpdate] = React.useState<UpdateStatus | null>(null);
  const [failed, setFailed] = React.useState(false);
  const [answers, setAnswers] = React.useState(0);
  const running = React.useRef(false);
  const version = React.useRef('');
  const reloading = React.useRef(false);
  const busy = React.useRef(false);
  const generation = React.useRef(0);

  const apply = React.useCallback((next: UpdateStatus) => {
    if (reloading.current) return;
    // Held (a new key is on screen): a later answer loads the page again.
    if (!held?.current && version.current && next.current && next.current !== version.current) {
      reloading.current = true;
      stored(() => sessionStorage.setItem(storageKey(UPDATED_KEY), next.current));
      window.location.reload();
      return;
    }
    version.current ||= next.current;
    running.current = runs(next.state);
    setUpdate(next);
    setFailed(false);
    setAnswers((n) => n + 1);
  }, [held]);

  /** For answers to a button: a poll that started before is old. */
  const replace = React.useCallback((next: UpdateStatus) => {
    generation.current += 1;
    apply(next);
  }, [apply]);

  const load = React.useCallback(async () => {
    if (busy.current) return;
    busy.current = true;
    const asked = generation.current;
    const limit = new AbortController();
    const timer = setTimeout(() => limit.abort(), REQUEST_LIMIT_MS);
    try {
      const next = await fetchUpdate(limit.signal);
      if (!isStatus(next)) throw new Error('no update status');
      if (asked === generation.current) apply(next);
    } catch (error) {
      // Expected while the server restarts, or a held 401; the Updates section shows it otherwise.
      if (asked === generation.current && !(held?.current && isUnauthorizedError(error))) setFailed(true);
    } finally {
      clearTimeout(timer);
      busy.current = false;
    }
  }, [apply, held]);

  return { update, setUpdate, failed, answers, running, load, replace };
}

function useUpdatePolling(load: () => Promise<void>, isRunning: boolean) {
  React.useEffect(() => { void load(); }, [load]);
  React.useEffect(() => {
    const tick = () => {
      if (isRunning || document.visibilityState !== 'hidden') void load();
    };
    const timer = setInterval(tick, isRunning ? FAST_MS : SLOW_MS);
    const onVisible = () => { if (document.visibilityState !== 'hidden') void load(); };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [load, isRunning]);
}

function useAway(isRunning: boolean, failed: boolean, answers: number, pushToast: Push): UpdateAway {
  const [lost, setLost] = React.useState(false);
  React.useEffect(() => {
    setLost(false);
    if (!isRunning) return;
    const timer = setTimeout(() => {
      setLost(true);
      pushToast({
        id: 'update-lost', kind: 'error', title: 'The dashboard did not come back',
        description: 'Run actr web status on that computer.',
      });
    }, GIVE_UP_MS);
    return () => clearTimeout(timer);
  }, [isRunning, answers, pushToast]);
  if (!isRunning || !failed) return '';
  return lost ? 'lost' : 'away';
}

function useUpdateToasts(update: UpdateStatus | null, pushToast: Push, openUpdates: () => void) {
  React.useEffect(() => {
    const version = stored(() => sessionStorage.getItem(storageKey(UPDATED_KEY)));
    if (!version) return;
    stored(() => sessionStorage.removeItem(storageKey(UPDATED_KEY)));
    pushToast({ id: 'updated', kind: 'success', title: `actr was updated to v${version}` });
  }, [pushToast]);

  const news = update?.available && update.state === 'idle' && update.policy === 'ask' ? update.latest : '';
  React.useEffect(() => {
    if (!news || stored(() => localStorage.getItem(storageKey(SEEN_KEY))) === news) return;
    stored(() => localStorage.setItem(storageKey(SEEN_KEY), news));
    pushToast({
      id: `update-${news}`, kind: 'info', title: `actr v${news} is available`,
      action: { label: 'See update', arrow: true, onClick: openUpdates },
    });
  }, [news, pushToast, openUpdates]);
}

type Status = ReturnType<typeof useUpdateStatus>;

function useUpdateActions({ update, load, replace, setUpdate }: Status, pushToast: Push) {
  // Settings shows no toast, so the section shows this one itself.
  const [updateError, setUpdateError] = React.useState('');
  React.useEffect(() => { setUpdateError(''); }, [update?.state]);
  const actions = React.useMemo(() => {
    const report = (title: string, error: unknown) => pushToast({
      id: `update-error-${Date.now()}`, kind: 'error', title,
      description: error instanceof Error ? error.message : undefined,
    });
    const act = async (request: () => Promise<UpdateStatus>, title: string) => {
      setUpdateError('');
      try {
        replace(await request());
      } catch (error) {
        setUpdateError(error instanceof Error ? `${title}. ${error.message}` : title);
        report(title, error);
        void load();
      }
    };
    return {
      /** False when no new version could be looked for. */
      checkUpdate: async () => {
        try {
          replace(await checkForUpdate());
          setUpdateError('');
          return true;
        } catch {
          return false;
        }
      },
      installUpdate: (when: 'now' | 'idle') => act(() => startUpdate(when), 'Could not start the update'),
      cancelUpdate: () => act(requestCancel, 'Could not cancel the update'),
      setUpdatePolicy: async (policy: UpdatePolicy) => {
        let before: UpdatePolicy | undefined;
        setUpdate((prev) => {
          before = prev?.policy;
          return prev && { ...prev, policy };
        });
        try {
          replace(await saveUpdatePolicy(policy));
        } catch (error) {
          setUpdate((prev) => (prev && before ? { ...prev, policy: before } : prev));
          report('Could not save the setting', error);
        }
      },
    };
  }, [load, replace, setUpdate, pushToast]);
  return { ...actions, updateError };
}

export function useUpdate(pushToast: Push, openSettings: (section: 'updates') => void, held?: React.RefObject<boolean>) {
  const status = useUpdateStatus(held);
  const { update, failed, answers, running, load } = status;
  const isRunning = update !== null && runs(update.state);
  useUpdatePolling(load, isRunning);
  const updateAway = useAway(isRunning, failed, answers, pushToast);
  const openUpdates = React.useCallback(() => openSettings('updates'), [openSettings]);
  useUpdateToasts(update, pushToast, openUpdates);
  const actions = useUpdateActions(status, pushToast);

  // The server goes away during an update, so the connection toasts would only alarm.
  const pushDataToast = React.useCallback((toast: ToastItemInput) => {
    if (toast.key !== 'connection') return pushToast(toast);
    // Back again: an update that this page never saw may be the reason.
    if (toast.kind === 'success') void load();
    if (!running.current) pushToast(toast);
  }, [pushToast, load, running]);

  return {
    update,
    updateAvailable: Boolean(update?.available),
    updateFailed: update === null && failed,
    updateAway,
    reloadUpdate: load,
    pushDataToast,
    ...actions,
  };
}
