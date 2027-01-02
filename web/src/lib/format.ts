export interface FormatDurationOptions {
  status?: string;
  allowZero?: boolean;
}

export type LogTimeMode = 'local' | 'utc';

const LOG_TIME_STORAGE_KEY = 'actr.logTimes';

export function getStoredLogTimes(): LogTimeMode {
  try {
    return localStorage.getItem(LOG_TIME_STORAGE_KEY) === 'local' ? 'local' : 'utc';
  } catch {
    return 'utc';
  }
}

export function setStoredLogTimes(mode: LogTimeMode): void {
  try {
    localStorage.setItem(LOG_TIME_STORAGE_KEY, mode);
  } catch {
    // Ignore storage unavailability
  }
}

export function formatDuration(
  seconds: number | null | undefined,
  options?: FormatDurationOptions
): string {
  if (options?.status?.toLowerCase() === 'queued') return '--';
  if (seconds === null || seconds === undefined || !Number.isFinite(seconds) || seconds < 0) {
    return '--';
  }
  const total = Math.floor(seconds);
  if (total === 0) return options?.allowZero ? '0s' : '--';

  const days = Math.floor(total / 86400);
  if (days > 0) {
    const hours = Math.floor((total % 86400) / 3600);
    return hours > 0 ? `${days}d ${hours}h` : `${days}d`;
  }

  const hours = Math.floor(total / 3600);
  if (hours > 0) {
    const mins = Math.floor((total % 3600) / 60);
    return mins > 0 ? `${hours}h ${mins}m` : `${hours}h`;
  }

  const mins = Math.floor(total / 60);
  const secs = total % 60;
  return mins > 0 ? `${mins}m ${secs}s` : `${secs}s`;
}

export function formatRunDuration(
  run: { status?: string; duration_sec?: number | null; started_at?: string | null },
  nowMs = Date.now()
): string {
  const normalized = run.status?.toLowerCase() ?? '';
  if (normalized === 'queued') return '--';
  if (normalized === 'running' || normalized === 'in_progress') {
    if (!run.started_at) return '--';
    const started = Date.parse(run.started_at);
    // The server sends the year 1 for a time it does not have.
    if (!(started > 0)) return '--';
    const elapsed = Math.max(0, Math.floor((nowMs - started) / 1000));
    return formatDuration(elapsed, { allowZero: true });
  }
  return formatDuration(run.duration_sec, { status: run.status, allowZero: true });
}

export function formatBytes(bytes: number | null | undefined, decimals = 1): string {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) {
    return '--';
  }
  if (bytes === 0) return '0 B';
  const k = 1024;
  const dm = Math.max(0, decimals);
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
  const idx = Math.max(0, Math.min(Math.floor(Math.log(bytes) / Math.log(k)), sizes.length - 1));
  return `${parseFloat((bytes / Math.pow(k, idx)).toFixed(dm))} ${sizes[idx]}`;
}

export function formatRate(bytesPerSec: number | null | undefined, decimals = 1): string {
  if (bytesPerSec === null || bytesPerSec === undefined || !Number.isFinite(bytesPerSec) || bytesPerSec < 0) {
    return '--';
  }
  if (bytesPerSec === 0) return '0 B/s';
  const k = 1024;
  const dm = Math.max(0, decimals);
  const sizes = ['B/s', 'KB/s', 'MB/s', 'GB/s', 'TB/s'];
  const idx = Math.max(0, Math.min(Math.floor(Math.log(bytesPerSec) / Math.log(k)), sizes.length - 1));
  return `${parseFloat((bytesPerSec / Math.pow(k, idx)).toFixed(dm))} ${sizes[idx]}`;
}

export function formatRelativeTime(
  dateStr: string | null | undefined,
  nowMs = Date.now()
): string {
  if (!dateStr) return '--';
  const parsed = Date.parse(dateStr);
  if (!(parsed > 0)) return '--';
  const diffSec = Math.max(0, Math.floor((nowMs - parsed) / 1000));
  if (diffSec < 60) return `${diffSec}s ago`;
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHour = Math.floor(diffMin / 60);
  if (diffHour < 24) return `${diffHour}h ago`;
  const diffDays = Math.floor(diffHour / 24);
  return `${diffDays}d ago`;
}

export function formatClockTime(
  input: Date | string | number | null | undefined,
  mode: LogTimeMode = 'local'
): string {
  if (input === null || input === undefined || input === '') return '--';
  const date = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(date.getTime())) return '--';
  const pad = (n: number) => String(n).padStart(2, '0');
  if (mode === 'utc') {
    return `${pad(date.getUTCHours())}:${pad(date.getUTCMinutes())}:${pad(date.getUTCSeconds())}`;
  }
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

export function formatAppVersion(raw?: string | null): { display: string; full: string } {
  if (!raw) return { display: '--', full: '--' };
  if (raw === 'dev') return { display: 'dev', full: 'dev' };
  let clean = raw.trim();
  while (clean.startsWith('vv')) {
    clean = clean.slice(1);
  }
  const match = clean.match(/^(v\d+\.\d+\.\d+)/);
  if (match) {
    const isDirty = clean.includes('dirty');
    const isAhead = clean.includes('-g') || clean.split('-').length > 2;
    return {
      display: isDirty || isAhead ? `${match[1]}-dev` : match[1],
      full: clean,
    };
  }
  return { display: clean.length > 12 ? `${clean.slice(0, 10)}…` : clean, full: clean };
}

const RELEASE = /^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})$/;

/** Whether release a is newer than release b; false if either is not a release. */
export function isNewerVersion(a: string, b: string): boolean {
  const [x, y] = [RELEASE.exec(a), RELEASE.exec(b)];
  if (!x || !y) return false;
  const i = [1, 2, 3].find((n) => Number(x[n]) !== Number(y[n]));
  return i !== undefined && Number(x[i]) > Number(y[i]);
}
