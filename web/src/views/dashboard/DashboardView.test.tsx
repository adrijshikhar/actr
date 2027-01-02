import type * as React from 'react';
import { fireEvent, waitFor, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RunnerInfo, RunRecord, StatusResponse } from '@/lib/api';
import { DashboardView } from '../DashboardView';

const BASE_STATUS: StatusResponse = {
  version: 'v0.4.1',
  daemon_connected: true,
  active_jobs: 1,
  total_runners: 2,
  max_concurrent_jobs: 8,
  host_cpu: 22.0,
  host_mem_used: 15.4 * 1024 ** 3,
  host_mem_total: 24 * 1024 ** 3,
  uptime_seconds: 273600,
};

const BASE_RUNNERS: RunnerInfo[] = [
  { repo: 'org/actr', name: 'r1', labels: ['self-hosted'], max_concurrency: 4, active_slots: 1, status: 'busy' },
  { repo: 'org/aim', name: 'r2', labels: ['self-hosted'], max_concurrency: 4, active_slots: 0, status: 'idle' },
];

function makeRun(id: string, overrides: Partial<RunRecord> = {}): RunRecord {
  return {
    id,
    name: `Run ${id}`,
    workflow: `Workflow ${id}`,
    repo: 'org/actr',
    repo_alias: 'actr',
    owner: 'org',
    status: 'success',
    started_at: new Date(Date.now() - 120_000).toISOString(),
    ended_at: new Date(Date.now() - 60_000).toISOString(),
    duration_sec: 60,
    driver: 'host',
    ...overrides,
  };
}

// The rolling digits render every digit of the column; the tests read the value.
vi.mock('@/components/ui/rolling-count', () => ({
  RollingCount: ({ value }: { value: number | null }) => <>{value ?? '--'}</>,
}));

const app = vi.hoisted(() => ({ ctx: null as Record<string, unknown> | null }));
vi.mock('@/context/AppContext', () => ({
  useAppContext: () => {
    if (!app.ctx) throw new Error('no provider');
    return app.ctx;
  },
}));

function card(title: string): HTMLElement {
  return screen.getByText(title, { exact: true }).closest<HTMLElement>('[class*="rounded-md"]')!;
}

const fetchMock = vi.fn();
beforeEach(() => {
  fetchMock.mockReset();
  fetchMock.mockImplementation(() => Promise.resolve(Response.json({ runs: [], total: 0 })));
  vi.stubGlobal('fetch', fetchMock);
  app.ctx = null;
});
afterEach(() => vi.unstubAllGlobals());

