import { renderHook, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { useServers } from './useServers';

const name = (value: string, own: boolean) => ({ name: value, own_name: own, runner_version: '', web_version: '0.6.0', role: 'admin', unencrypted: false });

function fake(answers: Record<string, unknown>) {
  vi.stubGlobal('fetch', vi.fn(async (url: string) =>
    url in answers
      ? new Response(JSON.stringify(answers[url]))
      : new Response('{"error":"no","code":"login_local"}', { status: 401 })));
}

afterEach(() => vi.unstubAllGlobals());

it('titles the tab with the server name', async () => {
  window.history.replaceState(null, '', '/?server=home-server');
  fake({
    '/api/name': name('mine', false),
    '/servers/home-server/api/name': name('home-server', true),
    '/api/servers': { servers: [{ name: 'home-server', address: 'http://x' }] },
  });
  const { result } = renderHook(useServers);
  await waitFor(() => expect(result.current.info?.name).toBe('home-server'));
  await waitFor(() => expect(result.current.others).toBe(true));
  expect(result.current).toMatchObject({ chosen: 'home-server', label: 'home-server', local: { name: 'mine' } });
  expect(document.title).toBe('home-server · actr');
});

it('says host and actr for a machine without its own name, and saves nothing when the list fails', async () => {
  fake({ '/api/name': name('machine', false) });
  const { result } = renderHook(useServers);
  await waitFor(() => expect(result.current.info?.name).toBe('machine'));
  expect(result.current).toMatchObject({ chosen: '', label: 'host', saved: [], others: false });
  expect(document.title).toBe('actr');
});

it('uses the own name of this machine', async () => {
  fake({ '/api/name': name('studio', true), '/api/servers': { servers: [] } });
  const { result } = renderHook(useServers);
  await waitFor(() => expect(result.current.label).toBe('studio'));
  expect(document.title).toBe('studio · actr');
});

it('calls this machine host when a saved server has its name', async () => {
  fake({ '/api/name': name('studio', true), '/api/servers': { servers: [{ name: 'studio', address: 'http://x' }] } });
  const { result } = renderHook(useServers);
  await waitFor(() => expect(result.current.asked).toBe(true));
  expect(result.current.label).toBe('host');
  expect(document.title).toBe('host · actr');
});

it('counts a chosen server as a second one when the list fails', async () => {
  window.history.replaceState(null, '', '/?server=home-server');
  fake({});
  const { result } = renderHook(useServers);
  expect(result.current).toMatchObject({ others: true, label: 'home-server' });
  await waitFor(() => expect(result.current.asked).toBe(true));
  expect(result.current.others).toBe(true);
  window.history.replaceState(null, '', '/');
});
