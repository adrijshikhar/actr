import { describe, expect, it, vi } from 'vitest';
import type { RunRecord } from '@/lib/api';
import { buildFailureNotificationPayload, buildMultiRunFailureToast, buildSingleRunFailureToast } from './runFailureHelpers';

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

describe('several runs since the last visit', () => {
  const named = (workflow: string, status = 'failed') => run({ id: workflow, workflow, status });

  it('says since your last visit when all of them failed', () => {
    const toast = buildMultiRunFailureToast([named('Integration tests (#891)'), named('CI (#317)')], true, vi.fn());
    expect(toast.title).toBe('2 runs failed since your last visit');
    expect(toast.description).toBe('Integration tests (#891) and CI (#317)');
  });

  it('leaves that out when some were interrupted', () => {
    const toast = buildMultiRunFailureToast(
      [named('Integration tests (#891)'), named('Deploy (preview)', 'interrupted'), named('CI (#317)')], true, vi.fn());
    expect(toast.title).toBe('3 runs failed or were interrupted');
    expect(toast.description).toBe('Integration tests (#891), Deploy (preview) and 1 more');
  });
});
