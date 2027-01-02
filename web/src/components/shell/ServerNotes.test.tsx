import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import App from '@/App';
import { StorageCleanUp } from '@/components/settings/StorageCleanUp';
import { ReleaseRows } from '@/components/settings/SettingsUpdatesRows';
import type { Storage } from '@/components/settings/useStorage';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { isNewerVersion } from '@/lib/format';
import type { UpdateStatus } from '@/lib/settings-api';
import { DeleteSecretDialog } from '@/views/secrets/DeleteSecretDialog';

// jsdom lacks it; the animated checkbox asks for it.
globalThis.SVGGeometryElement ??= SVGElement as unknown as typeof SVGGeometryElement;

const json = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));
const failure = (status: number, code: string) => json({ error: 'no', code }, status);
const info = (web_version: string, role = 'admin') => ({ name: 'n', own_name: false, runner_version: web_version, web_version, role, unencrypted: false });

interface World {
  /** What the other server answers instead of its data. */
  broken?: () => Promise<Response>;
  saved?: string[];
  remote?: string;
  local?: string;
  role?: string;
  service?: string;
  runners?: number;
}

function setup(search: string, world: World = {}) {
  const assign = vi.fn();
  vi.stubGlobal('location', { pathname: '/', search, hash: '', host: 'here:1', origin: 'http://here:1', assign, reload: vi.fn() });
  const { saved = ['lab'], service = 'running', runners = 1 } = world;
  const posts: string[] = [];
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (url === '/api/name') return json(info(world.local ?? 'v0.5.0', world.role));
    if (url === '/api/servers') return json({ servers: saved.map((name) => ({ name, address: `http://${name}.test` })) });
    if (url.startsWith('/servers/') && world.broken) return world.broken();
    const path = url.replace(/^\/servers\/[^/]+/, '').split('?')[0];
    if (init?.method === 'POST') posts.push(path);
    if (path === '/api/name') return json(info(world.remote ?? 'v0.5.0'));
    if (path === '/api/status') {
      return json({ version: 'v0.5.0', daemon_connected: service === 'running', active_jobs: 0, total_runners: runners, host_cpu: 1, host_mem_used: 1, host_mem_total: 2 });
    }
    if (path === '/api/runs') return json({ runs: [], total: 0 });
    if (path === '/api/runners') return json([]);
    if (path === '/api/service') return json({ status: service });
    if (path.startsWith('/api/service/')) return json({ status: 'ok' });
    return json({ error: 'nothing here' }, 404);
  }));
  return { assign, posts };
}

