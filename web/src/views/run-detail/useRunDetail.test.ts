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
    const { result } = renderHook(() => useRunDetail(run.id, false));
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
      const { result } = renderHook(() => useRunDetail(run.id, false));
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
      const { result } = renderHook(() => useRunDetail(run.id, false));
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
      const { result } = renderHook(() => useRunDetail(run.id, false));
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
});
