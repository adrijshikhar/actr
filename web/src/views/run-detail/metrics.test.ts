import { describe, expect, it } from 'vitest';
import type { RunRecord, StepMetadata, TelemetrySample } from '@/lib/api';
import {
  computeDiskWritten,
  computeNetworkIo,
  computePeakCpu,
  computePeakRss,
  computeRunMemoryDomain,
  formatFailedStepSummary,
  formatMetricBytesParts,
  isStepFailed,
} from './metrics';
import { stepStatus } from './runText';

function makeSample(overrides: Partial<TelemetrySample> = {}): TelemetrySample {
  return {
    timestamp: '2027-01-01T13:59:12Z',
    pid: 100,
    pgid: 100,
    process_count: 1,
    step_cpu: 0,
    step_rss_bytes: 0,
    step_elapsed_sec: 10,
    disk_used_bytes: 0,
    disk_free_bytes: 0,
    disk_total_bytes: 0,
    disk_used_ratio: 0,
    disk_write_rate: 0,
    disk_inodes_free: 0,
    net_rx_rate: 0,
    net_tx_rate: 0,
    host_cpu: 0,
    host_mem_used: 0,
    host_mem_total: 0,
    host_load_1m: 0,
    ...overrides,
  };
}

function makeStep(overrides: Partial<StepMetadata> = {}): StepMetadata {
  return {
    id: 'step-1',
    number: 1,
    name: 'Build',
    status: 'success',
    exit_code: 0,
    oom_killed: false,
    started_at: '2027-01-01T13:59:12Z',
    ended_at: '2027-01-01T13:59:20Z',
    duration_sec: 8,
    peak_rss_bytes: 0,
    log_bytes: 0,
    log_lines: 0,
    ...overrides,
  };
}

describe('run-scoped peak CPU and peak RSS', () => {
  it('ignores higher host_cpu and uses only metrics_summary and step_cpu', () => {
    const samples = [
      makeSample({ step_cpu: 18.4, host_cpu: 94.2 }),
      makeSample({ step_cpu: 64.7, host_cpu: 99.1 }),
    ];
    const run: Partial<RunRecord> = {
      metrics_summary: {
        peak_cpu_percent: 40.2,
        peak_rss_bytes: 0,
        total_net_rx_bytes: 0,
        total_net_tx_bytes: 0,
        total_disk_written_bytes: 0,
      },
    };
    expect(computePeakCpu(run as RunRecord, samples)).toBe(64.7);
  });

  it('returns null when neither metrics_summary nor samples exist', () => {
    expect(computePeakCpu(null, [])).toBeNull();
    expect(computePeakRss(null, [])).toBeNull();
  });

  it('normalizes step CPU and caps it when core count is unavailable', () => {
    const samples = [makeSample({ step_cpu: 200, host_cpu: 95 })];
    expect(computePeakCpu(null, samples)).toBe(100);
    expect(computePeakCpu(null, samples, 4)).toBe(50);
  });

  it('ignores higher host_mem_used and uses only metrics_summary and step_rss_bytes', () => {
    const mb = 1024 * 1024;
    const gb = 1024 * mb;
    const samples = [
      makeSample({ step_rss_bytes: 120 * mb, host_mem_used: 18 * gb, host_mem_total: 24 * gb }),
      makeSample({ step_rss_bytes: 275 * mb, host_mem_used: 20 * gb, host_mem_total: 24 * gb }),
    ];
    const run: Partial<RunRecord> = {
      metrics_summary: {
        peak_cpu_percent: 0,
        peak_rss_bytes: 200 * mb,
        total_net_rx_bytes: 0,
        total_net_tx_bytes: 0,
        total_disk_written_bytes: 0,
      },
    };
    expect(computePeakRss(run as RunRecord, samples)).toBe(275 * mb);
  });
});

describe('computeRunMemoryDomain', () => {
  it('scales to 512 MB for a 275 MB peak instead of host_mem_total', () => {
    const mb = 1024 * 1024;
    const [min, max] = computeRunMemoryDomain(275 * mb);
    expect(min).toBe(0);
    expect(max).toBe(512 * mb);
  });

  it('scales small peaks cleanly and handles zero peak', () => {
    const mb = 1024 * 1024;
    expect(computeRunMemoryDomain(100 * mb)).toEqual([0, 128 * mb]);
    expect(computeRunMemoryDomain(0)).toEqual([0, 64 * mb]);
  });
});

describe('docker disk written and network helpers', () => {
  it('returns null for disk written when driver is docker', () => {
    const run: Partial<RunRecord> = {
      driver: 'docker',
      metrics_summary: {
        peak_cpu_percent: 10,
        peak_rss_bytes: 1024,
        total_net_rx_bytes: 2000,
        total_net_tx_bytes: 500,
        total_disk_written_bytes: 999999,
      },
    };
    const samples = [makeSample({ disk_written_bytes: 500000 })];
    expect(computeDiskWritten(run as RunRecord, samples)).toBeNull();
    expect(computeNetworkIo(run as RunRecord, samples)).toBe(2500);
  });

  it('returns total_disk_written_bytes for host driver runs', () => {
    const gb = 1024 * 1024 * 1024;
    const run: Partial<RunRecord> = {
      driver: 'host',
      metrics_summary: {
        peak_cpu_percent: 10,
        peak_rss_bytes: 1024,
        total_net_rx_bytes: 0,
        total_net_tx_bytes: 0,
        total_disk_written_bytes: Math.round(2.4 * gb),
      },
    };
    expect(computeDiskWritten(run as RunRecord, [])).toBe(Math.round(2.4 * gb));
    expect(formatMetricBytesParts(275 * 1024 * 1024)).toEqual({ figure: '275', unit: 'MB' });
    expect(formatMetricBytesParts(null)).toEqual({ figure: '--' });
  });
});

describe('formatFailedStepSummary', () => {
  it('formats failed step index, total steps, and exit code', () => {
    const steps = [
      makeStep({ id: 's1', number: 1, status: 'success' }),
      makeStep({ id: 's2', number: 2, status: 'success' }),
      makeStep({ id: 's3', number: 3, status: 'success' }),
      makeStep({ id: 's4', number: 4, status: 'failed', exit_code: 1 }),
    ];
    expect(formatFailedStepSummary('failed', steps)).toBe('Failed at step 4 of 4, exit code 1');
  });

  it('returns null for non-failed runs or missing failed step', () => {
    const steps = [makeStep({ id: 's1', number: 1, status: 'success' })];
    expect(formatFailedStepSummary('success', steps)).toBeNull();
    expect(formatFailedStepSummary('failed', steps)).toBeNull();
  });

  it('shows nothing measured when the summary is all zero and there are no samples', () => {
    const run = {
      metrics_summary: { peak_cpu_percent: 0, peak_rss_bytes: 0, total_net_rx_bytes: 0, total_net_tx_bytes: 0, total_disk_written_bytes: 0 },
    } as unknown as RunRecord;
    expect(computePeakCpu(run, [])).toBeNull();
    expect(computePeakRss(run, [])).toBeNull();
    expect(computeNetworkIo(run, [])).toBeNull();
    expect(computeDiskWritten(run, [])).toBeNull();
  });
});

describe('stopped steps', () => {
  it('does not call a cancelled or interrupted step failed', () => {
    for (const status of ['cancelled', 'interrupted']) {
      const step = { id: 's', number: 1, name: 'x', status, exit_code: 130 } as StepMetadata;
      expect(isStepFailed(step)).toBe(false);
      expect(stepStatus(step)).toBe(status);
    }
  });
});