const note = (text: string) => screen.findByText(text);
const noAnswer = () => failure(502, 'no_answer');

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('server problems', () => {
  it('shows does not answer with Try again and recovers by click', async () => {
    const world: World = { broken: noAnswer };
    setup('?server=lab', world);
    render(<App />);
    expect(await note('lab does not answer')).toBeInTheDocument();
    expect(screen.getByText('No answer')).toBeInTheDocument();
    expect(screen.queryByText('Connection lost')).not.toBeInTheDocument();
    expect(screen.queryByText('Log in to actr')).not.toBeInTheDocument();
    world.broken = undefined;
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await vi.waitFor(() => expect(screen.queryByText('lab does not answer')).not.toBeInTheDocument());
    expect(screen.queryByText('Connected again')).not.toBeInTheDocument();
  });

  it('comes back by itself, and later silence is only the Connection lost toast', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const world: World = { broken: () => failure(502, 'bad_answer') };
    setup('?server=lab', world);
    render(<App />);
    expect(await note('lab does not answer')).toBeInTheDocument();
    world.broken = undefined;
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(screen.queryByText('lab does not answer')).not.toBeInTheDocument();
    expect(screen.queryByText('Log in to actr')).not.toBeInTheDocument();
    world.broken = noAnswer;
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(await note('Connection lost')).toBeInTheDocument();
    expect(screen.queryByText('lab does not answer')).not.toBeInTheDocument();
    expect(screen.queryByText(/Failed to communicate/)).not.toBeInTheDocument();
  });

  it('offers an observer of this machine no editing', async () => {
    setup('?server=lab', { broken: () => failure(403, 'role'), role: 'observer' });
    render(<App />);
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledWith(expect.stringMatching(/^\/servers\/lab\/api\/status/), expect.anything()));
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(screen.queryByRole('button', { name: 'Edit server' })).not.toBeInTheDocument();
  });

  it('offers Try again while the chosen server is not in the loaded list', async () => {
    const world: World = { broken: () => failure(502, 'wrong_key'), saved: [] };
    setup('?server=lab', world);
    render(<App />);
    expect(await note('lab does not accept the saved key')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Edit server' })).not.toBeInTheDocument();
    world.saved!.push('lab');
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('button', { name: 'Edit server' })).toBeInTheDocument();
  });

  it('shows the saved key note with Edit server and no login page', async () => {
    setup('?server=lab', { broken: () => failure(502, 'wrong_key') });
    render(<App />);
    expect(await note('lab does not accept the saved key')).toBeInTheDocument();
    expect(screen.getByText('Change it in Settings > Servers.')).toBeInTheDocument();
    expect(screen.getByText('Not authorized')).toBeInTheDocument();
    expect(screen.queryByText('Log in to actr')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Edit server' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit server' });
    expect(within(dialog).getByLabelText('Address')).toHaveValue('http://lab.test');
  });

  it('says to run actr web for ?server without a session', async () => {
    setup('?server=lab', { broken: () => failure(401, 'login_local') });
    render(<App />);
    expect(await note('Run actr web to log in')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy command actr web' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
    expect(screen.queryByText('Log in to actr')).not.toBeInTheDocument();
  });

  it('still shows the login page for 401 login_key', async () => {
    setup('?server=lab', { broken: () => failure(401, 'login_key') });
    render(<App />);
    expect(await screen.findByRole('heading', { name: 'Log in to actr' })).toBeInTheDocument();
  });

  it('offers host for a server that was removed', async () => {
    const { assign } = setup('?server=gone', { broken: () => failure(404, 'unknown_server') });
    render(<App />);
    expect(await note('gone is not in your list')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Open host' }));
    expect(assign).toHaveBeenCalledWith('/');
  });

  it('tells that the server is newer', async () => {
    setup('?server=lab', { remote: 'v0.6.0' });
    render(<App />);
    expect(await note('lab has a newer actr. Update this machine to see everything.')).toBeInTheDocument();
  });

  it('compares releases only', () => {
    expect(isNewerVersion('0.6.0', 'v0.5.9')).toBe(true);
    expect(isNewerVersion('v0.10.0', 'v0.9.0')).toBe(true);
    expect(isNewerVersion('v0.5.0', 'v0.5.0')).toBe(false);
    expect(isNewerVersion('dev', 'v0.5.0')).toBe(false);
    expect(isNewerVersion('v0.6.0', 'v0.5.0-2-gabc')).toBe(false);
  });
});

async function openSettings(section: string) {
  await userEvent.click(screen.getByRole('button', { name: /^Settings/ }));
  await userEvent.click(await screen.findByRole('tab', { name: new RegExp(`^${section}`) }));
}

