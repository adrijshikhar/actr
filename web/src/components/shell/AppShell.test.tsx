import * as React from 'react';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AppProvider, useAppContext, type NavTab } from '@/context/AppContext';
import { FloatingButton } from '@/components/ui/phone';
import { AppShell } from './AppShell';
import { TopBarActions, TopBarExtra, useTopBar } from './TopBarSlots';

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

function fetchMockFor(opts: { code?: number; service?: string; connected?: boolean } = {}) {
  return vi.fn().mockImplementation((url: string) => {
    if (opts.code === 401) return jsonRes({ error: 'unauthorized' }, 401);
    if (url.startsWith('/api/status')) {
      return jsonRes({
        version: 'v0.5.0', daemon_connected: opts.connected ?? true, active_jobs: 1, total_runners: 2,
        host_cpu: 22, host_mem_used: 15.4 * 1024 ** 3, host_mem_total: 24 * 1024 ** 3, uptime_seconds: 273600,
      });
    }
    if (url.startsWith('/api/runs')) return jsonRes({ runs: [], total: 1, limit: 25, offset: 0 });
    if (url.startsWith('/api/runners')) return jsonRes([{ name: 'r1' }, { name: 'r2' }]);
    return jsonRes({ status: opts.service ?? 'running' });
  });
}

function stubPhone() {
  vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({
    matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn(),
  }));
}

function Go({ tab }: { tab: NavTab }) {
  const { setActiveTab, activeTab } = useAppContext();
  return <button type="button" onClick={() => setActiveTab(tab)}>go {tab} from {activeTab}</button>;
}

function renderShell(children: React.ReactNode = <div>Child</div>) {
  return render(<AppProvider><AppShell>{children}</AppShell></AppProvider>);
}

const nav = () => screen.getByRole('navigation', { name: 'Primary navigation' });
const navButton = (name: RegExp) => within(nav()).getByRole('button', { name });

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('AppShell desktop', () => {
  it('shows version, nav marks and the status bar, without Refresh or Run detail', async () => {
    vi.stubGlobal('fetch', fetchMockFor());
    renderShell(<Go tab="run-detail" />);

    expect(await screen.findByText('Daemon running')).toBeInTheDocument();
    expect(screen.getByText('v0.5.0')).toBeInTheDocument();
    expect(navButton(/Runners/)).toHaveTextContent('2');
    expect(navButton(/History/)).toHaveTextContent('1 active');
    expect(screen.getByText('Up 3d 4h')).toBeInTheDocument();
    expect(screen.getByText('CPU 22.0%')).toBeInTheDocument();
    expect(screen.getByText('Memory 15.4 of 24 GB')).toBeInTheDocument();
    expect(screen.getByText('1 active job')).toBeInTheDocument();
    expect(screen.getByText(/^Refreshed \d\d:\d\d:\d\d$/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /refresh|reload/i })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: /go run-detail/ }));
    expect(navButton(/History/)).toHaveAttribute('aria-current', 'page');
    expect(screen.queryByRole('button', { name: 'Run detail' })).not.toBeInTheDocument();
  });

  it('on 401 shows the token note, no version, no marks, and stops polling', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const fetchMock = fetchMockFor({ code: 401 });
    vi.stubGlobal('fetch', fetchMock);
    renderShell();

    expect(await screen.findByText('Access token needed')).toBeInTheDocument();
    expect(screen.getByText(`${window.location.origin}/?token=YOUR_TOKEN`)).toBeInTheDocument();
    const alert = screen.getByRole('alert');
    expect(alert).toHaveTextContent('auth_token');
    expect(alert).toHaveTextContent('ACTR_WEB_TOKEN');
    expect(alert).toHaveTextContent('If you set neither');
    expect(screen.getByText('Not authorized')).toBeInTheDocument();
    expect(screen.queryByText('v0.5.0')).not.toBeInTheDocument();
    expect(navButton(/Runners/)).toHaveTextContent(/^Runners$/);

    const calls = fetchMock.mock.calls.length;
    await vi.advanceTimersByTimeAsync(11000);
    expect(fetchMock.mock.calls.length).toBe(calls);
  });

  it('when stopped shows the note with Start daemon, no job count, no uptime, no History dot', async () => {
    vi.stubGlobal('fetch', fetchMockFor({ connected: false, service: 'stopped' }));
    renderShell();

    expect(await screen.findByText('Daemon stopped')).toBeInTheDocument();
    expect(screen.getByText('Daemon is stopped')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Start daemon' })).toBeInTheDocument();
    expect(screen.queryByText(/^Up /)).not.toBeInTheDocument();
    expect(screen.queryByText(/active/)).not.toBeInTheDocument();
  });

  it('shows Daemon stopping', async () => {
    vi.stubGlobal('fetch', fetchMockFor({ service: 'stopping' }));
    renderShell();
    expect(await screen.findByText('Daemon stopping')).toBeInTheDocument();
  });

  it('shows a terminal-started daemon as running without offering Start', async () => {
    vi.stubGlobal('fetch', fetchMockFor({ service: 'installed/stopped' }));
    renderShell();
    expect(await screen.findByText('Daemon running')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Start daemon' })).not.toBeInTheDocument();
  });
});

