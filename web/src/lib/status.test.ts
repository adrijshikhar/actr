import { describe, expect, it } from 'vitest';
import { getStatusMeta, isTerminalFailureStatus } from './status';

describe('getStatusMeta run and step statuses', () => {
  it('maps running and in_progress to Running with blue accentText and loader-circle', () => {
    for (const raw of ['running', 'in_progress', 'RUNNING']) {
      const meta = getStatusMeta(raw);
      expect(meta.label).toBe('Running');
      expect(meta.tone).toBe('accentText');
      expect(meta.iconName).toBe('loader-circle');
      expect(meta.spin).toBe(true);
      expect(meta.accessibleLabel).toBe('Running');
    }
  });

  it('maps success to Succeeded with ok green and circle-check', () => {
    const meta = getStatusMeta('success');
    expect(meta.label).toBe('Succeeded');
    expect(meta.tone).toBe('ok');
    expect(meta.iconName).toBe('circle-check');
    expect(meta.accessibleLabel).toBe('Succeeded');
  });

  it('maps failed and cancelled statuses', () => {
    expect(getStatusMeta('failed')).toMatchObject({ label: 'Failed', tone: 'err', iconName: 'circle-x' });
    for (const raw of ['cancelled', 'canceled']) {
      expect(getStatusMeta(raw)).toMatchObject({
        label: 'Cancelled',
        tone: 'mutedText',
        iconName: 'circle-slash',
        accessibleLabel: 'Cancelled',
      });
    }
  });

  it('maps interrupted and queued statuses', () => {
    expect(getStatusMeta('interrupted')).toMatchObject({ label: 'Interrupted', tone: 'mutedText', iconName: 'circle-minus' });
    expect(getStatusMeta('queued')).toMatchObject({ label: 'Queued', tone: 'warn', iconName: 'clock' });
  });
});

describe('getStatusMeta runner and fallback statuses', () => {
  it('maps waiting, idle, busy, offline, and skipped accurately', () => {
    expect(getStatusMeta('waiting')).toMatchObject({ label: 'Waiting', tone: 'mutedText', iconName: 'clock' });
    expect(getStatusMeta('idle')).toMatchObject({ label: 'Idle', tone: 'ok', iconName: 'circle-dot' });
    expect(getStatusMeta('busy')).toMatchObject({ label: 'Busy', tone: 'accentText', iconName: 'loader-circle' });
    expect(getStatusMeta('offline')).toMatchObject({ label: 'Offline', tone: 'err', iconName: 'wifi-off' });
    expect(getStatusMeta('skipped')).toMatchObject({ label: 'Skipped', tone: 'mutedText', iconName: 'circle-slash' });
  });

  it('returns two hyphens fallback and identifies failure statuses', () => {
    expect(getStatusMeta(undefined)).toMatchObject({ label: '--', tone: 'mutedText', iconName: null, accessibleLabel: 'Unknown' });
    expect(isTerminalFailureStatus('failed')).toBe(true);
    expect(isTerminalFailureStatus('interrupted')).toBe(true);
    expect(isTerminalFailureStatus('success')).toBe(false);
    expect(isTerminalFailureStatus('running')).toBe(false);
  });
});
