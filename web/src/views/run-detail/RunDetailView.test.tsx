import * as React from 'react';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RunRecord, TelemetrySample } from '@/lib/api';
import * as sse from '@/lib/sse';

const rechartsCalls = vi.hoisted(() => ({
  composedChartCount: 0,
  areaChartCount: 0,
  lineDataKeys: [] as string[],
  yAxisDomains: [] as Array<{ id?: string; domain?: unknown }>,
  lastVitalsData: [] as Array<Record<string, unknown>>,
}));

vi.mock('recharts', () => {
  const Wrap = ({ children }: { children?: React.ReactNode }) => <div>{children}</div>;
  return {
    ResponsiveContainer: Wrap,
    ComposedChart: ({ children, data }: { children?: React.ReactNode; data?: Array<Record<string, unknown>> }) => {
      rechartsCalls.composedChartCount += 1;
      if (data) rechartsCalls.lastVitalsData = data;
      return <div data-testid="composed-chart">{children}</div>;
    },
    LineChart: ({ children, data }: { children?: React.ReactNode; data?: Array<Record<string, unknown>> }) => {
      if (data) rechartsCalls.lastVitalsData = data;
      return <div data-testid="line-chart">{children}</div>;
    },
    AreaChart: ({ children }: { children?: React.ReactNode }) => {
      rechartsCalls.areaChartCount += 1;
      return <div data-testid="area-chart">{children}</div>;
    },
    Line: ({ dataKey }: { dataKey?: string }) => {
      if (dataKey) rechartsCalls.lineDataKeys.push(dataKey);
      return <div data-testid={`line-${dataKey}`} />;
    },
    Area: ({ dataKey }: { dataKey?: string }) => <div data-testid={`area-${dataKey}`} />,
    XAxis: () => null,
    YAxis: ({ yAxisId, domain }: { yAxisId?: string; domain?: unknown }) => {
      rechartsCalls.yAxisDomains.push({ id: yAxisId, domain });
      return null;
    },
    CartesianGrid: () => null,
    Tooltip: () => null,
    Legend: () => null,
  };
});

import { AppProvider } from '@/context/AppContext';
import { ThroughputChart } from '@/components/charts/ThroughputChart';
import { CpuMemoryChart } from './CpuMemoryChart';
import { LogViewer } from '@/components/LogViewer';
import { StepsPanel } from './StepsPanel';
import { runFacts } from './runText';
import { RunDetailView } from '@/views/RunDetailView';
import { jsonRes, makeFailedRun, mockRunDetailFetch } from './runDetailTestFixtures';

function makeSample(overrides: Partial<TelemetrySample> = {}): TelemetrySample {
  return {
    timestamp: '2027-01-01T13:59:12Z',
    pid: 1, pgid: 1, process_count: 1,
    step_cpu: 35.5, step_rss_bytes: 275 * 1024 * 1024, step_elapsed_sec: 30,
    disk_used_bytes: 0, disk_free_bytes: 0, disk_total_bytes: 0, disk_used_ratio: 0,
    disk_write_rate: 18 * 1024 * 1024, disk_inodes_free: 0,
    net_rx_rate: 12 * 1024 * 1024, net_tx_rate: 2.3 * 1024 * 1024,
    host_cpu: 98.0, host_mem_used: 18 * 1024 * 1024 * 1024,
    host_mem_total: 24 * 1024 * 1024 * 1024, host_load_1m: 1.4,
    ...overrides,
  };
}

function setupBrowserStubs(isPhone = false) {
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} });
  vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({
    matches: isPhone,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }));
}