function DetailView() {
  const [, setCount] = React.useState(0);
  useTopBar({ title: 'Release', onBack: () => setCount((n) => n + 1) });
  return (
    <>
      <TopBarExtra><span>extra</span></TopBarExtra>
      <TopBarActions><button type="button">action</button></TopBarActions>
    </>
  );
}

function Toggled() {
  const [on, setOn] = React.useState(true);
  return (
    <>
      <button type="button" onClick={() => setOn(false)}>leave</button>
      {on && <DetailView />}
    </>
  );
}

describe('top bar slots', () => {
  it('takes title, back, extra and actions from the view and clears them when it leaves', async () => {
    vi.stubGlobal('fetch', fetchMockFor());
    renderShell(<Toggled />);
    const header = screen.getByRole('banner');

    expect(within(header).getByRole('heading', { name: 'Release' })).toBeInTheDocument();
    expect(within(header).getByRole('button', { name: 'Back' })).toBeInTheDocument();
    expect(within(header).getByText('extra')).toBeInTheDocument();
    expect(within(header).getByRole('button', { name: 'action' })).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'leave' }));
    expect(within(header).getByRole('heading', { name: 'Dashboard' })).toBeInTheDocument();
    expect(within(header).queryByRole('button', { name: 'Back' })).not.toBeInTheDocument();
    expect(within(header).queryByText('extra')).not.toBeInTheDocument();
  });

  it('renders extra and actions in place without a shell', () => {
    render(<><TopBarExtra><span>extra</span></TopBarExtra><TopBarActions><span>action</span></TopBarActions></>);
    expect(screen.getByText('extra')).toBeInTheDocument();
    expect(screen.getByText('action')).toBeInTheDocument();
  });
});

