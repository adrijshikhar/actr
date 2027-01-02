import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { RunnerInfo } from '@/lib/api';
import { TopBarProvider, useTopBarSlots } from '@/components/shell/TopBarSlots';
import { RunnersView } from '../RunnersView';
import { fetchRunnerEvents, openRunnerEventStream } from './runnerEventsApi';

vi.mock('./runnerEventsApi', async (load) => ({
  ...await load<typeof import('./runnerEventsApi')>(),
  fetchRunnerEvents: vi.fn(),
  openRunnerEventStream: vi.fn(),
}));

const fetchPage = vi.mocked(fetchRunnerEvents);

const app = vi.hoisted(() => ({ value: null as null | Record<string, unknown> }));
vi.mock('./useOptionalAppContext', async (load) => ({
  ...await load<typeof import('./useOptionalAppContext')>(),
  useOptionalAppContext: () => app.value,
}));

class Visible {
  constructor(private readonly callback: (entries: { isIntersecting: boolean }[]) => void) {}
  observe() { this.callback([{ isIntersecting: true }]); }
  unobserve() {}
  disconnect() {}
}

function useApp(over: Record<string, unknown> = {}) {
  app.value = {
    status: { daemon_connected: true, max_concurrent_jobs: 8, active_jobs: 2 }, serviceStatus: { status: 'running' },
    logTimes: 'utc', isPhone: false, activeTab: 'runners', setActiveTab: vi.fn(), isUnauthorized: false,
    isLoading: false, refreshHandlerRef: { current: null }, ...over,
  };
  return app.value;
}

beforeEach(() => {
  app.value = null;
  vi.stubGlobal('IntersectionObserver', Visible);
  fetchPage.mockReset();
  fetchPage.mockResolvedValue({ events: [], has_more: false, cursor: 0 });
  vi.mocked(openRunnerEventStream).mockReturnValue(vi.fn());
});

const SAMPLE_RUNNERS: RunnerInfo[] = [
  {
    name: 'actr-mac-01',
    repo: 'adrijshikhar/actr',
    labels: ['self-hosted', 'macOS'],
    max_concurrency: 4,
    active_slots: 2,
    queued_jobs: 3,
    status: 'busy',
  },
  {
    name: 'aim-mac-01',
    repo: 'adrijshikhar/aim',
    labels: ['self-hosted'],
    max_concurrency: 1,
    active_slots: 0,
    queued_jobs: 0,
    status: 'idle',
  },
];

/** The count rolls in its own element. */
const wholeText = (text: string) => (_: string, element: Element | null) =>
  element?.textContent === text && [...element.children].every((child) => child.textContent !== text);