describe('DashboardView metrics and recent runs', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('does not reload the count for an unchanged poll or retain it after losing access', async () => {
    const props = {
      status: BASE_STATUS, runs: [makeRun('before')], runners: BASE_RUNNERS,
      totalRunsCount: 101, onSelectRun: vi.fn(),
    };
    const runCalls = () => fetchMock.mock.calls.filter(([url]) => url !== '/api/name').length;
    const { rerender } = render(<DashboardView {...props} />);
    expect(await screen.findByRole('button', { name: /Failed in 24 hours/i })).toBeInTheDocument();
    rerender(<DashboardView {...props} runs={[makeRun('after')]} />);
    expect(runCalls()).toBe(1);

    rerender(<DashboardView {...props} isUnauthorized />);
    expect(screen.queryByRole('button', { name: /Failed in 24 hours/i })).not.toBeInTheDocument();
    expect(runCalls()).toBe(1);
  });

  it('uses server totalRunsCount, renders slots ring without %, and clicks Failed in 24 hours', async () => {
    const user = userEvent.setup();
    const onOpenHistoryWithStatus = vi.fn();
    const onSelectRun = vi.fn();
    fetchMock.mockImplementation(() => Promise.resolve(Response.json({ runs: [makeRun('sample')], total: 137 })));
    const runs = Array.from({ length: 12 }, (_, idx) =>
      makeRun(`run-${idx + 1}`, {
        status: idx < 2 ? 'failed' : idx === 2 ? 'queued' : 'success',
        driver: idx === 0 ? '' : 'host',
      })
    );

    render(
      <DashboardView
        status={BASE_STATUS}
        runs={runs}
        runners={BASE_RUNNERS}
        totalRunsCount={142}
        serviceStatus={{ status: 'running' }}
        onSelectRun={onSelectRun}
        onOpenHistoryWithStatus={onOpenHistoryWithStatus}
      />
    );

    expect(screen.getByText('1/8')).toBeInTheDocument();
    expect(card('Slots')).toHaveTextContent('7free');
    expect(screen.getByText('on 2 runners')).toBeInTheDocument();
    expect(screen.getByText('1 busy · 1 idle')).toBeInTheDocument();
    expect(screen.getByText('142')).toBeInTheDocument();
    expect(screen.queryByText('Available slots')).not.toBeInTheDocument();
    expect(screen.queryByText('Queued tasks')).not.toBeInTheDocument();

    const rows = screen.getAllByRole('row');
    expect(rows).toHaveLength(13); // 1 header + all 12
    expect(screen.getByRole('img', { name: 'Queued' })).toBeInTheDocument();
    expect(screen.queryByText('Action')).not.toBeInTheDocument();
    expect(screen.queryByText('View', { exact: true })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Driver info' })).toBeInTheDocument();
    expect(screen.getByText('CPU', { exact: true })).toBeInTheDocument();
    expect(screen.getByText('Memory', { exact: true })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Slots info' })).toBeInTheDocument();

    const failedTile = await screen.findByRole('button', { name: /Failed in 24 hours/i });
    expect(within(failedTile).getByText('137')).toBeInTheDocument();
    const request = new URL(fetchMock.mock.calls[0][0], 'http://localhost');
    expect(request.searchParams.get('limit')).toBe('1');
    expect(request.searchParams.get('status')).toBe('failed');
    const cutoff = request.searchParams.get('ended_since');
    expect(cutoff).not.toBeNull();
    expect(Math.abs(Date.now() - Date.parse(cutoff!) - 24 * 60 * 60 * 1000)).toBeLessThan(10_000);
    await user.click(failedTile);
    expect(onOpenHistoryWithStatus).toHaveBeenCalledWith('failed', cutoff);
    expect(within(rows[1]).getAllByRole('cell')[4]).toHaveTextContent('--');

    fireEvent.keyDown(rows[1], { key: 'Enter' });
    expect(onSelectRun).toHaveBeenCalledWith('run-1');
  });
});

describe('DashboardView recent runs fill the card', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  const show = (count: number, extra: Partial<React.ComponentProps<typeof DashboardView>> = {}) =>
    render(
      <DashboardView
        status={BASE_STATUS} runs={Array.from({ length: count }, (_, i) => makeRun(`f${i}`))}
        runners={BASE_RUNNERS} onSelectRun={vi.fn()} {...extra}
      />
    );

  it.each([[500, 13], [320, 8], [2000, 20]])('draws the whole rows that fit into %i px: %i', (height, rows) => {
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(height);
    show(25);
    expect(screen.getAllByRole('row')).toHaveLength(rows + 1);
  });

  it('draws as many skeleton rows as rows fit', () => {
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(500);
    show(0, { status: null, isLoading: true });
    expect(screen.getAllByRole('row')).toHaveLength(14);
  });
});

