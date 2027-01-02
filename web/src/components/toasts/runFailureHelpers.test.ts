import { describe, expect, it, vi } from 'vitest';
import type { RunRecord } from '@/lib/api';
import { buildFailureNotificationPayload, buildSingleRunFailureToast } from './runFailureHelpers';

const run = (over: Partial<RunRecord> = {}) =>
  ({ id: 'r1', workflow: 'Test (web-ui)', repo_alias: 'aim', status: 'failed', duration_sec: 204, ...over }) as RunRecord;
const text = (over: Partial<RunRecord>) => buildSingleRunFailureToast(run(over), vi.fn()).description;

describe('run failure texts', () => {
  it('leaves a missing duration out', () => {
    expect(text({})).toBe('aim, after 3m 24s');
    const noDuration = { duration_sec: undefined as unknown as number };
    expect(text(noDuration)).toBe('aim');
    expect(buildFailureNotificationPayload([run(noDuration)]).body).toBe('aim');
  });

  it('writes a missing repository as two hyphens', () => {
    expect(text({ repo_alias: '', repo: '', duration_sec: undefined as unknown as number })).toBe('--');
  });
});
