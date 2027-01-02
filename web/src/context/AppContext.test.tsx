import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { StopDaemonDialog } from '@/components/dialogs/StopDaemonDialog';
import { SettingsDialog } from '@/components/settings/SettingsDialog';
import { AppShell } from '@/components/shell/AppShell';
import { DaemonLogView } from '@/views/DaemonLogView';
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

  it('offers the daemon log when start succeeds but service stays stopped', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => {
      if (url === '/api/service/start') return jsonRes({ status: 'started' });
      if (url === '/api/service') return jsonRes({ status: 'stopped' });
      if (url.startsWith('/api/status')) {
        return jsonRes({ version: 'v0.5.0', daemon_connected: false, active_jobs: 0, total_runners: 0, host_cpu: 5, host_mem_used: 100, host_mem_total: 1000, uptime_seconds: 0 });
      }
      return url.startsWith('/api/runs') ? jsonRes({ runs: [], total: 0, limit: 25, offset: 0 }) : jsonRes([]);
    }));
    render(
      <AppProvider>
        <AppShell slots={{ renderDaemonLog: () => <DaemonLogView /> }}><StartProbe /></AppShell>
      </AppProvider>
    );
    await screen.findByText('Daemon stopped');
    await user.click(screen.getByRole('button', { name: 'Trigger start' }));
    expect(await screen.findByText('It started and then stopped')).toBeInTheDocument();
    expect(screen.getByText('The daemon log shows the cause.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();

    // Radix opens the toast area for the pointer one render after the toast; the browser has pointer-events-auto, jsdom no CSS.
    await waitFor(() => user.click(screen.getByRole('button', { name: 'View log' })));
    expect(screen.getByRole('dialog', { name: 'Daemon log' })).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog', { name: 'Daemon log' })).not.toBeInTheDocument();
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


describe('daemon action lifetime', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  async function beginRestart(failStart = false) {
    let finishStop = () => {};
    let serviceStatus = 'running';
    const stop = new Promise<Response>((resolve) => {
      finishStop = () => {
        serviceStatus = 'stopped';
        void jsonRes({ status: 'stopped' }).then(resolve);
      };
    });
    const start = vi.fn(() => {
      if (failStart) return jsonRes({ error: 'start failed' }, 500);
      serviceStatus = 'running';
      return jsonRes({ status: 'running' });
    });
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url === '/api/service/stop') return stop;
      if (url === '/api/service/start') return start();
      if (url === '/api/service') return jsonRes({ status: serviceStatus });
      if (url === '/api/status') return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1 });
      return url.startsWith('/api/runs') ? jsonRes({ runs: [], total: 0 }) : jsonRes([]);
    }));
    const user = userEvent.setup();
    render(<AppProvider><AppShell slots={{ renderSettingsDialog: () => <SettingsDialog /> }}><div /></AppShell></AppProvider>);
    await screen.findByText('Daemon running');
    await user.click(screen.getByRole('button', { name: 'Settings' }));
    await user.click(screen.getByRole('tab', { name: /^Daemon$/ }));
    await user.click(screen.getByRole('button', { name: 'Restart' }));
    return { user, finishStop, start };
  }

  it('finishes restart after Settings closes and shows a success toast', async () => {
    const { user, finishStop, start } = await beginRestart();
    await user.click(screen.getByRole('button', { name: 'Close settings' }));
    finishStop();
    expect(await screen.findByText('Daemon restarted')).toBeInTheDocument();
    expect(start).toHaveBeenCalledTimes(1);
  });

  it('shows restart failure as a toast after leaving the Daemon section', async () => {
    const { user, finishStop, start } = await beginRestart(true);
    await user.click(screen.getByRole('tab', { name: /^General$/ }));
    finishStop();
    await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
    await user.click(screen.getByRole('button', { name: 'Close settings' }));
    expect(await screen.findByText('The start command failed')).toBeInTheDocument();
  });
});

