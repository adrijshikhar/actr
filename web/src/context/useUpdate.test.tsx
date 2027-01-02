import * as React from 'react';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AppShell } from '@/components/shell/AppShell';
import { fakeServer } from '@/test/update-server';
import { AppProvider, useAppContext } from './AppContext';

const reload = vi.fn();

function Probe() {
  const { update, updateAway, updateAvailable, installUpdate } = useAppContext();
  return (
    <div>
      <span>state: {update?.state ?? 'none'}</span>
      <span>away: {updateAway || 'no'}</span>
      <span>available: {String(updateAvailable)}</span>
      <button type="button" onClick={() => void installUpdate('now')}>go</button>
    </div>
  );
}

const app = () => render(<AppProvider><AppShell><Probe /></AppShell></AppProvider>);
const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const gets = (calls: string[]) => calls.filter((c) => c === 'GET /api/update').length;
function setHidden(hidden: boolean) {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: hidden ? 'hidden' : 'visible' });
}

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  sessionStorage.clear();
  reload.mockClear();
  setHidden(false);
  vi.stubGlobal('location', { pathname: '/', origin: 'http://127.0.0.1:18490', reload });
});
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); });

describe('useUpdate polling', () => {
  it('loads at the start, every 5 minutes, and not while the page is hidden', async () => {
    const server = fakeServer();
    app();
    await pass(0);
    expect(gets(server.calls)).toBe(1);
    await pass(300_000);
    expect(gets(server.calls)).toBe(2);
    setHidden(true);
    await pass(600_000);
    expect(gets(server.calls)).toBe(2);
  });

  it('loads every 2 s while an update runs, also when hidden', async () => {
    const server = fakeServer({ state: 'waiting' });
    app();
    await pass(0);
    setHidden(true);
    await pass(6000);
    expect(gets(server.calls)).toBe(4);
  });

  it.each([[503], [404]])('stays quiet when the endpoint answers %i', async (code) => {
    const server = fakeServer();
    server.updateCode = code;
    app();
    await pass(0);
    expect(screen.getByText('state: none')).toBeInTheDocument();
    expect(screen.getByText('available: false')).toBeInTheDocument();
  });
});

describe('useUpdate while the server restarts', () => {
  it('shows no connection toast, reloads once for the new version and toasts after it', async () => {
    const server = fakeServer();
    const first = app();
    await pass(0);
    fireEvent.click(screen.getByText('go'));
    await pass(0);
    server.down = true;
    await pass(20_000);
    expect(screen.getByText('away: away')).toBeInTheDocument();
    expect(screen.queryByText('Connection lost')).not.toBeInTheDocument();
    server.down = false;
    server.update = { ...server.update, state: 'idle', current: '0.6.0', available: false };
    await pass(20_000);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(screen.queryByText('Connected again')).not.toBeInTheDocument();

    first.unmount();
    app();
    await pass(1000);
    expect(screen.getByText('actr was updated to v0.6.0')).toBeInTheDocument();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('gives up after 2 minutes without an answer', async () => {
    const server = fakeServer({ state: 'restarting' });
    app();
    await pass(0);
    server.down = true;
    await pass(118_000);
    expect(screen.getByText('away: away')).toBeInTheDocument();
    await pass(3000);
    expect(screen.getByText('away: lost')).toBeInTheDocument();
    expect(screen.getByText('The dashboard did not come back')).toBeInTheDocument();
    expect(screen.queryByText('Connection lost')).not.toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
  });

  it('reloads when an update it never saw changed the version', async () => {
    const server = fakeServer({ policy: 'idle' });
    app();
    await pass(0);
    server.down = true;
    await pass(6000);
    server.down = false;
    server.update = { ...server.update, current: '0.6.0', available: false };
    await pass(6000);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('loads the page again only after a held new key is gone', async () => {
    const server = fakeServer({ policy: 'idle' });
    let hold!: (on: boolean) => void;
    function Hold() {
      hold = useAppContext().holdAuthErrors;
      return null;
    }
    render(<AppProvider><Hold /></AppProvider>);
    await pass(0);
    act(() => hold(true));
    server.update = { ...server.update, current: '0.6.0', available: false };
    await pass(300_000);
    expect(reload).not.toHaveBeenCalled();
    act(() => hold(false));
    await pass(300_000);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('still reports a lost connection when no update runs', async () => {
    const server = fakeServer({ policy: 'idle' });
    app();
    await pass(0);
    server.down = true;
    await pass(6000);
    expect(screen.getByText('Connection lost')).toBeInTheDocument();
  });
});

describe('new version toast', () => {
  it('shows once per version and opens nothing by itself', async () => {
    fakeServer();
    const first = app();
    await pass(0);
    expect(screen.getByText('actr v0.6.0 is available')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /See update/ })).toBeInTheDocument();
    first.unmount();
    app();
    await pass(0);
    expect(screen.queryByText('actr v0.6.0 is available')).not.toBeInTheDocument();
  });

  it.each([['idle'], ['nightly']] as const)('is not shown with the policy %s', async (policy) => {
    fakeServer({ policy });
    app();
    await pass(0);
    expect(screen.queryByText('actr v0.6.0 is available')).not.toBeInTheDocument();
  });
});

describe('while a key is rotated', () => {
  function Held() {
    const { holdAuthErrors, updateFailed } = useAppContext();
    React.useEffect(() => { holdAuthErrors(true); }, [holdAuthErrors]);
    return <span>failed: {String(updateFailed)}</span>;
  }

  it('does not count a 401 as a failed update check', async () => {
    const server = fakeServer();
    server.updateCode = 401;
    render(<AppProvider><Held /></AppProvider>);
    await pass(0);
    expect(gets(server.calls)).toBe(1);
    expect(screen.getByText('failed: false')).toBeInTheDocument();
  });
});

describe('another server', () => {
  it('keeps the seen update per server', async () => {
    localStorage.setItem('actr-update-toast', '0.6.0');
    sessionStorage.setItem('actr-updated', '0.4.0');
    vi.stubGlobal('location', { pathname: '/', search: '?server=lab', reload });
    fakeServer();
    const local = window.fetch;
    vi.stubGlobal('fetch', (url: string, init?: RequestInit) => local(url.replace('/servers/lab', ''), init));
    app();
    await pass(0);
    expect(screen.getByText('actr v0.6.0 is available')).toBeInTheDocument();
    expect(screen.queryByText('actr was updated to v0.4.0')).not.toBeInTheDocument();
    expect(localStorage.getItem('actr-update-toast:lab')).toBe('0.6.0');
  });
});

describe('browser without storage', () => {
  it('still shows the dashboard and the new version', async () => {
    const denied = () => { throw new DOMException('denied', 'SecurityError'); };
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(denied);
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(denied);
    fakeServer();
    app();
    await pass(0);
    expect(screen.getByText('actr v0.6.0 is available')).toBeInTheDocument();
    vi.restoreAllMocks();
  });
});
