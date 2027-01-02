import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { StatusResponse, TelemetrySample } from '@/lib/api';
import * as api from '@/lib/api';
import * as sse from '@/lib/sse';
import { HostVitalsView } from '../HostVitalsView';
import { hasRunningJobs, mapTelemetrySample, TIME_WINDOWS } from './vitalsUtils';
import { buildAxis, memoryAxis, timeIndexes } from './vitalsScale';

class ResizeObserverMock {
  observe() {}
  unobserve() {}
  disconnect() {}
}

function makeSample(overrides: Partial<TelemetrySample> = {}): TelemetrySample {
  return {
    timestamp: '2027-01-02T10:00:00Z',
    pid: 123,
    pgid: 123,
    process_count: 4,
    step_cpu: 10,
    step_rss_bytes: 100,
    step_elapsed_sec: 15,
    disk_used_bytes: 186 * 1024 ** 3,
    disk_free_bytes: 308 * 1024 ** 3,
    disk_total_bytes: 494 * 1024 ** 3,
    disk_used_ratio: 0.376,
    disk_write_rate: 18 * 1024 ** 2,
    disk_inodes_free: 1000,
    net_rx_rate: 12 * 1024 ** 2,
    net_tx_rate: 2.3 * 1024 ** 2,
    host_cpu: 22.0,
    host_mem_used: 15.4 * 1024 ** 3,
    host_mem_total: 24 * 1024 ** 3,
    host_load_1m: 1.44,
    ...overrides,
  };
}

const ACTIVE_STATUS: StatusResponse = {
  version: 'v0.4.1',
  daemon_connected: true,
  active_jobs: 2,
  total_runners: 2,
  host_cpu: 22.0,
  host_mem_used: 15.4 * 1024 ** 3,
  host_mem_total: 24 * 1024 ** 3,
  uptime_seconds: 3600,
};

describe('time labels', () => {
  it.each([7, 9, 11, 12, 60, 300])('are never close together (%i samples)', (length) => {
    const indexes = timeIndexes(length, 6);
    const gaps = indexes.slice(1).map((index, i) => (index - indexes[i]) / (length - 1));
    expect([indexes[0], indexes.at(-1)]).toEqual([0, length - 1]);
    // 390 px is the plot at a window of 768 px, 60 px a label with its space.
    expect(Math.min(...gaps) * 390).toBeGreaterThan(60);
  });
});

describe('vitalsUtils mapping', () => {
  it('copies disk_used_ratio cleanly and detects active job state', () => {
    const mapped = mapTelemetrySample({ disk_used_ratio: 0.42, host_cpu: 31.5 });
    expect(mapped.disk_used_ratio).toBe(0.42);
    expect(hasRunningJobs({ ...ACTIVE_STATUS, active_jobs: 0 })).toBe(false);
    expect(hasRunningJobs(ACTIVE_STATUS)).toBe(true);
  });
});