describe('DashboardView empty and first-start states', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders Empty state with Get started and hides View all', async () => {
    const user = userEvent.setup();
    const onOpenSettings = vi.fn();
    render(
      <DashboardView
        status={{ ...BASE_STATUS, active_jobs: 0 }}
        runs={[]}
        runners={BASE_RUNNERS}
        totalRunsCount={0}
        serviceStatus={{ status: 'running' }}
        onSelectRun={vi.fn()}
        onOpenSettings={onOpenSettings}
      />
    );

    expect(screen.getByText('No runs yet')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /View all/i })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Get started/i }));
    expect(onOpenSettings).toHaveBeenCalledWith('help');
  });

  it('renders First start state when there are 0 runners', () => {
    render(
      <DashboardView
        status={{ ...BASE_STATUS, total_runners: 0, active_jobs: 0, daemon_connected: false }}
        runs={[]}
        runners={[]}
        totalRunsCount={0}
        serviceStatus={{ status: 'stopped' }}
        onSelectRun={vi.fn()}
      />
    );

    expect(screen.getByText('Connect a repository')).toBeInTheDocument();
    expect(screen.getByText('actr register')).toBeInTheDocument();
    expect(screen.getByText('Stopped')).toBeInTheDocument();
    expect(screen.getByText('Not running')).toBeInTheDocument();
    expect(card('Slots')).toHaveTextContent('No runners');
    expect(screen.queryByRole('button', { name: /Runners/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reload' })).not.toBeInTheDocument();
    expect(card('Active jobs')).toHaveTextContent('--');
  });
});

describe('DashboardView offline state', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('shows a terminal-started daemon as running, and uses a dash for unavailable CPU', async () => {
    render(
      <DashboardView
        status={{ ...BASE_STATUS, host_cpu: null }}
        runs={[]}
        runners={BASE_RUNNERS}
        serviceStatus={{ status: 'not installed' }}
        onSelectRun={vi.fn()}
      />
    );

    expect(screen.getByText('Running')).toBeInTheDocument();
    expect(screen.getByText('1/8')).toBeInTheDocument();
    expect(screen.queryByText('100.0% idle')).not.toBeInTheDocument();
    expect(screen.queryByText('All cores, live')).not.toBeInTheDocument();
    expect(await screen.findByRole('button', { name: /Failed in 24 hours/i })).toBeInTheDocument();
  });

  it('renders Daemon offline state keeping past runs and showing -- for slots and active jobs', () => {
    render(
      <DashboardView
        status={{ ...BASE_STATUS, daemon_connected: false, active_jobs: 0 }}
        runs={[makeRun('offline-1')]}
        runners={BASE_RUNNERS}
        totalRunsCount={12}
        serviceStatus={{ status: 'stopped' }}
        onSelectRun={vi.fn()}
      />
    );

    expect(screen.getByText('Stopped')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Slots unknown' })).toBeInTheDocument();
    expect(screen.getByText('12')).toBeInTheDocument();
    expect(screen.getByText('Workflow offline-1')).toBeInTheDocument();
    expect(card('Slots')).toHaveTextContent('No jobs run');
    expect(card('Active jobs')).toHaveTextContent('--');
    expect(screen.getByRole('button', { name: 'Manage' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Start daemon' })).not.toBeInTheDocument();
  });
});

describe('DashboardView 401 and loading states', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders Not signed in (401) state with -- and no fake zeros', () => {
    render(
      <DashboardView
        status={null}
        runs={[]}
        runners={[]}
        totalRunsCount={0}
        isUnauthorized
        onSelectRun={vi.fn()}
      />
    );

    expect(screen.getByRole('img', { name: 'Slots unknown' })).toBeInTheDocument();
    expect(screen.queryByText('0')).not.toBeInTheDocument();
    expect(screen.queryByText('Running')).not.toBeInTheDocument();
    expect(screen.queryByText('—')).not.toBeInTheDocument();
    // 4 cards, 4 counts, ring and runs body
    expect(screen.getAllByText('--').length).toBeGreaterThanOrEqual(10);
    expect(screen.queryByRole('button', { name: 'Reload' })).not.toBeInTheDocument();
  });

  it('renders Loading skeletons with reload disabled', () => {
    render(
      <DashboardView
        status={null}
        runs={[]}
        runners={[]}
        isLoading
        onSelectRun={vi.fn()}
      />
    );

    expect(screen.getByRole('button', { name: 'Reload' })).toBeDisabled();
    expect(screen.getAllByRole('row')).toHaveLength(21); // 1 header + 20 skeleton rows (height unknown)
  });
});

describe('DashboardView phone', () => {
  const phone = (extra: Partial<React.ComponentProps<typeof DashboardView>> = {}) => {
    const setActiveTab = vi.fn();
    app.ctx = { isPhone: true, lastRefreshed: new Date(2027, 0, 1, 19, 30), setActiveTab, refreshRuns: vi.fn() };
    render(
      <DashboardView
        status={BASE_STATUS}
        runs={Array.from({ length: 8 }, (_, i) => makeRun(`p${i}`))}
        runners={BASE_RUNNERS}
        totalRunsCount={8}
        serviceStatus={{ status: 'running' }}
        onSelectRun={vi.fn()}
        {...extra}
      />
    );
    return { setActiveTab };
  };

  it('shows the slots card, two counts, 5 runs, host rows and the refresh time', async () => {
    const user = userEvent.setup();
    const { setActiveTab } = phone();

    expect(screen.getByText('on 2 runners · 1 busy')).toBeInTheDocument();
    expect(screen.getByText('Failed in 24 h')).toBeInTheDocument();
    expect(screen.queryByText('Runs in history')).not.toBeInTheDocument();
    expect(screen.getAllByText(/^Workflow p/)).toHaveLength(5);
    expect(screen.getByText('15.4 of 24 GB')).toBeInTheDocument();
    expect(screen.getByText('22.0%')).toBeInTheDocument();
    expect(screen.getByText('Refreshed 19:30:00')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /5 free|7 free/ }));
    expect(setActiveTab).toHaveBeenCalledWith('runners');
  });

  it('says Not running when the daemon is stopped', () => {
    phone({ status: { ...BASE_STATUS, daemon_connected: false }, serviceStatus: { status: 'stopped' } });

    expect(screen.getByText('Not running')).toBeInTheDocument();
    expect(screen.getByText('on 2 runners')).toBeInTheDocument();
    expect(card('Active jobs')).toHaveTextContent('--');
    expect(screen.getByText('Stopped')).toBeInTheDocument();
  });

  it('leaves everything to the shell note when not signed in', () => {
    phone({ status: null, runs: [], runners: [], isUnauthorized: true });

    expect(screen.queryByText('Slots')).not.toBeInTheDocument();
    expect(screen.queryByText('Recent runs')).not.toBeInTheDocument();
  });

  it('shows only the connect card on first start', () => {
    phone({ status: { ...BASE_STATUS, total_runners: 0, active_jobs: 0 }, runs: [], runners: [], totalRunsCount: 0 });

    expect(screen.getByText('Run this on the computer, in the folder of the repository:')).toBeInTheDocument();
    expect(screen.getByText('actr register')).toBeInTheDocument();
    expect(screen.queryByText('Slots')).not.toBeInTheDocument();
  });
});

