import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/lib/api';
import * as api from '@/lib/settings-api';
import type { StorageCleanUp, StorageItem, StorageStatus } from '@/lib/settings-api';
import { SettingsStorageSection } from './SettingsStorageSection';

const ctx = { pushToast: vi.fn(), refreshAll: vi.fn().mockResolvedValue(undefined) };
vi.mock('@/context/AppContext', () => ({ useAppContext: () => ctx }));
vi.mock('@/lib/settings-api');
// jsdom lacks it; the animated check mark asks for it.
globalThis.SVGGeometryElement ??= SVGElement as unknown as typeof SVGGeometryElement;

const GB = 1024 ** 3;
const MB = 1024 ** 2;
const ITEMS: StorageItem[] = [
  { id: 'job_folders', bytes: 2.2 * GB, blocked: '' },
  { id: 'actions', bytes: 310 * MB, blocked: '' },
  { id: 'tools', bytes: 1.5 * GB, blocked: '' },
  { id: 'daemon_log', bytes: 117 * MB, blocked: '' },
];
const status = (over: Partial<StorageStatus> = {}): StorageStatus => ({
  state: 'ready', scanned_at: '2027-01-02T00:00:00Z', total_bytes: 4.1 * GB, jobs_running: 0, items: ITEMS, clean_up: null, ...over,
});
const cleanUp = (over: Partial<StorageCleanUp> = {}): StorageCleanUp => ({
  state: 'done', items: ['job_folders'], freed_bytes: 2.2 * GB, failed: 0, ...over,
});
const LIMITS = { max_runs: 100, max_log_mb: 500, max_metric_days: 30 };

const tick = (ms = 0) => act(() => vi.advanceTimersByTimeAsync(ms));
const click = async (el: Element) => { fireEvent.click(el); await tick(); };
const button = (name: RegExp | string) => screen.getByRole('button', { name });
const box = (name: RegExp) => screen.getByRole('checkbox', { name });
const field = (name: string) => screen.getByLabelText(name) as HTMLInputElement;
const type = (name: string, value: string) => fireEvent.change(field(name), { target: { value } });

async function open() {
  const view = render(<SettingsStorageSection isPhone={false} />);
  await tick();
  return view;
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.resetAllMocks();
  ctx.refreshAll.mockResolvedValue(undefined);
  vi.mocked(api.fetchStorage).mockResolvedValue(status());
  vi.mocked(api.fetchLimits).mockResolvedValue(LIMITS);
  vi.mocked(api.previewLimits).mockResolvedValue({ runs_to_delete: 39 });
});
afterEach(() => { vi.useRealTimers(); });