it('reports a pending Stop failure if its confirmation dialog closes', async () => {
  let failStop = () => {};
  const stop = new Promise<Response>((resolve) => {
    failStop = () => { void jsonRes({ error: 'Stop request failed' }, 500).then(resolve); };
  });
  vi.stubGlobal('fetch', vi.fn((url: string) => {
    if (url === '/api/service/stop') return stop;
    if (url === '/api/service') return jsonRes({ status: 'running' });
    if (url === '/api/status') return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 1, total_runners: 1 });
    return url.startsWith('/api/runs') ? jsonRes({ runs: [], total: 0 }) : jsonRes([]);
  }));
  const app = (open: boolean) => (
    <AppProvider>
      <AppShell slots={{ renderStopDialog: () => <StopDaemonDialog open={open} /> }}><div /></AppShell>
    </AppProvider>
  );
  try {
    const user = userEvent.setup();
    const { rerender } = render(app(true));
    const dialog = await screen.findByRole('dialog', { name: 'Stop the daemon?' });
    expect(dialog).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /^Stop daemon$/ }));
    rerender(app(false));
    failStop();
    expect(await screen.findByText('Stop request failed')).toBeInTheDocument();
  } finally {
    vi.unstubAllGlobals();
  }
});

it('keeps the stop dialog open on browser back only while the daemon stops', async () => {
  let failStop = () => {};
  const stop = new Promise<Response>((resolve) => {
    failStop = () => { void jsonRes({ error: 'Stop request failed' }, 500).then(resolve); };
  });
  vi.stubGlobal('fetch', vi.fn((url: string) => {
    if (url === '/api/service/stop') return stop;
    if (url === '/api/service') return jsonRes({ status: 'running' });
    if (url === '/api/status') return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 1, total_runners: 1 });
    return url.startsWith('/api/runs') ? jsonRes({ runs: [], total: 0 }) : jsonRes([]);
  }));
  const Ask = () => {
    const { setStopModalOpen } = useAppContext();
    return <button type="button" onClick={() => setStopModalOpen(true)}>ask</button>;
  };
  const browserBack = () => act(() => { window.dispatchEvent(new PopStateEvent('popstate')); });
  try {
    const user = userEvent.setup();
    render(<AppProvider><AppShell slots={{ renderStopDialog: () => <StopDaemonDialog /> }}><Ask /></AppShell></AppProvider>);
    await screen.findByText('Daemon running');
    await user.click(screen.getByRole('button', { name: 'ask' }));
    await user.click(screen.getByRole('button', { name: /^Stop daemon$/ }));
    browserBack();
    expect(screen.getByRole('dialog', { name: 'Stop the daemon?' })).toBeInTheDocument();
    failStop();
    expect(await screen.findByText('Stop request failed')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: /^Stop daemon$/ })).toBeEnabled());
    browserBack();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  } finally {
    vi.unstubAllGlobals();
  }
});

function StopProbe() {
  const { handleStopDaemon, handleRestartDaemon, status } = useAppContext();
  return (
    <div>
      <span>Jobs: {status?.active_jobs ?? 'none'}</span>
      <button type="button" onClick={() => void handleStopDaemon()}>Trigger stop</button>
      <button type="button" onClick={() => void handleRestartDaemon()}>Trigger restart</button>
    </div>
  );
}

describe('daemon retry with running jobs', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  it.each([
    ['stop', 'dialog'],
    ['restart', 'settings'],
  ])('asks again before it retries a %s', async (action) => {
    const user = userEvent.setup();
    let jobs = 0;
    let stops = 0;
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => {
      if (url === '/api/service/stop') { stops += 1; jobs = 2; return jsonRes({ error: 'boom' }, 500); }
      if (url === '/api/service') return jsonRes({ status: 'running' });
      if (url.startsWith('/api/status')) {
        return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: jobs, total_runners: 1, host_cpu: 5, host_mem_used: 1, host_mem_total: 10, uptime_seconds: 10 });
      }
      return url.startsWith('/api/runs') ? jsonRes({ runs: [], total: 0, limit: 25, offset: 0 }) : jsonRes([]);
    }));
    render(
      <AppProvider>
        <AppShell slots={{ renderStopDialog: () => <StopDaemonDialog />, renderSettingsDialog: () => <SettingsDialog /> }}>
          <StopProbe />
        </AppShell>
      </AppProvider>
    );
    await screen.findByText('Jobs: 0');
    await user.click(screen.getByRole('button', { name: `Trigger ${action}` }));
    await screen.findByText('Jobs: 2');
    await user.click(await screen.findByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(stops).toBe(1);
  });
});
