import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { RunRecord } from '@/lib/api';
import { TooltipProvider } from '@/components/ui/tooltip';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { HistoryView } from '../HistoryView';

function makeRun(idx: number, overrides?: Partial<RunRecord>): RunRecord {
  return {
    id: `run-${String(idx).padStart(4, '0')}-abcd`,
    name: `Workflow ${idx}`,
    workflow: `Workflow ${idx}`,
    repo: idx % 2 === 0 ? 'adrijshikhar/aim' : 'adrijshikhar/actr',
    repo_alias: idx % 2 === 0 ? 'aim' : 'actr',
    owner: 'adrijshikhar',
    status: 'success',
    started_at: '2027-01-01T12:00:00Z',
    ended_at: '2027-01-01T12:01:00Z',
    duration_sec: 48,
    driver: 'host',
    ...overrides,
  };
}

function makeSlice(offset: number, limit: number, total = 100) {
  const end = Math.min(offset + limit, total);
  const runs: RunRecord[] = [];
  for (let i = offset; i < end; i += 1) runs.push(makeRun(i + 1));
  return { runs, total, limit, offset };
}

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

function renderHistory(onSelectRun = vi.fn()) {
  return render(
    <TooltipProvider>
      <HistoryView onSelectRun={onSelectRun} />
    </TooltipProvider>
  );
}

describe('HistoryView buffered pagination', () => {
  afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers(); });

  it('loads 75 items initially, renders page 2 immediately, and prefetches page 4', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      const u = new URL(url, 'http://localhost');
      return jsonRes(makeSlice(Number(u.searchParams.get('offset') ?? '0'), Number(u.searchParams.get('limit') ?? '25'), 100));
    });
    vi.stubGlobal('fetch', fetchMock);
    renderHistory();
    expect(await screen.findByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('limit=75&offset=0'), expect.any(Object));
    expect(screen.getByText('1 to 25 of 100 runs')).toBeInTheDocument();

    const callsBeforeNext = fetchMock.mock.calls.length;
    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(screen.getByRole('row', { name: /Workflow 26\b/i })).toBeInTheDocument();
    expect(screen.getByText('26 to 50 of 100 runs')).toBeInTheDocument();
    await waitFor(() => {
      expect(fetchMock.mock.calls.length).toBe(callsBeforeNext + 1);
      expect(fetchMock).toHaveBeenLastCalledWith(expect.stringContaining('limit=25&offset=75'), expect.any(Object));
    });
  });
});

describe('HistoryView request abort on filter change', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('aborts in-flight requests when filters change and keeps old rows until response arrives', async () => {
    const signals: AbortSignal[] = [];
    let resolveLatest: ((res: Response) => void) | null = null;
    let callCount = 0;
    vi.stubGlobal('fetch', vi.fn().mockImplementation((_url: string, init?: RequestInit) => {
      callCount += 1;
      if (init?.signal) signals.push(init.signal);
      if (callCount === 1) return jsonRes(makeSlice(0, 75, 25));
      return new Promise<Response>((resolve) => { resolveLatest = resolve; });
    }));

    renderHistory();
    expect(await screen.findByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'failed' } });
    expect(screen.getByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'running' } });
    expect(signals[1]?.aborted).toBe(true);

    await act(async () => {
      resolveLatest?.(new Response(JSON.stringify({ runs: [makeRun(99, { status: 'running' })], total: 1, limit: 75, offset: 0 }), { status: 200 }));
    });
    expect(await screen.findByRole('row', { name: /Workflow 99\b/i })).toBeInTheDocument();
  });
});

describe('HistoryView filters and Clear filters', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('sends status=success for Succeeded, exact repo filter, and resets on Clear filters', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      const u = new URL(url, 'http://localhost');
      if (u.searchParams.get('status') === 'success' && u.searchParams.get('repo') === 'adrijshikhar/aim') {
        return jsonRes({ runs: [], total: 0, limit: 75, offset: 0 });
      }
      return jsonRes(makeSlice(0, 75, 2));
    });
    vi.stubGlobal('fetch', fetchMock);
    renderHistory();
    expect(await screen.findByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Status'), 'success');
    await waitFor(() => expect(fetchMock).toHaveBeenLastCalledWith(expect.stringContaining('status=success'), expect.any(Object)));
    expect(fetchMock).not.toHaveBeenCalledWith(expect.stringContaining('status=completed'), expect.any(Object));

    await user.selectOptions(screen.getByLabelText('Repository'), 'adrijshikhar/aim');
    expect(await screen.findByText('No runs found')).toBeInTheDocument();
    expect(screen.getByText('No runs match these filters.')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(await screen.findByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    expect((screen.getByLabelText('Status') as HTMLSelectElement).value).toBe('all');
    expect((screen.getByLabelText('Repository') as HTMLSelectElement).value).toBe('');
  });
});

describe('HistoryView keyboard navigation and queued duration', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('opens run detail on Enter key and renders em dash for queued duration', async () => {
    const onSelectRun = vi.fn();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ runs: [makeRun(1, { id: 'queued-123456', status: 'queued', duration_sec: 0 })], total: 1, limit: 75, offset: 0 }), { status: 200 })
    ));
    renderHistory(onSelectRun);
    const row = await screen.findByRole('row', { name: /Workflow 1\b/i });
    expect(within(row).getByText('—')).toBeInTheDocument();
    row.focus();
    fireEvent.keyDown(row, { key: 'Enter' });
    expect(onSelectRun).toHaveBeenCalledWith('queued-123456');
  });
});

function InitialStatusHarness() {
  const { activeTab, historyInitialStatus, openHistoryWithStatus, refreshHandlerRef } = useAppContext();
  return (
    <div>
      <button type="button" onClick={() => openHistoryWithStatus('failed')}>Open failed</button>
      <button type="button" onClick={() => void refreshHandlerRef.current?.()}>Refresh page</button>
      <div data-testid="pending-status">{historyInitialStatus ?? 'none'}</div>
      {activeTab === 'history' && <TooltipProvider><HistoryView onSelectRun={vi.fn()} /></TooltipProvider>}
    </div>
  );
}

describe('HistoryView AppContext integration', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('consumes historyInitialStatus and polls only visible page on refresh', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      if (url.startsWith('/api/status')) return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1, host_cpu: 5, host_mem_used: 100, host_mem_total: 1000, uptime_seconds: 10 });
      if (url.startsWith('/api/runners')) return jsonRes([{ name: 'r1', repo: 'adrijshikhar/actr', labels: [], max_concurrency: 2, active_slots: 0, status: 'idle' }]);
      if (url.startsWith('/api/runs')) return jsonRes(makeSlice(0, 75, 40));
      return jsonRes({ status: 'running' });
    });
    vi.stubGlobal('fetch', fetchMock);
    render(<AppProvider><InitialStatusHarness /></AppProvider>);
    await user.click(await screen.findByRole('button', { name: 'Open failed' }));
    await waitFor(() => {
      expect(screen.getByTestId('pending-status')).toHaveTextContent('none');
      expect((screen.getByLabelText('Status') as HTMLSelectElement).value).toBe('failed');
    });
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/api/runs?limit=75&offset=0&status=failed'), expect.any(Object));
    await user.click(screen.getByRole('button', { name: 'Refresh page' }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/api/runs?limit=25&offset=0&status=failed'), expect.any(Object)));
  });
});
