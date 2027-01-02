import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useDashboardData } from './useDashboardData';

const STATUS = { version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1 };
type Answer = (url: string, init?: RequestInit) => Response | Promise<Response> | undefined;

function stub(answer: Answer = () => undefined) {
  const fetchMock = vi.fn((url: string, init?: RequestInit) => {
    const own = answer(url, init);
    if (own) return Promise.resolve(own);
    if (url.startsWith('/api/status')) return Promise.resolve(Response.json(STATUS));
    if (url.startsWith('/api/runs')) return Promise.resolve(Response.json({ runs: [], total: 0 }));
    if (url.startsWith('/api/runners')) return Promise.resolve(Response.json([]));
    return Promise.resolve(Response.json({ status: 'running' }));
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

function deferred() {
  let resolve!: (res: Response) => void;
  const promise = new Promise<Response>((done) => { resolve = done; });
  return { promise, resolve };
}

const runners = (name: string) => Response.json([{ name }]);

beforeEach(() => { vi.useFakeTimers(); });
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); });

const tick = (ms = 0) => act(() => vi.advanceTimersByTimeAsync(ms));

describe('useDashboardData refreshes', () => {
  it('does not look refreshed when one part of the refresh fails', async () => {
    let fail = false;
    stub((url) => (fail && url.startsWith('/api/runs') ? Response.json({ error: 'db busy' }, { status: 503 }) : undefined));
    const push = vi.fn();
    const { result } = renderHook(() => useDashboardData(push));
    await tick();
    const first = result.current.lastRefreshed;
    expect(first).not.toBeNull();

    fail = true;
    await tick(5000);
    expect(result.current.lastRefreshed).toBe(first);
    expect(result.current.requestError).toBe('db busy');
  });

  it('does not cancel a slow request with the next poll', async () => {
    const slow = deferred();
    const fetchMock = stub((url) => (url.startsWith('/api/status') ? slow.promise : undefined));
    const push = vi.fn();
    const { result } = renderHook(() => useDashboardData(push));
    await tick(12_000);
    expect(fetchMock.mock.calls.filter(([url]) => url.startsWith('/api/status'))).toHaveLength(1);
    await act(async () => { slow.resolve(Response.json(STATUS)); });
    await tick();
    expect(result.current.status?.version).toBe('v0.5.0');
  });

  it('asks again when a poll gets no answer for 30 seconds', async () => {
    const fetchMock = stub((url) => (url.startsWith('/api/status') ? deferred().promise : undefined));
    const push = vi.fn();
    renderHook(() => useDashboardData(push));
    const asked = () => fetchMock.mock.calls.filter(([url]) => url.startsWith('/api/status'));
    await tick(25_000);
    expect(asked()).toHaveLength(1);
    await tick(5000);
    expect(asked()).toHaveLength(2);
    expect(asked()[0][1]?.signal?.aborted).toBe(true);
  });

  it('keeps the runs when an answer has none', async () => {
    let broken = false;
    stub((url) => {
      if (!url.startsWith('/api/runs')) return undefined;
      return Response.json(broken ? [] : { runs: [{ id: 'a' }], total: 1 });
    });
    const push = vi.fn();
    const { result } = renderHook(() => useDashboardData(push));
    await tick();
    broken = true;
    await tick(5000);
    expect(result.current.runs).toHaveLength(1);
    await act(() => result.current.refreshRuns());
    expect(result.current.runs).toHaveLength(1);
    expect(result.current.totalRunsCount).toBe(1);
  });

  it('drops a poll answer that is older than a single refresh', async () => {
    const slow = deferred();
    let calls = 0;
    stub((url) => {
      if (!url.startsWith('/api/runners')) return undefined;
      calls += 1;
      return calls === 1 ? slow.promise : runners('new');
    });
    const push = vi.fn();
    const { result } = renderHook(() => useDashboardData(push));
    await act(() => result.current.refreshRunners());
    await act(async () => { slow.resolve(runners('old')); });
    await tick();
    expect(result.current.runners.map((r) => r.name)).toEqual(['new']);
  });
});
