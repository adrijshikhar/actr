import { describe, expect, it } from 'vitest';
import {
  isNewerVersion,
  formatAppVersion,
  formatBytes,
  formatClockTime,
  formatDuration,
  formatRate,
  formatRelativeTime,
  formatRunDuration,
} from './format';

describe('formatDuration', () => {
  it('returns two hyphens for null, undefined, negative, NaN, or queued status', () => {
    expect(formatDuration(null)).toBe('--');
    expect(formatDuration(undefined)).toBe('--');
    expect(formatDuration(-10)).toBe('--');
    expect(formatDuration(Number.NaN)).toBe('--');
    expect(formatDuration(0, { status: 'queued' })).toBe('--');
    expect(formatDuration(45, { status: 'queued' })).toBe('--');
    expect(formatDuration(0)).toBe('--');
    expect(formatDuration(0, { allowZero: true })).toBe('0s');
  });

  it('formats seconds, minutes, hours, and days', () => {
    expect(formatDuration(48)).toBe('48s');
    expect(formatDuration(134)).toBe('2m 14s');
    expect(formatDuration(480)).toBe('8m 0s');
    expect(formatDuration(3665)).toBe('1h 1m');
    expect(formatDuration(7200)).toBe('2h');
    expect(formatDuration(3 * 86400 + 4 * 3600)).toBe('3d 4h');
    expect(formatDuration(2 * 86400)).toBe('2d');
  });
});

describe('formatRunDuration', () => {
  it('returns two hyphens for queued runs', () => {
    expect(formatRunDuration({ status: 'queued', duration_sec: 0, started_at: '' })).toBe('--');
  });

  it('counts from started_at when running', () => {
    const now = Date.parse('2027-01-01T12:02:14Z');
    expect(
      formatRunDuration(
        { status: 'running', duration_sec: 0, started_at: '2027-01-01T12:00:00Z' },
        now
      )
    ).toBe('2m 14s');
  });

  it('formats finished runs with 0s allowed', () => {
    expect(formatRunDuration({ status: 'success', duration_sec: 0, started_at: '' })).toBe('0s');
    expect(formatRunDuration({ status: 'failed', duration_sec: 126, started_at: '' })).toBe('2m 6s');
  });
});

describe('formatBytes & formatRate', () => {
  it('formats bytes and handles missing or negative values', () => {
    expect(formatBytes(null)).toBe('--');
    expect(formatBytes(undefined)).toBe('--');
    expect(formatBytes(-1)).toBe('--');
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(1024)).toBe('1 KB');
    expect(formatBytes(15.4 * 1024 * 1024 * 1024)).toBe('15.4 GB');
  });

  it('formats byte rates and handles missing or negative values', () => {
    expect(formatRate(null)).toBe('--');
    expect(formatRate(0.5)).toBe('0.5 B/s');
    expect(formatRate(undefined)).toBe('--');
    expect(formatRate(-5)).toBe('--');
    expect(formatRate(0)).toBe('0 B/s');
    expect(formatRate(18 * 1024 * 1024)).toBe('18 MB/s');
  });
});

describe('formatRelativeTime', () => {
  it('returns two hyphens for empty or invalid input', () => {
    expect(formatRelativeTime('')).toBe('--');
    expect(formatRelativeTime(null)).toBe('--');
    expect(formatRelativeTime(undefined)).toBe('--');
    expect(formatRelativeTime('not-a-date')).toBe('--');
  });

  it('formats relative seconds, minutes, hours, and days', () => {
    const now = Date.parse('2027-01-01T12:00:00Z');
    expect(formatRelativeTime('2027-01-01T11:59:12Z', now)).toBe('48s ago');
    expect(formatRelativeTime('2027-01-01T11:58:00Z', now)).toBe('2m ago');
    expect(formatRelativeTime('2027-01-01T09:00:00Z', now)).toBe('3h ago');
    expect(formatRelativeTime('2026-12-30T12:00:00Z', now)).toBe('2d ago');
  });
});

describe('formatClockTime', () => {
  it('formats 24-hour clock in UTC and returns two hyphens on invalid input', () => {
    expect(formatClockTime(null, 'utc')).toBe('--');
    expect(formatClockTime('2027-01-01T07:05:09Z', 'utc')).toBe('07:05:09');
  });
});

describe('formatAppVersion', () => {
  it('normalizes version strings and handles dev/empty', () => {
    expect(formatAppVersion(undefined)).toEqual({ display: '--', full: '--' });
    expect(formatAppVersion('')).toEqual({ display: '--', full: '--' });
    expect(formatAppVersion('dev')).toEqual({ display: 'dev', full: 'dev' });
    expect(formatAppVersion('v0.4.1')).toEqual({ display: 'v0.4.1', full: 'v0.4.1' });
    expect(formatAppVersion('vv0.5.0')).toEqual({ display: 'v0.5.0', full: 'v0.5.0' });
    expect(formatAppVersion('v0.4.1-3-g1234abcd-dirty')).toEqual({
      display: 'v0.4.1-dev',
      full: 'v0.4.1-3-g1234abcd-dirty',
    });
  });
});

describe('a step or run without a real start time', () => {
  it('shows two hyphens for the Go zero time', () => {
    expect(formatRunDuration({ status: 'running', started_at: '0001-01-01T00:00:00Z' })).toBe('--');
    expect(formatRelativeTime('0001-01-01T00:00:00Z')).toBe('--');
  });
});


describe('isNewerVersion', () => {
  it('is no release with more than nine digits', () => {
    expect(isNewerVersion('v1000000000.0.0', 'v1.0.0')).toBe(false);
  });

  it('compares padded parts as numbers', () => {
    expect(isNewerVersion('v01.2.1', 'v1.2.0')).toBe(true);
  });
});
