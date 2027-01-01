import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { StatusResponse, TelemetrySample } from '@/lib/api';
import * as api from '@/lib/api';
import * as sse from '@/lib/sse';
import { HostVitalsView } from '../HostVitalsView';
import { hasRunningJobs, mapTelemetrySample } from './vitalsUtils';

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

  it('shows em-dash and Measured while a job runs when active_jobs <= 0', async () => {
    vi.spyOn(api, 'fetchMetricsHistory').mockResolvedValue([makeSample()]);
    const unsub = vi.fn();
    vi.spyOn(sse, 'subscribeMetrics').mockReturnValue(unsub);

    const { unmount } = render(
      <HostVitalsView status={{ ...ACTIVE_STATUS, active_jobs: 0 }} />
    );

    await waitFor(() => expect(api.fetchMetricsHistory).toHaveBeenCalledWith(500, undefined, expect.any(AbortSignal)));
    expect(screen.getAllByText('Measured while a job runs')).toHaveLength(4);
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
  });
});
