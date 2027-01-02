import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { RunRecord } from '@/lib/api';
import { TooltipProvider } from '@/components/ui/tooltip';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { HistoryView } from '../HistoryView';
import { toastCutoffLabels } from './historyBuffer';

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

afterEach(() => vi.unstubAllGlobals());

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

describe('HistoryView load states', () => {
  it('waits for the fetched total and can retry an initial request failure', async () => {
    const fetchMock = vi.fn()
      .mockImplementationOnce(() => jsonRes({ error: 'Unavailable' }, 503))
      .mockImplementationOnce(() => jsonRes(makeSlice(0, 75, 80)));
    vi.stubGlobal('fetch', fetchMock);
    render(<TooltipProvider><HistoryView runs={[makeRun(1)]} onSelectRun={vi.fn()} /></TooltipProvider>);

    expect(screen.getByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    expect(screen.queryByText('1 to 1 of 1 runs')).not.toBeInTheDocument();
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load run history');
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('1 to 25 of 80 runs')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('renders nothing for a rejected session without showing Access token needed', async () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonRes({ error: 'Unauthorized' }, 401)));
    const { container } = renderHistory();
    await waitFor(() => expect(container).toBeEmptyDOMElement());
    expect(screen.queryByText('Access token needed')).not.toBeInTheDocument();
    expect(screen.queryByText('No runs yet')).not.toBeInTheDocument();
  });

  it('shows unfiltered empty history without a Clear filters action', async () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonRes(makeSlice(0, 75, 0))));
    renderHistory();
    expect(await screen.findByText('No runs yet')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Clear filters' })).not.toBeInTheDocument();
  });
});

describe('HistoryView request abort on filter change', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('aborts in-flight requests when filters change and keeps old rows until response arrives', async () => {
    const signals: AbortSignal[] = [];
    const resolvers: Array<(res: Response) => void> = [];
    let callCount = 0;
    vi.stubGlobal('fetch', vi.fn().mockImplementation((_url: string, init?: RequestInit) => {
      callCount += 1;
      if (init?.signal) signals.push(init.signal);
      if (callCount === 1) return jsonRes(makeSlice(0, 75, 25));
      return new Promise<Response>((resolve) => resolvers.push(resolve));
    }));

    renderHistory();
    expect(await screen.findByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'failed' } });
    expect(screen.getByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'running' } });
    expect(signals[1]?.aborted).toBe(true);

    await act(async () => { resolvers[0](Response.json({ error: 'Unavailable' }, { status: 503 })); });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();

    await act(async () => {
      resolvers[1](Response.json({ runs: [makeRun(99, { status: 'running' })], total: 1, limit: 75, offset: 0 }));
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

  it('opens run detail on Enter key and renders two hyphens for queued duration', async () => {
    const onSelectRun = vi.fn();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ runs: [makeRun(1, { id: 'queued-123456', status: 'queued', duration_sec: 0, driver: '' })], total: 1, limit: 75, offset: 0 }), { status: 200 })
    ));
    renderHistory(onSelectRun);
    const row = await screen.findByRole('row', { name: /Workflow 1\b/i });
    const cells = within(row).getAllByRole('cell');
    expect(cells[4]).toHaveTextContent('--');
    expect(cells[5]).toHaveTextContent('--');
    row.focus();
    fireEvent.keyDown(row, { key: 'Enter' });
    expect(onSelectRun).toHaveBeenCalledWith('queued-123456');
  });
});

const DAY_CUTOFF = '2027-01-01T12:00:00.000Z';