describe('HostVitalsView states and stream lifecycle', () => {
  beforeEach(() => {
    vi.stubGlobal('ResizeObserver', ResizeObserverMock);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('shows -- and Measured while a job runs when active_jobs <= 0', async () => {
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    const unsub = vi.fn();
    vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(unsub);

    const { unmount } = render(
      <HostVitalsView status={{ ...ACTIVE_STATUS, active_jobs: 0 }} />
    );

    await waitFor(() => expect(api.fetchMetricsHistory).toHaveBeenCalledWith(500, undefined, expect.any(AbortSignal)));
    expect(screen.getAllByText('Measured while a job runs')).toHaveLength(4);
    expect(screen.getAllByText('--')).toHaveLength(4);
    expect(screen.queryByText('—')).not.toBeInTheDocument();
    expect(screen.queryByText('0 B/s')).not.toBeInTheDocument();
    expect(screen.queryByText('Live Vitals')).not.toBeInTheDocument();

    unmount();
    expect(unsub).toHaveBeenCalledTimes(1);
  });

  it('does not invent job telemetry in the initial status sample', async () => {
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([]);
    vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(vi.fn());
    render(<HostVitalsView status={ACTIVE_STATUS} />);
    await waitFor(() => expect(api.fetchMetricsHistory).toHaveBeenCalled());
    expect(screen.queryByText('Load 0.00 over 1 minute')).not.toBeInTheDocument();
    expect(screen.queryByText('0 B/s')).not.toBeInTheDocument();
  });

  it('pre-fills history, shows active Disk write & Network values, and toggles pause', async () => {
    const user = userEvent.setup();
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(vi.fn());

    render(<HostVitalsView status={ACTIVE_STATUS} />);

    expect(await screen.findByText('Load 1.44 over 1 minute')).toBeInTheDocument();
    expect(screen.getByText('186 GB of 494 GB used on disk')).toBeInTheDocument();
    expect(screen.getByText('RX 12 MB/s · TX 2.3 MB/s')).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Time window range' })).toHaveValue('300');

    await user.click(screen.getByRole('button', { name: 'Pause metrics stream' }));
    expect(screen.getByRole('combobox', { name: 'Auto-refresh interval' })).toHaveValue('off');
    expect(screen.getByRole('button', { name: 'Resume live metrics stream' })).toBeInTheDocument();
    expect(screen.getByText('RX 12 MB/s · TX 2.3 MB/s')).toBeInTheDocument();
  });

  it('shows the latest value in each chart head', async () => {
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(vi.fn());
    render(<HostVitalsView status={ACTIVE_STATUS} />);
    expect(await screen.findByText('22.0%')).toBeInTheDocument();
    expect(screen.getByText('15.4 GB')).toBeInTheDocument();
    expect(screen.getByText('18 MB/s')).toBeInTheDocument();
  });

  it('phone: one card per metric, short captions, no interval select', async () => {
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(vi.fn());
    render(<HostVitalsView status={ACTIVE_STATUS} isPhone />);
    expect(await screen.findByText('8.6 GB free of 24 GB')).toBeInTheDocument();
    expect(screen.getByText('186 of 494 GB used')).toBeInTheDocument();
    expect(screen.getByText('RX 12 · TX 2.3 MB/s')).toBeInTheDocument();
    expect(screen.getByText('14.3')).toBeInTheDocument();
    for (const name of ['CPU', 'Memory', 'Disk write', 'Network']) {
      expect(screen.getByRole('heading', { name })).toBeInTheDocument();
    }
    expect(screen.getByRole('button', { name: 'Pause metrics stream' })).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Auto-refresh interval' })).not.toBeInTheDocument();
  });

  it('phone without a job: -- and the reason once per card, never 0', async () => {
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(vi.fn());
    render(<HostVitalsView status={{ ...ACTIVE_STATUS, active_jobs: 0 }} isPhone />);
    expect(await screen.findByText('Load 1.44 over 1 minute')).toBeInTheDocument();
    expect(screen.getAllByText('--')).toHaveLength(2);
    expect(screen.getAllByText('Measured while a job runs')).toHaveLength(2);
  });
});

describe('vitals axes', () => {
  const GB = 1024 ** 3;
  const MB = 1024 ** 2;
  const labels = (axis: ReturnType<typeof buildAxis>) => axis.ticks.map((t) => axis.format(t));

  it('writes the time ranges out', () => {
    expect(TIME_WINDOWS.map((w) => w.label)).toContain('Last 5 minutes');
    expect(TIME_WINDOWS.map((w) => w.label)).toContain('Last 1 hour');
  });

  it('ends memory at the host total in round steps', () => {
    expect(labels(memoryAxis(24 * GB))).toEqual(['0 B', '6 GB', '12 GB', '18 GB', '24 GB']);
    expect(labels(memoryAxis(15.6 * GB))).toEqual(['0 B', '4 GB', '8 GB', '12 GB', '16 GB']);
  });

  it('starts rate axes at 0 with round steps', () => {
    expect(labels(buildAxis(25 * MB, '/s'))).toEqual(['0 B/s', '8 MB/s', '16 MB/s', '24 MB/s', '32 MB/s']);
    expect(labels(buildAxis(14 * MB, '/s'))).toEqual(['0 B/s', '5 MB/s', '10 MB/s', '15 MB/s', '20 MB/s']);
    expect(labels(buildAxis(0, '/s'))).toEqual(['0 B/s', '256 KB/s', '512 KB/s', '768 KB/s', '1024 KB/s']);
    expect(labels(buildAxis(3000, '/s')).at(-1)).toBe('4 KB/s');
  });
});

describe('HostVitalsView live values and long windows', () => {
  beforeEach(() => { vi.stubGlobal('ResizeObserver', ResizeObserverMock); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('says when the live values stop, until the next one arrives', async () => {
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    const subscribe = vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(vi.fn());
    render(<HostVitalsView status={ACTIVE_STATUS} />);
    const [onMetrics, options] = subscribe.mock.calls[0];
    act(() => options?.onError?.(new Event('error')));
    expect(screen.getByText(/Live values stopped/)).toBeInTheDocument();
    act(() => onMetrics(makeSample() as never));
    expect(screen.queryByText(/Live values stopped/)).not.toBeInTheDocument();
  });

  it('loads more history for a longer window', async () => {
    const history = vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    const subscribe = vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(vi.fn());
    render(<HostVitalsView status={ACTIVE_STATUS} />);
    const select = screen.getByRole('combobox', { name: 'Time window range' });
    await userEvent.selectOptions(select, '3600');
    expect(history).toHaveBeenLastCalledWith(3600, undefined, expect.any(AbortSignal));
    await userEvent.selectOptions(select, '604800');
    expect(history).toHaveBeenLastCalledWith(10000, undefined, expect.any(AbortSignal));
    await userEvent.selectOptions(select, '60');
    expect(history).toHaveBeenCalledTimes(3);
    expect(subscribe).toHaveBeenCalledTimes(1);
  });
});
