import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { EMPTY_RUNNER_FILTERS, fetchRunnerEvents, openRunnerEventStream, type RunnerEvent } from './runnerEventsApi';
import { RUNNER_SOURCE } from './runnerSource';
import { captureLogAnchor, mergeLogRows, restoreLogAnchor, shouldLoadLogPage } from './logBuffer';
import { initialLog, LogSession } from './logSession';
import { RUNNER_TEXTS } from './useRunnerLogPanel';
import { visibleLogWindow } from './useLogViewport';

vi.mock('./runnerEventsApi', async (load) => ({
  ...await load<typeof import('./runnerEventsApi')>(),
  fetchRunnerEvents: vi.fn(),
  openRunnerEventStream: vi.fn(),
}));

const fetchPage = vi.mocked(fetchRunnerEvents);
const openStream = vi.mocked(openRunnerEventStream);

function entry(id: number, count = 1): RunnerEvent {
  return { id, level: 'warning', count, at: '2027-01-01T12:00:00Z', last_at: '2027-01-01T12:00:00Z', runner: 'mac', message: `Entry ${id}` };
}

function entries(first: number, last: number) {
  return Array.from({ length: last - first + 1 }, (_, index) => entry(index + first));
}

function resolvePage(events: RunnerEvent[], cursor = 1, has_more = false) {
  fetchPage.mockResolvedValueOnce({ events, cursor, has_more });
}

let active: LogSession<RunnerEvent, typeof EMPTY_RUNNER_FILTERS> | undefined;

function makeSession() {
  let state = initialLog(RUNNER_SOURCE);
  const session = new LogSession(RUNNER_SOURCE, EMPTY_RUNNER_FILTERS, state, (next) => { state = next; });
  active = session;
  return { session, state: () => state };
}

beforeEach(() => {
  fetchPage.mockReset();
  openStream.mockReset();
  openStream.mockReturnValue(vi.fn());
});

afterEach(() => {
  active?.stop();
  vi.useRealTimers();
});

