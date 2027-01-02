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
  separate_caches: false,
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
afterEach(() => {
  vi.useRealTimers();
  delete (ctx as { servers?: unknown }).servers;
});

it('does not let an observer switch the build caches', async () => {
  Object.assign(ctx, { servers: { chosen: '', info: { role: 'observer' } } });
  await open();
  const toggle = screen.getByRole('switch', { name: 'Separate build caches for jobs' });
  expect(toggle).toHaveAttribute('aria-disabled', 'true');
  await click(toggle);
  expect(api.saveCaches).not.toHaveBeenCalled();
});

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

const withCaches = (gb: number, separate: boolean | null = true, over: Partial<StorageStatus> = {}) => status({
  separate_caches: separate,
  items: [...ITEMS.slice(0, 3), { id: 'build_caches', bytes: gb * GB, blocked: '' }, ITEMS[3]!],
  ...over,
});
const serve = (s: StorageStatus) => vi.mocked(api.fetchStorage).mockResolvedValue(s);
const toggle = () => screen.getByRole('switch', { name: 'Separate build caches for jobs' });
const USUAL = 'Downloads and build results of Go, npm and pnpm. The next job takes longer.';
const OFF = 'Jobs no longer use these files. You can delete them.';
const ON_CAPTION = 'New jobs use their own Go, npm and pnpm caches, not yours.';
const OFF_CAPTION = 'Jobs use your own Go, npm and pnpm caches. When on, the first job takes longer.';
const CACHE_ERROR = 'Enter a whole number from 1 to 10,000, or leave it empty.';
const saved = (over = {}) => ({ ...LIMITS, deleted_runs: 0, restart_needed: false, ...over });

describe('build caches row', () => {
  it('is hidden while empty, then stays once shown, never checked at first', async () => {
    serve(withCaches(0));
    await open();
    expect(screen.queryByRole('checkbox', { name: /^Build caches/ })).not.toBeInTheDocument();
    serve(withCaches(3));
    await tick(15_000);
    expect(box(/^Build caches/)).not.toBeChecked();
    expect(screen.getAllByRole('checkbox').map((b) => b.getAttribute('aria-label')!.split(',')[0]))
      .toEqual(['Job folders', 'Downloaded actions', 'Tools', 'Build caches', 'Daemon log']);
    serve(withCaches(0, false));
    await tick(15_000);
    expect(box(/^Build caches/)).toHaveAccessibleName(/Nothing to clean up\.$/);
  });

  it('is not there while the sizes are measured', async () => {
    serve(withCaches(0, true, { state: 'scanning', scanned_at: null, total_bytes: 0 }));
    await open();
    expect(screen.queryByRole('checkbox', { name: /^Build caches/ })).not.toBeInTheDocument();
  });

  it('says what applies: blocked, then switch off, then the usual', async () => {
    serve(withCaches(3));
    await open();
    expect(screen.getByText(USUAL)).toBeInTheDocument();
    serve(withCaches(3, false));
    await tick(15_000);
    expect(screen.getByText(OFF)).toBeInTheDocument();
    for (const [blocked, text] of [['jobs_running', 'Not while jobs run.'], ['daemon_unknown', 'The daemon does not answer.']] as const) {
      serve(status({ items: [{ id: 'build_caches', bytes: GB, blocked }] }));
      await tick(15_000);
      expect(box(/^Build caches/)).toBeDisabled();
      expect(box(/^Build caches/)).toHaveAccessibleName(new RegExp(text));
    }
  });
});

describe('separate caches switch', () => {
  it('is a skeleton, never off, while the setting is not loaded or not readable', async () => {
    vi.mocked(api.fetchStorage).mockReturnValue(new Promise(() => {}));
    const view = await open();
    expect(screen.getByText('Separate build caches for jobs')).toBeInTheDocument();
    expect(screen.queryByRole('switch')).not.toBeInTheDocument();
    view.unmount();
    serve(withCaches(0, null));
    await open();
    expect(screen.queryByRole('switch')).not.toBeInTheDocument();
    expect(screen.queryByText(OFF_CAPTION)).not.toBeInTheDocument();
  });

  it('changes at once, sends once, stops polling and keeps the focus', async () => {
    let answer!: (s: StorageStatus) => void;
    vi.mocked(api.saveCaches).mockReturnValue(new Promise((resolve) => { answer = resolve; }));
    await open();
    expect(screen.getByText(OFF_CAPTION)).toBeInTheDocument();
    toggle().focus();
    await click(toggle());
    expect(toggle()).toBeChecked();
    expect(screen.getByText(ON_CAPTION)).toBeInTheDocument();
    await click(toggle());
    await tick(60_000);
    expect(api.saveCaches).toHaveBeenCalledTimes(1);
    expect(api.saveCaches).toHaveBeenCalledWith(true);
    expect(api.fetchStorage).toHaveBeenCalledTimes(1);
    serve(withCaches(0));
    await act(async () => answer(withCaches(0)));
    await tick();
    expect(toggle()).toBeChecked();
    expect(toggle()).toHaveFocus();
  });

  it('goes back and says so when the save fails, without a toast', async () => {
    vi.mocked(api.saveCaches).mockRejectedValue(new ApiError(500, 'internal error'));
    await open();
    await click(toggle());
    expect(toggle()).not.toBeChecked();
    expect(screen.getByText('Not saved. Try again.')).toHaveAttribute('role', 'status');
    expect(screen.getByText('Not saved. Try again.')).toHaveClass('copy-13', 'text-amber-900');
    expect(ctx.pushToast).not.toHaveBeenCalled();
  });

  it('works while the daemon does not answer and while a clean-up runs', async () => {
    serve(status({
      items: ITEMS.map((i) => ({ ...i, blocked: 'daemon_unknown' as const })),
      clean_up: cleanUp({ state: 'running' }),
    }));
    vi.mocked(api.saveCaches).mockResolvedValue(withCaches(0));
    await open();
    serve(withCaches(0));
    await click(toggle());
    expect(api.saveCaches).toHaveBeenCalledWith(true);
    expect(toggle()).toBeChecked();
  });

  it('takes only the cache limit afterwards; typed fields stay', async () => {
    vi.mocked(api.saveCaches).mockResolvedValue(withCaches(0));
    await open();
    expect(screen.queryByLabelText('Build caches')).not.toBeInTheDocument();
    expect(screen.getByText('Above a limit, the oldest runs are deleted.')).toBeInTheDocument();
    type('Runs', '200');
    vi.mocked(api.fetchLimits).mockResolvedValue({ ...LIMITS, max_cache_gb: 20 });
    serve(withCaches(0));
    await click(toggle());
    expect(field('Build caches').value).toBe('20');
    expect(field('Runs').value).toBe('200');
    expect(screen.getByText('Above a limit, old runs or whole caches are deleted.')).toBeInTheDocument();
  });
});

