import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import * as sse from '@/lib/sse';
import { jsonRes, makeFailedRun, mockRunDetailFetch } from './runDetailTestFixtures';
import { useRunDetail } from './useRunDetail';

describe('Run detail reconnect recovery', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('reloads missed logs and steps on reconnect and keeps concurrent output once', async () => {
    const run = { ...makeFailedRun(), status: 'running' };
    const baseFetch = mockRunDetailFetch(run, ['before disconnect'], []);
    const reconnectLogs = new Map<string, (response: Response) => void>();
    let reconnecting = false;
    let persistedLogs = ['before disconnect'];
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.includes('/logs') && reconnectLogs.size === 2 && !reconnecting) return jsonRes({ logs: persistedLogs });
      if (reconnecting && url.includes('/logs')) {
        return new Promise<Response>((resolve) => reconnectLogs.set(url.includes('step_id=s1') ? 'step' : 'run', resolve));
      }
      return baseFetch(url);
    }));
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    const { result } = renderHook(() => useRunDetail(run.id));
    await waitFor(() => expect(result.current.displayedLogs).toEqual(['before disconnect']));
    act(() => result.current.selectStep('s1'));
    await waitFor(() => expect(result.current.stepLogs.current?.lines).toEqual(['before disconnect']));
    const [, onEvent, options] = subscribe.mock.calls[0];
    act(() => options?.onOpen?.());
    expect(baseFetch.mock.calls.filter(([url]) => url === `/api/runs/${run.id}`)).toHaveLength(1);
    act(() => options?.onError?.(new Event('error')));
    run.steps![0] = { ...run.steps![0], duration_sec: 10 };
    reconnecting = true;
    act(() => options?.onOpen?.());
    await waitFor(() => expect(reconnectLogs.size).toBe(2));
    await waitFor(() => expect(result.current.steps[0].duration_sec).toBe(10));

    const expected = ['before disconnect', 'missed while offline', 'repeated line'];
    const snapshot = await jsonRes({ logs: expected, truncated: false });
    const stepSnapshot = snapshot.clone();
    await act(async () => {
      reconnectLogs.get('run')!(snapshot);
      reconnectLogs.get('step')!(stepSnapshot);
    });

    // The stream can deliver an already-persisted line after the HTTP response.
    act(() => onEvent({ type: 'log', step_id: 's1', line: 'repeated line' }));
    expect(result.current.logLines).toEqual(expected);
    expect(result.current.stepLogs.current?.lines).toEqual(expected);

    // A distinct row with the same text still has to appear.
    persistedLogs = [...expected, 'repeated line'];
    reconnecting = false;
    act(() => onEvent({ type: 'log', step_id: 's1', line: 'repeated line' }));
    await waitFor(() => {
      expect(result.current.logLines).toEqual(persistedLogs);
      expect(result.current.stepLogs.current?.lines).toEqual(persistedLogs);
    }, { timeout: 3500 });
  });

  it('finds terminal status and final logs while the stream stays disconnected', async () => {
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    const logs = ['before disconnect'];
    const fetchMock = mockRunDetailFetch(run, logs, []);
    vi.stubGlobal('fetch', fetchMock);
    const unsubscribe = vi.fn();
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(unsubscribe);
    vi.useFakeTimers();
    try {
      const { result } = renderHook(() => useRunDetail(run.id));
      await act(async () => {});
      const options = subscribe.mock.calls[0][2];
      act(() => options?.onOpen?.());
      run.duration_sec += 1;
      await act(async () => vi.advanceTimersByTimeAsync(2500));
      expect(result.current.run?.duration_sec).toBe(run.duration_sec);

      act(() => options?.onError?.(new Event('error')));
      run.status = 'success';
      logs.push('finished while offline');

      await act(async () => vi.advanceTimersByTimeAsync(2500));
      expect(result.current.run?.status).toBe('success');
      expect(unsubscribe).toHaveBeenCalled();
      await act(async () => vi.advanceTimersByTimeAsync(600));
      expect(result.current.displayedLogs).toEqual(logs);
    } finally {
      vi.useRealTimers();
    }
  });

  it('keeps live step progress while the saved run still lists the steps as queued', async () => {
    const run = { ...makeFailedRun(), status: 'running' };
    run.steps = run.steps!.map((step) => ({ ...step, status: 'queued' }));
    vi.stubGlobal('fetch', mockRunDetailFetch(run, [], []));
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    vi.useFakeTimers();
    try {
      const { result } = renderHook(() => useRunDetail(run.id));
      await act(async () => {});
      const [, onEvent, options] = subscribe.mock.calls[0];
      act(() => options?.onOpen?.());
      act(() => onEvent({ type: 'step_start', step: { id: 's1', name: 'Set up job', status: 'running' } }));
      await act(async () => vi.advanceTimersByTimeAsync(2500));
      expect(result.current.steps.map((step) => step.status)).toEqual(['running', 'queued']);
      await act(() => result.current.loadRunData());
      expect(result.current.steps.map((step) => step.status)).toEqual(['running', 'queued']);

      run.steps = [{ ...run.steps![0], status: 'success' }, run.steps![1]];
      await act(async () => vi.advanceTimersByTimeAsync(2500));
      expect(result.current.steps.map((step) => step.status)).toEqual(['success', 'queued']);
    } finally {
      vi.useRealTimers();
    }
  });

  it('clears a failed log reload after the next one succeeds', async () => {
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    const baseFetch = mockRunDetailFetch(run, ['a line'], []);
    let failLogs = false;
    vi.stubGlobal('fetch', vi.fn((url: string) => failLogs && url.includes('/logs') ? jsonRes({ error: 'busy' }, 500) : baseFetch(url)));
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    vi.useFakeTimers();
    try {
      const { result } = renderHook(() => useRunDetail(run.id));
      await act(async () => {});
      const options = subscribe.mock.calls[0][2];
      act(() => options?.onError?.(new Event('error')));
      await act(async () => options?.onOpen?.());
      failLogs = true;
      await act(async () => vi.advanceTimersByTimeAsync(2500));
      expect(result.current.error).toBe('Could not load logs. Try refreshing.');
      failLogs = false;
      await act(async () => vi.advanceTimersByTimeAsync(2500));
      expect(result.current.error).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  async function openRunning(run: ReturnType<typeof makeFailedRun>, fetchMock: (url: string) => Promise<Response>) {
    vi.stubGlobal('fetch', vi.fn(fetchMock));
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    vi.useFakeTimers();
    const hook = renderHook(() => useRunDetail(run.id));
    await act(async () => {});
    const [, onEvent, options] = subscribe.mock.calls[0];
    return { ...hook, onEvent, options: options! };
  }

  it('updates the step with the same id when two steps share a name', async () => {
    const base = makeFailedRun();
    const run = { ...base, status: 'running', steps: base.steps!.map((s) => ({ ...s, name: 'Checkout', status: 'queued' })) };
    const { result, onEvent } = await openRunning(run, mockRunDetailFetch(run, [], []));
    act(() => onEvent({ type: 'step_start', step: { id: 's2', name: 'Checkout', status: 'running' } }));
    expect(result.current.steps.map((s) => [s.id, s.status])).toEqual([['s1', 'queued'], ['s2', 'running']]);
    vi.useRealTimers();
  });

  it('takes over lines the connected stream dropped, once each', async () => {
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    const stored = ['a'];
    const base = mockRunDetailFetch(run, stored, []);
    const urls: string[] = [];
    const { result, onEvent, options } = await openRunning(run, (url) => { urls.push(url); return base(url); });
    act(() => options.onOpen?.());
    stored.push('b', 'c', 'd');
    act(() => onEvent({ type: 'log', line: 'c' }));
    await act(async () => vi.advanceTimersByTimeAsync(2500));
    expect(result.current.logLines).toEqual(['a', 'b', 'c', 'd']);
    expect(urls.filter((u) => u.includes('/logs')).at(-1)).toContain('max_lines=200');
    // The stream can still deliver a line the stored log already gave.
    act(() => onEvent({ type: 'log', line: 'd' }));
    expect(result.current.logLines).toEqual(['a', 'b', 'c', 'd']);
    vi.useRealTimers();
  });

  it('does not repeat a line the stored log keeps in another place', async () => {
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    const stored = ['a'];
    const { result, onEvent } = await openRunning(run, mockRunDetailFetch(run, stored, []));
    act(() => { onEvent({ type: 'log', line: 'b' }); onEvent({ type: 'log', line: 'post' }); });
    // A post step line is saved with its own step, before later steps.
    stored.push('post', 'b');
    await act(async () => vi.advanceTimersByTimeAsync(2500));
    expect(result.current.logLines).toEqual(['a', 'b', 'post']);
    vi.useRealTimers();
  });

  it('reads the whole log again after a long gap, although lines repeat', async () => {
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    // Every second line is empty, so many lines of the old and the new end are equal.
    const line = (i: number) => (i % 2 ? '' : `compiling module ${i}`);
    let stored = Array.from({ length: 400 }, (_, i) => line(i));
    const baseFetch = mockRunDetailFetch(run, [], []);
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (!url.includes('/logs')) return baseFetch(url);
      const max = Number(new URL(url, 'http://x').searchParams.get('max_lines'));
      return jsonRes({ logs: stored.slice(-max), truncated: stored.length > max });
    }));
    vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    vi.useFakeTimers();
    try {
      const { result } = renderHook(() => useRunDetail(run.id));
      await act(async () => {});
      expect(result.current.logLines).toEqual(stored);
      stored = Array.from({ length: 1400 }, (_, i) => line(i));
      await act(async () => vi.advanceTimersByTimeAsync(2500));
      expect(result.current.logLines).toEqual(stored);
    } finally {
      vi.useRealTimers();
    }
  });

  it('reads the metrics of a live run again only while they are shown', async () => {
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    const fetchMock = mockRunDetailFetch(run, [], []);
    vi.stubGlobal('fetch', fetchMock);
    vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    const reads = () => fetchMock.mock.calls.filter(([url]) => String(url).includes('/metrics')).length;
    vi.useFakeTimers();
    try {
      const { rerender } = renderHook(({ shown }) => useRunDetail(run.id, shown), { initialProps: { shown: false } });
      await act(async () => vi.advanceTimersByTimeAsync(30_000));
      expect(reads()).toBe(1);
      rerender({ shown: true });
      await act(async () => {});
      expect(reads()).toBe(2);
      await act(async () => vi.advanceTimersByTimeAsync(10_000));
      expect(reads()).toBe(3);
      rerender({ shown: false });
      await act(async () => vi.advanceTimersByTimeAsync(30_000));
      expect(reads()).toBe(3);
    } finally {
      vi.useRealTimers();
    }
  });

  it('keeps showing stored lines while the stream cannot reconnect', async () => {
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    const stored = ['a'];
    const { result, options } = await openRunning(run, mockRunDetailFetch(run, stored, []));
    act(() => options.onError?.(new Event('error')));
    stored.push('b');
    await act(async () => vi.advanceTimersByTimeAsync(2500));
    expect(result.current.logLines).toEqual(['a', 'b']);
    vi.useRealTimers();
  });

  it('keeps a run error when a step log request succeeds, and drops a step error on another step', async () => {
    const run = makeFailedRun();
    const base = mockRunDetailFetch(run, ['a'], []);
    let failRun = false;
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (failRun && url === `/api/runs/${run.id}`) return jsonRes({}, 500);
      if (url.includes('step_id=s1')) return jsonRes({}, 500);
      return base(url);
    }));
    const { result } = renderHook(() => useRunDetail(run.id));
    await waitFor(() => expect(result.current.stepLogs.current?.lines).toEqual(['a']));
    act(() => result.current.selectStep('s1'));
    await waitFor(() => expect(result.current.error).toBe('Could not load step logs. Try refreshing.'));
    act(() => result.current.selectStep(null));
    expect(result.current.error).toBeNull();
    act(() => result.current.selectStep('s2'));
    await waitFor(() => expect(result.current.stepLogs.current?.lines).toEqual(['a']));
    failRun = true;
    await act(() => result.current.loadRunData());
    await act(() => result.current.stepLogs.refresh());
    expect(result.current.error).toBe('Could not load this run. Try refreshing.');
  });
});
