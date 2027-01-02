// API Client for actr embedded web dashboard
import { apiPath, chosenServer } from './server';
import { authHeaders } from './session';

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public code?: string
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export class NetworkError extends Error {
  constructor(message = 'Unable to reach actr web server') {
    super(message);
    this.name = 'NetworkError';
  }
}

export function isUnauthorizedError(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401;
}

/** What is wrong with the chosen server, as the passing-on server reports it. */
export type ServerProblem = '' | 'no_answer' | 'wrong_key' | 'login_local' | 'unknown_server';

const PROBLEMS: Partial<Record<string, ServerProblem>> = {
  no_answer: 'no_answer', bad_answer: 'no_answer', wrong_key: 'wrong_key',
  login_local: 'login_local', unknown_server: 'unknown_server',
};

export function serverProblemOf(err: unknown): ServerProblem {
  return err instanceof ApiError && chosenServer() ? (PROBLEMS[err.code ?? ''] ?? '') : '';
}

export function isNetworkError(err: unknown): boolean {
  return err instanceof NetworkError;
}

const absolute = (endpoint: string) => (endpoint.startsWith('/') ? endpoint : `/${endpoint}`);

/** Asks the chosen server. */
export async function request<T>(endpoint: string, options?: RequestInit): Promise<T> {
  const path = absolute(endpoint);
  const url = apiPath(path);
  try {
    return await requestLocal<T>(url, options);
  } catch (err) {
    if (url !== path && err instanceof ApiError && err.status === 404 && err.message === 'api endpoint not found') {
      throw new ApiError(404, `Needs a newer actr on ${chosenServer()}`, 'too_old');
    }
    throw err;
  }
}

/** Asks the machine that served the page. */
export async function requestLocal<T>(endpoint: string, options?: RequestInit): Promise<T> {
  const url = absolute(endpoint);
  let res: Response;
  try {
    res = await fetch(url, {
      ...options,
      headers: {
        'Content-Type': 'application/json',
        'X-Actr-Web': '1',
        ...authHeaders(),
        ...options?.headers,
      },
    });
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw err;
    }
    throw new NetworkError(err instanceof Error ? err.message : undefined);
  }

  if (!res.ok) {
    let errMsg = `Request failed with status ${res.status}`;
    let code: string | undefined;
    try {
      const errBody = await res.json();
      if (errBody && typeof errBody.error === 'string') {
        errMsg = errBody.error;
      }
      if (errBody && typeof errBody.code === 'string') {
        code = errBody.code;
      }
    } catch {
      // Body not JSON
    }
    throw new ApiError(res.status, errMsg, code);
  }

  try {
    return (await res.json()) as T;
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err;
    // An answer that breaks off is no answer: the request may have done its work.
    throw new NetworkError();
  }
}

export interface StatusResponse {
  version: string;
  daemon_connected: boolean;
  active_jobs: number;
  queued_jobs?: number;
  total_runners: number;
  max_concurrent_jobs?: number;
  cpu_cores?: number;
  host_cpu: number | null;
  host_mem_used: number;
  host_mem_total: number;
  uptime_seconds: number;
}

export interface RunnerInfo {
  repo: string;
  name: string;
  labels: string[];
  max_concurrency: number;
  active_slots: number;
  queued_jobs?: number;
  status: string;
}

export interface StepMetadata {
  id: string;
  number: number;
  name: string;
  status: string;
  exit_code: number;
  oom_killed: boolean;
  started_at: string;
  ended_at: string;
  duration_sec: number;
  peak_rss_bytes: number;
  log_bytes: number;
  log_lines: number;
}

export interface RunMetricsSummary {
  peak_cpu_percent: number;
  peak_rss_bytes: number;
  total_net_rx_bytes: number;
  total_net_tx_bytes: number;
  total_disk_written_bytes: number;
}

export interface RunRecord {
  id: string;
  name: string;
  workflow: string;
  repo: string;
  repo_alias?: string;
  repo_url?: string;
  owner: string;
  status: string;
  started_at: string;
  ended_at: string;
  duration_sec: number;
  driver: string;
  metrics_summary?: RunMetricsSummary;
  steps?: StepMetadata[];
}

export interface RunsListResponse {
  runs: RunRecord[];
  total: number;
  limit: number;
  offset: number;
}

export interface RunsQueryParams {
  limit?: number;
  offset?: number;
  repo?: string;
  status?: string;
  q?: string;
  ended_since?: string;
}

export interface LogsResponse {
  logs: string[];
  truncated?: boolean;
}

export interface FetchLogsOptions {
  maxLines?: number;
  offset?: number;
  tail?: boolean;
}

export interface TelemetrySample {
  timestamp: string;
  pid: number;
  pgid: number;
  process_count: number;
  step_cpu: number;
  step_rss_bytes: number;
  step_working_set_bytes?: number;
  step_elapsed_sec: number;
  active_step_name?: string;
  thread_count?: number;
  cpu_throttled_sec?: number;
  disk_used_bytes: number;
  disk_free_bytes: number;
  disk_total_bytes: number;
  disk_used_ratio: number;
  disk_write_rate?: number;
  step_disk_read_rate?: number;
  disk_inodes_free: number;
  disk_written_bytes?: number;
  net_rx_rate?: number;
  net_tx_rate?: number;
  net_rx_bytes?: number;
  net_tx_bytes?: number;
  host_cpu?: number;
  host_mem_used: number;
  host_mem_total: number;
  host_load_1m?: number;
  trace_id?: string;
  span_id?: string;
}

