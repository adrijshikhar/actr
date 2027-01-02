import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, request } from './api';
import {
  authHeaders,
  finishLoginFromAddress,
  isLoggedIn,
  logIn,
  logOut,
} from './session';

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

describe('session management', () => {
  const reload = vi.fn();

  beforeEach(() => {
    localStorage.clear();
    reload.mockClear();
    vi.stubGlobal('location', {
      pathname: '/',
      search: '',
      hash: '',
      origin: 'http://127.0.0.1:18490',
      reload,
    });
  });

  afterEach(async () => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.stubGlobal('location', { ...window.location, reload });
    vi.stubGlobal('fetch', vi.fn(() => jsonRes({ ok: true })));
    await logOut();
    localStorage.clear();
    vi.unstubAllGlobals();
  });

  it('logIn stores the proof and request() sends it as X-Actr-Session', async () => {
    const fetchMock = vi.fn((url: string) => {
      if (url === '/api/login') return jsonRes({ proof: 'proof-123', role: 'admin' });
      return jsonRes({ ok: true });
    });
    vi.stubGlobal('fetch', fetchMock);

    expect(isLoggedIn()).toBe(false);
    await logIn('actr_key_abc');

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/login',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ key: 'actr_key_abc' }),
      })
    );
    expect(isLoggedIn()).toBe(true);
    expect(localStorage.getItem('actr.session')).toBe('proof-123');
    expect(authHeaders()).toEqual({ 'X-Actr-Session': 'proof-123' });

    await request('/api/status');
    const [, statusInit] = fetchMock.mock.calls[1] as unknown as [string, RequestInit];
    expect(statusInit.headers).toMatchObject({ 'X-Actr-Session': 'proof-123' });
  });

  it('logIn throws ApiError with code on wrong_key', async () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonRes({ error: 'wrong key', code: 'wrong_key' }, 401)));

    let caught: unknown;
    try {
      await logIn('bad');
    } catch (err) {
      caught = err;
    }

    expect(caught).toBeInstanceOf(ApiError);
    expect((caught as ApiError).status).toBe(401);
    expect((caught as ApiError).code).toBe('wrong_key');
    expect(isLoggedIn()).toBe(false);
  });

  it('finishLoginFromAddress removes #login from the address and posts the code', async () => {
    const replaceState = vi.fn();
    vi.stubGlobal('history', { state: null, replaceState });
    vi.stubGlobal('location', {
      pathname: '/',
      search: '?view=metrics',
      hash: '#login=one-time-code',
      origin: 'http://127.0.0.1:18490',
      reload,
    });
    const fetchMock = vi.fn(() => jsonRes({ proof: 'code-proof', role: 'admin' }));
    vi.stubGlobal('fetch', fetchMock);

    await finishLoginFromAddress();

    expect(replaceState).toHaveBeenCalledWith(null, '', '/?view=metrics');
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/login',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ code: 'one-time-code' }),
      })
    );
    expect(isLoggedIn()).toBe(true);

    // Also removes #login and does not throw when the answer is 401.
    await logOut();
    replaceState.mockClear();
    vi.stubGlobal('location', {
      pathname: '/',
      search: '',
      hash: '#login=expired-code',
      origin: 'http://127.0.0.1:18490',
      reload,
    });
    vi.stubGlobal('fetch', vi.fn(() => jsonRes({ error: 'wrong key', code: 'wrong_key' }, 401)));

    await expect(finishLoginFromAddress()).resolves.toBeUndefined();
    expect(replaceState).toHaveBeenCalledWith(null, '', '/');
    expect(isLoggedIn()).toBe(false);
  });

  it('gives up on a stalled one-time code after 5 seconds', async () => {
    const limit = new AbortController();
    const timeout = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(limit.signal);
    vi.stubGlobal('history', { state: null, replaceState: vi.fn() });
    vi.stubGlobal('location', { pathname: '/', search: '', hash: '#login=slow', reload });
    vi.stubGlobal('fetch', vi.fn((_url: string, init?: RequestInit) => new Promise<Response>((_resolve, reject) => {
      init?.signal?.addEventListener('abort', () => reject(new DOMException('Timed out', 'TimeoutError')));
    })));

    const done = finishLoginFromAddress();
    expect(timeout).toHaveBeenCalledWith(5000);
    limit.abort();

    await expect(done).resolves.toBeUndefined();
  });

  it('logs in one tab at a time when the browser has locks', async () => {
    let queue: Promise<unknown> = Promise.resolve();
    const lock = vi.fn((_name: string, _options: unknown, run: () => Promise<unknown>) => (queue = queue.then(run)));
    Object.defineProperty(navigator, 'locks', { configurable: true, value: { request: lock } });
    const answers: ((res: Response) => void)[] = [];
    const fetchMock = vi.fn(() => new Promise<Response>((resolve) => answers.push(resolve)));
    vi.stubGlobal('fetch', fetchMock);

    try {
      const first = logIn('one');
      const second = logIn('two');
      await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
      answers[0](await jsonRes({ proof: 'p-1' }));
      await first;
      await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
      answers[1](await jsonRes({ proof: 'p-2' }));
      await second;
      expect(localStorage.getItem('actr.session')).toBe('p-2');
    } finally {
      delete (navigator as { locks?: unknown }).locks;
    }
  });

  it('keeps the proof in memory when localStorage throws', async () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    const fetchMock = vi.fn((url: string) => {
      if (url === '/api/login') return jsonRes({ proof: 'mem-proof', role: 'observer' });
      return jsonRes({ ok: true });
    });
    vi.stubGlobal('fetch', fetchMock);

    await logIn('actr_key_mem');

    expect(isLoggedIn()).toBe(true);
    expect(authHeaders()).toEqual({ 'X-Actr-Session': 'mem-proof' });
    await request('/api/name');
    const [, nameInit] = fetchMock.mock.calls[1] as unknown as [string, RequestInit];
    expect(nameInit.headers).toMatchObject({ 'X-Actr-Session': 'mem-proof' });
  });

  it('logOut clears the proof even when the request fails and reloads', async () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonRes({ proof: 'p-1', role: 'admin' })));
    await logIn('k');
    expect(isLoggedIn()).toBe(true);

    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')));
    await logOut();

    expect(isLoggedIn()).toBe(false);
    expect(localStorage.getItem('actr.session')).toBeNull();
    expect(reload).toHaveBeenCalledTimes(1);
  });
});
