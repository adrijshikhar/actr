import * as React from 'react';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { initialLog, LogSession } from '../runners/logSession';
import { DaemonLogView } from '../DaemonLogView';
import { EMPTY_DAEMON_FILTERS, fetchDaemonLog, openDaemonLogStream, type DaemonEntry } from './daemonLogApi';
import { DAEMON_SOURCE } from './daemonSource';

vi.mock('./daemonLogApi', async (load) => ({
  ...await load<typeof import('./daemonLogApi')>(),
  fetchDaemonLog: vi.fn(),
  openDaemonLogStream: vi.fn(),
}));

const app = vi.hoisted(() => ({ value: {} as Record<string, unknown> }));
vi.mock('@/context/AppContext', () => ({ useAppContext: () => app.value }));

const fetchPage = vi.mocked(fetchDaemonLog);
const openStream = vi.mocked(openDaemonLogStream);

const line = (id: number, over: Partial<DaemonEntry> = {}): DaemonEntry =>
  ({ id, time: '2027-01-01T19:00:00Z', level: 'info', message: `Line ${id}`, fields: '', ...over });

class Visible {
  constructor(private readonly callback: (entries: { isIntersecting: boolean }[]) => void) {}
  observe() { this.callback([{ isIntersecting: true }]); }
  unobserve() {}
  disconnect() {}
}

let active: { stop: () => void } | undefined;

function makeSession() {
  let state = initialLog(DAEMON_SOURCE);
  const session = new LogSession(DAEMON_SOURCE, EMPTY_DAEMON_FILTERS, state, (next) => { state = next; });
  active = session;
  return { session, state: () => state };
}

beforeEach(() => {
  fetchPage.mockReset();
  fetchPage.mockResolvedValue({ events: [], has_more: false, cursor: 1 });
  openStream.mockReset();
  openStream.mockReturnValue(vi.fn());
  vi.stubGlobal('IntersectionObserver', Visible);
  app.value = {
    daemonLogOpen: true, closeDaemonLog: vi.fn(), closeSettings: vi.fn(), isPhone: false, logTimes: 'utc',
    status: { daemon_connected: true }, serviceStatus: { status: 'running' },
  };
});

afterEach(() => {
  active?.stop();
  active = undefined;
  vi.unstubAllGlobals();
});

describe('daemon log paging', () => {
  it('goes on from next until a page is full', async () => {
    fetchPage.mockResolvedValueOnce({ events: [], has_more: true, cursor: 900, next: 500 });
    fetchPage.mockResolvedValueOnce({ events: [line(400)], has_more: true, cursor: 900, next: 300 });
    fetchPage.mockResolvedValueOnce({ events: [line(200)], has_more: false, cursor: 900 });
    const { session, state } = makeSession();
    await session.start();
    await waitFor(() => expect(state().hasOlder).toBe(false));
    expect(fetchPage.mock.calls.slice(1).map((call) => call[1].before)).toEqual([500, 300]);
    expect(state().entries.map(({ id }) => id)).toEqual([200, 400]);
  });

  it('stops after a few empty pages and loads on when asked', async () => {
    let next = 1000;
    fetchPage.mockImplementation(async () => ({ events: [], has_more: true, cursor: 2000, next: (next -= 10) }));
    const { session, state } = makeSession();
    await session.start();
    await waitFor(() => expect(state().stalled).toBe(true));
    expect(fetchPage).toHaveBeenCalledTimes(6);
    await session.loadPage('older');
    expect(fetchPage).toHaveBeenCalledTimes(6);
    await session.loadOlder();
    expect(fetchPage).toHaveBeenCalledTimes(11);
    expect(fetchPage.mock.calls[6][1].before).toBe(940);
  });

  it('replaces everything with the newest page when a position was stale', async () => {
    fetchPage.mockResolvedValueOnce({ events: [line(500), line(600)], has_more: true, cursor: 700 });
    const { session, state } = makeSession();
    await session.start();
    fetchPage.mockResolvedValueOnce({ events: [line(1)], has_more: false, cursor: 40, reset: true });
    fetchPage.mockResolvedValueOnce({ events: [line(1), line(20)], has_more: false, cursor: 40 });
    await session.loadPage('older');
    await waitFor(() => expect(state().entries.map(({ id }) => id)).toEqual([1, 20]));
    expect(fetchPage.mock.lastCall![1]).toEqual({ limit: 150 });
  });

  it('loads the newest page again on the stream event reset', async () => {
    fetchPage.mockResolvedValueOnce({ events: [line(500)], has_more: false, cursor: 700 });
    const { session, state } = makeSession();
    session.setVisible(true);
    await session.start();
    fetchPage.mockResolvedValueOnce({ events: [line(2)], has_more: false, cursor: 9 });
    openStream.mock.calls[0][2].reset!();
    await waitFor(() => expect(state().entries.map(({ id }) => id)).toEqual([2]));
    expect(openStream.mock.lastCall![1]).toBe(9);
  });
});

