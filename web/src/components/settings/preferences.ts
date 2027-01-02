import { storageKey } from '@/lib/server';

export const FAIL_ALERTS_STORAGE_KEY = 'actr.failAlerts';
export const LAST_VISIT_STORAGE_KEY = 'actr.lastVisit';

export interface FailAlertsRequestResult {
  enabled: boolean;
  blocked: boolean;
  unsupported: boolean;
}

export function getStoredFailAlerts(): boolean {
  try {
    return localStorage.getItem(FAIL_ALERTS_STORAGE_KEY) === 'true';
  } catch {
    return false;
  }
}

export function setStoredFailAlerts(enabled: boolean): void {
  try {
    localStorage.setItem(FAIL_ALERTS_STORAGE_KEY, enabled ? 'true' : 'false');
  } catch {
    // Ignore storage unavailability
  }
}

export function getStoredLastVisit(): number | null {
  try {
    const raw = localStorage.getItem(storageKey(LAST_VISIT_STORAGE_KEY));
    if (!raw) return null;
    const parsed = Number(raw);
    return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
  } catch {
    return null;
  }
}

export function setStoredLastVisit(timestampMs: number): void {
  if (!Number.isFinite(timestampMs) || timestampMs <= 0) return;
  try {
    localStorage.setItem(storageKey(LAST_VISIT_STORAGE_KEY), String(Math.floor(timestampMs)));
  } catch {
    // Ignore storage unavailability
  }
}

export function isNotificationSupported(): boolean {
  return typeof Notification !== 'undefined' && typeof Notification.requestPermission === 'function';
}

export function getNotificationPermission(): NotificationPermission | 'unsupported' {
  if (typeof Notification === 'undefined') return 'unsupported';
  return Notification.permission;
}

export async function requestFailAlertsPermission(): Promise<FailAlertsRequestResult> {
  if (!isNotificationSupported()) {
    setStoredFailAlerts(false);
    return { enabled: false, blocked: false, unsupported: true };
  }
  if (Notification.permission === 'denied') {
    setStoredFailAlerts(false);
    return { enabled: false, blocked: true, unsupported: false };
  }
  if (Notification.permission === 'granted') {
    setStoredFailAlerts(true);
    return { enabled: true, blocked: false, unsupported: false };
  }
  try {
    const permission = await Notification.requestPermission();
    const granted = permission === 'granted';
    setStoredFailAlerts(granted);
    return { enabled: granted, blocked: permission === 'denied', unsupported: false };
  } catch {
    setStoredFailAlerts(false);
    return { enabled: false, blocked: false, unsupported: true };
  }
}

export function canSendFailNotification(): boolean {
  return (
    getStoredFailAlerts() &&
    typeof Notification !== 'undefined' &&
    Notification.permission === 'granted'
  );
}
