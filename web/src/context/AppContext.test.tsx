import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AppShell } from '@/components/shell/AppShell';
import { AppProvider, useAppContext } from './AppContext';

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

function StartProbe() {
  const { handleStartDaemon, status } = useAppContext();
  return (
    <div>
      <span>Version: {status?.version ?? 'none'}</span>
      <button type="button" onClick={() => void handleStartDaemon()}>
        Trigger start
      </button>
    </div>
  );
}

describe('AppContext decoupling', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('keeps healthy status when /api/runs fails transiently', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (url.startsWith('/api/status')) {
          return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1, host_cpu: 5, host_mem_used: 100, host_mem_total: 1000, uptime_seconds: 10 });
        }
        if (url.startsWith('/api/runs')) return jsonRes({ error: 'db busy' }, 503);
        if (url.startsWith('/api/runners')) return jsonRes([]);
        return jsonRes({ status: 'running' });
      })
    );

    render(<AppProvider><AppShell><StartProbe /></AppShell></AppProvider>);
    expect(await screen.findByText('Version: v0.5.0')).toBeInTheDocument();
    expect(screen.queryByText('Connection lost')).not.toBeInTheDocument();
  });
});

describe('AppContext service start daemon.log fallback', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('reports ~/.actr/daemon.log error when start succeeds but service stays stopped', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => {
      if (url === '/api/service/start') return jsonRes({ status: 'started' });
      if (url === '/api/service') return jsonRes({ status: 'stopped' });
      if (url.startsWith('/api/status')) {
        return jsonRes({ version: 'v0.5.0', daemon_connected: false, active_jobs: 0, total_runners: 0, host_cpu: 5, host_mem_used: 100, host_mem_total: 1000, uptime_seconds: 0 });
      }
      return url.startsWith('/api/runs') ? jsonRes({ runs: [], total: 0, limit: 25, offset: 0 }) : jsonRes([]);
    }));
    render(<AppProvider><AppShell><StartProbe /></AppShell></AppProvider>);
    await screen.findByText('Daemon stopped');
    await user.click(screen.getByRole('button', { name: 'Trigger start' }));
    expect(await screen.findByText('It started and then stopped')).toBeInTheDocument();
    expect(screen.getByText('The cause is in ~/.actr/daemon.log')).toBeInTheDocument();
  });
});

describe('AppContext service start web.log fallback', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('reports ~/.actr/web.log error when /api/service/start rejects', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => {
      if (url === '/api/service/start') return jsonRes({ error: 'boom' }, 500);
      if (url === '/api/service') return jsonRes({ status: 'stopped' });
      if (url.startsWith('/api/status')) {
        return jsonRes({ version: 'v0.5.0', daemon_connected: false, active_jobs: 0, total_runners: 0, host_cpu: 5, host_mem_used: 100, host_mem_total: 1000, uptime_seconds: 0 });
      }
      return url.startsWith('/api/runs') ? jsonRes({ runs: [], total: 0, limit: 25, offset: 0 }) : jsonRes([]);
    }));
    render(<AppProvider><AppShell><StartProbe /></AppShell></AppProvider>);
    await screen.findByText('Daemon stopped');
    await user.click(screen.getByRole('button', { name: 'Trigger start' }));
    await waitFor(() => expect(screen.getByText('The start command failed')).toBeInTheDocument());
    expect(screen.getByText('The cause is in ~/.actr/web.log')).toBeInTheDocument();
  });
});
