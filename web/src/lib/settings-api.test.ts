import { afterEach, describe, expect, it, vi } from 'vitest';
import { cancelUpdate, cleanUpStorage, previewLimits, startUpdate } from './settings-api';

const limits = { max_runs: 100, max_log_mb: 500, max_metric_days: 30 };

function stubFetch() {
  const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => new Response('{}', { status: 200 }));
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

describe('settings api', () => {
  it('sends the items of a clean-up', async () => {
    const fetchMock = stubFetch();
    await cleanUpStorage(['job_folders', 'daemon_log']);
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe('/api/storage/cleanup');
    expect(init).toMatchObject({ method: 'POST', body: '{"items":["job_folders","daemon_log"]}' });
  });

  it('puts the limits of a preview into the address', async () => {
    const fetchMock = stubFetch();
    await previewLimits(limits);
    expect(fetchMock.mock.calls[0][0]).toBe('/api/storage/limits/preview?max_runs=100&max_log_mb=500&max_metric_days=30');
  });

  it('starts and cancels an update', async () => {
    const fetchMock = stubFetch();
    await startUpdate('idle');
    await cancelUpdate();
    expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: 'POST', body: '{"when":"idle"}' });
    expect(fetchMock.mock.calls[1]).toEqual(['/api/update/install', expect.objectContaining({ method: 'DELETE' })]);
  });
});
