import { act, render, renderHook, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@/components/ui/tooltip';
import type { RunRecord } from '@/lib/api';
import { PhoneHistory } from './PhoneHistory';
import { useHistoryFilters } from './useHistoryFilters';
import { useHistoryList } from './useHistoryList';

const makeRun = (idx: number): RunRecord => ({
  id: `run-${idx}`, name: `Flow ${idx}`, workflow: `Flow ${idx}`, repo: 'me/actr', repo_alias: 'actr',
  owner: 'me', status: 'success', started_at: '2027-01-01T12:00:00Z', ended_at: '2027-01-01T12:01:00Z', duration_sec: 48, driver: 'host',
});

function stubRuns(total: number) {
  const fetchMock = vi.fn().mockImplementation((url: string) => {
    const query = new URL(url, 'http://localhost').searchParams;
    const count = query.get('status') === 'failed' ? 2 : query.get('q') ? 0 : total;
    const offset = Number(query.get('offset') ?? 0);
    const end = Math.min(offset + Number(query.get('limit')), count);
    const runs = Array.from({ length: Math.max(0, end - offset) }, (_, i) => makeRun(offset + i + 1));
    return Promise.resolve(Response.json({ runs, total: count }));
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

function Harness({ onSelectRun }: { onSelectRun: (id: string) => void }) {
  const filters = useHistoryFilters(null);
  return <TooltipProvider><PhoneHistory {...filters} onSelectRun={onSelectRun} /></TooltipProvider>;
}

function stubObserver() {
  const callbacks: Array<() => void> = [];
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: IntersectionObserverCallback, options?: IntersectionObserverInit) {
      if (!options?.rootMargin?.includes('3400px')) return;
      callbacks.push(() => callback([{ isIntersecting: true } as IntersectionObserverEntry], this as never));
    }
    observe() {}
    unobserve() {} disconnect() {}
  });
  return () => act(async () => { callbacks[callbacks.length - 1]?.(); });
}

describe('PhoneHistory', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('opens a run from its row and loads more at the end of the list', async () => {
    const fetchMock = stubRuns(100);
    const reachEnd = stubObserver();
    const onSelectRun = vi.fn();
    render(<Harness onSelectRun={onSelectRun} />);

    await userEvent.click(await screen.findByText('Flow 1'));
    expect(onSelectRun).toHaveBeenCalledWith('run-1');
    expect(screen.queryByText('Flow 76')).not.toBeInTheDocument();

    await reachEnd();
    expect(await screen.findByText('Flow 100')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenLastCalledWith(expect.stringContaining('limit=50&offset=75'), expect.any(Object));
  });

  it('filters through the drawer, shows chips with the count, and removes a chip', async () => {
    const user = userEvent.setup();
    stubRuns(5);
    render(<Harness onSelectRun={vi.fn()} />);
    await screen.findByText('Flow 5');

    await user.click(screen.getByRole('button', { name: 'Filter runs' }));
    const drawer = within(screen.getByRole('dialog', { name: 'Filter runs' }));
    await user.click(drawer.getByRole('button', { name: 'Failed' }));
    await user.click(await drawer.findByRole('button', { name: 'Show 2 runs' }));

    await waitFor(() => expect(screen.queryByText('Flow 5')).not.toBeInTheDocument());
    expect(screen.getByTestId('history-count')).toHaveTextContent('2 runs');
    await user.click(screen.getByRole('button', { name: 'Remove filter Failed' }));
    expect(await screen.findByText('Flow 5')).toBeInTheDocument();
  });

  it('offers Clear filters when nothing matches', async () => {
    const user = userEvent.setup();
    stubRuns(3);
    render(<Harness onSelectRun={vi.fn()} />);
    await screen.findByText('Flow 1');
    await user.type(screen.getByRole('textbox', { name: 'Search runs' }), 'zzz');
    await user.click(await screen.findByRole('button', { name: 'Clear filters' }));
    expect(await screen.findByText('Flow 1')).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Search runs' })).toHaveValue('');
  });
});

describe('useHistoryList', () => {
  afterEach(() => vi.unstubAllGlobals());

  const ALL = { q: '', status: 'all', repo: '' };
  const runs = (from: number, count: number) => Array.from({ length: count }, (_, i) => makeRun(from + i));
  const page = (from: number, count: number, total: number) => Promise.resolve(Response.json({ runs: runs(from, count), total }));
  const unavailable = () => Promise.resolve(Response.json({ error: 'Unavailable' }, { status: 503 }));

  async function renderList(fetchMock: (url: string) => Promise<Response>) {
    vi.stubGlobal('fetch', vi.fn(fetchMock));
    const view = renderHook((filters) => useHistoryList(filters, false), { initialProps: ALL });
    await waitFor(() => expect(view.result.current.total).not.toBeNull());
    return view;
  }

  it('drops rows of the old filters when the new request fails', async () => {
    const { result, rerender } = await renderList((url) => (url.includes('status=') ? unavailable() : page(1, 2, 2)));
    rerender({ ...ALL, status: 'failed' });
    await waitFor(() => expect(result.current.error).toBe('request'));
    expect(result.current.runs).toEqual([]);
  });

  it('does not let an older poll overwrite a newer one', async () => {
    const polls: Array<(res: Response) => void> = [];
    const { result } = await renderList((url) =>
      url.includes('limit=25') ? new Promise((resolve) => polls.push(resolve)) : page(1, 2, 2));
    await act(async () => {
      void result.current.refresh();
      void result.current.refresh();
    });
    await act(async () => {
      polls[1]?.(Response.json({ runs: runs(0, 3), total: 3 }));
      polls[0](Response.json({ runs: runs(1, 2), total: 2 }));
    });
    expect(polls).toHaveLength(1);
    expect(result.current.total).toBe(2);
  });

  it('gets the final status of an active run beyond the first page', async () => {
    const fetchMock = (url: string) => {
      if (url === '/api/runs/run-30') return Promise.resolve(Response.json({ ...makeRun(30), status: 'failed' }));
      const limit = Number(new URL(url, 'http://localhost').searchParams.get('limit'));
      const all = runs(1, 40).map((run) => (run.id === 'run-30' ? { ...run, status: 'running' } : run));
      return Promise.resolve(Response.json({ runs: all.slice(0, limit), total: 40 }));
    };
    const { result } = await renderList(fetchMock);
    await act(() => result.current.refresh());
    expect(result.current.runs.find((run) => run.id === 'run-30')?.status).toBe('failed');
  });

  it('keeps the retry of a failed load more through polls', async () => {
    let pollFails = false;
    const { result } = await renderList((url) => {
      if (url.includes('offset=75') || (pollFails && url.includes('limit=25'))) return unavailable();
      return page(1, url.includes('limit=25') ? 25 : 75, 100);
    });
    await act(() => result.current.loadMore());
    await act(() => result.current.refresh());
    expect(result.current.error).toBe('more');
    pollFails = true;
    await act(() => result.current.refresh());
    expect(result.current.error).toBe('more');
  });
});

describe('PhoneHistory status choice', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('offers Cancelled after Failed', async () => {
    stubRuns(1);
    render(<Harness onSelectRun={vi.fn()} />);
    await userEvent.click(screen.getByRole('button', { name: 'Filter runs' }));
    const drawer = within(screen.getByRole('dialog', { name: 'Filter runs' }));
    const names = drawer.getAllByRole('button').map((b) => b.textContent);
    expect(names.indexOf('Cancelled')).toBe(names.indexOf('Failed') + 1);
  });
});
