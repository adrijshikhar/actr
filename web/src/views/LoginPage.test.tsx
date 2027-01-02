import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '@/App';
import { LoginPage } from './LoginPage';

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

describe('LoginPage and App 401 gate', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('LoginPage: Enter submits; success calls onDone; wrong_key and a network error show their texts', async () => {
    const user = userEvent.setup();
    const onDone = vi.fn();
    let mode: 'wrong_key' | 'network' | 'ok' = 'wrong_key';

    const fetchMock = vi.fn((url: string) => {
      if (url === '/api/health') return jsonRes({ status: 'running' });
      if (mode === 'wrong_key') return jsonRes({ error: 'wrong key', code: 'wrong_key' }, 401);
      if (mode === 'network') return Promise.reject(new TypeError('Failed to fetch'));
      return jsonRes({ proof: 'session-proof', role: 'admin' });
    });
    vi.stubGlobal('fetch', fetchMock);

    render(<LoginPage onDone={onDone} />);

    expect(screen.getByRole('heading', { name: 'Log in to actr' })).toBeInTheDocument();
    const input = screen.getByLabelText('Access key') as HTMLInputElement;
    expect(input).not.toHaveFocus();
    expect(input).toHaveAttribute('type', 'password');
    expect(input).toHaveAttribute('autocomplete', 'current-password');
    expect(screen.getByText(/Lost it\? Run/)).toBeInTheDocument();
    expect(screen.getByText('actr keys list')).toBeInTheDocument();
    expect(screen.getByText('actr keys rotate <name>')).toBeInTheDocument();
    expect(screen.queryByText('This connection is not encrypted')).not.toBeInTheDocument();
    expect(screen.getByRole('heading').nextElementSibling).toHaveTextContent(window.location.host);

    await user.click(screen.getByRole('button', { name: 'Log in' }));
    expect(fetchMock).not.toHaveBeenCalledWith('/api/login', expect.anything());
    await user.click(screen.getByRole('button', { name: 'Show access key' }));
    expect(input).toHaveAttribute('type', 'text');
    await user.click(screen.getByRole('button', { name: 'Hide access key' }));
    expect(input).toHaveAttribute('type', 'password');

    await user.type(input, 'bad-key{Enter}');
    expect(await screen.findByText('This key does not work here.')).toBeInTheDocument();
    expect(screen.getByText(/Lost it\? Run/)).toBeInTheDocument();
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input).toHaveAccessibleDescription('This key does not work here.');
    expect(onDone).not.toHaveBeenCalled();

    mode = 'network';
    await user.clear(input);
    await user.type(input, 'any-key{Enter}');
    expect(await screen.findByText('No answer. Is the server switched on?')).toBeInTheDocument();
    expect(onDone).not.toHaveBeenCalled();

    mode = 'ok';
    await user.clear(input);
    await user.type(input, 'good-key{Enter}');
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(screen.getByRole('button', { name: 'Logging in…' })).toBeDisabled();
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/login',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ key: 'good-key' }),
      })
    );
  });

  it('warns above the field on an unencrypted connection, before a key is typed', async () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonRes({ status: 'running', unencrypted: true })));
    render(<LoginPage onDone={vi.fn()} />);
    const note = await screen.findByText('This connection is not encrypted');
    expect(note.compareDocumentPosition(screen.getByLabelText('Access key'))).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  });

  it('asks this machine about the connection, not the chosen server', () => {
    window.history.replaceState(null, '', '/?server=box');
    const fetchMock = vi.fn(() => new Promise<Response>(() => {}));
    vi.stubGlobal('fetch', fetchMock);
    render(<LoginPage onDone={vi.fn()} />);
    window.history.replaceState(null, '', '/');
    expect(fetchMock).toHaveBeenCalledWith('/api/health', expect.anything());
  });

  it('shows the text of the server for other errors', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn((url: string) => (url === '/api/login'
      ? jsonRes({ error: 'Could not start a session. See the server log.' }, 500)
      : new Promise<Response>(() => {}))));
    render(<LoginPage onDone={vi.fn()} />);
    await user.type(screen.getByLabelText('Access key'), 'key{Enter}');
    expect(await screen.findByText('Could not start a session. See the server log.')).toBeInTheDocument();
  });

  it('goes on after the login without a reload, also when storage is blocked', async () => {
    const user = userEvent.setup();
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked'); });
    window.history.replaceState(null, '', '/history?from=link');
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (url === '/api/login') return jsonRes({ proof: 'memory-proof', role: 'admin' });
      if (!(init?.headers as Record<string, string> | undefined)?.['X-Actr-Session']) {
        return jsonRes({ error: 'unauthorized', code: 'login_key' }, 401);
      }
      if (url.startsWith('/api/runs')) return jsonRes({ runs: [], total: 0, limit: 25, offset: 0 });
      if (url.startsWith('/api/runners')) return jsonRes([]);
      if (url.startsWith('/api/status')) return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 0 });
      return jsonRes({});
    }));

    render(<App />);
    await user.type(await screen.findByLabelText('Access key'), 'good-key{Enter}');

    expect(await screen.findByText('No runs yet')).toBeInTheDocument();
    expect(screen.queryByLabelText('Access key')).not.toBeInTheDocument();
    expect(window.location.pathname + window.location.search).toBe('/history?from=link');
  });

  it('App shows the login page on 401', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => jsonRes({ error: 'unauthorized', code: 'login_key' }, 401))
    );

    render(<App />);

    expect(await screen.findByRole('heading', { name: 'Log in to actr' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument();
  });
});