function InitialStatusHarness() {
  const { activeTab, historyInitialStatus, openHistoryWithStatus, refreshHandlerRef } = useAppContext();
  return (
    <div>
      <button type="button" onClick={() => openHistoryWithStatus('failed', DAY_CUTOFF)}>Open failed</button>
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
    let runTotal = 40;
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      if (url.startsWith('/api/status')) return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1, host_cpu: 5, host_mem_used: 100, host_mem_total: 1000, uptime_seconds: 10 });
      if (url.startsWith('/api/runners')) return jsonRes([{ name: 'r1', repo: 'adrijshikhar/actr', labels: [], max_concurrency: 2, active_slots: 0, status: 'idle' }]);
      if (url.startsWith('/api/runs')) {
        const query = new URL(url, 'http://localhost').searchParams;
        return jsonRes(makeSlice(Number(query.get('offset') ?? '0'), Number(query.get('limit') ?? '25'), runTotal));
      }
      return jsonRes({ status: 'running' });
    });
    vi.stubGlobal('fetch', fetchMock);
    render(<AppProvider><InitialStatusHarness /></AppProvider>);
    await user.click(await screen.findByRole('button', { name: 'Open failed' }));
    await waitFor(() => {
      expect(screen.getByTestId('pending-status')).toHaveTextContent('none');
      expect((screen.getByLabelText('Status') as HTMLSelectElement).value).toBe('failed');
    });
    const filteredQuery = (limit: number, offset: number) =>
      `/api/runs?limit=${limit}&offset=${offset}&status=failed&ended_since=${encodeURIComponent(DAY_CUTOFF)}`;
    expect(fetchMock).toHaveBeenCalledWith(filteredQuery(75, 0), expect.any(Object));
    await user.click(await screen.findByRole('button', { name: 'Next' }));
    expect(screen.getByText('26 to 40 of 40 runs')).toBeInTheDocument();

    runTotal = 20;
    await user.click(screen.getByRole('button', { name: 'Refresh page' }));
    expect(await screen.findByText('1 to 20 of 20 runs')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(filteredQuery(25, 25), expect.any(Object));
    expect(fetchMock).toHaveBeenCalledWith(filteredQuery(25, 0), expect.any(Object));

    await user.click(screen.getByRole('button', { name: 'Clear 24-hour filter' }));
    expect(fetchMock).toHaveBeenCalledWith('/api/runs?limit=75&offset=0&status=failed', expect.any(Object));
  });
});

function ExpiryHarness() {
  const { status, isUnauthorized } = useAppContext();
  if (isUnauthorized) return <p>signed out</p>;
  return status ? <HistoryView onSelectRun={vi.fn()} /> : null;
}

describe('HistoryView on an expired session', () => {
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it.each([['desktop', 1024], ['phone', 390]])('asks for the global data again at once (%s)', async (_name, width) => {
    vi.stubGlobal('innerWidth', width);
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: width < 768 && query.includes('max-width'), media: query, addEventListener() {}, removeEventListener() {} }));
    let expired = false;
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.startsWith('/api/runs?limit=75')) expired = true; // the first request of the history itself
      if (expired) return jsonRes({ error: 'unauthorized' }, 401);
      if (url.startsWith('/api/status')) return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 0 });
      if (url.startsWith('/api/runners')) return jsonRes([]);
      if (url.startsWith('/api/runs')) return jsonRes(makeSlice(0, 25, 0));
      return jsonRes({});
    }));
    render(<AppProvider><TooltipProvider><ExpiryHarness /></TooltipProvider></AppProvider>);
    expect(await screen.findByText('signed out')).toBeInTheDocument();
  });
});

