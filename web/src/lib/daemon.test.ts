import { afterEach, expect, it, vi } from 'vitest';
import { runDaemonAction } from './daemon';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

function response(status: string) {
  return new Response(JSON.stringify({ status }));
}

it('keeps polling an accepted stop and never starts after the deadline', async () => {
  vi.useFakeTimers();
  const fetcher = vi.fn((path: string) => Promise.resolve(response(path.endsWith('/stop') ? 'stopping' : 'running')));
  vi.stubGlobal('fetch', fetcher);
  const result = runDaemonAction('restart', { pollIntervalMs: 100, timeoutMs: 500 });
  const rejected = expect(result).rejects.toThrow('Shutdown has not been confirmed');
  await vi.advanceTimersByTimeAsync(500);
  await rejected;
  expect(fetcher.mock.calls.map(([path]) => path)).not.toContain('/api/service/start');
});

it('does not start when the restart is cancelled during a stop probe', async () => {
  const controller = new AbortController();
  const fetcher = vi.fn((path: string) => {
    if (path === '/api/service') controller.abort();
    return Promise.resolve(response('installed/stopped'));
  });
  vi.stubGlobal('fetch', fetcher);
  await expect(runDaemonAction('restart', { signal: controller.signal })).rejects.toMatchObject({ name: 'AbortError' });
  expect(fetcher.mock.calls.map(([path]) => path)).toEqual(['/api/service/stop', '/api/service']);
});