describe('clean up files', () => {
  it('shows sizes with only job folders checked and sends nothing by itself', async () => {
    await open();
    expect(screen.getByText('4.1 GB in use')).toBeInTheDocument();
    expect(box(/^Job folders/)).toBeChecked();
    expect(box(/^Daemon log/)).not.toBeChecked();
    expect(button('Clean up 2.2 GB')).toBeEnabled();
    await tick(60_000);
    expect(api.cleanUpStorage).not.toHaveBeenCalled();
  });

  it('measures on the first scan and polls every 2 s', async () => {
    const empty = ITEMS.map((i) => ({ ...i, bytes: 0 }));
    vi.mocked(api.fetchStorage).mockResolvedValue(status({ state: 'scanning', scanned_at: null, total_bytes: 0, items: empty }));
    await open();
    expect(screen.getByText('Measuring…')).toBeInTheDocument();
    expect(button(/^Clean up/)).toBeDisabled();
    expect(screen.queryByText('Nothing to clean up.')).not.toBeInTheDocument();
    await tick(2000);
    expect(api.fetchStorage).toHaveBeenCalledTimes(2);
  });

  it('polls every 15 s when idle and stops when closed', async () => {
    const view = await open();
    await tick(14_000);
    expect(api.fetchStorage).toHaveBeenCalledTimes(1);
    await tick(1000);
    expect(api.fetchStorage).toHaveBeenCalledTimes(2);
    view.unmount();
    await tick(60_000);
    expect(api.fetchStorage).toHaveBeenCalledTimes(2);
  });

  it('toggles a row by a click on it and disables empty and blocked rows', async () => {
    await open();
    await click(screen.getByText('Downloaded actions'));
    expect(box(/^Downloaded actions/)).toBeChecked();
    vi.mocked(api.fetchStorage).mockResolvedValue(status({
      items: [ITEMS[0]!, { id: 'actions', bytes: 310 * MB, blocked: 'jobs_running' }, { id: 'tools', bytes: 0, blocked: '' }, { id: 'daemon_log', bytes: MB, blocked: '' }],
    }));
    await tick(15_000);
    expect(box(/^Downloaded actions/)).toBeDisabled();
    expect(box(/^Downloaded actions/)).not.toBeChecked();
    expect(screen.getByText('Not while jobs run.')).toBeInTheDocument();
    expect(box(/^Tools/)).toBeDisabled();
    expect(screen.getByText('Nothing to clean up.')).toBeInTheDocument();
    vi.mocked(api.fetchStorage).mockResolvedValue(status());
    await tick(15_000);
    expect(box(/^Downloaded actions/)).not.toBeChecked();
  });

  it('says when the daemon does not answer', async () => {
    vi.mocked(api.fetchStorage).mockResolvedValue(status({ items: ITEMS.map((i) => ({ ...i, blocked: i.id === 'daemon_log' ? '' : 'daemon_unknown' })) }));
    await open();
    expect(screen.getAllByText('The daemon does not answer.')).toHaveLength(3);
    expect(button('Clean up')).toBeDisabled();
  });

  it('sends once, locks the rows and tells the end once', async () => {
    let answer!: (s: StorageStatus) => void;
    vi.mocked(api.cleanUpStorage).mockReturnValue(new Promise((resolve) => { answer = resolve; }));
    await open();
    await click(button('Clean up 2.2 GB'));
    fireEvent.click(button(/Cleaning up…/));
    expect(api.cleanUpStorage).toHaveBeenCalledTimes(1);
    expect(api.cleanUpStorage).toHaveBeenCalledWith(['job_folders']);
    expect(box(/^Job folders/)).toBeDisabled();
    expect(screen.getByText('Cleaning up…', { selector: '[role="status"]' })).toHaveFocus();
    vi.mocked(api.fetchStorage).mockResolvedValue(status({ clean_up: cleanUp({ failed: 3 }) }));
    await act(async () => answer(status({ clean_up: cleanUp({ state: 'running' }) })));
    await tick(30_000);
    expect(ctx.pushToast).toHaveBeenCalledTimes(1);
    expect(ctx.pushToast).toHaveBeenCalledWith(expect.objectContaining({ kind: 'success', title: '2.2 GB freed' }));
    expect(screen.getByText('3 folders could not be deleted. They belong to another user or are in use.')).toBeInTheDocument();
    expect(screen.getByText('2.2 GB freed')).toBeInTheDocument();
  });

  it('asks before it empties the daemon log', async () => {
    vi.mocked(api.cleanUpStorage).mockResolvedValue(status({ clean_up: cleanUp() }));
    await open();
    await click(box(/^Daemon log/));
    await click(button('Clean up 2.3 GB'));
    expect(screen.getByText('Empty the daemon log?')).toBeInTheDocument();
    expect(screen.getByText('It shows why the daemon failed. This cannot be undone.')).toBeInTheDocument();
    await click(button('Cancel'));
    expect(api.cleanUpStorage).not.toHaveBeenCalled();
    await click(button('Clean up 2.3 GB'));
    await click(button('Clean up'));
    expect(api.cleanUpStorage).toHaveBeenCalledWith(['job_folders', 'daemon_log']);
  });

  it('does not send a row that became blocked while the question was open', async () => {
    vi.mocked(api.cleanUpStorage).mockResolvedValue(status({ clean_up: cleanUp() }));
    await open();
    await click(box(/^Tools/));
    await click(box(/^Daemon log/));
    await click(button(/^Clean up/));
    vi.mocked(api.fetchStorage).mockResolvedValue(status({
      items: ITEMS.map((i) => (i.id === 'tools' ? { ...i, blocked: 'jobs_running' as const } : i)),
    }));
    await tick(15_000);
    await click(button('Clean up'));
    expect(api.cleanUpStorage).toHaveBeenCalledWith(['job_folders', 'daemon_log']);
  });

  it('does not tell about a clean-up that ended before it opened', async () => {
    vi.mocked(api.fetchStorage).mockResolvedValue(status({ clean_up: cleanUp({ failed: 2 }) }));
    await open();
    await tick(30_000);
    expect(ctx.pushToast).not.toHaveBeenCalled();
    expect(screen.queryByText(/could not be deleted/)).not.toBeInTheDocument();
  });

  it('shows a clean-up that already runs and tells its failure once', async () => {
    vi.mocked(api.fetchStorage).mockResolvedValue(status({ clean_up: cleanUp({ state: 'running', items: ['tools'] }) }));
    await open();
    expect(button(/Cleaning up…/)).toBeDisabled();
    expect(box(/^Tools/)).toBeChecked();
    vi.mocked(api.fetchStorage).mockResolvedValue(status({ clean_up: cleanUp({ state: 'failed', error: 'Cannot tell which jobs are running.' }) }));
    await tick(2000);
    await tick(30_000);
    expect(ctx.pushToast).toHaveBeenCalledTimes(1);
    expect(ctx.pushToast).toHaveBeenCalledWith(expect.objectContaining({ kind: 'error', title: 'Clean-up failed', description: 'Cannot tell which jobs are running.' }));
  });

  it('tells why a clean-up did not start', async () => {
    vi.mocked(api.cleanUpStorage).mockRejectedValue(new ApiError(409, 'Jobs are running.'));
    await open();
    await click(button('Clean up 2.2 GB'));
    expect(ctx.pushToast).toHaveBeenCalledWith(expect.objectContaining({ kind: 'error', description: 'Jobs are running.' }));
    expect(button('Clean up 2.2 GB')).toBeEnabled();
  });

  it('offers to try again when nothing answers', async () => {
    vi.mocked(api.fetchStorage).mockRejectedValue(new ApiError(503, 'not available'));
    vi.mocked(api.fetchLimits).mockRejectedValue(new ApiError(503, 'not available'));
    await open();
    expect(screen.getByText('Not available right now.')).toBeInTheDocument();
    vi.mocked(api.fetchStorage).mockResolvedValue(status());
    vi.mocked(api.fetchLimits).mockResolvedValue(LIMITS);
    await click(button('Try again'));
    expect(box(/^Job folders/)).toBeChecked();
    expect(field('Runs').value).toBe('100');
  });
});

