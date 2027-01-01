import * as React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { AppShell } from './AppShell';

function TestConsumer({ onRefreshView }: { onRefreshView: () => void }) {
  const { refreshHandlerRef, activeTab } = useAppContext();
  React.useEffect(() => {
    refreshHandlerRef.current = onRefreshView;
    return () => { refreshHandlerRef.current = null; };
  }, [onRefreshView, refreshHandlerRef]);
  return <div>Active: {activeTab}</div>;
}

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

function createDashboardFetchMock(opts?: { statusCode?: number; service?: string }) {
  const code = opts?.statusCode ?? 200;
  return vi.fn().mockImplementation((url: string) => {
    if (code === 401) return jsonRes({ error: 'unauthorized' }, 401);
    if (url.startsWith('/api/status')) {
      return jsonRes({
        version: 'v0.5.0',
        daemon_connected: true,
        active_jobs: 1,
        total_runners: 2,
        host_cpu: 12.5,
        host_mem_used: 1024,
        host_mem_total: 4096,
        uptime_seconds: 120,
      });
    }
    if (url.startsWith('/api/runs')) return jsonRes({ runs: [], total: 0, limit: 25, offset: 0 });
    if (url.startsWith('/api/runners')) return jsonRes([{ name: 'r1' }, { name: 'r2' }]);
    return jsonRes({ status: opts?.service ?? 'running' });
  });
}

describe('AppShell & AppProvider 401 handling', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('shows AccessTokenBanner, hides badges, and stops polling on 401', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const fetchMock = createDashboardFetchMock({ statusCode: 401 });
    vi.stubGlobal('fetch', fetchMock);

    render(
      <AppProvider>
        <AppShell>
          <div>Child</div>
        </AppShell>
      </AppProvider>
    );

    expect(await screen.findByText('Access token needed')).toBeInTheDocument();
    expect(screen.getByText('Not authorized')).toBeInTheDocument();
    expect(screen.queryByText('v0.5.0')).not.toBeInTheDocument();
    expect(screen.queryByText('Connected')).not.toBeInTheDocument();

    const callsAfter401 = fetchMock.mock.calls.length;
    await vi.advanceTimersByTimeAsync(11000);
    expect(fetchMock.mock.calls.length).toBe(callsAfter401);
  });
});

describe('AppShell & AppProvider refresh', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('shows a terminal-started daemon as running without offering Start', async () => {
    vi.stubGlobal('fetch', createDashboardFetchMock({ service: 'installed/stopped' }));
    render(<AppProvider><AppShell><div>Child</div></AppShell></AppProvider>);
    expect(await screen.findByText('Daemon running')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Start daemon' })).not.toBeInTheDocument();
  });

  it('shows version/nav badges and refetches status, runs, and view handler on Refresh', async () => {
    const user = userEvent.setup();
    const onRefreshView = vi.fn();
    const fetchMock = createDashboardFetchMock();
    vi.stubGlobal('fetch', fetchMock);

    render(
      <AppProvider>
        <AppShell>
          <TestConsumer onRefreshView={onRefreshView} />
        </AppShell>
      </AppProvider>
    );

    expect(await screen.findByText('Daemon running')).toBeInTheDocument();
    expect(screen.getByText('v0.5.0')).toBeInTheDocument();
    expect(screen.getByText('Connected')).toBeInTheDocument();
    expect(screen.getByText('1 active')).toBeInTheDocument();

    const callsBefore = fetchMock.mock.calls.map((c) => c[0] as string);
    const statusBefore = callsBefore.filter((u) => u.startsWith('/api/status')).length;
    const runsBefore = callsBefore.filter((u) => u.startsWith('/api/runs')).length;

    await user.click(screen.getByRole('button', { name: 'Refresh' }));
    await waitFor(() => expect(onRefreshView).toHaveBeenCalledTimes(1));

    const callsAfter = fetchMock.mock.calls.map((c) => c[0] as string);
    expect(callsAfter.filter((u) => u.startsWith('/api/status')).length).toBeGreaterThan(statusBefore);
    expect(callsAfter.filter((u) => u.startsWith('/api/runs')).length).toBeGreaterThan(runsBefore);
  });
});

describe('AppShell mobile drawer focus & inerting', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('inerts background when mobile drawer opens and does not yank focus when Settings opens', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', createDashboardFetchMock());
    vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({
      matches: true,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    }));

    render(
      <AppProvider>
        <AppShell slots={{ renderSettingsDialog: () => <SettingsFocusProbe /> }}>
          <div>Child</div>
        </AppShell>
      </AppProvider>
    );

    const menuBtn = await screen.findByRole('button', { name: 'Open navigation menu' });
    await user.click(menuBtn);
    const aside = screen.getByRole('dialog', { name: 'Primary navigation' });
    expect(aside.nextElementSibling).toHaveAttribute('inert');

    await user.click(screen.getByRole('button', { name: 'Settings' }));
    expect(screen.getByRole('button', { name: 'Settings focus target' })).toHaveFocus();
  });
});

function SettingsFocusProbe() {
  const { settingsSection } = useAppContext();
  const ref = React.useRef<HTMLButtonElement | null>(null);
  React.useEffect(() => {
    if (settingsSection) ref.current?.focus();
  }, [settingsSection]);
  if (!settingsSection) return null;
  return <button ref={ref} type="button">Settings focus target</button>;
}
