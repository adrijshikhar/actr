import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { LAST_VISIT_STORAGE_KEY, setStoredFailAlerts, setStoredLastVisit } from '@/components/settings/preferences';
import { ToastProvider } from '@/components/ui/toast';
import { AppProvider, useAppContext } from '@/context/AppContext';
import type { RunRecord } from '@/lib/api';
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
    expect(openHistoryWithStatus).toHaveBeenCalledWith('failed');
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
});

describe('useRunFailureToasts interrupted on open', () => {
  beforeEach(() => { localStorage.clear(); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('mentions interrupted runs when interrupted failures are included', async () => {
    const pushInterrupted = vi.fn();
    setStoredLastVisit(Date.parse('2027-01-01T10:00:00Z'));
    render(
      <HookHarness
        runs={[makeRun({ id: 'r2', workflow: 'CI', status: 'interrupted', ended_at: '2027-01-01T10:06:00Z' })]}
        isLoading={false}
        isUnauthorized={false}
        pushToast={pushInterrupted}
        fetchFailedRuns={vi.fn().mockResolvedValue([makeRun({ id: 'r1', workflow: 'Build', status: 'failed', ended_at: '2027-01-01T10:05:00Z' })])}
      />
    );
    await waitFor(() => expect(pushInterrupted).toHaveBeenCalledTimes(1));
    expect(pushInterrupted.mock.calls[0][0].title).toBe('2 runs failed or were interrupted since your last visit');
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
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });

    const { rerender } = render(<HookHarness runs={[makeRun({ id: 'r1', workflow: 'Test (web-ui)', status: 'running' })]} isLoading={false} isUnauthorized={false} pushToast={pushToast} />);
    rerender(<HookHarness runs={[makeRun({ id: 'r1', workflow: 'Test (web-ui)', status: 'failed', ended_at: '2027-01-01T10:03:00Z' })]} isLoading={false} isUnauthorized={false} pushToast={pushToast} />);

    await vi.advanceTimersByTimeAsync(2100);
    expect(NotificationMock).toHaveBeenCalledWith('Test (web-ui) failed', { body: 'aim, after 3m 24s' });
    expect(pushToast).not.toHaveBeenCalled();
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => false });
  });
});

describe('AppToastViewport integration', () => {
  beforeEach(() => { localStorage.clear(); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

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