describe('DashboardView after failed requests', () => {
  it('does not say No runners when only the runner details are missing', () => {
    render(<DashboardView status={BASE_STATUS} runs={[makeRun('a')]} runners={[]} onSelectRun={vi.fn()} />);
    expect(card('Slots')).not.toHaveTextContent('No runners');
    expect(card('Slots')).toHaveTextContent('on 2 runners');
  });

  it.each([false, true])('shows no first-start text before a history answer (phone %s)', (isPhone) => {
    app.ctx = { isPhone, runsSnapshotReady: false, refreshRuns: vi.fn() };
    render(
      <DashboardView
        status={{ ...BASE_STATUS, total_runners: 0, active_jobs: 0 }}
        runs={[]} runners={[]} totalRunsCount={0} onSelectRun={vi.fn()}
      />
    );
    expect(screen.queryByText('Connect a repository')).not.toBeInTheDocument();
    expect(screen.queryByText('actr register')).not.toBeInTheDocument();
    expect(screen.queryByText('No runs yet')).not.toBeInTheDocument();
    expect(screen.getByText('Recent runs')).toBeInTheDocument();
  });

  it('gives each memory number its unit on the phone when the units differ', () => {
    app.ctx = { isPhone: true, refreshRuns: vi.fn() };
    render(
      <DashboardView
        status={{ ...BASE_STATUS, host_mem_used: 512 * 1024 ** 2, host_mem_total: 8 * 1024 ** 3 }}
        runs={[makeRun('a')]} runners={BASE_RUNNERS} onSelectRun={vi.fn()}
      />
    );
    expect(screen.getByText('512 MB of 8 GB')).toBeInTheDocument();
  });
});

describe('DashboardView unencrypted connection note', () => {
  it('Dashboard shows the note only when unencrypted', async () => {
    let unencrypted = false;
    let failName = false;
    fetchMock.mockImplementation((url: string) => {
      if (url === '/api/name') {
        if (failName) return Promise.reject(new TypeError('offline'));
        return Promise.resolve(Response.json({
          name: 'box', own_name: false, runner_version: '', web_version: '0.5.0', role: 'admin', unencrypted,
        }));
      }
      return Promise.resolve(Response.json({ runs: [], total: 0 }));
    });

    const { unmount } = render(
      <DashboardView status={BASE_STATUS} runs={[]} runners={BASE_RUNNERS} onSelectRun={vi.fn()} />
    );
    await screen.findByText('Recent runs');
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith('/api/name', expect.anything()));
    expect(screen.queryByText('This connection is not encrypted')).not.toBeInTheDocument();
    unmount();

    unencrypted = true;
    const { unmount: unmount2 } = render(
      <DashboardView status={BASE_STATUS} runs={[]} runners={BASE_RUNNERS} onSelectRun={vi.fn()} />
    );
    const note = await screen.findByRole('status');
    expect(note).toHaveTextContent('This connection is not encrypted');
    expect(note).toHaveTextContent(
      'Others in this network can read your access key. Use an HTTPS address, or set allow_http in web.yaml if you trust the network.'
    );
    unmount2();

    failName = true;
    render(<DashboardView status={BASE_STATUS} runs={[]} runners={BASE_RUNNERS} onSelectRun={vi.fn()} />);
    await screen.findByText('Recent runs');
    expect(screen.queryByText('This connection is not encrypted')).not.toBeInTheDocument();
  });
});