describe('cache limit', () => {
  async function openOn(limit: number | undefined = 20, gb = 5) {
    serve(withCaches(gb));
    vi.mocked(api.fetchLimits).mockResolvedValue({ ...LIMITS, max_cache_gb: limit });
    vi.mocked(api.saveLimits).mockResolvedValue(saved());
    await open();
  }

  it('takes empty as no limit and refuses other values', async () => {
    await openOn();
    expect(field('Build caches').placeholder).toBe('No limit');
    for (const value of ['0', '1.5', '10001']) {
      type('Build caches', value);
      expect(screen.getByText(CACHE_ERROR)).toBeInTheDocument();
      expect(button('Save changes')).toBeDisabled();
    }
    type('Build caches', '');
    expect(screen.queryByText(CACHE_ERROR)).not.toBeInTheDocument();
    await click(button('Save changes'));
    expect(api.saveLimits).toHaveBeenCalledWith({ max_cache_gb: null });
  });

  it('is sent only when the person changed it', async () => {
    await openOn(undefined);
    type('Runs', '200');
    await click(button('Save changes'));
    expect(api.saveLimits).toHaveBeenCalledWith({ ...LIMITS, max_runs: 200 });
  });

  it('is sent alone when no history field changed', async () => {
    await openOn();
    vi.mocked(api.saveLimits).mockResolvedValue(saved({ max_runs: 200, max_cache_gb: 30 }));
    type('Build caches', '30');
    await click(button('Save changes'));
    expect(api.saveLimits).toHaveBeenCalledWith({ max_cache_gb: 30 });
    // Another tab raised the runs meanwhile.
    expect(field('Runs').value).toBe('200');
  });

  it('keeps the restart notice when only the cache limit is saved', async () => {
    await openOn();
    vi.mocked(api.saveLimits).mockResolvedValueOnce(saved({ max_runs: 200, restart_needed: true }));
    type('Runs', '200');
    await click(button('Save changes'));
    type('Build caches', '30');
    await click(button('Save changes'));
    expect(screen.getByText('Restart the daemon, so that it uses the new limits.')).toBeInTheDocument();
  });

  it('previews only the three old fields', async () => {
    await openOn();
    type('Build caches', '30');
    await tick(1000);
    expect(api.previewLimits).not.toHaveBeenCalled();
    type('Runs', '50');
    await tick(300);
    expect(api.previewLimits).toHaveBeenCalledWith(
      { max_runs: 50, max_log_mb: 500, max_metric_days: 30 }, expect.anything());
  });

  it('warns and tells the result when the new limit is below the size', async () => {
    await openOn();
    type('Build caches', '2');
    expect(screen.getByText('Saving deletes some or all build caches when no job runs.')).toBeInTheDocument();
    type('Runs', '50');
    await tick(300);
    expect(screen.getByText('Saving deletes the 39 oldest runs with their logs. Some or all build caches follow when no job runs.')).toBeInTheDocument();
    await click(button('Save changes'));
    expect(api.saveLimits).toHaveBeenCalledWith({ ...LIMITS, max_runs: 50, max_cache_gb: 2 });
    expect(screen.getByText('Limits saved. Some or all build caches are deleted when no job runs.')).toBeInTheDocument();
  });

  it('has one full stop between the deleted runs and the caches', async () => {
    await openOn();
    vi.mocked(api.saveLimits).mockResolvedValue(saved({ deleted_runs: 2, max_cache_gb: 2 }));
    type('Build caches', '2');
    await click(button('Save changes'));
    expect(screen.getByText('Limits saved. 2 runs deleted. Some or all build caches are deleted when no job runs.')).toBeInTheDocument();
  });

  it('does not warn for a limit above the size, an unchanged one or none', async () => {
    await openOn(2);
    expect(screen.queryByText(/^Saving/)).not.toBeInTheDocument();
    for (const value of ['6', '']) {
      type('Build caches', value);
      expect(screen.queryByText(/build caches when/)).not.toBeInTheDocument();
    }
  });
});

it('shows what the server says when a job starts during a clean-up', async () => {
  serve(status({ clean_up: cleanUp({ state: 'running' }) }));
  await open();
  serve(status({ clean_up: cleanUp({ state: 'failed', error: 'A job started, so some files were kept.' }) }));
  await tick(2000);
  expect(screen.getByText('Clean-up failed. A job started, so some files were kept.')).toBeInTheDocument();
});
