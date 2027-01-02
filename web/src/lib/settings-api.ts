// Endpoints of the Settings sections Updates and Storage. Types mirror internal/web/settings_types.go.
import { request } from './api';

export type StorageItemId = 'job_folders' | 'actions' | 'tools' | 'build_caches' | 'daemon_log';

export interface StorageItem {
  id: StorageItemId;
  bytes: number;
  blocked: '' | 'jobs_running' | 'daemon_unknown';
}

export interface StorageCleanUp {
  state: 'running' | 'done' | 'failed';
  items: StorageItemId[];
  freed_bytes: number;
  failed: number;
  error?: string;
  finished_at?: string;
}

export interface StorageStatus {
  state: 'scanning' | 'ready';
  scanned_at: string | null;
  total_bytes: number;
  jobs_running: number;
  /** null: the config file cannot be read. */
  separate_caches: boolean | null;
  items: StorageItem[];
  clean_up: StorageCleanUp | null;
}

export interface RetentionLimits {
  max_runs: number;
  max_log_mb: number;
  max_metric_days: number;
  /** Left out: no limit, or do not change it. null: remove the limit. */
  max_cache_gb?: number | null;
}

/** What a save sends: the history fields, or the cache limit alone, which leaves them as they are. */
export type LimitsChange = RetentionLimits | { max_cache_gb: number | null };

export interface SavedLimits extends RetentionLimits {
  deleted_runs: number;
  restart_needed: boolean;
  /** The limits are saved, but old runs or metrics could not be deleted. */
  prune_failed?: boolean;
}

export type UpdatePolicy = 'ask' | 'idle' | 'nightly';

export interface UpdateStatus {
  current: string;
  latest: string;
  available: boolean;
  checked_at: string | null;
  release_url: string;
  state: 'idle' | 'waiting' | 'installing' | 'restarting' | 'failed';
  jobs_running: number;
  error: string;
  blocked: '' | 'development' | 'not_writable' | 'unsupported';
  command: string;
  policy: UpdatePolicy;
  restart_by_hand: boolean;
}

const send = <T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown, signal?: AbortSignal) =>
  request<T>(path, { method, signal, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });

export const fetchStorage = (signal?: AbortSignal) => request<StorageStatus>('/api/storage', { signal });

export const cleanUpStorage = (items: StorageItemId[]) =>
  send<StorageStatus>('POST', '/api/storage/cleanup', { items });

export const saveCaches = (separate: boolean) => send<StorageStatus>('PUT', '/api/storage/caches', { separate });

export const fetchLimits = (signal?: AbortSignal) => request<RetentionLimits>('/api/storage/limits', { signal });

export function previewLimits(limits: RetentionLimits, signal?: AbortSignal) {
  const query = new URLSearchParams(Object.entries(limits).map(([key, value]) => [key, String(value)]));
  return request<{ runs_to_delete: number }>(`/api/storage/limits/preview?${query}`, { signal });
}

export const saveLimits = (limits: LimitsChange) => send<SavedLimits>('PUT', '/api/storage/limits', limits);

export const fetchUpdate = (signal?: AbortSignal) => request<UpdateStatus>('/api/update', { signal });

export const checkForUpdate = () => send<UpdateStatus>('POST', '/api/update/check');

export const startUpdate = (when: 'now' | 'idle') => send<UpdateStatus>('POST', '/api/update/install', { when });

export const cancelUpdate = () => send<UpdateStatus>('DELETE', '/api/update/install');

export const saveUpdatePolicy = (policy: UpdatePolicy) =>
  send<UpdateStatus>('PUT', '/api/update/policy', { policy });