describe('AppShell phone', () => {
  it('navigates with the bottom bar and marks the active section', async () => {
    stubPhone();
    vi.stubGlobal('fetch', fetchMockFor());
    const { container } = renderShell(<><Go tab="run-detail" /><Go tab="runner-log" /></>);

    await waitFor(() => expect(navButton(/History/)).toHaveTextContent('1 active'));
    expect(within(nav()).getAllByRole('button')).toHaveLength(5);
    expect(navButton(/Dashboard/)).toHaveAttribute('aria-current', 'page');
    expect(screen.queryByRole('button', { name: 'Open navigation menu' })).not.toBeInTheDocument();
    expect(screen.queryByText('Daemon running')).not.toBeInTheDocument();
    expect((container.firstChild as HTMLElement).style.getPropertyValue('--bottom-bar')).toContain('57px');

    await userEvent.click(navButton(/Secrets/));
    expect(navButton(/Secrets/)).toHaveAttribute('aria-current', 'page');
    expect(navButton(/Dashboard/)).not.toHaveAttribute('aria-current');

    await userEvent.click(screen.getByRole('button', { name: /go run-detail/ }));
    expect(navButton(/History/)).toHaveAttribute('aria-current', 'page');
    await userEvent.click(screen.getByRole('button', { name: /go runner-log/ }));
    expect(navButton(/Runners/)).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('heading', { name: 'Runner log' })).toBeInTheDocument();
  });

  it('has Reload and Settings on a page; Reload runs refreshAll', async () => {
    stubPhone();
    const fetchMock = fetchMockFor();
    vi.stubGlobal('fetch', fetchMock);
    renderShell();
    const reload = screen.getByRole('button', { name: 'Reload' });
    expect(reload).toBeDisabled();
    await waitFor(() => expect(reload).toBeEnabled());
    expect(screen.getByRole('button', { name: 'Settings' })).toBeInTheDocument();

    const before = fetchMock.mock.calls.length;
    await userEvent.click(reload);
    expect(fetchMock.mock.calls.length).toBeGreaterThan(before);
  });

  it('on a detail view shows back, no Settings, and Reload runs onReload', async () => {
    stubPhone();
    vi.stubGlobal('fetch', fetchMockFor());
    const onReload = vi.fn();
    const onBack = vi.fn();
    function Detail() {
      useTopBar({ title: 'Release', onBack, onReload });
      return <TopBarActions>desktop only</TopBarActions>;
    }
    renderShell(<Detail />);
    await waitFor(() => expect(screen.getByRole('button', { name: 'Reload' })).toBeEnabled());
    await act(() => userEvent.click(screen.getByRole('button', { name: 'Reload' })));
    await userEvent.click(screen.getByRole('button', { name: 'Back' }));

    expect(onReload).toHaveBeenCalledTimes(1);
    expect(onBack).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('button', { name: 'Settings' })).not.toBeInTheDocument();
    expect(screen.queryByText('desktop only')).not.toBeInTheDocument();
  });

  it('shows the second line of a detail top bar', () => {
    stubPhone();
    vi.stubGlobal('fetch', fetchMockFor());
    function Detail() {
      useTopBar({ title: 'Release', sub: 'actr · host · 8m 0s', onBack: () => {} });
      return null;
    }
    renderShell(<Detail />);
    expect(within(screen.getByRole('banner')).getByText('actr · host · 8m 0s')).toBeInTheDocument();
  });

  it('marks the toast area and the floating button, so that toasts sit above it', () => {
    stubPhone();
    vi.stubGlobal('fetch', fetchMockFor());
    const { container } = renderShell(<FloatingButton label="Add secret" onClick={() => {}} />);
    expect(screen.getByRole('button', { name: 'Add secret' })).toHaveAttribute('data-floating-button');
    expect(container.querySelector('[data-toast-viewport]')).not.toBeNull();
  });

  it('puts a large Start daemon button under the stopped note and hides the History dot', async () => {
    stubPhone();
    vi.stubGlobal('fetch', fetchMockFor({ connected: false, service: 'stopped' }));
    renderShell();
    expect(await screen.findByText('Jobs will not run until you start it.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Start daemon' })).toHaveClass('w-full');
    expect(navButton(/History/)).toHaveTextContent(/^History$/);
  });
});

it('draws another run after the page of the run before it crashed', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {});
  vi.stubGlobal('fetch', fetchMockFor());
  function Run() {
    const { activeRunId } = useAppContext();
    if (activeRunId === 'bad') throw new Error('boom');
    return <p>run {activeRunId}</p>;
  }
  function Open({ id }: { id: string }) {
    const { openRunDetail } = useAppContext();
    return <button type="button" onClick={() => openRunDetail(id)}>open {id}</button>;
  }
  render(<AppProvider><Open id="bad" /><Open id="good" /><AppShell><Run /></AppShell></AppProvider>);
  await userEvent.click(screen.getByRole('button', { name: 'open bad' }));
  expect(screen.getByText('This page could not be shown')).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'open good' }));
  expect(screen.getByText('run good')).toBeInTheDocument();
});
