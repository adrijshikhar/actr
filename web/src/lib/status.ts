export type StatusTone = 'ok' | 'accentText' | 'warn' | 'err' | 'mutedText';

export type StatusIconName =
  | 'clock'
  | 'loader-circle'
  | 'circle-check'
  | 'circle-x'
  | 'circle-slash'
  | 'circle-minus'
  | 'circle-dot'
  | 'wifi-off';

export type CanonicalStatus =
  | 'queued'
  | 'running'
  | 'success'
  | 'failed'
  | 'cancelled'
  | 'interrupted'
  | 'waiting'
  | 'idle'
  | 'busy'
  | 'offline'
  | 'skipped'
  | 'unknown';

export interface StatusMeta {
  canonical: CanonicalStatus;
  label: string;
  tone: StatusTone;
  iconName: StatusIconName | null;
  spin: boolean;
  accessibleLabel: string;
}

const STATUS_TABLE: Record<Exclude<CanonicalStatus, 'unknown'>, StatusMeta> = {
  queued: {
    canonical: 'queued',
    label: 'Queued',
    tone: 'warn',
    iconName: 'clock',
    spin: false,
    accessibleLabel: 'Queued',
  },
  running: {
    canonical: 'running',
    label: 'Running',
    tone: 'accentText',
    iconName: 'loader-circle',
    spin: true,
    accessibleLabel: 'Running',
  },
  success: {
    canonical: 'success',
    label: 'Succeeded',
    tone: 'ok',
    iconName: 'circle-check',
    spin: false,
    accessibleLabel: 'Succeeded',
  },
  failed: {
    canonical: 'failed',
    label: 'Failed',
    tone: 'err',
    iconName: 'circle-x',
    spin: false,
    accessibleLabel: 'Failed',
  },
  cancelled: {
    canonical: 'cancelled',
    label: 'Cancelled',
    tone: 'mutedText',
    iconName: 'circle-slash',
    spin: false,
    accessibleLabel: 'Cancelled',
  },
  interrupted: {
    canonical: 'interrupted',
    label: 'Interrupted',
    tone: 'mutedText',
    iconName: 'circle-minus',
    spin: false,
    accessibleLabel: 'Interrupted',
  },
  waiting: {
    canonical: 'waiting',
    label: 'Waiting',
    tone: 'mutedText',
    iconName: 'clock',
    spin: false,
    accessibleLabel: 'Waiting',
  },
  idle: {
    canonical: 'idle',
    label: 'Idle',
    tone: 'ok',
    iconName: 'circle-dot',
    spin: false,
    accessibleLabel: 'Idle',
  },
  busy: {
    canonical: 'busy',
    label: 'Busy',
    tone: 'accentText',
    iconName: 'loader-circle',
    spin: true,
    accessibleLabel: 'Busy',
  },
  offline: {
    canonical: 'offline',
    label: 'Offline',
    tone: 'err',
    iconName: 'wifi-off',
    spin: false,
    accessibleLabel: 'Offline',
  },
  skipped: {
    canonical: 'skipped',
    label: 'Skipped',
    tone: 'mutedText',
    iconName: 'circle-slash',
    spin: false,
    accessibleLabel: 'Skipped',
  },
};

const ALIASES: Record<string, Exclude<CanonicalStatus, 'unknown'>> = {
  queued: 'queued',
  running: 'running',
  in_progress: 'running',
  success: 'success',
  succeeded: 'success',
  failed: 'failed',
  failure: 'failed',
  cancelled: 'cancelled',
  canceled: 'cancelled',
  interrupted: 'interrupted',
  waiting: 'waiting',
  pending: 'waiting',
  idle: 'idle',
  busy: 'busy',
  offline: 'offline',
  stopped: 'offline',
  skipped: 'skipped',
};

const UNKNOWN_STATUS: StatusMeta = {
  canonical: 'unknown',
  label: '--',
  tone: 'mutedText',
  iconName: null,
  spin: false,
  accessibleLabel: 'Unknown',
};

export function normalizeStatus(raw?: string | null): CanonicalStatus {
  if (!raw) return 'unknown';
  return ALIASES[raw.trim().toLowerCase()] ?? 'unknown';
}

export function getStatusMeta(raw?: string | null): StatusMeta {
  const canonical = normalizeStatus(raw);
  if (canonical === 'unknown') return UNKNOWN_STATUS;
  return STATUS_TABLE[canonical];
}

export function isRunningStatus(raw?: string | null): boolean {
  return normalizeStatus(raw) === 'running';
}

export function isTerminalFailureStatus(raw?: string | null): boolean {
  const c = normalizeStatus(raw);
  return c === 'failed' || c === 'interrupted';
}
