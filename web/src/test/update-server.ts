import { vi } from 'vitest';
import type { UpdateStatus } from '@/lib/settings-api';

export const UPDATE: UpdateStatus = {
  current: '0.5.0', latest: '0.6.0', available: true, checked_at: new Date().toISOString(),
  release_url: 'https://github.com/adrijshikhar/actr/releases/tag/v0.6.0', state: 'idle', jobs_running: 0,
  error: '', blocked: '', command: '', policy: 'ask', restart_by_hand: false,
};

const json = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));

/** A fake actr web server. Change its fields while a test runs. */
export function fakeServer(update: Partial<UpdateStatus> = {}) {
  const server = {
    down: false,
    updateCode: 200,
    checkCode: 200,
    policyCode: 200,
    installCode: 200,
    activeJobs: 0,
    update: { ...UPDATE, ...update } as UpdateStatus,
    calls: [] as string[],
  };
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET';
    server.calls.push(`${method} ${url}${init?.body ? ` ${String(init.body)}` : ''}`);
    if (server.down) return Promise.reject(new TypeError('Failed to fetch'));
    if (url === '/api/update/check') {
      return server.checkCode === 200 ? json(server.update) : json({ error: 'nope' }, server.checkCode);
    }
    if (url === '/api/update/policy') {
      if (server.policyCode !== 200) return json({ error: 'nope' }, server.policyCode);
      server.update = { ...server.update, ...JSON.parse(String(init?.body)) };
      return json(server.update);
    }
    if (url === '/api/update/install') {
      if (server.installCode !== 200) return json({ error: 'nope' }, server.installCode);
      const idle = String(init?.body).includes('idle');
      server.update = { ...server.update, state: method === 'DELETE' ? 'idle' : idle ? 'waiting' : 'installing' };
      return json(server.update);
    }
    if (url === '/api/update') {
      return server.updateCode === 200 ? json(server.update) : json({ error: 'not available' }, server.updateCode);
    }
    if (url.startsWith('/api/status')) {
      return json({ version: 'v0.5.0', daemon_connected: true, active_jobs: server.activeJobs, total_runners: 1, host_cpu: 5, host_mem_used: 1, host_mem_total: 10, uptime_seconds: 10 });
    }
    if (url.startsWith('/api/runs')) return json({ runs: [], total: 0, limit: 25, offset: 0 });
    if (url === '/api/service') return json({ status: 'running' });
    return json([]);
  }));
  return server;
}