describe('Telemetry chart bug fixes', () => {
  beforeEach(() => {
    rechartsCalls.composedChartCount = 0;
    rechartsCalls.areaChartCount = 0;
    rechartsCalls.lineDataKeys = [];
    rechartsCalls.yAxisDomains = [];
    rechartsCalls.lastVitalsData = [];
  });

  it('ThroughputChart uses ComposedChart and renders Disk, Net RX, and Net TX Line series', () => {
    render(<ThroughputChart data={[makeSample()]} />);
    expect(screen.getByTestId('composed-chart')).toBeInTheDocument();
    expect(rechartsCalls.composedChartCount).toBe(1);
    expect(rechartsCalls.areaChartCount).toBe(0);
    expect(rechartsCalls.lineDataKeys).toEqual(expect.arrayContaining(['diskWriteRate', 'netRxRate', 'netTxRate']));
    expect(rechartsCalls.yAxisDomains).toHaveLength(1);
  });

  it('CpuMemoryChart uses run-scoped CPU/RSS without host fallback and scales memory axis to peak RSS', () => {
    const mb = 1024 * 1024;
    const samples = [
      makeSample({ step_cpu: 0, step_rss_bytes: 0, host_cpu: 92, host_mem_used: 18 * 1024 * mb }),
      makeSample({ step_cpu: 35.5, step_rss_bytes: 275 * mb, host_cpu: 98, host_mem_used: 20 * 1024 * mb }),
    ];
    render(<CpuMemoryChart data={samples} />);
    expect(rechartsCalls.lastVitalsData[0]?.cpu).toBe(0);
    expect(rechartsCalls.lastVitalsData[0]?.memory).toBe(0);
    expect(rechartsCalls.yAxisDomains.find((y) => y.id === 'mem')?.domain).toEqual([0, 512 * mb]);
  });
});

describe('LogViewer shortcuts & styling', () => {
  beforeEach(() => setupBrowserStubs(false));
  afterEach(() => vi.restoreAllMocks());

  it('scopes Cmd/Ctrl+F to log panel, cycles matches with Enter/Shift+Enter, and toggles fullscreen with Z', async () => {
    const logs = [
      '2027-01-01T13:23:56Z first match line',
      '2027-01-01T13:24:00Z second match line',
      '2027-01-01T13:27:26Z --- FAIL: TestDeadlock (10.00s)',
    ];
    render(<div><button type="button">Outside</button><LogViewer logs={logs} /></div>);
    Element.prototype.scrollTo = vi.fn();

    const outside = screen.getByRole('button', { name: 'Outside' });
    outside.focus();
    fireEvent.keyDown(outside, { key: 'f', ctrlKey: true });
    expect(screen.queryByPlaceholderText('Search logs...')).not.toBeInTheDocument();

    const region = screen.getByRole('region', { name: 'Run log output' });
    region.focus();
    fireEvent.keyDown(region, { key: 'f', ctrlKey: true });
    const searchInput = await screen.findByPlaceholderText('Search logs...');
    fireEvent.change(searchInput, { target: { value: 'match' } });
    expect(screen.getByText('1 of 2')).toBeInTheDocument();
    fireEvent.keyDown(searchInput, { key: 'Enter' });
    expect(screen.getByText('2 of 2')).toBeInTheDocument();
    fireEvent.keyDown(searchInput, { key: 'Enter', shiftKey: true });
    expect(screen.getByText('1 of 2')).toBeInTheDocument();

    fireEvent.keyDown(searchInput, { key: 'Escape' });
    expect(screen.queryByPlaceholderText('Search logs...')).not.toBeInTheDocument();
    fireEvent.keyDown(region, { key: 'z' });
    expect(screen.getByRole('button', { name: 'Exit full screen' })).toBeInTheDocument();
  });

  it('highlights failed log lines red', () => {
    render(<LogViewer logs={['2027-01-01T13:27:26Z FAIL: exit status 1']} />);
    const row = document.getElementById('log-line-0');
    expect(row?.className).toContain('bg-red-200');
    expect(row?.innerHTML).toContain('text-red-900');
  });
});

