import * as React from 'react';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AppProvider, useAppContext, type SettingsSection } from '@/context/AppContext';
import { SettingsDialog } from './SettingsDialog';

type Answer = [number, unknown];
let servers: { name: string; address: string }[];
let answers: Record<string, Answer>;
let calls: { url: string; method: string; body?: unknown }[];
const assign = vi.fn();

const fail = (status: number, code: string): Answer => [status, { error: code, code }];
const nameInfo: Answer = [200, { name: 'x', own_name: true, runner_version: '', web_version: '0.6.0', role: 'admin', unencrypted: false }];

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  servers = [{ name: 'home-server', address: 'http://192.168.1.20:18490' }];
  answers = { 'GET /servers/home-server/api/name': nameInfo };
  calls = [];
  assign.mockClear();
  vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET';
    calls.push({ url, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    const [status, body] = answers[`${method} ${url}`]
      ?? (method === 'GET' && url === '/api/servers' ? [200, { servers }] : fail(500, 'nothing'));
    return new Response(JSON.stringify(body), { status });
  }));
});
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

function at(search: string) {
  vi.stubGlobal('location', { ...window.location, search, assign });
}

function Open({ section, isPhone }: { section: SettingsSection | null; isPhone: boolean }) {
  const { openSettings, visibleToasts } = useAppContext();
  React.useEffect(() => { if (section) openSettings(section); }, [openSettings, section]);
  return (
    <>
      {visibleToasts.map((toast) => <p key={toast.id}>toast: {toast.title}</p>)}
      <SettingsDialog isPhone={isPhone} />
    </>
  );
}

const open = (section: SettingsSection | null = 'servers', isPhone = false) =>
  render(<AppProvider><Open section={section} isPhone={isPhone} /></AppProvider>);

// What Enter does in a browser; user-event ignores a submit button that stands outside its form.
const enter = (dialog: HTMLElement) => fireEvent.submit(dialog.querySelector('form')!);

const writes = () => calls.filter((c) => c.method !== 'GET');

async function openAdd(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Add server' }));
  return screen.findByRole('dialog', { name: 'Add server' });
}

async function fill(user: ReturnType<typeof userEvent.setup>, dialog: HTMLElement, address = 'http://h:1') {
  await user.type(within(dialog).getByLabelText('Address *'), address);
  await user.type(within(dialog).getByLabelText('Access key *'), 'typed-key');
}

