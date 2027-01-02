import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { getStoredLastVisit, LAST_VISIT_STORAGE_KEY, setStoredFailAlerts, setStoredLastVisit } from '@/components/settings/preferences';
import { ToastProvider } from '@/components/ui/toast';
import { AppProvider, useAppContext } from '@/context/AppContext';
import type { RunRecord } from '@/lib/api';
import { toastCutoffLabels } from '@/views/history/historyBuffer';
import { AppToastViewport } from './AppToastViewport';
import { useRunFailureToasts, type UseRunFailureToastsOptions } from './useRunFailureToasts';

function makeRun(overrides: Partial<RunRecord> = {}): RunRecord {
  return {
    id: 'run-1',
    name: 'Test (web-ui)',
    workflow: 'Test (web-ui)',
    repo: 'adrijshikhar/aim',
    repo_alias: 'aim',
    owner: 'adrijshikhar',
    status: 'running',
    started_at: '2027-01-01T10:00:00Z',
    ended_at: '',
    duration_sec: 204,
    driver: 'docker',
    ...overrides,
  };
}

function HookHarness(props: UseRunFailureToastsOptions) {
  useRunFailureToasts(props);
  return null;
}

const previousVisit = Date.parse('2027-01-01T10:00:00Z');

describe('useRunFailureToasts on open', () => {
  beforeEach(() => { localStorage.clear(); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('initializes actr.lastVisit and emits no toast on first visit ever', () => {
    const pushToast = vi.fn();
    const fetchFailedRuns = vi.fn().mockResolvedValue([makeRun({ id: 'old-fail', status: 'failed', ended_at: '2027-01-01T09:00:00Z' })]);
    render(<HookHarness runs={[]} isLoading={false} isUnauthorized={false} pushToast={pushToast} fetchFailedRuns={fetchFailedRuns} />);
    expect(localStorage.getItem(LAST_VISIT_STORAGE_KEY)).not.toBeNull();
    expect(fetchFailedRuns).not.toHaveBeenCalled();
    expect(pushToast).not.toHaveBeenCalled();
  });

  it('shows summary toast when multiple runs failed since last visit', async () => {
    const pushToast = vi.fn();
    const openHistoryWithStatus = vi.fn();
    setStoredLastVisit(Date.parse('2027-01-01T10:00:00Z'));
    const fetchFailedRuns = vi.fn().mockResolvedValue([
      makeRun({ id: 'r1', workflow: 'Integration tests (#12)', status: 'failed', ended_at: '2027-01-01T10:05:00Z' }),
      makeRun({ id: 'r2', workflow: 'CI (#45)', status: 'failed', ended_at: '2027-01-01T10:06:00Z' }),
      makeRun({ id: 'r-old', workflow: 'Old', status: 'failed', ended_at: '2027-01-01T09:00:00Z' }),
    ]);

    render(<HookHarness runs={[]} isLoading={false} isUnauthorized={false} pushToast={pushToast} openHistoryWithStatus={openHistoryWithStatus} fetchFailedRuns={fetchFailedRuns} />);
    await waitFor(() => expect(pushToast).toHaveBeenCalledTimes(1));
    const toast = pushToast.mock.calls[0][0];
    expect(toast.title).toBe('2 runs failed since your last visit');
    expect(toast.description).toBe('Integration tests (#12) and CI (#45)');
    toast.action.onClick();
    expect(openHistoryWithStatus).toHaveBeenCalledWith('failed', '2027-01-01T10:00:00.000Z');
  });

  it('uses single-run text on open for 1 failure', async () => {
    const pushToast = vi.fn();
    const openRunDetail = vi.fn();
    setStoredLastVisit(Date.parse('2027-01-01T10:00:00Z'));
    const fetchFailedRuns = vi.fn().mockResolvedValue([
      makeRun({ id: 'r1', workflow: 'Test (web-ui)', status: 'failed', duration_sec: 204, ended_at: '2027-01-01T10:05:00Z' }),
    ]);
    render(<HookHarness runs={[]} isLoading={false} isUnauthorized={false} pushToast={pushToast} openRunDetail={openRunDetail} fetchFailedRuns={fetchFailedRuns} />);
    await waitFor(() => expect(pushToast).toHaveBeenCalledTimes(1));
    expect(pushToast.mock.calls[0][0]).toMatchObject({ title: 'Test (web-ui) failed', description: 'aim, after 3m 24s' });
    pushToast.mock.calls[0][0].action.onClick();
    expect(openRunDetail).toHaveBeenCalledWith('r1');
  });

  it('waits for the first successful snapshot and retries a rejected catch-up without advancing the visit', async () => {
    setStoredLastVisit(previousVisit);
    const pushToast = vi.fn();
    const fetchFailedRuns = vi.fn()
      .mockRejectedValueOnce(new Error('History unavailable'))
      .mockResolvedValue([makeRun({ status: 'failed', ended_at: '2027-01-01T10:05:00Z' })]);
    const props = { pushToast, fetchFailedRuns, isLoading: false, runsSnapshotAt: previousVisit + 600000 };
    const { rerender } = render(<HookHarness runs={[]} runsSnapshotReady={false} {...props} />);
    expect(fetchFailedRuns).not.toHaveBeenCalled();
    expect(getStoredLastVisit()).toBe(previousVisit);

    await act(async () => rerender(<HookHarness runs={[]} runsSnapshotReady {...props} />));
    expect(fetchFailedRuns).toHaveBeenCalledTimes(1);
    expect(getStoredLastVisit()).toBe(previousVisit);
    expect(pushToast).not.toHaveBeenCalled();

    rerender(<HookHarness runs={[]} runsSnapshotReady {...props} />);
    await waitFor(() => expect(pushToast).toHaveBeenCalledTimes(1));
    expect(fetchFailedRuns).toHaveBeenCalledTimes(2);
    expect(getStoredLastVisit()).toBeGreaterThan(previousVisit);
  });

  it('remembers the successful run snapshot time when the tab hides', async () => {
    const fetchFailedRuns = () => Promise.resolve([]);
    const { rerender } = render(<HookHarness runs={[]} runsSnapshotAt={previousVisit} fetchFailedRuns={fetchFailedRuns} />);
    const nextSnapshot = previousVisit + 5000;
    await act(async () => rerender(<HookHarness runs={[]} runsSnapshotAt={nextSnapshot} fetchFailedRuns={fetchFailedRuns} />));
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    document.dispatchEvent(new Event('visibilitychange'));
    expect(getStoredLastVisit()).toBe(nextSnapshot);
  });
});

describe('useRunFailureToasts interrupted on open', () => {
  beforeEach(() => { localStorage.clear(); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('includes interrupted runs outside the dashboard snapshot and beyond the first history page', async () => {
    const pushToast = vi.fn();
    setStoredLastVisit(previousVisit);
    const fetchMock = vi.fn((url: string) => {
      const query = new URL(url, 'http://localhost').searchParams;
      const offset = Number(query.get('offset'));
      const status = query.get('status') ?? '';
      const total = status === 'interrupted' ? 101 : 1;
      const runs = Array.from({ length: Math.min(total - offset, 100) }, (_, index) => makeRun({
        id: `${status}-${offset + index}`, status, ended_at: '2027-01-01T10:05:00Z',
      }));
      return Promise.resolve(new Response(JSON.stringify({ runs, total, limit: 100, offset })));
    });
    vi.stubGlobal('fetch', fetchMock);
    render(<HookHarness runs={[]} pushToast={pushToast} />);
    await waitFor(() => expect(pushToast).toHaveBeenCalledTimes(1));
    expect(pushToast.mock.calls[0][0].title).toBe('102 runs failed or were interrupted since your last visit');
    expect(fetchMock.mock.calls.map(([url]) => new URL(url, 'http://localhost').searchParams.get('ended_since')))
      .toEqual(Array(3).fill('2027-01-01T10:00:00.000Z'));
  });
});

describe('useRunFailureToasts live transitions and notifications', () => {
  beforeEach(() => { localStorage.clear(); vi.useFakeTimers({ shouldAdvanceTime: true }); });
  afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('batches live failures within 2s and ignores succeeded/started/queued runs', async () => {
    const pushToast = vi.fn();
    const initial = [makeRun({ id: 'r1', workflow: 'Lint', status: 'running' }), makeRun({ id: 'r2', workflow: 'Test', status: 'running' }), makeRun({ id: 'r3', workflow: 'Build', status: 'running' })];
    const { rerender } = render(<HookHarness runs={initial} isLoading={false} isUnauthorized={false} pushToast={pushToast} />);

    rerender(<HookHarness runs={[makeRun({ id: 'r1', workflow: 'Lint', status: 'failed', ended_at: '2027-01-01T10:02:00Z' }), makeRun({ id: 'r3', workflow: 'Build', status: 'success', ended_at: '2027-01-01T10:02:00Z' }), makeRun({ id: 'r4', workflow: 'Deploy', status: 'queued' }), makeRun({ id: 'r2', workflow: 'Test', status: 'running' })]} isLoading={false} isUnauthorized={false} pushToast={pushToast} />);
    await vi.advanceTimersByTimeAsync(1000);
    rerender(<HookHarness runs={[makeRun({ id: 'r1', workflow: 'Lint', status: 'failed', ended_at: '2027-01-01T10:02:00Z' }), makeRun({ id: 'r2', workflow: 'Test', status: 'failed', ended_at: '2027-01-01T10:02:01Z' })]} isLoading={false} isUnauthorized={false} pushToast={pushToast} />);

    expect(pushToast).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1100);
    expect(pushToast).toHaveBeenCalledTimes(1);
    expect(pushToast.mock.calls[0][0].title).toBe('2 runs failed');
  });

  it('sends browser Notification instead of toast when document is hidden and alerts enabled', async () => {
    const pushToast = vi.fn();
    const NotificationMock = vi.fn();
    Object.assign(NotificationMock, { permission: 'granted', requestPermission: vi.fn() });
    vi.stubGlobal('Notification', NotificationMock);
    setStoredFailAlerts(true);
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);

    const { rerender } = render(<HookHarness runs={[makeRun({ id: 'r1', workflow: 'Test (web-ui)', status: 'running' })]} isLoading={false} isUnauthorized={false} pushToast={pushToast} />);
    rerender(<HookHarness runs={[makeRun({ id: 'r1', workflow: 'Test (web-ui)', status: 'failed', ended_at: '2027-01-01T10:03:00Z' })]} isLoading={false} isUnauthorized={false} pushToast={pushToast} />);

    await vi.advanceTimersByTimeAsync(2100);
    expect(NotificationMock).toHaveBeenCalledWith('Test (web-ui) failed', { body: 'aim, after 3m 24s' });
    expect(pushToast).not.toHaveBeenCalled();
  });

  it('falls back to an in-app toast when browser notification creation throws', async () => {
    const pushToast = vi.fn();
    const NotificationMock = vi.fn(function () { throw new TypeError('Unsupported'); });
    Object.assign(NotificationMock, { permission: 'granted' });
    vi.stubGlobal('Notification', NotificationMock);
    setStoredFailAlerts(true);
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    const { rerender } = render(<HookHarness runs={[makeRun()]} pushToast={pushToast} />);
    rerender(<HookHarness runs={[makeRun({ status: 'failed' })]} pushToast={pushToast} />);
    await vi.advanceTimersByTimeAsync(2100);
    expect(NotificationMock).toHaveBeenCalledTimes(1);
    expect(pushToast).toHaveBeenCalledTimes(1);
  });

  it('requires a genuine recent end time for unseen failures', async () => {
    vi.setSystemTime(new Date('2027-01-01T10:00:00Z'));
    const pushToast = vi.fn();
    const { rerender } = render(<HookHarness runs={[]} pushToast={pushToast} />);
    rerender(<HookHarness pushToast={pushToast} runs={[
      makeRun({ id: 'empty', status: 'failed' }),
      makeRun({ id: 'invalid', status: 'failed', ended_at: 'invalid' }),
      makeRun({ id: 'old', status: 'interrupted', ended_at: '2027-01-01T09:59:59Z' }),
      makeRun({ id: 'new', status: 'failed', ended_at: '2027-01-01T10:00:00Z' }),
    ]} />);
    await vi.advanceTimersByTimeAsync(2100);
    expect(pushToast).toHaveBeenCalledTimes(1);
    expect(pushToast.mock.calls[0][0].id).toBe('run-failed-new');
  });

  it.each(['catch-up', 'live'])('reports a failure once when the %s alert arrives first', async (first) => {
    setStoredLastVisit(previousVisit);
    const pushToast = vi.fn();
    let completeCatchUp!: (runs: RunRecord[]) => void;
    const fetchFailedRuns = () => new Promise<RunRecord[]>((resolve) => { completeCatchUp = resolve; });
    const { rerender } = render(<HookHarness runs={[makeRun()]} pushToast={pushToast} fetchFailedRuns={fetchFailedRuns} />);
    const failure = makeRun({ status: 'failed', ended_at: '2027-01-01T10:05:00Z' });
    rerender(<HookHarness runs={[failure]} pushToast={pushToast} fetchFailedRuns={fetchFailedRuns} />);
    if (first === 'live') {
      await vi.advanceTimersByTimeAsync(2100);
      expect(pushToast).toHaveBeenCalledTimes(1);
      expect(getStoredLastVisit()).toBe(previousVisit);
    }
    await act(async () => completeCatchUp([failure]));
    await vi.advanceTimersByTimeAsync(2100);
    expect(pushToast).toHaveBeenCalledTimes(1);
  });
});

describe('useRunFailureToasts View runs and old runs', () => {
  beforeEach(() => { localStorage.clear(); vi.useFakeTimers({ shouldAdvanceTime: true }); vi.setSystemTime(new Date('2027-01-01T10:00:00Z')); });
  afterEach(() => { toastCutoffLabels.clear(); vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it.each([
    [['failed', 'failed'], 'failed'],
    [['interrupted', 'interrupted'], 'interrupted'],
    [['failed', 'interrupted'], 'all'],
  ])('opens History for %j with status %s and the time of the batch', async (statuses, filter) => {
    const pushToast = vi.fn();
    const openHistoryWithStatus = vi.fn();
    const props = { pushToast, openHistoryWithStatus, fetchFailedRuns: () => Promise.resolve([]) };
    const { rerender } = render(<HookHarness runs={[]} {...props} />);
    rerender(<HookHarness {...props} runs={statuses.map((status, i) => makeRun({ id: `r${i}`, status, ended_at: `2027-01-01T10:0${2 - i}:00Z` }))} />);
    await vi.advanceTimersByTimeAsync(2100);
    pushToast.mock.calls[0][0].action.onClick();
    expect(openHistoryWithStatus).toHaveBeenCalledWith(filter, '2027-01-01T10:01:00.000Z');
    expect(toastCutoffLabels.get('2027-01-01T10:01:00.000Z')).toMatch(/^Since \d\d:\d\d:00$/);
  });

  it('names the catch-up time limit after the last visit', async () => {
    setStoredLastVisit(previousVisit - 3600000);
    const pushToast = vi.fn();
    const fetchFailedRuns = () => Promise.resolve(['a', 'b'].map((id) => makeRun({ id, status: 'failed', ended_at: '2027-01-01T09:30:00Z' })));
    render(<HookHarness runs={[]} pushToast={pushToast} openHistoryWithStatus={vi.fn()} fetchFailedRuns={fetchFailedRuns} />);
    await waitFor(() => expect(pushToast).toHaveBeenCalledTimes(1));
    pushToast.mock.calls[0][0].action.onClick();
    expect(toastCutoffLabels.get('2027-01-01T09:00:00.000Z')).toBe('Since last visit');
  });

  it('reports a long-running failure that is not among the newest runs, once', async () => {
    const opened = Date.parse('2027-01-01T10:00:00Z');
    setStoredLastVisit(opened - 1000);
    const pushToast = vi.fn();
    const old = makeRun({ id: 'old', status: 'failed', ended_at: '2027-01-01T10:00:03Z' });
    const fetchFailedRuns = vi.fn().mockResolvedValueOnce([]).mockRejectedValueOnce(new Error('offline')).mockResolvedValue([old]);
    const props = { pushToast, fetchFailedRuns, runs: [] };
    const { rerender } = render(<HookHarness {...props} runsSnapshotAt={opened} />);
    await act(async () => rerender(<HookHarness {...props} runsSnapshotAt={opened + 5000} />));
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    document.dispatchEvent(new Event('visibilitychange'));
    expect(getStoredLastVisit()).toBe(opened);
    await act(async () => rerender(<HookHarness {...props} runsSnapshotAt={opened + 10000} />));
    await vi.advanceTimersByTimeAsync(2100);
    await act(async () => rerender(<HookHarness {...props} runsSnapshotAt={opened + 15000} />));
    await vi.advanceTimersByTimeAsync(2100);
    expect(pushToast).toHaveBeenCalledTimes(1);
    expect(pushToast.mock.calls[0][0].id).toBe('run-failed-old');
    expect(fetchFailedRuns.mock.calls[2][0]).toBe(opened);
  });
});

describe('AppToastViewport integration', () => {
  beforeEach(() => { localStorage.clear(); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('waits for a valid runs response even when the rest of the dashboard loads', async () => {
    const user = userEvent.setup();
    setStoredLastVisit(previousVisit);
    const firstRuns = vi.fn()
      .mockResolvedValueOnce(new Response('', { status: 503 }))
      .mockImplementation(() => Promise.resolve(new Response(JSON.stringify({ runs: [], total: 0, limit: 25, offset: 0 }))));
    const catchUp = vi.fn().mockImplementation(() => Promise.resolve(new Response(JSON.stringify({
      runs: [makeRun({ id: 'late', workflow: 'Delayed', status: 'failed', ended_at: '2027-01-01T10:05:00Z' })],
      total: 1, limit: 100, offset: 0,
    }))));
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.includes('status=failed')) return catchUp();
      if (url.includes('status=interrupted')) return Promise.resolve(new Response(JSON.stringify({ runs: [], total: 0, limit: 100, offset: 0 })));
      if (url.startsWith('/api/runs')) return firstRuns();
      return Promise.resolve(new Response('{}'));
    }));
    function Refresh() {
      const { isLoading, refreshAll } = useAppContext();
      return <button type="button" disabled={isLoading} onClick={() => void refreshAll()}>Refresh</button>;
    }
    render(<AppProvider><ToastProvider><Refresh /><AppToastViewport /></ToastProvider></AppProvider>);

    const refresh = screen.getByRole('button', { name: 'Refresh' });
    await waitFor(() => expect(refresh).toBeEnabled());
    expect(catchUp).not.toHaveBeenCalled();
    expect(getStoredLastVisit()).toBe(previousVisit);
    await user.click(refresh);
    expect(await screen.findByText('Delayed failed')).toBeInTheDocument();
    expect(catchUp).toHaveBeenCalledTimes(1);
  });

  it('renders inside AppProvider and holds toasts while dialog is open', async () => {
    const user = userEvent.setup();
    setStoredLastVisit(Date.parse('2027-01-01T10:00:00Z'));
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => {
      if (url.startsWith('/api/status')) return Promise.resolve(new Response(JSON.stringify({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1, host_cpu: 5, host_mem_used: 1, host_mem_total: 2, uptime_seconds: 10 }), { status: 200 }));
      if (url.includes('status=failed')) return Promise.resolve(new Response(JSON.stringify({ runs: [makeRun({ id: 'rf', workflow: 'Nightly', status: 'failed', ended_at: '2099-01-01T00:00:00Z' })], total: 1, limit: 100, offset: 0 }), { status: 200 }));
      if (url.startsWith('/api/runs')) return Promise.resolve(new Response(JSON.stringify({ runs: [], total: 0, limit: 25, offset: 0 }), { status: 200 }));
      if (url.startsWith('/api/runners')) return Promise.resolve(new Response(JSON.stringify([]), { status: 200 }));
      return Promise.resolve(new Response(JSON.stringify({ status: 'running' }), { status: 200 }));
    }));
    function DialogGate() {
      const { openSettings, closeSettings } = useAppContext();
      return (<><button type="button" onClick={() => openSettings('general')}>Open</button><button type="button" onClick={() => closeSettings()}>Close</button></>);
    }
    render(<AppProvider><ToastProvider><DialogGate /><AppToastViewport /></ToastProvider></AppProvider>);

    expect(await screen.findByText('Nightly failed')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Open' }));
    expect(screen.queryByText('Nightly failed')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Close' }));
    expect(await screen.findByText('Nightly failed')).toBeInTheDocument();
  });
});
