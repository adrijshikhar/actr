import * as React from 'react';
import { fetchLimits, previewLimits, saveLimits, type RetentionLimits, type SavedLimits } from '@/lib/settings-api';
import type { ToastItemInput } from '@/lib/toast-queue';

export const LIMIT_FIELDS = [
  { key: 'max_runs', label: 'Runs', unit: 'runs', max: 10_000 },
  { key: 'max_log_mb', label: 'Logs', unit: 'MB', max: 1_000_000 },
  { key: 'max_metric_days', label: 'Metrics', unit: 'days', max: 3650 },
] as const;

type Draft = Record<keyof RetentionLimits, string>;

const toDraft = (limits: RetentionLimits): Draft => ({
  max_runs: String(limits.max_runs),
  max_log_mb: String(limits.max_log_mb),
  max_metric_days: String(limits.max_metric_days),
});

function limitError(value: string, max: number): string | undefined {
  const number = Number(value);
  if (/^\d+$/.test(value) && number >= 1 && number <= max) return undefined;
  return `Enter a whole number from 1 to ${max.toLocaleString('en-US')}.`;
}

/** The limits of the draft, when all fields are valid and something changed. */
function changedLimits(draft: Draft, saved: RetentionLimits): RetentionLimits | null {
  if (LIMIT_FIELDS.some(({ key, max }) => limitError(draft[key], max))) return null;
  const next = {
    max_runs: Number(draft.max_runs),
    max_log_mb: Number(draft.max_log_mb),
    max_metric_days: Number(draft.max_metric_days),
  };
  return LIMIT_FIELDS.some(({ key }) => next[key] !== saved[key]) ? next : null;
}

/** How many runs the change would delete; null while it is not known. */
function usePreview(change: RetentionLimits | null): number | null {
  const key = change ? JSON.stringify(change) : '';
  const [answer, setAnswer] = React.useState<{ key: string; runs: number } | null>(null);
  React.useEffect(() => {
    setAnswer(null);
    if (!key) return;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      previewLimits(JSON.parse(key) as RetentionLimits, controller.signal).then(
        (result) => { if (!controller.signal.aborted) setAnswer({ key, runs: result.runs_to_delete }); },
        () => {} // the line then says it without a number
      );
    }, 300);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [key]);
  return answer && answer.key === key ? answer.runs : null;
}

function warningText(change: RetentionLimits | null, saved: RetentionLimits | null, runs: number | null): string {
  if (!change || !saved) return '';
  if (runs === null) {
    const lowered = change.max_runs < saved.max_runs || change.max_log_mb < saved.max_log_mb;
    return lowered ? 'Saving can delete old runs with their logs.' : '';
  }
  if (runs === 0) return '';
  return runs === 1
    ? 'Saving deletes the oldest run with its log.'
    : `Saving deletes the ${runs} oldest runs with their logs.`;
}

function savedTitle({ deleted_runs: deleted }: SavedLimits): string {
  if (deleted === 0) return 'Limits saved';
  return `Limits saved. ${deleted} ${deleted === 1 ? 'run' : 'runs'} deleted.`;
}

/** The limits as the server has them. */
function useSavedLimits() {
  const [saved, setSaved] = React.useState<RetentionLimits | null>(null);
  const [draft, setDraft] = React.useState<Draft | null>(null);
  const [unavailable, setUnavailable] = React.useState(false);
  const [round, setRound] = React.useState(0);
  const take = (limits: RetentionLimits) => {
    setSaved(limits);
    setDraft(toDraft(limits));
  };
  React.useEffect(() => {
    const controller = new AbortController();
    fetchLimits(controller.signal).then(
      (limits) => { if (!controller.signal.aborted) take(limits); },
      () => { if (!controller.signal.aborted) setUnavailable(true); }
    );
    return () => controller.abort();
  }, [round]);
  const retry = () => { setUnavailable(false); setRound((n) => n + 1); };
  return { saved, draft, setDraft, take, unavailable, retry };
}

export function useLimits(pushToast: (toast: ToastItemInput) => void, refreshAll: () => Promise<void>) {
  const { saved, draft, setDraft, take, unavailable, retry } = useSavedLimits();
  const [saving, setSaving] = React.useState(false);
  const [result, setResult] = React.useState('');
  const [restartNeeded, setRestartNeeded] = React.useState(false);
  const savingRef = React.useRef(false);
  const change = saved && draft ? changedLimits(draft, saved) : null;
  const runs = usePreview(change);

  const tell = (toast: ToastItemInput) => {
    setResult(toast.description ? `${toast.title}. ${toast.description}` : toast.title);
    pushToast(toast);
  };
  const save = async () => {
    if (!change || savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    setResult('');
    const id = `storage-limits-${Date.now()}`;
    try {
      const answer = await saveLimits(change);
      take({ max_runs: answer.max_runs, max_log_mb: answer.max_log_mb, max_metric_days: answer.max_metric_days });
      setRestartNeeded(answer.restart_needed);
      tell(answer.prune_failed
        ? { id, kind: 'error', title: 'Limits saved', description: 'Old runs could not be deleted.' }
        : { id, kind: 'success', title: savedTitle(answer) });
      // Its own failures show in the views that it reloads.
      void refreshAll();
    } catch {
      tell({ id, kind: 'error', title: 'Limits not saved', description: 'actr did not answer as expected. Try again.' });
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };
  const edit = (key: keyof RetentionLimits, value: string) => {
    setResult('');
    setDraft((now) => (now ? { ...now, [key]: value } : now));
  };
  const errorOf = (key: keyof RetentionLimits, max: number) => (draft ? limitError(draft[key], max) : undefined);

  return {
    draft, edit, errorOf, save, saving, result, restartNeeded, unavailable, retry,
    changed: change !== null,
    warning: warningText(change, saved, runs),
  };
}

export type Limits = ReturnType<typeof useLimits>;