describe('Settings > Servers', () => {
  it('lists servers with their state', async () => {
    servers = ['a', 'b', 'c'].map((name) => ({ name, address: `http://${name}` }));
    answers = {
      'GET /servers/a/api/name': nameInfo,
      'GET /servers/b/api/name': fail(502, 'no_answer'),
      'GET /servers/c/api/name': fail(502, 'wrong_key'),
    };
    open();
    expect(await screen.findByText('4 servers')).toBeInTheDocument();
    expect(await screen.findByText('Connected')).toBeInTheDocument();
    expect(await screen.findByText('No answer')).toBeInTheDocument();
    expect(await screen.findByText('Wrong key')).toBeInTheDocument();
    expect(screen.getByText('Runs this dashboard')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: /^Edit / })).toHaveLength(3);
    expect(screen.getByRole('button', { name: 'Remove a' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /host/ })).not.toBeInTheDocument();
  });

  it('adds a server, opens it and shows the toast once', async () => {
    const user = userEvent.setup();
    at('');
    servers = [];
    answers['POST /api/servers'] = [200, { name: 'home-server', address: 'http://h:1', role: 'admin' }];
    const first = open();
    const dialog = await openAdd(user);
    await fill(user, dialog);
    enter(dialog);
    enter(dialog);
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/?server=home-server'));
    expect(writes()).toEqual([{ url: '/api/servers', method: 'POST', body: { address: 'http://h:1', key: 'typed-key' } }]);
    expect(Object.values({ ...sessionStorage, ...localStorage }).join()).not.toContain('typed-key');
    first.unmount();
    const second = open(null);
    expect(await screen.findByText('toast: home-server was added')).toBeInTheDocument();
    second.unmount();
    calls = [];
    open(null);
    await waitFor(() => expect(calls.length).toBeGreaterThan(0));
    expect(screen.queryByText(/toast:/)).not.toBeInTheDocument();
  });

  it.each([
    ['no_answer', 'Address *', 'No answer from this address. Is the server switched on?'],
    ['not_actr', 'Address *', 'There is no actr at this address.'],
    ['bad_address', 'Address *', 'There is no actr at this address.'],
    ['too_old', 'Address *', 'Needs a newer actr on that server.'],
    ['wrong_key', 'Access key *', 'This key does not belong to that server.'],
  ])('shows %s under its field and keeps the input', async (code, label, text) => {
    const user = userEvent.setup();
    answers['POST /api/servers'] = fail(code === 'bad_address' ? 400 : 502, code);
    open();
    const dialog = await openAdd(user);
    await fill(user, dialog);
    await user.click(within(dialog).getByRole('button', { name: 'Add server' }));
    expect(await within(dialog).findByText(text)).toBeInTheDocument();
    expect(within(dialog).getByLabelText(label)).toHaveAccessibleDescription(text);
    expect(within(dialog).getByLabelText('Address *')).toHaveValue('http://h:1');
    expect(within(dialog).getByLabelText('Access key *')).toHaveValue('typed-key');
  });

  it('keeps the lost-key line under a wrong key, on Add and Edit', async () => {
    const user = userEvent.setup();
    answers['POST /api/servers'] = fail(502, 'wrong_key');
    answers['PUT /api/servers/home-server'] = fail(502, 'wrong_key');
    open();
    let dialog = await openAdd(user);
    await fill(user, dialog);
    enter(dialog);
    await within(dialog).findByText('This key does not belong to that server.');
    expect(dialog).toHaveTextContent('Lost it? Run actr keys list, then actr keys rotate <name> on that computer.');
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));

    await user.click(screen.getByRole('button', { name: 'Edit home-server' }));
    dialog = await screen.findByRole('dialog', { name: 'Edit server' });
    await user.type(within(dialog).getByLabelText('Access key'), 'other');
    enter(dialog);
    await within(dialog).findByText('This key does not belong to that server.');
    expect(dialog).toHaveTextContent('Lost it? Run actr keys list, then actr keys rotate <name> on that computer.');
  });

  it('asks for a name when it is taken', async () => {
    const user = userEvent.setup();
    at('');
    answers['POST /api/servers'] = fail(409, 'name_taken');
    open();
    const dialog = await openAdd(user);
    await fill(user, dialog);
    enter(dialog);
    expect(await within(dialog).findByText('You already have a server with this name.')).toBeInTheDocument();
    answers['POST /api/servers'] = [200, { name: 'lab', address: 'http://h:1', role: 'admin' }];
    await user.type(within(dialog).getByLabelText('Name *'), 'lab');
    enter(dialog);
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/?server=lab'));
    expect(writes().at(-1)?.body).toEqual({ address: 'http://h:1', key: 'typed-key', name: 'lab' });
  });

  it('warns about an address without encryption', async () => {
    const user = userEvent.setup();
    open();
    const dialog = await openAdd(user);
    const address = within(dialog).getByLabelText('Address *');
    const warning = 'This address is not encrypted. Use it only in a network you trust.';
    expect(within(dialog).queryByText(warning)).not.toBeInTheDocument();
    for (const [value, warns] of [['http://x', true], ['x', true], ['https://x', false]] as const) {
      await user.clear(address);
      await user.type(address, value);
      expect(within(dialog).queryByText(warning) !== null).toBe(warns);
    }
  });

  it('needs the key again for a new address', async () => {
    const user = userEvent.setup();
    answers['PUT /api/servers/home-server'] = [200, { name: 'home-server', address: 'http://new', role: 'admin' }];
    open();
    await user.click(await screen.findByRole('button', { name: 'Edit home-server' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit server' });
    expect(within(dialog).getByText('Leave empty to keep the saved key.')).toBeInTheDocument();
    const address = within(dialog).getByLabelText('Address');
    await user.clear(address);
    await user.type(address, 'http://new');
    expect(within(dialog).getByText('New address: enter its access key.')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Save changes' })).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Access key'), 'k2');
    enter(dialog);
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Edit server' })).not.toBeInTheDocument());
    expect(writes()).toEqual([{ url: '/api/servers/home-server', method: 'PUT', body: { address: 'http://new', key: 'k2' } }]);
  });

  it('sends the shown address with a new key, and forgets a typed key on close', async () => {
    const user = userEvent.setup();
    answers['PUT /api/servers/home-server'] = [200, { name: 'home-server', address: 'http://192.168.1.20:18490', role: 'admin' }];
    open();
    const edit = await screen.findByRole('button', { name: 'Edit home-server' });
    await user.click(edit);
    let dialog = await screen.findByRole('dialog', { name: 'Edit server' });
    await user.type(within(dialog).getByLabelText('Access key'), 'dropped');
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await user.click(edit);
    dialog = await screen.findByRole('dialog', { name: 'Edit server' });
    expect(within(dialog).getByLabelText('Access key')).toHaveValue('');
    await user.type(within(dialog).getByLabelText('Access key'), 'k2');
    enter(dialog);
    await waitFor(() => expect(writes()).toEqual([
      { url: '/api/servers/home-server', method: 'PUT', body: { address: 'http://192.168.1.20:18490', key: 'k2' } },
    ]));

    const added = await openAdd(user);
    await fill(user, added);
    await user.click(within(added).getByRole('button', { name: 'Cancel' }));
    expect(within(await openAdd(user)).getByLabelText('Access key *')).toHaveValue('');
  });

  it('ignores an older list that answers late', async () => {
    const user = userEvent.setup();
    at('');
    servers = ['a', 'b'].map((name) => ({ name, address: `http://${name}` }));
    answers['DELETE /api/servers/a'] = [200, { name: 'a' }];
    answers['DELETE /api/servers/b'] = [200, { name: 'b' }];
    open();
    await screen.findByText('3 servers');
    const real = window.fetch;
    let late!: () => void;
    let held = false;
    vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
      const answer = await real(url, init);
      // The section asks first after a change; its first answer after removing a is held back.
      if (url === '/api/servers' && !init?.method && !held) {
        held = true;
        await new Promise<void>((resolve) => { late = resolve; });
      }
      return answer;
    }));
    for (const name of ['a', 'b']) {
      await user.click(screen.getByRole('button', { name: `Remove ${name}` }));
      const dialog = await screen.findByRole('dialog', { name: `Remove ${name}?` });
      servers = servers.filter((s) => s.name !== name);
      await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
      await waitFor(() => expect(dialog).not.toBeInTheDocument());
    }
    await act(async () => late());
    expect(screen.getByText('1 server')).toBeInTheDocument();
  });

  it('opens the new address of a renamed chosen server', async () => {
    const user = userEvent.setup();
    at('?server=home-server');
    answers['PUT /api/servers/home-server'] = [200, { name: 'lab', address: 'http://192.168.1.20:18490', role: '' }];
    open();
    await user.click(await screen.findByRole('button', { name: 'Edit home-server' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit server' });
    const name = within(dialog).getByLabelText('Name');
    await user.clear(name);
    await user.type(name, 'lab');
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/?server=lab'));
  });

  it('asks before Remove, and the focus goes to Add server after it', async () => {
    const user = userEvent.setup();
    at('');
    answers['DELETE /api/servers/home-server'] = [200, { name: 'home-server' }];
    open();
    const remove = await screen.findByRole('button', { name: 'Remove home-server' });
    await user.click(remove);
    let dialog = await screen.findByRole('dialog', { name: 'Remove home-server?' });
    await waitFor(() => expect(within(dialog).getByRole('button', { name: 'Cancel' })).toHaveFocus());
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(remove).toHaveFocus());
    await user.click(remove);
    dialog = await screen.findByRole('dialog', { name: 'Remove home-server?' });
    servers = [];
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Add server' })).toHaveFocus());
    expect(screen.getByText('1 server')).toBeInTheDocument();
    expect(assign).not.toHaveBeenCalled();
  });

  it('opens host after removing the chosen server, from Edit on the phone', async () => {
    const user = userEvent.setup();
    at('?server=home-server');
    answers['DELETE /api/servers/home-server'] = [200, { name: 'home-server' }];
    open('servers', true);
    await user.click(await screen.findByRole('button', { name: /home-server/ }));
    const edit = await screen.findByRole('dialog', { name: 'Edit server' });
    await user.click(within(edit).getByRole('button', { name: 'Remove server' }));
    const dialog = await screen.findByRole('dialog', { name: 'Remove home-server?' });
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/'));
  });

  it('says to run actr web when not logged in', async () => {
    answers['GET /api/servers'] = fail(401, 'login_local');
    open();
    expect(await screen.findByText('Run actr web to log in')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy command actr web' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add server' })).not.toBeInTheDocument();
  });

  it('names the chosen server in the section head, only with saved servers', async () => {
    at('?server=home-server');
    const first = open('daemon');
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Daemon' }).parentElement).toHaveTextContent('home-server'));
    first.unmount();
    servers = [];
    at('/');
    open('daemon');
    await waitFor(() => expect(calls.length).toBeGreaterThan(0));
    expect(screen.getByRole('heading', { name: 'Daemon' }).parentElement).toHaveTextContent(/^Daemon$/);
  });

  it('scrolls the chosen tab clear of the fade', async () => {
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const tab = this.getAttribute('aria-selected') === 'true';
      return { left: tab ? 400 : 0, right: tab ? 480 : 390 } as DOMRect;
    });
    open('keys', true);
    const list = await screen.findByRole('tablist', { name: 'Settings sections' });
    await waitFor(() => expect(list.scrollLeft).toBe(480 - (390 - 24)));
  });

  it('shows the fade only while tabs continue to the right', async () => {
    open('general', true);
    const list = await screen.findByRole('tablist', { name: 'Settings sections' });
    expect(screen.queryByTestId('tabs-fade')).not.toBeInTheDocument();
    Object.defineProperty(list, 'scrollWidth', { configurable: true, value: 500 });
    Object.defineProperty(list, 'clientWidth', { configurable: true, value: 390 });
    fireEvent.scroll(list);
    expect(screen.getByTestId('tabs-fade')).toBeInTheDocument();
    list.scrollLeft = 110;
    fireEvent.scroll(list);
    expect(screen.queryByTestId('tabs-fade')).not.toBeInTheDocument();
  });
});
