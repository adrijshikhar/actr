import { vi } from 'vitest';
import type { RunRecord, TelemetrySample } from '@/lib/api';

export function makeFailedRun(): RunRecord {
  return {
    id: '4c10a832deadbeef',
    name: 'Integration tests (PR 891)',
    workflow: 'Integration tests (PR 891)',
    repo: 'trade-journal',
    owner: 'org',
    status: 'failed',
    started_at: '2027-01-01T13:20:00Z',
    ended_at: '2027-01-01T13:28:00Z',
    duration_sec: 480,
    driver: 'docker',
    metrics_summary: {
      peak_cpu_percent: 64.7,
      peak_rss_bytes: 275 * 1024 * 1024,
      total_net_rx_bytes: 1500 * 1024 * 1024,
      total_net_tx_bytes: 500 * 1024 * 1024,
      total_disk_written_bytes: 999999999,
    },
    steps: [
      { id: 's1', number: 1, name: 'Set up job', status: 'success', exit_code: 0, oom_killed: false, started_at: '', ended_at: '', duration_sec: 6, peak_rss_bytes: 0, log_bytes: 0, log_lines: 1 },
      { id: 's2', number: 2, name: 'Run tests', status: 'failed', exit_code: 1, oom_killed: false, started_at: '', ended_at: '', duration_sec: 60, peak_rss_bytes: 0, log_bytes: 0, log_lines: 2 },
    ],
  };
}

export function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
}

export function mockRunDetailFetch(run: RunRecord, logs: string[], metrics: TelemetrySample[]) {
  return vi.fn().mockImplementation((url: string) => {
    if (url.includes('/stream')) return new Promise(() => {});
    if (url.startsWith('/api/status')) {
      return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1, host_cpu: 98, host_mem_used: 18 * 1024 * 1024 * 1024, host_mem_total: 24 * 1024 * 1024 * 1024, uptime_seconds: 120 });
    }
    if (url.startsWith('/api/service')) return jsonRes({ status: 'running' });
    if (url.startsWith('/api/runners')) return jsonRes([]);
    if (url.startsWith('/api/runs?') || url === '/api/runs') return jsonRes({ runs: [run], total: 1, limit: 25, offset: 0 });
    if (url.includes('/logs')) return jsonRes({ logs, truncated: false });
    if (url.includes('/metrics')) return jsonRes(metrics);
    if (url.startsWith(`/api/runs/${run.id}`)) return jsonRes(run);
    return jsonRes({});
  });
}