describe('RunDetailView redesign & interactions', () => {
  afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers(); });

  it('renders failed-step summary, docker disk dash, and ignores higher host metrics', async () => {
    setupBrowserStubs(false);
    const user = userEvent.setup();
    const run = makeFailedRun();
    const logs = ['2027-01-01T13:23:56Z go test ./...', '2027-01-01T13:27:26Z FAIL: exit status 1'];
    vi.stubGlobal('fetch', mockRunDetailFetch(run, logs, [makeSample()]));

    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    expect(await screen.findByText('Failed at step 2 of 2, exit code 1')).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Metrics' }));
    await waitFor(() => expect(screen.getByText('Disk written')).toBeInTheDocument());
    expect(screen.getByText('64.7')).toBeInTheDocument();
    expect(screen.getByText('275')).toBeInTheDocument();
    expect(screen.getByText('--')).toBeInTheDocument();
    expect(screen.getByText('All cores')).toBeInTheDocument();
    expect(screen.getByText('of 24 GB')).toBeInTheDocument();
    expect(screen.getAllByText('Whole computer')).toHaveLength(2);
  });

  it('bounds phone log rendering and lets users page to earlier lines', async () => {
    const user = userEvent.setup();
    const lines = Array.from({ length: 1200 }, (_, i) => `line ${i}`);
    render(<LogViewer logs={lines} isPhone />);
    expect(screen.queryByText('line 0')).not.toBeInTheDocument();
    expect(screen.getByText('line 1199')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Earlier lines' }));
    expect(screen.getByText('line 200')).toBeInTheDocument();
    expect(screen.queryByText('line 1199')).not.toBeInTheDocument();
  });

  it('reports a missing run and does not request host metrics for it', async () => {
    const fetchMock = mockRunDetailFetch(makeFailedRun(), [], []);
    fetchMock.mockImplementation((url: string) => url.startsWith('/api/runs/missing') ? jsonRes({}, 404) : jsonRes({}));
    vi.stubGlobal('fetch', fetchMock);
    render(<AppProvider><RunDetailView runId="missing" onBack={() => {}} /></AppProvider>);
    expect(await screen.findByRole('alert')).toHaveTextContent('Run not found.');
    expect(fetchMock.mock.calls.some((call) => String(call[0]).includes('/api/metrics/current'))).toBe(false);
  });

  it('auto-selects failed step and formats HH:MM:SS log timestamps on phone', async () => {
    setupBrowserStubs(true);
    const run = makeFailedRun();
    const logs = ['2027-01-01T13:27:26Z FAIL: exit status 1'];
    const fetchMock = mockRunDetailFetch(run, logs, []);
    vi.stubGlobal('fetch', fetchMock);

    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    expect(await screen.findByRole('button', { name: /Run tests/ })).toBeInTheDocument();
    await waitFor(() => {
      const stepLogCalls = fetchMock.mock.calls.filter((c) => String(c[0]).includes('step_id=s2'));
      expect(stepLogCalls.length).toBeGreaterThan(0);
    });
    expect(screen.getByText('13:27:26')).toBeInTheDocument();
  });

  it('expands truncated step logs, preserves rows on error, and ignores a response after switching steps', async () => {
    setupBrowserStubs(false);
    const user = userEvent.setup();
    const run = makeFailedRun();
    const baseFetch = mockRunDetailFetch(run, ['aggregate line'], []);
    let resolveExpansion: ((response: Response) => void) | undefined;
    let expansionAttempts = 0;
    const fetchMock = vi.fn((url: string) => {
      if (url.includes('step_id=s1') && url.includes('max_lines=20000')) {
        expansionAttempts++;
        if (expansionAttempts === 1) return jsonRes({}, 500);
        if (expansionAttempts === 2) return new Promise<Response>((resolve) => { resolveExpansion = resolve; });
        return jsonRes({ logs: ['older line', 'recent line'], truncated: false });
      }
      if (url.includes('step_id=s1')) return jsonRes({ logs: ['recent line'], truncated: true });
      if (url.includes('step_id=s2')) return jsonRes({ logs: ['other step'], truncated: false });
      return baseFetch(url);
    });
    vi.stubGlobal('fetch', fetchMock);
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    await user.click(await screen.findByRole('button', { name: /Set up job/ }));
    expect(await screen.findByText('recent line')).toBeInTheDocument();
    const expand = await screen.findByRole('button', { name: 'Load up to 20,000 lines' });
    await user.click(expand);
    expect(await screen.findByText(/Could not load more logs/)).toBeInTheDocument();
    expect(screen.getByText('recent line')).toBeInTheDocument();
    await user.click(expand);
    await waitFor(() => expect(resolveExpansion).toBeDefined());
    await user.click(screen.getByRole('button', { name: /Run tests/ }));
    expect(await screen.findByText('other step')).toBeInTheDocument();
    await act(async () => resolveExpansion!(await jsonRes({ logs: ['stale line'], truncated: false })));
    expect(screen.queryByText('stale line')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Set up job/ }));
    await user.click(await screen.findByRole('button', { name: 'Load up to 20,000 lines' }));
    expect(await screen.findByText('older line')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load up to 20,000 lines' })).not.toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([url]) => url.includes('step_id=s1') && url.includes('max_lines=20000'))).toBe(true);
  });

  it('shows Live only while the run stream is open', async () => {
    setupBrowserStubs(false);
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    vi.stubGlobal('fetch', mockRunDetailFetch(run, [], []));
    const unsubscribe = vi.fn();
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(unsubscribe);
    const { rerender } = render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    await waitFor(() => expect(subscribe).toHaveBeenCalled());
    const options = subscribe.mock.calls[0][2]!;
    expect(screen.queryByText('Live')).not.toBeInTheDocument();
    expect(screen.getByText('Waiting for runner process output...')).toBeInTheDocument();
    act(() => options.onOpen?.());
    expect(screen.getByText('Live')).toBeInTheDocument();
    act(() => options.onError?.(new Event('error')));
    expect(screen.queryByText('Live')).not.toBeInTheDocument();
    act(() => options.onOpen?.());
    act(() => subscribe.mock.calls[0][1]({ type: 'run_finished', job: { status: 'success' } }));
    expect(screen.queryByText('Live')).not.toBeInTheDocument();
    rerender(<AppProvider><RunDetailView runId={null} onBack={vi.fn()} /></AppProvider>);
    expect(unsubscribe).toHaveBeenCalled();
    expect(screen.queryByText('Live')).not.toBeInTheDocument();
  });

  it('offers to load earlier lines immediately when live output exceeds 5,000 lines', async () => {
    setupBrowserStubs(true);
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    const logs = Array.from({ length: 5000 }, (_, index) => `line ${index}`);
    const fetchMock = mockRunDetailFetch(run, logs, []);
    vi.stubGlobal('fetch', fetchMock);
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    expect(await screen.findByText('line 4999')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load up to 20,000 lines' })).toBeNull();
    const [, onEvent, options] = subscribe.mock.calls[0];
    act(() => {
      options?.onOpen?.();
      onEvent({ type: 'log', line: 'line 5000' });
    });
    const expand = screen.getByRole('button', { name: 'Load up to 20,000 lines' });
    expect(screen.getByText(/Showing last 5,000 lines/)).toBeInTheDocument();
    logs.push('line 5000');
    await userEvent.click(expand);
    expect(fetchMock.mock.calls.some(([url]) => url.includes('max_lines=20000'))).toBe(true);
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Load up to 20,000 lines' })).toBeNull());
  });

  it('shows dash duration for queued runs and registers refreshHandlerRef', async () => {
    setupBrowserStubs(false);
    const run: RunRecord = { ...makeFailedRun(), status: 'queued', duration_sec: 0, steps: [] };
    vi.stubGlobal('fetch', mockRunDetailFetch(run, [], []));
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    expect(await screen.findByText('Queued')).toBeInTheDocument();
    expect(screen.getByText('--')).toBeInTheDocument();
  });

  it('shows the details card and opens a failed run on the failed step', async () => {
    setupBrowserStubs(false);
    const run = makeFailedRun();
    vi.stubGlobal('fetch', mockRunDetailFetch(run, ['FAIL: exit status 1'], []));
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    const details = await screen.findByRole('group', { name: 'Run details' });
    await waitFor(() => expect(details).toHaveTextContent('Duration8m 0s'));
    expect(details).toHaveTextContent('Repositorytrade-journal');
    expect(details).toHaveTextContent('Driverdocker');
    expect(details).toHaveTextContent('Run ID4c10a832');
    await waitFor(() => expect(screen.getByRole('button', { name: /Run tests/ })).toHaveAttribute('aria-pressed', 'true'));
    const log = screen.getByRole('region', { name: 'Run log output' });
    expect(within(log).getByText('Run tests')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /All steps/ }));
    expect(within(log).queryByText('Run tests')).not.toBeInTheDocument();
  });

  it('counts the steps and their log lines once no step runs', () => {
    const step = (id: string, status: string, log_lines: number) => ({
      id, number: 1, name: id, status, exit_code: 0, oom_killed: false, started_at: '', ended_at: '',
      duration_sec: 1, peak_rss_bytes: 0, log_bytes: 0, log_lines,
    });
    const panel = (steps: ReturnType<typeof step>[]) => <StepsPanel steps={steps} selectedStepId={null} onSelectStep={vi.fn()} />;
    const { rerender } = render(panel([step('a', 'success', 1200), step('b', 'running', 4)]));
    expect(screen.getByText('2 steps')).toBeInTheDocument();
    expect(screen.queryByText(/lines?$/)).not.toBeInTheDocument();
    // The saved state of a step that runs can still be `queued`.
    rerender(panel([step('a', 'success', 1200), step('b', 'queued', 4)]));
    expect(screen.queryByText(/lines?$/)).not.toBeInTheDocument();
    rerender(panel([step('a', 'success', 1200), step('b', 'success', 4)]));
    expect(screen.getByRole('button', { name: /^All steps/ })).toHaveTextContent('1,204 lines');
    rerender(panel([step('a', 'success', 1)]));
    expect(screen.getByText('1 step')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^All steps/ })).toHaveTextContent('1 line');
  });

  it('gives the same number of lines beside All steps as over the log', async () => {
    const run = { ...makeFailedRun(), status: 'success' };
    run.steps = run.steps!.map((step) => ({ ...step, status: 'success', exit_code: 0, log_lines: 2 }));
    setupBrowserStubs(false);
    vi.stubGlobal('fetch', mockRunDetailFetch(run, ['##[group]Set up', 'ready', '##[endgroup]', 'done'], []));
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    await waitFor(() => expect(screen.getByRole('button', { name: /^All steps/ })).toHaveTextContent('3 lines'));
    expect(screen.getAllByText('3 lines')).toHaveLength(2);
  });

  it('fades the foot of the step list only while more steps are below', () => {
    const steps = makeFailedRun().steps!;
    const panel = (list: typeof steps) => <StepsPanel steps={list} selectedStepId={null} onSelectStep={vi.fn()} />;
    const { rerender } = render(panel(steps));
    expect(screen.queryByTestId('more-steps')).not.toBeInTheDocument();
    const list = screen.getByRole('button', { name: /^All steps/ }).parentElement!;
    let height = 600;
    Object.defineProperties(list, { scrollHeight: { get: () => height }, clientHeight: { get: () => 500 } });
    rerender(panel([...steps]));
    expect(screen.getByTestId('more-steps')).toHaveClass('pointer-events-none', 'h-6');
    list.scrollTop = 100;
    fireEvent.scroll(list);
    expect(screen.queryByTestId('more-steps')).not.toBeInTheDocument();
    list.scrollTop = 40;
    fireEvent.scroll(list);
    expect(screen.getByTestId('more-steps')).toBeInTheDocument();
    height = 500;
    list.scrollTop = 0;
    rerender(panel([...steps]));
    expect(screen.queryByTestId('more-steps')).not.toBeInTheDocument();
  });

  it('puts the facts of a run in one line, without the owner of the repository', () => {
    vi.useFakeTimers({ now: new Date('2027-01-01T14:06:00Z') });
    const run = { ...makeFailedRun(), repo: 'org/trade-journal' };
    expect(runFacts(run)).toBe('trade-journal · docker · 8m 0s · 46m ago');
    expect(runFacts({ ...run, status: 'running' })).toBe('trade-journal · docker · started 46m ago');
    expect(runFacts(null)).toBeUndefined();
  });

  it('shows only the failure note over the tabs on the phone, and the log time zone beside them', async () => {
    setupBrowserStubs(true);
    const run = makeFailedRun();
    vi.stubGlobal('fetch', mockRunDetailFetch(run, ['a line'], []));
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    expect(await screen.findByText('Failed at step 2 of 2, exit code 1')).toBeInTheDocument();
    expect(screen.queryByText(/trade-journal/)).not.toBeInTheDocument();
    expect(screen.getByText('UTC')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('tab', { name: 'Metrics' }));
    expect(screen.queryByText('UTC')).not.toBeInTheDocument();
  });

  it('chooses steps in a drawer on the phone', async () => {
    setupBrowserStubs(true);
    const user = userEvent.setup();
    const run = makeFailedRun();
    const fetchMock = mockRunDetailFetch(run, ['a', 'b', 'c'], []);
    vi.stubGlobal('fetch', fetchMock);
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    await user.click(await screen.findByRole('button', { name: /Run tests/ }));
    const drawer = await screen.findByRole('dialog', { name: 'Steps' });
    expect(within(drawer).getByRole('button', { name: /All steps/ })).toHaveTextContent('3 lines');
    expect(within(drawer).getByText('2 steps')).toBeInTheDocument();
    await user.click(within(drawer).getByRole('button', { name: /Set up job/ }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByRole('button', { name: /Set up job/ })).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([url]) => String(url).includes('step_id=s1'))).toBe(true);
  });

  it('tells each step status in the step button name', async () => {
    setupBrowserStubs(false);
    const run = makeFailedRun();
    vi.stubGlobal('fetch', mockRunDetailFetch(run, [], []));
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    expect(await screen.findByRole('button', { name: /Succeeded.*Set up job/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Failed.*Run tests/ })).toBeInTheDocument();
  });

  it('says loading, then no output, for a finished step of a running run', async () => {
    setupBrowserStubs(false);
    const run = { ...makeFailedRun(), status: 'running' };
    const base = mockRunDetailFetch(run, [], []);
    let resolveStep: ((response: Response) => void) | undefined;
    vi.stubGlobal('fetch', vi.fn((url: string) => url.includes('step_id=s1')
      ? new Promise<Response>((resolve) => { resolveStep = resolve; })
      : base(url)));
    vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    await userEvent.click(await screen.findByRole('button', { name: /Set up job/ }));
    expect(screen.getByText('Loading logs...')).toBeInTheDocument();
    await act(async () => resolveStep!(await jsonRes({ logs: [] })));
    expect(screen.getByText('No output received for this step.')).toBeInTheDocument();
    expect(screen.queryByText('Waiting for runner process output...')).not.toBeInTheDocument();
  });

  it('does not draw the charts again for a new log line', async () => {
    setupBrowserStubs(false);
    const run = { ...makeFailedRun(), status: 'running', steps: [] };
    vi.stubGlobal('fetch', mockRunDetailFetch(run, [], [makeSample()]));
    const subscribe = vi.spyOn(sse, 'subscribeLogs').mockReturnValue(vi.fn());
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    await waitFor(() => expect(subscribe).toHaveBeenCalled());
    await userEvent.click(screen.getByRole('tab', { name: 'Metrics' }));
    await screen.findAllByTestId('composed-chart');
    await act(async () => {});
    const drawn = rechartsCalls.composedChartCount;
    act(() => subscribe.mock.calls[0][1]({ type: 'log', line: 'new line' }));
    expect(rechartsCalls.composedChartCount).toBe(drawn);
  });

  it('shows metric times in the chosen log time zone', async () => {
    setupBrowserStubs(false);
    vi.stubEnv('TZ', 'Asia/Kolkata');
    localStorage.setItem('actr.logTimes', 'utc');
    const run = makeFailedRun();
    vi.stubGlobal('fetch', mockRunDetailFetch(run, [], [makeSample()]));
    render(<AppProvider><RunDetailView runId={run.id} onBack={vi.fn()} /></AppProvider>);
    await userEvent.click(await screen.findByRole('tab', { name: 'Metrics' }));
    await waitFor(() => expect(rechartsCalls.lastVitalsData[0]?.clock).toBe('13:59:12'));
    vi.unstubAllEnvs();
    localStorage.clear();
  });
});