describe('DaemonLogView', () => {
  it('shows lines, plain text without time or level, and Live only while connected', async () => {
    fetchPage.mockResolvedValueOnce({
      events: [line(1, { level: 'error', message: 'job failed', fields: 'repo=aim' }),
        line(2, { time: '', level: '', message: 'panic: boom' })],
      has_more: false, cursor: 3,
    });
    render(<DaemonLogView />);
    expect(await screen.findByText('job failed')).toBeInTheDocument();
    expect(screen.getByText('repo=aim')).toBeInTheDocument();
    expect(screen.getByText('panic: boom').closest('[data-id]')!.querySelector('time, svg')).toBeNull();
    expect(screen.queryByText('Live')).not.toBeInTheDocument();
    act(() => openStream.mock.lastCall![2].open());
    expect(screen.getByText('Live')).toBeInTheDocument();
  });

  it.each([['utc', 'UTC', 'Times in UTC'], ['local', 'Local', 'Local times']])(
    'names the time setting %s on desktop and phone', async (logTimes, short, line) => {
      app.value = { ...app.value, logTimes };
      const desktop = render(<DaemonLogView />);
      expect(screen.getByText(short)).toBeInTheDocument();
      await screen.findByText('No lines yet');
      desktop.unmount();
      app.value = { ...app.value, isPhone: true, activeTab: 'dashboard', setActiveTab: vi.fn(), runs: [], status: null };
      render(<DaemonLogView />);
      expect(screen.getByText(line)).toBeInTheDocument();
    });

  it('says Daemon stopped and never Live', async () => {
    app.value = { ...app.value, status: { daemon_connected: false }, serviceStatus: { status: 'stopped' } };
    render(<DaemonLogView />);
    expect(await screen.findByText('No lines yet')).toBeInTheDocument();
    expect(screen.getByText('Daemon stopped')).toBeInTheDocument();
    act(() => openStream.mock.lastCall![2].open());
    expect(screen.queryByText('Live')).not.toBeInTheDocument();
  });

  it('sends the level and offers a way out of an empty result', async () => {
    render(<DaemonLogView />);
    fireEvent.change(screen.getByRole('combobox', { name: 'Level' }), { target: { value: 'info' } });
    expect(await screen.findByText('No lines match these filters.')).toBeInTheDocument();
    expect(fetchPage.mock.lastCall![0]).toEqual({ q: '', level: 'info' });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(await screen.findByText('No lines yet')).toBeInTheDocument();
  });

  it('says that it failed and tries again', async () => {
    fetchPage.mockRejectedValueOnce(new Error('no'));
    render(<DaemonLogView />);
    expect(await screen.findByText('The daemon log could not be loaded.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('No lines yet')).toBeInTheDocument();
  });

  it('takes the focus and gives it back on Escape and on the cross', async () => {
    const user = userEvent.setup();
    function Harness() {
      const [open, setOpen] = React.useState(false);
      app.value = { ...app.value, daemonLogOpen: open, closeDaemonLog: () => setOpen(false) };
      return <><button type="button" onClick={() => setOpen(true)}>View log</button><DaemonLogView /></>;
    }
    render(<Harness />);
    const opener = screen.getByRole('button', { name: 'View log' });
    for (const close of [() => user.keyboard('{Escape}'), () => user.click(screen.getByRole('button', { name: 'Close' }))]) {
      await user.click(opener);
      const view = screen.getByRole('dialog', { name: 'Daemon log' });
      expect(view.contains(document.activeElement)).toBe(true);
      await close();
      await waitFor(() => expect(opener).toHaveFocus());
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    }
  });

  it('has the phone parts with the level filter only and a back button', async () => {
    app.value = { ...app.value, isPhone: true, activeTab: 'dashboard', setActiveTab: vi.fn(), runs: [], status: null };
    render(<DaemonLogView />);
    fireEvent.click(screen.getByRole('button', { name: 'Filters' }));
    expect(screen.getByRole('group', { name: 'Level' })).toBeInTheDocument();
    expect(screen.queryByRole('group', { name: 'Runner' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Show 0 lines' }));
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(app.value.closeDaemonLog).toHaveBeenCalled();
  });
});