describe('RunnersView', () => {
  it('shows the slot summary and one card per runner without labels or queued counts', async () => {
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    expect(screen.getByText(wholeText('2 of 5 slots in use'))).toBeInTheDocument();
    expect(screen.getByText('1 busy · 1 idle')).toBeInTheDocument();
    expect(screen.getByTitle('actr-mac-01')).toBeInTheDocument();
    expect(screen.getByText('2 free')).toBeInTheDocument();
    expect(screen.getByText('of 4 slots')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Busy' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Idle' })).toBeInTheDocument();
    expect(screen.queryByText(/queued/i)).not.toBeInTheDocument();
    expect(await screen.findByText('No entries yet')).toBeInTheDocument();
  });

  it('shows Offline, -- and "Daemon is stopped" without Live while the daemon is stopped', async () => {
    useApp({ status: { daemon_connected: false }, serviceStatus: { status: 'stopped' } });
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    expect(screen.getByText('Daemon is stopped')).toBeInTheDocument();
    expect(screen.queryByText(/slots in use/)).not.toBeInTheDocument();
    expect(screen.getAllByRole('img', { name: 'Offline' })).toHaveLength(2);
    expect(screen.queryByText('2 free')).not.toBeInTheDocument();
    expect(screen.getAllByText('--').length).toBeGreaterThanOrEqual(4);
    await screen.findByText('No entries yet');
    act(() => vi.mocked(openRunnerEventStream).mock.lastCall![2].open());
    expect(screen.queryByText('Live')).not.toBeInTheDocument();
  });

  it('sends each level as its own value', async () => {
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    const select = screen.getByRole('combobox', { name: 'Level' });
    expect([...select.querySelectorAll('option')].map((o) => o.textContent)).toEqual(['All levels', 'Info', 'Warning', 'Error']);
    for (const level of ['info', 'warning', 'error']) {
      fireEvent.change(select, { target: { value: level } });
      await waitFor(() => expect(fetchPage.mock.lastCall![0].level).toBe(level));
    }
  });

  it('shows the newest 4 entries on the phone and opens the log with View all', async () => {
    const context = useApp({ isPhone: true });
    const events = [1, 2, 3, 4].map((id) => ({ id, at: `2027-01-01T19:29:1${id}Z`, last_at: `2027-01-01T19:29:1${id}Z`,
      level: 'info' as const, runner: 'mac', message: `Entry ${id}`, count: 1 }));
    fetchPage.mockResolvedValue({ events, has_more: true, cursor: 4 });
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    expect(screen.getByText(wholeText('2 of 5 slots in use'))).toBeInTheDocument();
    expect(await screen.findByText('Entry 4')).toBeInTheDocument();
    expect(screen.getAllByText(/^Entry /).map((el) => el.textContent)).toEqual(['Entry 1', 'Entry 2', 'Entry 3', 'Entry 4']);
    expect(fetchPage.mock.lastCall![1]).toEqual({ limit: 4 });
    expect(screen.queryByRole('log')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'View all' }));
    expect(context.setActiveTab).toHaveBeenCalledWith('runner-log');
  });

  it.each([['utc', 'UTC', 'Times in UTC'], ['local', 'Local', 'Local times']])(
    'names the time setting %s on the card and on the phone log page', async (logTimes, short, line) => {
      useApp({ logTimes });
      const desktop = render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
      expect(screen.getByText(short)).toBeInTheDocument();
      await screen.findByText('No entries yet');
      desktop.unmount();
      useApp({ logTimes, isPhone: true, activeTab: 'runner-log' });
      const Sub = () => <p>{useTopBarSlots().options.sub}</p>;
      render(<TopBarProvider><RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} /><Sub /></TopBarProvider>);
      expect(await screen.findByText(line)).toBeInTheDocument();
    });

  it('filters the phone log in a drawer and removes a filter with its chip', async () => {
    useApp({ isPhone: true, activeTab: 'runner-log' });
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    await screen.findByText('No entries yet');
    fireEvent.click(screen.getByRole('button', { name: 'Filters' }));
    const drawer = screen.getByRole('dialog', { name: 'Filter entries' });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Warning' }));
    fireEvent.click(within(drawer).getByRole('button', { name: 'aim-mac-01' }));
    await waitFor(() => expect(fetchPage.mock.lastCall![0]).toEqual({ q: '', runner: 'aim-mac-01', level: 'warning' }));
    fireEvent.click(await within(drawer).findByRole('button', { name: 'Show 0 entries' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    fireEvent.click(screen.getByRole('button', { name: 'Remove filter Warning' }));
    await waitFor(() => expect(fetchPage.mock.lastCall![0].level).toBe(''));
    fireEvent.click(screen.getByRole('button', { name: 'Filters' }));
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    await waitFor(() => expect(fetchPage.mock.lastCall![0].runner).toBe(''));
  });

  it('renders empty state with no fake data when runners list is empty', async () => {
    render(<RunnersView runners={[]} onRefresh={vi.fn()} />);

    expect(screen.getByText('No runners configured')).toBeInTheDocument();
    expect(screen.queryByText(/slots in use/i)).not.toBeInTheDocument();
    expect(screen.getByRole('log', { name: 'Runner log' })).toBeInTheDocument();
    expect(await screen.findByText('No entries yet')).toBeInTheDocument();
  });

  it('renders loading skeletons when loading with no runners yet', async () => {
    const { container } = render(<RunnersView runners={[]} onRefresh={vi.fn()} isLoading />);
    expect(screen.queryByText('No runners configured')).not.toBeInTheDocument();
    expect(container.querySelectorAll('.animate-pulse').length).toBeGreaterThan(0);
    expect(await screen.findByText('No entries yet')).toBeInTheDocument();
  });

  it('cancels a page request immediately when a search changes and debounces the new query', async () => {
    fetchPage.mockImplementationOnce(() => new Promise(() => {}));
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    const firstSignal = fetchPage.mock.calls[0][2];
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'session' } });
    expect(firstSignal.aborted).toBe(true);
    expect(fetchPage).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(fetchPage).toHaveBeenCalledTimes(2));
    expect(fetchPage.mock.calls[1][0].q).toBe('session');
    expect(await screen.findByText('No entries match these filters.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(await screen.findByText('No entries yet')).toBeInTheDocument();
  });

  it('copies loaded entries and preserves them in full screen', async () => {
    fetchPage.mockResolvedValueOnce({
      events: [{ id: 1, at: '2027-01-01T13:25:01Z', last_at: '2027-01-01T13:26:02Z', level: 'warning',
        runner: 'daemon', message: 'GitHub closed the session', count: 2 }],
      has_more: false,
      cursor: 1,
    });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    expect(await screen.findByText('GitHub closed the session')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Warning' })).toBeInTheDocument();
    expect(screen.getByText('2 times')).toHaveAttribute('title', 'Last seen 2027-01-01 13:26:02');

    fireEvent.click(screen.getByRole('button', { name: 'Copy' }));
    expect(writeText).toHaveBeenCalledWith('2027-01-01 13:25:01\tWarning\tdaemon\tGitHub closed the session\t2 times');
    expect(await screen.findByText('Runner log copied.')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Full screen' }));
    expect(screen.getByRole('dialog', { name: 'Runner log' })).toBeInTheDocument();
    expect(screen.getByText('GitHub closed the session')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Exit full screen' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.getByText('GitHub closed the session')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Full screen' })).toHaveFocus());
  });
  it('keeps the same line in view when it prefetches an older page', async () => {
    const events = (first: number, count: number) => Array.from({ length: count }, (_, index) => ({
      id: first + index, at: '2027-01-01T13:25:01Z', last_at: '2027-01-01T13:25:01Z',
      level: 'info' as const, runner: 'daemon', message: `Entry ${first + index}`, count: 1,
    }));
    fetchPage.mockResolvedValueOnce({ events: events(151, 150), has_more: true, cursor: 300 });
    let completePage: (page: Awaited<ReturnType<typeof fetchRunnerEvents>>) => void = () => {};
    fetchPage.mockImplementationOnce(() => new Promise((resolve) => { completePage = resolve; }));
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);
    const log = screen.getByRole('log', { name: 'Runner log' });
    Object.defineProperties(log, {
      clientHeight: { get: () => 400 },
      scrollHeight: { get: () => {
        const rows = log.firstElementChild as HTMLDivElement;
        return parseInt(rows.style.paddingTop, 10) + rows.childElementCount * 24 + parseInt(rows.style.paddingBottom, 10);
      } },
    });

    await screen.findByText('Entry 300');
    expect(fetchPage).toHaveBeenCalledTimes(1);
    expect(log.scrollTop).toBe(4400);
    log.scrollTop = 3575;
    fireEvent.scroll(log);
    expect(log.scrollTop).toBe(3575);
    expect(fetchPage).toHaveBeenCalledTimes(2);
    expect(screen.getByText('Entry 250')).toBeInTheDocument();
    fireEvent.scroll(log);
    expect(fetchPage).toHaveBeenCalledTimes(2);
    await act(async () => completePage({ events: events(101, 50), has_more: true, cursor: 300 }));
    expect(log.scrollTop).toBe(4775);
    expect(screen.getByText('Entry 250')).toBeInTheDocument();

    const stream = vi.mocked(openRunnerEventStream).mock.lastCall![2];
    act(() => stream.event(events(301, 1)[0], 301));
    expect(log.scrollTop).toBe(4775);
    fireEvent.click(screen.getByRole('button', { name: '1 new entry' }));
    expect(log.scrollTop).toBe(5624);
    expect(screen.getByText('Entry 301')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '1 new entry' })).not.toBeInTheDocument();
  });

});

describe('RunnersView without runner details', () => {
  it('does not say there are no runners when the status counts some, or is missing', () => {
    useApp({ status: { total_runners: 2, daemon_connected: true } });
    const { rerender } = render(<RunnersView runners={[]} onRefresh={vi.fn()} />);
    expect(screen.queryByText('No runners configured')).not.toBeInTheDocument();
    useApp({ status: null });
    rerender(<RunnersView runners={[]} onRefresh={vi.fn()} />);
    expect(screen.queryByText('No runners configured')).not.toBeInTheDocument();
    useApp({ status: { total_runners: 0, daemon_connected: true } });
    rerender(<RunnersView runners={[]} onRefresh={vi.fn()} />);
    expect(screen.getByText('No runners configured')).toBeInTheDocument();
  });
});