describe('runner log buffer', () => {
  it('starts fetching the older page when fewer than 100 loaded entries remain and deduplicates the request', async () => {
    const { session, state } = makeSession();
    resolvePage(entries(151, 300), 300, true);
    await session.start();
    expect(fetchPage).toHaveBeenCalledWith(EMPTY_RUNNER_FILTERS, { limit: 150 }, expect.any(AbortSignal));

    const list = state();
    expect(shouldLoadLogPage(list, 'older', (50 + 100) * 20, 400, 20)).toBe(false);
    expect(shouldLoadLogPage(list, 'older', (50 + 99) * 20, 400, 20)).toBe(true);
    resolvePage(entries(101, 150), 300, true);
    await Promise.all([session.loadPage('older'), session.loadPage('older')]);
    expect(fetchPage).toHaveBeenCalledTimes(2);
    expect(fetchPage).toHaveBeenLastCalledWith(EMPTY_RUNNER_FILTERS, { before: 151, limit: 50 }, expect.any(AbortSignal));
  });

  it('preserves the pixel and entry on screen when a page arrives above the viewport', () => {
    const before = { entries: entries(51, 200), hasOlder: true, hasNewer: false };
    const anchor = captureLogAnchor(before, 1127, 20)!;
    const after = mergeLogRows({ ...before, hasOlder: false }, entries(1, 50), 'older');
    expect(anchor).toEqual({ id: 57, offset: 7 });
    expect(captureLogAnchor(after, restoreLogAnchor(after, anchor, 20), 20)).toEqual(anchor);
    expect(visibleLogWindow(2000, 1000, 400, 20)).toEqual({ first: 35, last: 85, total: 2000 });
  });

  it('drops and marks the far end of each 2,000-entry window', () => {
    const current = { entries: entries(51, 2050), hasOlder: true, hasNewer: false };
    const older = mergeLogRows({ ...current, hasOlder: false }, entries(1, 50), 'older');
    const newer = mergeLogRows(current, entries(2051, 2100), 'newer');
    expect(older).toMatchObject({ hasOlder: false, hasNewer: true });
    expect(newer).toMatchObject({ hasOlder: true, hasNewer: false });
    expect(older.entries.map(({ id }) => id)).toEqual(entries(1, 2000).map(({ id }) => id));
    expect(newer.entries[0].id).toBe(101);
    expect(newer.entries).toHaveLength(2000);
  });

  it('preserves the visible end if scrolling reverses before an older page arrives at the buffer cap', async () => {
    const { session, state } = makeSession();
    resolvePage(entries(1951, 2100), 2100, true);
    await session.start();
    for (let end = 1950; end >= 150; end -= 50) {
      resolvePage(entries(end - 49, end), 2100, true);
      await session.loadPage('older');
    }
    const previous = state();
    expect(previous.entries).toHaveLength(2000);
    resolvePage(entries(51, 100), 2100, true);
    const delayed = session.loadPage('older');
    session.setViewport(true, 'newer');
    await delayed;
    expect(state().entries.map(({ id }) => id)).toEqual(previous.entries.map(({ id }) => id));
    expect(state()).toMatchObject({ hasOlder: true, hasNewer: false });
  });

  it('fills every page of an after-ID gap and resumes repeat updates from the old stream cursor', async () => {
    vi.useFakeTimers();
    const { session, state } = makeSession();
    resolvePage(entries(11, 20), 100, true);
    session.setVisible(true);
    await session.start();
    const first = openStream.mock.calls[0][2];
    first.open();
    first.event(entry(21), 101);
    session.setViewport(false, 'older');
    first.error();
    expect(state().connected).toBe(false);

    resolvePage(entries(22, 23), 103, true);
    resolvePage(entries(24, 25), 106);
    await vi.advanceTimersByTimeAsync(1000);
    expect(fetchPage.mock.calls.slice(1).map((call) => call[1].after)).toEqual([21, 23]);
    expect(openStream.mock.calls[1][1]).toBe(101);

    const next = openStream.mock.calls[1][2];
    next.open();
    next.event(entry(23), 103);
    next.event(entry(19, 3), 107);
    expect(state().entries.map(({ id }) => id)).toEqual(entries(11, 25).map(({ id }) => id));
    expect(state().entries.find(({ id }) => id === 19)?.count).toBe(3);
    expect(state()).toMatchObject({ newCount: 4, connected: true });
    session.setViewport(true, 'newer');
    expect(state().newCount).toBe(0);
  });

  it('only opens the stream while the panel is visible', async () => {
    const { session, state } = makeSession();
    const close = vi.fn();
    openStream.mockReturnValue(close);
    resolvePage([entry(1)]);
    await session.start();
    expect(openStream).not.toHaveBeenCalled();
    session.setVisible(true);
    openStream.mock.calls[0][2].open();
    expect(state().connected).toBe(true);
    session.setVisible(false);
    expect(close).toHaveBeenCalledOnce();
    expect(state().connected).toBe(false);
  });
});

describe('runner log after a failed filter request', () => {
  it('drops the lines of the old filter, and keeps them when the same filter fails', async () => {
    const { session, state } = makeSession();
    resolvePage(entries(1, 3));
    await session.start();
    const again = (filters: typeof EMPTY_RUNNER_FILTERS) => {
      let next = state();
      fetchPage.mockRejectedValueOnce(new Error('offline'));
      return new LogSession(RUNNER_SOURCE, filters, next, (value) => { next = value; }).start().then(() => next);
    };
    expect((await again(EMPTY_RUNNER_FILTERS)).entries).toHaveLength(3);
    expect(await again({ ...EMPTY_RUNNER_FILTERS, level: 'error' })).toMatchObject({ entries: [], failed: true, hasOlder: false });
  });

  it('shows a repeated warning that arrives after a newer entry', async () => {
    const { session, state } = makeSession();
    resolvePage(entries(1, 9), 9);
    session.setVisible(true);
    await session.start();
    const handlers = openStream.mock.calls[0][2];
    handlers.open();
    handlers.event(entry(11), 11);
    handlers.event(entry(10, 2), 12);
    expect(state().entries.map(({ id }) => id).slice(-3)).toEqual([9, 10, 11]);
  });
});

describe('runner log end notice', () => {
  it('names both limits', () => {
    expect(RUNNER_TEXTS.endNotice).toBe('The runner log keeps up to 50,000 entries for up to 30 days.');
  });
});
