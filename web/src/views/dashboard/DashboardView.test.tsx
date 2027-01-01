import { fireEvent, render, screen, within } from '@testing-library/react';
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

const fetchMock = vi.fn();
beforeEach(() => {
  fetchMock.mockReset();
  fetchMock.mockImplementation(() => Promise.resolve(Response.json({ runs: [], total: 0 })));
  vi.stubGlobal('fetch', fetchMock);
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
    const { rerender } = render(<DashboardView {...props} />);
    expect(await screen.findByRole('button', { name: /Failed in 24 hours/i })).toBeInTheDocument();
    rerender(<DashboardView {...props} runs={[makeRun('after')]} />);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    rerender(<DashboardView {...props} isUnauthorized />);
    expect(screen.queryByRole('button', { name: /Failed in 24 hours/i })).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(1);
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
    expect(screen.getByText('7 free')).toBeInTheDocument();
    expect(screen.getByText('on 2 runners')).toBeInTheDocument();
    expect(screen.getByText('1 busy · 1 idle')).toBeInTheDocument();
    expect(screen.getByText('142')).toBeInTheDocument();
    expect(screen.queryByText('Available slots')).not.toBeInTheDocument();
    expect(screen.queryByText('Queued tasks')).not.toBeInTheDocument();

    const rows = screen.getAllByRole('row');
    expect(rows).toHaveLength(11); // 1 header + 10 rows max
    expect(screen.getByRole('img', { name: 'Queued' })).toBeInTheDocument();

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
    expect(within(rows[1]).getAllByRole('cell')[4]).toHaveTextContent('—');

    fireEvent.keyDown(rows[1], { key: 'Enter' });
    expect(onSelectRun).toHaveBeenCalledWith('run-1');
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

  it('renders Daemon offline state keeping past runs and showing em-dash for slots and active jobs', () => {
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
  });
});

describe('DashboardView 401 and loading states', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders Not signed in (401) state with em-dashes and no fake zeros', () => {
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
    expect(screen.queryByText('0%')).not.toBeInTheDocument();
    expect(screen.queryByText('Running')).not.toBeInTheDocument();
    expect(screen.getAllByText('—').length).toBeGreaterThanOrEqual(7);
  });

  it('renders Loading skeletons and hides View all while loading', () => {
    render(
      <DashboardView
        status={null}
        runs={[]}
        runners={[]}
        isLoading
        onSelectRun={vi.fn()}
      />
    );

    expect(screen.queryByRole('button', { name: /View all/i })).not.toBeInTheDocument();
    expect(screen.getAllByRole('row')).toHaveLength(7); // 1 header + 6 skeleton rows
  });
});