describe('HistoryView repairs', () => {
  it('offers Cancelled after Failed', () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonRes(makeSlice(0, 75, 1))));
    renderHistory();
    const options = within(screen.getByLabelText('Status')).getAllByRole('option').map((o) => (o as HTMLOptionElement).value);
    expect(options.indexOf('cancelled')).toBe(options.indexOf('failed') + 1);
  });

  it('drops rows of the old filters when the new request fails', async () => {
    const fetchMock = vi.fn()
      .mockImplementationOnce(() => jsonRes(makeSlice(0, 75, 1)))
      .mockImplementation(() => jsonRes({ error: 'Unavailable' }, 503));
    vi.stubGlobal('fetch', fetchMock);
    renderHistory();
    expect(await screen.findByRole('row', { name: /Workflow 1\b/i })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'failed' } });
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load run history');
    expect(screen.queryByRole('row', { name: /Workflow 1\b/i })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('drops the other buffered pages when a refresh of page one moves the rows', async () => {
    let shift = 0;
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.startsWith('/api/runners')) return jsonRes([]);
      if (!url.startsWith('/api/runs')) return jsonRes({});
      const query = new URL(url, 'http://localhost').searchParams;
      const offset = Number(query.get('offset'));
      const count = Math.min(Number(query.get('limit')), 100 + shift - offset);
      const runs = Array.from({ length: count }, (_, i) => makeRun(offset + i + 1 - shift));
      return jsonRes({ runs, total: 100 + shift, offset });
    }));
    let reload!: () => void | Promise<void>;
    function Harness() {
      const { refreshHandlerRef } = useAppContext();
      reload = () => refreshHandlerRef.current?.();
      return <TooltipProvider><HistoryView onSelectRun={vi.fn()} /></TooltipProvider>;
    }
    render(<AppProvider><Harness /></AppProvider>);
    expect(await screen.findByText('1 to 25 of 100 runs')).toBeInTheDocument();
    shift = 1;
    await act(async () => { await reload(); });
    await userEvent.click(screen.getByRole('button', { name: 'Next' }));
    expect(await screen.findByRole('row', { name: /Workflow 25\b/i })).toBeInTheDocument();
  });

  it('opens a toast preset with clean filters and the true name of its time limit', async () => {
    const user = userEvent.setup();
    toastCutoffLabels.set(DAY_CUTOFF, 'Since last visit');
    const fetchMock = vi.fn((url: string) => {
      if (url.startsWith('/api/runs')) return jsonRes(makeSlice(0, 75, 2));
      if (url.startsWith('/api/runners')) return jsonRes([]);
      return jsonRes({});
    });
    vi.stubGlobal('fetch', fetchMock);
    render(<AppProvider><InitialStatusHarness /></AppProvider>);
    await user.click(screen.getByRole('button', { name: 'Open failed' }));
    await screen.findByRole('row', { name: /Workflow 1\b/i });
    await user.selectOptions(screen.getByLabelText('Repository'), 'adrijshikhar/aim');
    await user.type(screen.getByLabelText('Search by workflow or run ID'), 'zzz');
    await user.click(screen.getByRole('button', { name: 'Open failed' }));
    await waitFor(() => expect(screen.getByLabelText('Search by workflow or run ID')).toHaveValue(''));
    expect(screen.getByLabelText('Repository')).toHaveValue('');
    await waitFor(() => expect(fetchMock).toHaveBeenLastCalledWith(
      `/api/runs?limit=75&offset=0&status=failed&ended_since=${encodeURIComponent(DAY_CUTOFF)}`, expect.any(Object)));
    expect(screen.getByRole('button', { name: 'Clear time filter' })).toHaveTextContent('Since last visit');
    toastCutoffLabels.clear();
  });
});

function BackHarness() {
  const { activeTab, setActiveTab, openRunDetail, goBackTo, openHistoryWithStatus } = useAppContext();
  return (
    <div>
      <button type="button" onClick={() => openHistoryWithStatus('failed', DAY_CUTOFF)}>Open failed</button>
      <button type="button" onClick={() => openRunDetail('run-1')}>Open run</button>
      <button type="button" onClick={() => goBackTo('history')}>Back arrow</button>
      <button type="button" onClick={() => setActiveTab('dashboard')}>Menu Dashboard</button>
      <button type="button" onClick={() => setActiveTab('history')}>Menu History</button>
      {activeTab === 'history' && <TooltipProvider><HistoryView onSelectRun={vi.fn()} /></TooltipProvider>}
    </div>
  );
}

describe('HistoryView filter in the history entry', () => {
  const status = () => (screen.getByLabelText('Status') as HTMLSelectElement).value;
  const click = (name: string) => userEvent.click(screen.getByRole('button', { name }));
  const stub = () => vi.stubGlobal('fetch', vi.fn((url: string) => jsonRes(url.startsWith('/api/runs') ? makeSlice(0, 75, 2) : url.startsWith('/api/runners') ? [] : {})));

  it('keeps status and time limit through back, and starts fresh from the menu', async () => {
    stub();
    render(<AppProvider><BackHarness /></AppProvider>);
    await click('Open failed');
    const kept = () => {
      expect(status()).toBe('failed');
      expect(screen.getByRole('button', { name: /^Clear .*filter$/ })).toBeInTheDocument();
    };

    await click('Open run');
    act(() => window.history.back()); // the browser's own back
    await waitFor(kept);

    await click('Open run');
    await click('Back arrow');
    await waitFor(kept);

    await click('Menu Dashboard');
    await click('Menu History');
    expect(status()).toBe('all');
    expect(screen.queryByRole('button', { name: /^Clear .*filter$/ })).not.toBeInTheDocument();
  });

  it('ignores a history entry of another shape', () => {
    stub();
    window.history.replaceState({ historyFilter: 'failed' }, '', '/history');
    render(<AppProvider><BackHarness /></AppProvider>);
    expect(status()).toBe('all');
  });
});
