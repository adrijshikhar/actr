import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  FAIL_ALERTS_STORAGE_KEY,
  LAST_VISIT_STORAGE_KEY,
  canSendFailNotification,
  getStoredFailAlerts,
  getStoredLastVisit,
  requestFailAlertsPermission,
  setStoredFailAlerts,
  setStoredLastVisit,
} from './preferences';

describe('settings preferences storage', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('defaults failAlerts to false and persists boolean values', () => {
    expect(getStoredFailAlerts()).toBe(false);
    setStoredFailAlerts(true);
    expect(localStorage.getItem(FAIL_ALERTS_STORAGE_KEY)).toBe('true');
    expect(getStoredFailAlerts()).toBe(true);
    setStoredFailAlerts(false);
    expect(getStoredFailAlerts()).toBe(false);
  });

  it('parses and stores lastVisit timestamps cleanly', () => {
    expect(getStoredLastVisit()).toBeNull();
    localStorage.setItem(LAST_VISIT_STORAGE_KEY, 'not-a-number');
    expect(getStoredLastVisit()).toBeNull();
    setStoredLastVisit(1700000000123.9);
    expect(getStoredLastVisit()).toBe(1700000000123);
  });
});

describe('requestFailAlertsPermission', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('enables alerts when Notification permission is granted', async () => {
    const requestPermission = vi.fn().mockResolvedValue('granted');
    vi.stubGlobal('Notification', { permission: 'default', requestPermission });

    const res = await requestFailAlertsPermission();
    expect(requestPermission).toHaveBeenCalledTimes(1);
    expect(res).toEqual({ enabled: true, blocked: false, unsupported: false });
    expect(getStoredFailAlerts()).toBe(true);
  });

  it('keeps alerts off and marks blocked when Notification permission is denied', async () => {
    const requestPermission = vi.fn().mockResolvedValue('denied');
    vi.stubGlobal('Notification', { permission: 'default', requestPermission });

    const res = await requestFailAlertsPermission();
    expect(res).toEqual({ enabled: false, blocked: true, unsupported: false });
    expect(getStoredFailAlerts()).toBe(false);
  });

  it('handles missing Notification API gracefully without throwing', async () => {
    vi.stubGlobal('Notification', undefined);

    const res = await requestFailAlertsPermission();
    expect(res).toEqual({ enabled: false, blocked: false, unsupported: true });
    expect(getStoredFailAlerts()).toBe(false);
    expect(canSendFailNotification()).toBe(false);
  });

  it('allows browser notifications only when stored true and permission granted', () => {
    vi.stubGlobal('Notification', { permission: 'granted', requestPermission: vi.fn() });
    setStoredFailAlerts(false);
    expect(canSendFailNotification()).toBe(false);
    setStoredFailAlerts(true);
    expect(canSendFailNotification()).toBe(true);
  });
});
