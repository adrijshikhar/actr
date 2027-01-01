import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  NetworkError,
  fetchMetricsHistory,
  fetchRuns,
  fetchServiceStatus,
  isNetworkError,
  isUnauthorizedError,
} from './api';

describe('api client errors', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('throws ApiError(401) and detects unauthorized responses', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: 'unauthorized' }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' },
        })
      )
    );

    let caught: unknown;
    try {
      await fetchServiceStatus();
    } catch (err) {
      caught = err;
    }

    expect(caught).toBeInstanceOf(ApiError);
    expect((caught as ApiError).status).toBe(401);
    expect(isUnauthorizedError(caught)).toBe(true);
  });

  it('throws NetworkError when fetch rejects due to offline/network failure', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));

    let caught: unknown;
    try {
      await fetchServiceStatus();
    } catch (err) {
      caught = err;
    }

    expect(caught).toBeInstanceOf(NetworkError);
    expect(isNetworkError(caught)).toBe(true);
    expect(isUnauthorizedError(caught)).toBe(false);
  });
});

describe('api client queries', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('forwards AbortSignal in fetchRuns and builds query parameters', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ runs: [], total: 0, limit: 25, offset: 0 }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    );
    vi.stubGlobal('fetch', fetchMock);
    const controller = new AbortController();
    await fetchRuns({ limit: 25, offset: 50, status: 'success', repo: 'org/app', q: 'build' }, controller.signal);
    expect(fetchMock.mock.calls[0][0]).toBe('/api/runs?limit=25&offset=50&repo=org%2Fapp&status=success&q=build');
    expect(fetchMock.mock.calls[0][1].signal).toBe(controller.signal);
  });

  it('fetches metrics history with optional limit and run_id', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify([]), { status: 200, headers: { 'Content-Type': 'application/json' } })
    );
    vi.stubGlobal('fetch', fetchMock);
    await fetchMetricsHistory(300, 'run-42');
    expect(fetchMock.mock.calls[0][0]).toBe('/api/metrics/history?limit=300&run_id=run-42');
  });
});

describe('api client edge cases', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('rethrows AbortError without wrapping in NetworkError', async () => {
    const abortErr = new DOMException('Aborted', 'AbortError');
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(abortErr));
    await expect(fetchServiceStatus()).rejects.toBe(abortErr);
  });

  it('falls back to status code message on non-JSON error body', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('Internal Server Error', { status: 500 })));
    await expect(fetchServiceStatus()).rejects.toEqual(
      expect.objectContaining({ status: 500, message: 'Request failed with status 500' })
    );
  });
});
