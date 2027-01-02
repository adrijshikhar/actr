import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '@/App';
import { useAppContext } from '@/context/AppContext';
import { SettingsKeysSection } from './SettingsKeysSection';

// The section by itself, inside the real App: its login page, its new-key dialog.
// Keyed by layout: the real dialog also mounts the section anew when the phone turns.
vi.mock('@/components/settings/SettingsDialog', () => ({
  SettingsDialog: function Pane() {
    const { isPhone } = useAppContext();
    return <SettingsKeysSection key={String(isPhone)} isPhone={isPhone} />;
  },
}));

const NEW_KEY = 'actr_key_new0000000000000000000000000000000000000000000000000';
// Local noon, so that the date is 2 April in every time zone.
const later = (year: number) => new Date(year, 3, 2, 12).toISOString();
const THIS_YEAR = new Date().getFullYear();
const key = (name: string, extra: object = {}) => ({
  name, role: 'admin', created: '2026-01-01T00:00:00Z', expires: null, last_used: null,
  current: false, ...extra,
});
const KEYS = [
  key('main', { current: true, last_used: new Date(Date.now() - 120_000).toISOString() }),
  key('my-agent', { role: 'observer', expires: later(THIS_YEAR + 1) }),
];

type Call = { method: string; url: string; body?: unknown };
type Answer = (call: Call) => Response | Promise<Response> | undefined;
const fail = (status: number, code: string, error = code) => Response.json({ error, code }, { status });

let calls: Call[];
let phone: boolean;
let turned: ((event: { matches: boolean }) => void)[];

function serve(answer: Answer = () => undefined, { keys = KEYS as object[], saved = [] as object[] } = {}) {
  vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
    const call = { method: init?.method ?? 'GET', url, body: init?.body ? JSON.parse(String(init.body)) : undefined };
    calls.push(call);
    const own = await answer(call);
    if (own) return own;
    const path = url.replace(/^\/servers\/lab/, '');
    if (path === '/api/keys' && call.method === 'GET') return Response.json({ keys });
    if (path === '/api/keys') return Response.json({ name: (call.body as { name: string }).name, role: 'observer', key: NEW_KEY });
    if (path.endsWith('/rotate')) {
      const name = decodeURIComponent(path.split('/')[3]);
      const old = (keys as ReturnType<typeof key>[]).find((k) => k.name === name);
      return Response.json({ name, role: old?.role, current: old?.current, key: NEW_KEY });
    }
    if (path.startsWith('/api/keys/')) return Response.json({ name: 'x' });
    if (url === '/api/servers') return Response.json({ servers: saved });
    if (url === '/api/login') return Response.json({ proof: 'p2' });
    if (url.startsWith('/api/servers/')) return Response.json({ name: 'lab', address: 'http://x', role: 'admin' });
    if (path === '/api/name') return Response.json({ name: 'box', own_name: false, runner_version: '', web_version: '', role: 'admin' });
    if (path.startsWith('/api/status')) return Response.json({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 0 });
    if (path.startsWith('/api/runs')) return Response.json({ runs: [], total: 0 });
    if (path === '/api/service') return Response.json({ status: 'running' });
    if (path === '/api/update') return Response.json({ error: 'no' }, { status: 503 });
    return Response.json([]);
  }));
}

const sent = (method: string, url: string) => calls.filter((c) => c.method === method && c.url === url);
const row = (name: string) => screen.getByRole('listitem', { name });
const open = async () => {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  const view = render(<App />);
  await screen.findByText(/^\d keys?$|No keys yet/);
  return { user, view };
};
const dialog = (name: string) => screen.findByRole('dialog', { name });
const click = (user: ReturnType<typeof userEvent.setup>, name: string | RegExp) =>
  user.click(screen.getByRole('button', { name }));

/** Rotates a key and waits for the new one. */
async function rotate(user: ReturnType<typeof userEvent.setup>, name: string) {
  await click(user, `Rotate ${name}`);
  await user.click(within(await screen.findByRole('dialog', { name: new RegExp(`^Rotate ${name}`) })).getByRole('button', { name: 'Rotate' }));
  return dialog(`Key for ${name}`);
}

beforeEach(() => {
  calls = [];
  phone = false;
  turned = [];
  localStorage.clear();
  vi.useFakeTimers({ shouldAdvanceTime: true });
  vi.stubGlobal('matchMedia', (query: string) => ({
    get matches() { return phone && query.includes('max-width'); }, media: query, addEventListener: (_: string, listener: (event: { matches: boolean }) => void) => turned.push(listener), removeEventListener() {},
  }));
});
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); });