export type RunnerMetrics = TelemetrySample;

export interface SecretMetadata {
  key: string;
  provider: string;
  scope?: string;
  updatedAt?: string;
}

export interface SecretMutationResponse {
  status: string;
  key: string;
}

export interface ServiceStatusResponse {
  status: string;
  daemon_socket?: string;
}

export interface ServiceActionResponse {
  status: string;
}

export interface NameInfo {
  name: string;
  own_name: boolean;
  runner_version: string;
  web_version: string;
  role: 'admin' | 'observer';
  unencrypted: boolean;
}

/** Public: answers before the login, which is always one on the machine that served the page. */
export async function fetchHealth(signal?: AbortSignal): Promise<{ unencrypted?: boolean }> {
  return requestLocal('/api/health', { signal });
}

export async function fetchName(signal?: AbortSignal): Promise<NameInfo> {
  return request<NameInfo>('/api/name', { signal });
}

export async function fetchStatus(signal?: AbortSignal): Promise<StatusResponse> {
  return request<StatusResponse>('/api/status', { signal });
}

export async function fetchRunners(signal?: AbortSignal): Promise<RunnerInfo[]> {
  return request<RunnerInfo[]>('/api/runners', { signal });
}

export async function fetchRuns(
  params?: RunsQueryParams,
  signal?: AbortSignal
): Promise<RunsListResponse> {
  const query = new URLSearchParams();
  if (params?.limit !== undefined) query.set('limit', String(params.limit));
  if (params?.offset !== undefined) query.set('offset', String(params.offset));
  if (params?.repo) query.set('repo', params.repo);
  if (params?.status) query.set('status', params.status);
  if (params?.q) query.set('q', params.q);
  if (params?.ended_since) query.set('ended_since', params.ended_since);

  const qs = query.toString();
  return request<RunsListResponse>(`/api/runs${qs ? `?${qs}` : ''}`, { signal });
}

export async function fetchRun(id: string, signal?: AbortSignal): Promise<RunRecord> {
  return request<RunRecord>(`/api/runs/${encodeURIComponent(id)}`, { signal });
}

export async function fetchLogs(
  id: string,
  stepId?: string,
  options?: FetchLogsOptions,
  signal?: AbortSignal
): Promise<LogsResponse> {
  const query = new URLSearchParams();
  if (stepId) query.set('step_id', stepId);
  if (options?.maxLines !== undefined) query.set('max_lines', String(options.maxLines));
  if (options?.offset !== undefined) query.set('offset', String(options.offset));
  if (options?.tail !== undefined) query.set('tail', String(options.tail));
  const qs = query.toString();
  return request<LogsResponse>(
    `/api/runs/${encodeURIComponent(id)}/logs${qs ? `?${qs}` : ''}`,
    { signal }
  );
}

export async function fetchRunMetrics(
  id: string,
  signal?: AbortSignal
): Promise<TelemetrySample[]> {
  return request<TelemetrySample[]>(`/api/runs/${encodeURIComponent(id)}/metrics`, { signal });
}

export async function fetchCurrentMetrics(signal?: AbortSignal): Promise<RunnerMetrics> {
  return request<RunnerMetrics>('/api/metrics/current', { signal });
}

export async function fetchMetricsHistory(
  limit?: number,
  runId?: string,
  signal?: AbortSignal
): Promise<TelemetrySample[]> {
  const query = new URLSearchParams();
  if (limit !== undefined) query.set('limit', String(limit));
  if (runId) query.set('run_id', runId);
  const qs = query.toString();
  return request<TelemetrySample[]>(`/api/metrics/history${qs ? `?${qs}` : ''}`, { signal });
}

export async function fetchSecrets(signal?: AbortSignal): Promise<SecretMetadata[]> {
  return request<SecretMetadata[]>('/api/secrets', { signal });
}

export async function secretExists(key: string, secrets?: SecretMetadata[]): Promise<boolean> {
  const list = secrets ?? (await fetchSecrets());
  const normalized = key.trim();
  return list.some((item) => item.key === normalized);
}

export async function createSecret(
  key: string,
  value: string,
  scope?: string
): Promise<SecretMutationResponse> {
  return request<SecretMutationResponse>('/api/secrets', {
    method: 'POST',
    body: JSON.stringify({ key, value, scope: scope || '' }),
  });
}

export async function deleteSecret(key: string): Promise<SecretMutationResponse> {
  return request<SecretMutationResponse>(`/api/secrets/${encodeURIComponent(key)}`, {
    method: 'DELETE',
  });
}

export async function fetchServiceStatus(signal?: AbortSignal): Promise<ServiceStatusResponse> {
  return request<ServiceStatusResponse>('/api/service', { signal });
}

export async function startService(signal?: AbortSignal): Promise<ServiceActionResponse> {
  return request<ServiceActionResponse>('/api/service/start', {
    method: 'POST',
    signal,
  });
}

export async function stopService(signal?: AbortSignal): Promise<ServiceActionResponse> {
  return request<ServiceActionResponse>('/api/service/stop', {
    method: 'POST',
    signal,
  });
}
