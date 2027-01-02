import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@/components/ui/tooltip';
import type { RunRecord } from '@/lib/api';
import { PhoneHistory } from './PhoneHistory';
import { useHistoryFilters } from './useHistoryFilters';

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