describe('keep at most', () => {
  it('saves only a valid change', async () => {
    await open();
    expect(button('Save changes')).toBeDisabled();
    for (const value of ['0', '1.5', '10001', '']) {
      type('Runs', value);
      expect(screen.getByText('Enter a whole number from 1 to 10,000.')).toBeInTheDocument();
      expect(button('Save changes')).toBeDisabled();
    }
    type('Runs', '200');
    expect(button('Save changes')).toBeEnabled();
    await tick(1000);
    expect(api.saveLimits).not.toHaveBeenCalled();
  });

  it('previews 300 ms after the last key and drops old answers', async () => {
    const answers: ((v: { runs_to_delete: number }) => void)[] = [];
    vi.mocked(api.previewLimits).mockImplementation(() => new Promise((resolve) => answers.push(resolve)));
    await open();
    type('Runs', '5');
    await tick(200);
    type('Runs', '50');
    await tick(299);
    expect(api.previewLimits).not.toHaveBeenCalled();
    await tick(1);
    expect(screen.getByText('Saving can delete old runs with their logs.')).toBeInTheDocument();
    expect(button('Save changes')).toBeEnabled();
    type('Runs', '60');
    await tick(300);
    await act(async () => answers[1]!({ runs_to_delete: 1 }));
    await act(async () => answers[0]!({ runs_to_delete: 39 }));
    expect(screen.getByText('Saving deletes the oldest run with its log.')).toBeInTheDocument();
    expect(screen.queryByText(/39/)).not.toBeInTheDocument();
  });

  it('shows the number, and no line for none', async () => {
    await open();
    type('Runs', '50');
    await tick(300);
    expect(screen.getByText('Saving deletes the 39 oldest runs with their logs.')).toBeInTheDocument();
    vi.mocked(api.previewLimits).mockResolvedValue({ runs_to_delete: 0 });
    type('Runs', '40');
    await tick(300);
    expect(screen.queryByText(/^Saving/)).not.toBeInTheDocument();
  });

  it('saves once, reloads the runs and asks for a restart', async () => {
    vi.mocked(api.saveLimits).mockResolvedValue({ ...LIMITS, max_runs: 50, deleted_runs: 39, restart_needed: true });
    await open();
    type('Runs', '50');
    fireEvent.click(button('Save changes'));
    fireEvent.click(button(/Save changes|Saving…/));
    await tick();
    expect(api.saveLimits).toHaveBeenCalledTimes(1);
    expect(api.saveLimits).toHaveBeenCalledWith({ ...LIMITS, max_runs: 50 });
    expect(ctx.pushToast).toHaveBeenCalledWith(expect.objectContaining({ kind: 'success', title: 'Limits saved. 39 runs deleted.' }));
    expect(ctx.refreshAll).toHaveBeenCalledTimes(1);
    expect(screen.getByText('Restart the daemon, so that it uses the new limits.')).toBeInTheDocument();
    expect(screen.getByText('Limits saved. 39 runs deleted.')).toHaveFocus();
    expect(button('Save changes')).toBeDisabled();
  });

  it('keeps the change when saving fails', async () => {
    vi.mocked(api.saveLimits).mockRejectedValue(new ApiError(500, 'internal error'));
    await open();
    type('Runs', '200');
    await click(button('Save changes'));
    expect(ctx.pushToast).toHaveBeenCalledWith(expect.objectContaining({ kind: 'error', title: 'Limits not saved' }));
    expect(field('Runs').value).toBe('200');
    expect(button('Save changes')).toBeEnabled();
  });

  it('shows a failed save while the warning about deleted runs is still true', async () => {
    vi.mocked(api.saveLimits).mockRejectedValue(new ApiError(500, 'internal error'));
    await open();
    type('Runs', '50');
    await tick(300);
    await click(button('Save changes'));
    expect(screen.getByText(/^Limits not saved\./)).toBeInTheDocument();
  });

  it('says that the limits are saved when old runs could not be deleted', async () => {
    vi.mocked(api.saveLimits).mockResolvedValue({ ...LIMITS, max_runs: 50, deleted_runs: 0, restart_needed: false, prune_failed: true });
    await open();
    type('Runs', '50');
    await click(button('Save changes'));
    expect(ctx.pushToast).toHaveBeenCalledWith(expect.objectContaining({ kind: 'error', title: 'Limits saved' }));
    expect(screen.getByText('Limits saved. Old runs could not be deleted.')).toBeInTheDocument();
    expect(button('Save changes')).toBeDisabled();
  });
});
