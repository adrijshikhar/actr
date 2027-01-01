import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { RunnerInfo } from '@/lib/api';
import { RunnersView } from '../RunnersView';
import { fetchRunnerEvents, openRunnerEventStream } from './runnerEventsApi';

vi.mock('./runnerEventsApi', async (load) => ({
  ...await load<typeof import('./runnerEventsApi')>(),
  fetchRunnerEvents: vi.fn(),
  openRunnerEventStream: vi.fn(),
}));

const fetchPage = vi.mocked(fetchRunnerEvents);

beforeEach(() => {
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

describe('RunnersView', () => {
  it('renders summary card and compact RunnerCards without labels, queued badges, or refresh button', async () => {
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);

    expect(screen.getByText('2 of 5 slots in use')).toBeInTheDocument();
    expect(screen.getByText('1 busy · 1 idle')).toBeInTheDocument();

    expect(screen.getByTitle('actr-mac-01')).toBeInTheDocument();
    expect(screen.getByText('2/4')).toBeInTheDocument();
    expect(screen.getByText('2 free')).toBeInTheDocument();
    expect(screen.getByText('of 4 slots')).toBeInTheDocument();
    expect(screen.getByText('Busy')).toBeInTheDocument();

    expect(screen.getByTitle('aim-mac-01')).toBeInTheDocument();
    expect(screen.getByText('0/1')).toBeInTheDocument();
    expect(screen.getByText('1 free')).toBeInTheDocument();
    expect(screen.getByText(/^of 1 slots?$/)).toBeInTheDocument();
    expect(screen.getByText('Idle')).toBeInTheDocument();

    expect(screen.queryByRole('button', { name: /Refresh/i })).not.toBeInTheDocument();
    expect(screen.queryByText(/Registered Runners/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/Labels/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/queued/i)).not.toBeInTheDocument();
    expect(screen.getByRole('log', { name: 'Runner log' })).toBeInTheDocument();
    expect(await screen.findByText('No entries yet')).toBeInTheDocument();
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

    fireEvent.click(screen.getByRole('button', { name: 'Copy runner log' }));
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
        return parseInt(rows.style.paddingTop, 10) + rows.childElementCount * 20 + parseInt(rows.style.paddingBottom, 10);
      } },
    });

    await screen.findByText('Entry 300');
    expect(fetchPage).toHaveBeenCalledTimes(1);
    expect(log.scrollTop).toBe(3600);
    log.scrollTop = 2987;
    fireEvent.scroll(log);
    expect(log.scrollTop).toBe(2987);
    expect(fetchPage).toHaveBeenCalledTimes(2);
    expect(screen.getByText('Entry 250')).toBeInTheDocument();
    fireEvent.scroll(log);
    expect(fetchPage).toHaveBeenCalledTimes(2);
    await act(async () => completePage({ events: events(101, 50), has_more: true, cursor: 300 }));
    expect(log.scrollTop).toBe(3987);
    expect(screen.getByText('Entry 250')).toBeInTheDocument();

    const stream = vi.mocked(openRunnerEventStream).mock.lastCall![2];
    act(() => stream.event(events(301, 1)[0], 301));
    expect(log.scrollTop).toBe(3987);
    fireEvent.click(screen.getByRole('button', { name: '1 new entry' }));
    expect(log.scrollTop).toBe(4620);
    expect(screen.getByText('Entry 301')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '1 new entry' })).not.toBeInTheDocument();
  });

});
