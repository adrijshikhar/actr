import * as React from 'react';
import { fetchLimits, previewLimits, saveLimits, type LimitsChange, type RetentionLimits, type SavedLimits } from '@/lib/settings-api';
import type { ToastItemInput } from '@/lib/toast-queue';

export const LIMIT_FIELDS = [
  { key: 'max_runs', label: 'Runs', unit: 'runs', max: 10_000 },
  { key: 'max_log_mb', label: 'Logs', unit: 'MB', max: 1_000_000 },
  { key: 'max_metric_days', label: 'Metrics', unit: 'days', max: 3650 },
] as const;

export const CACHE_FIELD = { key: 'max_cache_gb', label: 'Build caches', unit: 'GB', max: 10_000 } as const;

type Draft = Record<keyof RetentionLimits, string>;
export type LimitField = (typeof LIMIT_FIELDS)[number] | typeof CACHE_FIELD;

const toCacheDraft = (gb: number | null | undefined) => (gb == null ? '' : String(gb));

const toDraft = (limits: RetentionLimits): Draft => ({
  max_runs: String(limits.max_runs),
  max_log_mb: String(limits.max_log_mb),
  max_metric_days: String(limits.max_metric_days),
  max_cache_gb: toCacheDraft(limits.max_cache_gb),
});

function limitError(value: string, max: number): string | undefined {
  const number = Number(value);
  if (/^\d+$/.test(value) && number >= 1 && number <= max) return undefined;
  return `Enter a whole number from 1 to ${max.toLocaleString('en-US')}.`;
}

function fieldError(draft: Draft, field: LimitField): string | undefined {
  if (field.key !== 'max_cache_gb') return limitError(draft[field.key], field.max);
  const value = draft.max_cache_gb;
  if (value === '' || !limitError(value, field.max)) return undefined;
  return 'Enter a whole number from 1 to 10,000, or leave it empty.';
}

/** What a save would send, when all shown fields are valid and something changed. */
function changedLimits(draft: Draft, saved: RetentionLimits, cacheShown: boolean) {
  const fields: LimitField[] = cacheShown ? [...LIMIT_FIELDS, CACHE_FIELD] : [...LIMIT_FIELDS];
  if (fields.some((field) => fieldError(draft, field))) return null;
  const old = {
    max_runs: Number(draft.max_runs),
    max_log_mb: Number(draft.max_log_mb),
    max_metric_days: Number(draft.max_metric_days),
  };
  const oldChanged = LIMIT_FIELDS.some(({ key }) => old[key] !== saved[key]);
  const gb = draft.max_cache_gb === '' ? null : Number(draft.max_cache_gb);
  const cacheChanged = cacheShown && gb !== (saved.max_cache_gb ?? null);
  if (!oldChanged && !cacheChanged) return null;
  // The history fields only when one changed: another tab may have raised them, and old values delete runs.
  const body: LimitsChange = !oldChanged
    ? { max_cache_gb: gb }
    : cacheChanged ? { ...old, max_cache_gb: gb } : old;
  return { body, preview: oldChanged ? old : null };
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

function runsWarning(change: RetentionLimits, saved: RetentionLimits, runs: number | null): string {
  if (runs === null) {
    const lowered = change.max_runs < saved.max_runs || change.max_log_mb < saved.max_log_mb;
    return lowered ? 'Saving can delete old runs with their logs.' : '';
  }
  if (runs === 0) return '';
  return runs === 1
    ? 'Saving deletes the oldest run with its log.'
    : `Saving deletes the ${runs} oldest runs with their logs.`;
}

function warningText(change: RetentionLimits | null, saved: RetentionLimits | null, runs: number | null, caches: boolean): string {
  const text = change && saved ? runsWarning(change, saved, runs) : '';
  if (!caches) return text;
  return text
    ? `${text} Some or all build caches follow when no job runs.`
    : 'Saving deletes some or all build caches when no job runs.';
}

const CACHES_FOLLOW = 'Some or all build caches are deleted when no job runs.';

function savedToast(id: string, answer: SavedLimits, caches: boolean): ToastItemInput {
  const follow = caches ? CACHES_FOLLOW : undefined;
  if (!answer.prune_failed) return { id, kind: 'success', title: savedTitle(answer), description: follow };
  const description = ['Old runs could not be deleted.', follow].filter(Boolean).join(' ');
  return { id, kind: 'error', title: 'Limits saved', description };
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
  // Only the cache limit, so that what the person typed in the other fields stays.
  const reloadCache = () => {
    fetchLimits().then(
      ({ max_cache_gb }) => {
        setSaved((now) => (now ? { ...now, max_cache_gb } : now));
        setDraft((now) => (now ? { ...now, max_cache_gb: toCacheDraft(max_cache_gb) } : now));
      },
      // shortcut: the field keeps its old value until the section opens again; it is not sent unless changed.
      () => {}
    );
  };
  return { saved, draft, setDraft, take, unavailable, retry, reloadCache };
}

export function useLimits(
  pushToast: (toast: ToastItemInput) => void,
  refreshAll: () => Promise<void>,
  cache: { shown: boolean; bytes: number }
) {
  const { saved, draft, setDraft, take, unavailable, retry, reloadCache } = useSavedLimits();
  const [saving, setSaving] = React.useState(false);
  const [result, setResult] = React.useState('');
  const [restartNeeded, setRestartNeeded] = React.useState(false);
  const savingRef = React.useRef(false);
  const change = saved && draft ? changedLimits(draft, saved, cache.shown) : null;
  const runs = usePreview(change?.preview ?? null);
  const limitGb = change?.body.max_cache_gb;
  const deletesCaches = typeof limitGb === 'number' && limitGb * 1024 ** 3 < cache.bytes;

  const tell = (toast: ToastItemInput) => {
    setResult(toast.description ? `${toast.title.replace(/\.$/, '')}. ${toast.description}` : toast.title);
    pushToast(toast);
  };
  const save = async () => {
    if (!change || savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    setResult('');
    const id = `storage-limits-${Date.now()}`;
    try {
      const answer = await saveLimits(change.body);
      const { max_runs, max_log_mb, max_metric_days, max_cache_gb } = answer;
      take({ max_runs, max_log_mb, max_metric_days, max_cache_gb });
      // A save of the cache limit alone does not ask the daemon, so an earlier notice stays.
      if (change.preview) setRestartNeeded(answer.restart_needed);
      tell(savedToast(id, answer, deletesCaches));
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
  const errorOf = (field: LimitField) => (draft ? fieldError(draft, field) : undefined);

  return {
    draft, edit, errorOf, save, saving, result, restartNeeded, unavailable, retry, reloadCache,
    cacheShown: cache.shown,
    changed: change !== null,
    warning: warningText(change?.preview ?? null, saved, runs, deletesCaches),
  };
}

export type Limits = ReturnType<typeof useLimits>;