describe('questions with several servers', () => {
  it('always asks before Stop and Restart', async () => {
    const { posts } = setup('?server=lab');
    render(<App />);
    await screen.findByText('Daemon running');
    await openSettings('Daemon');
    await userEvent.click(screen.getByRole('button', { name: 'Restart' }));
    let dialog = await screen.findByRole('dialog', { name: 'Restart the daemon on lab?' });
    expect(within(dialog).getByText('New jobs wait until it is back.')).toBeInTheDocument();
    expect(within(dialog).getByText('lab').tagName).toBe('CODE');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await userEvent.click(screen.getByRole('button', { name: 'Stop daemon' }));
    dialog = await screen.findByRole('dialog', { name: 'Stop the daemon on lab?' });
    expect(within(dialog).getByText('Jobs will not run until you start it.')).toBeInTheDocument();
    expect(posts).toEqual([]);
    expect(screen.getByRole('button', { name: 'Copy command http://lab.test', hidden: true })).toBeInTheDocument();
    expect(screen.queryByText('This dashboard')).not.toBeInTheDocument();
  });

  it('asks nothing new with one server', async () => {
    const { posts } = setup('', { saved: [] });
    render(<App />);
    await screen.findByText('Daemon running');
    await openSettings('Daemon');
    expect(screen.getByText('This dashboard')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Stop daemon' }));
    await vi.waitFor(() => expect(posts).toEqual(['/api/service/stop']));
    expect(screen.queryByRole('dialog', { name: /^Stop the daemon/ })).not.toBeInTheDocument();
  });

  function Update() {
    const app = useAppContext();
    const update = { available: true, latest: '0.6.0', current: '0.5.0', jobs_running: 1, state: 'idle', release_url: '' } as UpdateStatus;
    return app.servers.others ? <ReleaseRows app={app} update={update} isPhone={false} running={false} /> : null;
  }

  const storage = {
    status: { scanned_at: 'x', total_bytes: 5, items: [{ id: 'daemon_log', bytes: 5 }] },
    selected: [{ id: 'daemon_log', bytes: 5 }], chosen: [], running: false, result: null, notDeleted: 0,
    toggle() {}, cleanUp: async () => {},
  } as unknown as Storage;

  it('names the server in Update now and Empty the daemon log', async () => {
    setup('?server=lab');
    render(<AppProvider><Update /><StorageCleanUp storage={storage} isPhone={false} /></AppProvider>);
    expect(await screen.findByText('lab runs v0.5.0. Updating restarts the daemon.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Update now' }));
    const dialog = await screen.findByRole('dialog', { name: 'Update now on lab?' });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await userEvent.click(screen.getByRole('button', { name: /^Clean up/ }));
    expect(await screen.findByRole('dialog', { name: 'Empty the daemon log on lab?' })).toBeInTheDocument();
  });

  it('names the server in Delete secret', async () => {
    setup('?server=lab');
    render(
      <AppProvider>
        <DeleteSecretDialog targetKey="TOKEN" isPhone={false} onClose={() => {}} onDeleted={() => {}} onRestoreFocus={() => {}} />
      </AppProvider>,
    );
    expect(await screen.findByRole('dialog', { name: 'Delete secret on lab' })).toBeInTheDocument();
  });
});

describe('where to run a command', () => {
  it('names the server on the first start and in Help', async () => {
    setup('?server=lab', { runners: 0 });
    render(<App />);
    expect(await note('Run this on lab, in the folder of the repository:')).toBeInTheDocument();
    await openSettings('Help');
    expect(screen.getByText('For a second repository, see Documentation. Run this on lab, in the folder of the repository:')).toBeInTheDocument();
    expect(screen.getAllByText('Run this on lab:')).toHaveLength(2);
    expect(screen.getByText('Check lab')).toBeInTheDocument();
  });

  it('names the server in the stopped note', async () => {
    setup('?server=lab', { service: 'stopped' });
    render(<App />);
    expect(await screen.findByText(/Start it here\. Run this on lab:/)).toBeInTheDocument();
  });

  it('names the server above the install command', async () => {
    setup('?server=lab', { service: 'not installed' });
    render(<App />);
    await screen.findByText('Daemon stopped');
    await openSettings('Daemon');
    expect(screen.getByText('Run this on lab:')).toBeInTheDocument();
  });

  it('says nothing for this machine', async () => {
    setup('', { service: 'stopped', runners: 0 });
    render(<App />);
    expect(await note('Run this in the folder of the repository:')).toBeInTheDocument();
    await openSettings('Help');
    expect(screen.queryByText(/Run this on/)).not.toBeInTheDocument();
  });
});
