import { afterEach, describe, expect, it, vi } from 'vitest';
import { getStoredLastVisit, setStoredLastVisit } from '@/components/settings/preferences';
import { ApiError, request, requestLocal } from './api';
import { openEventStream } from './eventStream';
import { apiPath, chooseServer, chosenServer, serverHref, storageKey } from './server';
import * as api from './servers-api';

const visit = (href: string) => window.history.replaceState(null, '', href);
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe('the server named in the address', () => {
  it('prefixes api paths for the chosen server only', () => {
    expect(apiPath('/api/runs?x=1')).toBe('/api/runs?x=1');
    visit('/?server=home-server');
    expect(apiPath('/api/runs?x=1')).toBe('/servers/home-server/api/runs?x=1');
    expect(apiPath('/api/keys')).toBe('/servers/home-server/api/keys');
    for (const path of ['/api/login', '/api/logout', '/api/servers', '/api/servers/a', '/api/servers?x=1']) {
      expect(apiPath(path)).toBe(path);
    }
    for (const bad of ['../x', 'A', '-a', 'a-', 'a'.repeat(41)]) {
      visit(`/?server=${bad}`);
      expect(chosenServer()).toBe('');
    }
  });

  it('names storage keys and addresses per server', () => {
    expect([storageKey('k'), serverHref('')]).toEqual(['k', '/']);
    visit('/?server=lab');
    expect([storageKey('k'), serverHref('lab')]).toEqual(['k:lab', '/?server=lab']);
  });

  it('loads the page again only for another server', () => {
    const assign = vi.fn();
    vi.stubGlobal('location', { search: '?server=lab', assign });
    chooseServer('lab');
    expect(assign).not.toHaveBeenCalled();
    chooseServer('');
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('keeps last visit per server', () => {
    setStoredLastVisit(1000);
    visit('/?server=lab');
    expect(getStoredLastVisit()).toBeNull();
    setStoredLastVisit(2000);
    visit('/');
    expect(getStoredLastVisit()).toBe(1000);
  });

  it('sends live streams through the prefix', () => {
    const fetch = vi.fn().mockReturnValue(new Promise(() => {}));
    vi.stubGlobal('fetch', fetch);
    visit('/?server=lab');
    openEventStream('/api/metrics/stream', { open() {}, error() {}, event() {} })();
    expect(fetch.mock.calls[0][0]).toBe('/servers/lab/api/metrics/stream');
  });

  it('says Needs a newer actr for an unknown route', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ error: 'api endpoint not found' }, 404)));
    await expect(request('/api/keys')).rejects.toMatchObject({ message: 'api endpoint not found' });
    visit('/?server=lab');
    await expect(request('/api/keys')).rejects.toEqual(new ApiError(404, 'Needs a newer actr on lab', 'too_old'));
    await expect(request('/api/keys')).rejects.toMatchObject({ code: 'too_old' });
    await expect(requestLocal('/api/keys')).rejects.toMatchObject({ message: 'api endpoint not found' });
  });

  it('calls the routes for servers and keys', async () => {
    const fetch = vi.fn(async (_url: string, _init?: RequestInit) => json({ servers: [], keys: [] }));
    vi.stubGlobal('fetch', fetch);
    visit('/?server=lab');
    await api.fetchLocalName();
    await api.fetchServerName('');
    await api.fetchServerName('nas');
    await api.fetchServers();
    await api.addServer({ address: 'a', key: 'k' });
    await api.updateServer('nas', { key: 'k' });
    await api.removeServer('nas');
    await api.fetchKeys();
    await api.createKey({ name: 'n', role: 'observer' });
    await api.rotateKey('(setting)');
    await api.revokeKey('n');
    expect(fetch.mock.calls.map(([url, init]) => [init?.method ?? 'GET', url, init?.body].filter(Boolean).join(' '))).toEqual([
      'GET /api/name',
      'GET /api/name',
      'GET /servers/nas/api/name',
      'GET /api/servers',
      'POST /api/servers {"address":"a","key":"k"}',
      'PUT /api/servers/nas {"key":"k"}',
      'DELETE /api/servers/nas',
      'GET /servers/lab/api/keys',
      'POST /servers/lab/api/keys {"name":"n","role":"observer"}',
      'POST /servers/lab/api/keys/(setting)/rotate',
      'DELETE /servers/lab/api/keys/n',
    ]);
  });
});