describe('Access keys', () => {
  it('creates an observer key that never expires by default and shows it once', async () => {
    serve();
    const { user } = await open();
    await click(user, 'New key');
    await user.type(screen.getByLabelText('Name *'), 'laptop');
    expect(screen.getByRole('radio', { name: /^Observer/ })).toBeChecked();
    await user.keyboard('{Enter}{Enter}');
    const shown = await dialog('Key for laptop');
    expect(sent('POST', '/api/keys')).toEqual([{ method: 'POST', url: '/api/keys', body: { name: 'laptop', role: 'observer' } }]);
    expect(within(shown).getByText(NEW_KEY)).toBeInTheDocument();
    await user.click(within(shown).getByRole('button', { name: 'Done' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(document.body.innerHTML).not.toContain(NEW_KEY);
    expect(JSON.stringify({ ...localStorage, ...sessionStorage })).not.toContain(NEW_KEY);
  });

  it('sends role and days, and shows key name errors under the name', async () => {
    let code = 'name_taken';
    serve((c) => (c.method === 'POST' && c.url === '/api/keys' ? fail(code === 'bad_name' ? 400 : 409, code) : undefined));
    const { user } = await open();
    await click(user, 'New key');
    await user.type(screen.getByLabelText('Name *'), 'main');
    await user.click(screen.getByRole('radio', { name: /^Admin/ }));
    await user.selectOptions(screen.getByLabelText('Expires'), 'In 90 days');
    await click(user, 'Create key');
    expect(await screen.findByText('You already have a key with this name.')).toBeInTheDocument();
    expect(sent('POST', '/api/keys')[0].body).toEqual({ name: 'main', role: 'admin', expires_days: 90 });
    code = 'bad_name';
    await click(user, 'Create key');
    expect(await screen.findByText('Use lowercase letters, digits and hyphens.')).toBeInTheDocument();
    expect(screen.getByLabelText('Name *')).toHaveValue('main');
  });

  it('has no Revoke for the key in use', async () => {
    serve();
    await open();
    expect(within(row('main')).getByText('This key')).toBeInTheDocument();
    expect(within(row('main')).getByRole('button', { name: 'Rotate main' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Revoke main' })).not.toBeInTheDocument();
    expect(within(row('main')).getByText('Never expires, used 2 min ago')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Revoke my-agent' })).toBeInTheDocument();
  });

  it('opens a sheet from a phone row with role, expiry, last use, Rotate and Revoke', async () => {
    phone = true;
    serve();
    const { user } = await open();
    await click(user, /^my-agent/);
    const sheet = await dialog('my-agent');
    // The head grows with a long title.
    expect(within(sheet).getByRole('heading', { name: 'my-agent' }).parentElement).toHaveClass('min-h-13');
    for (const text of ['Role', 'Observer', 'Expires', `2 Apr ${THIS_YEAR + 1}`, 'Last used', 'Never']) {
      expect(within(sheet).getByText(text)).toBeInTheDocument();
    }
    await user.click(within(sheet).getByRole('button', { name: 'Revoke' }));
    await user.click(within(await dialog('Revoke my-agent?')).getByRole('button', { name: 'Revoke' }));
    await waitFor(() => expect(sent('DELETE', '/api/keys/my-agent')).toHaveLength(1));

    await click(user, /^main/);
    const own = await dialog('main');
    expect(within(own).getByRole('button', { name: 'Rotate' })).toBeInTheDocument();
    expect(within(own).queryByRole('button', { name: 'Revoke' })).not.toBeInTheDocument();
  });

  it('shows the empty state', async () => {
    serve(undefined, { keys: [] });
    await open();
    expect(screen.getByText('No keys yet')).toBeInTheDocument();
    expect(screen.getByText('A key lets another computer or an agent use this actr.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New key' })).toBeInTheDocument();
  });

  it('shows expired, other-year and no-answer states', async () => {
    serve((c) => (c.method === 'POST' ? Promise.reject(new TypeError('Failed to fetch')) : undefined), {
      keys: [key('old', { expires: later(THIS_YEAR - 1) }), key('next', { expires: later(THIS_YEAR + 1) })],
    });
    const { user } = await open();
    expect(screen.getByText(`Expired 2 Apr ${THIS_YEAR - 1}`)).toHaveClass('text-red-900');
    expect(screen.getByText(`Expires 2 Apr ${THIS_YEAR + 1}`, { exact: false })).toBeInTheDocument();
    await click(user, 'Rotate old');
    await user.click(within(await dialog('Rotate old?')).getByRole('button', { name: 'Rotate' }));
    expect(await screen.findByText('No answer. Check the list before you try again.')).toBeInTheDocument();
    await waitFor(() => expect(sent('GET', '/api/keys').length).toBeGreaterThan(1));
  });

  it('says to run actr web when not logged in', async () => {
    serve((c) => (c.url === '/api/keys' ? fail(401, 'login_local') : undefined));
    render(<App />);
    expect(await screen.findByText('Run actr web to log in')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy command actr web' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'New key' })).not.toBeInTheDocument();
  });

  it('closes the new key only with Done and starts on Copy', async () => {
    serve();
    const { user } = await open();
    const shown = await rotate(user, 'my-agent');
    const copy = within(shown).getByRole('button', { name: 'Copy' });
    await waitFor(() => expect(copy).toHaveFocus());
    await user.keyboard('{Escape}');
    fireEvent.pointerDown(document.body); // a click outside
    fireEvent.click(document.body);
    expect(within(shown).queryByRole('button', { name: 'Close' })).not.toBeInTheDocument();
    expect(screen.getByText(NEW_KEY)).toBeInTheDocument();
    await user.click(copy);
    expect(await navigator.clipboard.readText()).toBe(NEW_KEY);
  });

  it('has no close cross on the new key sheet of a phone', async () => {
    phone = true;
    serve();
    const { user } = await open();
    await click(user, /^my-agent/);
    await user.click(within(await dialog('my-agent')).getByRole('button', { name: 'Rotate' }));
    await user.click(within(await dialog('Rotate my-agent?')).getByRole('button', { name: 'Rotate' }));
    const shown = await dialog('Key for my-agent');
    await user.keyboard('{Escape}');
    expect(within(shown).queryByRole('button', { name: 'Close' })).not.toBeInTheDocument();
    expect(screen.getByText(NEW_KEY)).toBeInTheDocument();
  });

  it('logs in with the new key after rotating the one in use', async () => {
    serve();
    const { user } = await open();
    await rotate(user, 'main');
    await waitFor(() => expect(sent('POST', '/api/login')).toHaveLength(1));
    expect(sent('POST', '/api/login')[0].body).toEqual({ key: NEW_KEY });
  });

  it('saves the new key for the chosen server after rotating its key', async () => {
    window.history.replaceState(null, '', '/?server=lab');
    serve(undefined, { saved: [{ name: 'lab', address: 'http://x' }] });
    const { user } = await open();
    await rotate(user, 'main');
    await waitFor(() => expect(sent('PUT', '/api/servers/lab')).toHaveLength(1));
    expect(sent('PUT', '/api/servers/lab')[0].body).toEqual({ address: 'http://x', key: NEW_KEY });
    expect(sent('POST', '/api/login')).toHaveLength(0);
  });

  it('keeps the new key on screen while polls answer 401, also after Settings is gone', async () => {
    let dead = false;
    serve((c) => {
      if (c.url.endsWith('/rotate')) dead = true;
      else if (dead && c.method === 'GET') return fail(401, 'login_key');
      return undefined;
    });
    const { user } = await open();
    await rotate(user, 'main');
    await act(() => vi.advanceTimersByTimeAsync(20_000));
    expect(screen.getByText(NEW_KEY)).toBeInTheDocument();
    expect(screen.queryByText('Log in to actr')).not.toBeInTheDocument();
    dead = false;
    await user.click(screen.getByRole('button', { name: 'Done' }));
    // Released again: a later 401 shows the login page.
    dead = true;
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(await screen.findByText('Log in to actr')).toBeInTheDocument();
  });

  it('keeps the new key on screen when saving it fails', async () => {
    window.history.replaceState(null, '', '/?server=lab');
    serve((c) => (c.method === 'PUT' ? fail(502, 'no_answer') : undefined), { saved: [{ name: 'lab', address: 'http://x' }] });
    const { user } = await open();
    await rotate(user, 'main');
    expect(await screen.findByText('The new key could not be saved. Copy it, then edit the server in Settings > Servers.')).toBeInTheDocument();
    expect(screen.getByText(NEW_KEY)).toBeInTheDocument();
  });

  it('logs in when the answer says that the rotated key was the one in use', async () => {
    serve((c) => (c.url.endsWith('/rotate') ? Response.json({ name: 'my-agent', role: 'observer', current: true, key: NEW_KEY }) : undefined));
    const { user } = await open();
    await rotate(user, 'my-agent');
    await waitFor(() => expect(sent('POST', '/api/login')).toHaveLength(1));
  });

  it('shows the error in place of a list that could not be loaded again', async () => {
    let gone = false;
    serve((c) => {
      if (c.method === 'DELETE') gone = true;
      else if (gone && c.url === '/api/keys') return fail(500, 'broken');
      return undefined;
    });
    const { user } = await open();
    await click(user, 'Revoke my-agent');
    await user.click(within(await dialog('Revoke my-agent?')).getByRole('button', { name: 'Revoke' }));
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^(Rotate|Revoke) / })).not.toBeInTheDocument();
  });

  it('makes only one key at a time, also after the phone turns', async () => {
    serve((c) => (c.method === 'POST' && c.url === '/api/keys' ? new Promise<Response>(() => {}) : undefined));
    const { user } = await open();
    await click(user, 'New key');
    await user.type(screen.getByLabelText('Name *'), 'one{Enter}');
    phone = true;
    act(() => turned.forEach((listener) => listener({ matches: true })));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await click(user, 'New key');
    await user.type(screen.getByLabelText('Name *'), 'two{Enter}');
    expect(sent('POST', '/api/keys')).toHaveLength(1);
  });

  it('names the server in the question', async () => {
    window.history.replaceState(null, '', '/?server=lab');
    serve(undefined, { saved: [{ name: 'lab', address: 'http://x' }] });
    const { user } = await open();
    await click(user, 'Revoke my-agent');
    const question = await dialog('Revoke my-agent on lab?');
    expect([...question.querySelectorAll('code')].map((c) => c.textContent)).toEqual(['my-agent', 'lab']);
  });
});
