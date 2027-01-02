import * as React from 'react';
import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { SettingsDialog } from '@/components/settings/SettingsDialog';
import { AppShell } from './AppShell';
import { useTopBar } from './TopBarSlots';

const info = (version: string) => ({ name: 'n', own_name: false, runner_version: version, web_version: 'v0.4.2', role: 'admin', unencrypted: false });
const json = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }));

function setup({ saved = ['home-server', 'lab'], search = '', phone = false, names = {} as Record<string, () => Promise<Response>> } = {}) {
  const assign = vi.fn();
  vi.stubGlobal('location', { pathname: '/', search, hash: '', assign });
  vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({ matches: phone, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  vi.stubGlobal('fetch', vi.fn((url: string) => {
    if (names[url]) return names[url]();
    if (url === '/api/name') return json(info('v0.4.2'));
    if (url === '/servers/home-server/api/name') return json(info('v0.4.1'));
    if (url === '/servers/lab/api/name') return json({ error: 'no', code: 'no_answer' }, 502);
    if (url === '/api/servers') return json({ servers: saved.map((name) => ({ name, address: `http://${name}.test` })) });
    return json({}, 401);
  }));
  return { assign };
}

function Detail() {
  useTopBar({ onBack: () => {} });
  return null;
}

function Probe() {
  const { settingsSection } = useAppContext();
  const [detail, setDetail] = React.useState(false);
  return (
    <>
      <span data-testid="section">{settingsSection}</span>
      <button type="button" onClick={() => setDetail(true)}>open detail</button>
      {detail && <Detail />}
    </>
  );
}

const renderShell = () => render(<AppProvider><AppShell><Probe /></AppShell></AppProvider>);
const trigger = (label = 'host') => screen.findByRole('button', { name: `Server: ${label}` });

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('ServerSwitch', () => {
  it('lists host first, then the saved servers, with versions', async () => {
    setup();
    renderShell();
    await userEvent.click(await trigger());
    const menu = await screen.findByRole('menu');
    expect(await within(menu).findByText('No answer')).toBeInTheDocument();
    const rows = within(menu).getAllByRole('menuitemradio');
    expect(rows.map((r) => r.textContent)).toEqual([
      'hostRuns this dashboardv0.4.2', 'home-serverv0.4.1', 'labNo answer',
    ]);
    expect(rows[0]).toHaveAttribute('aria-checked', 'true');
    expect(menu).not.toHaveTextContent('.test');
    expect(menu).toHaveTextContent('This dashboardv0.4.2');
  });

  it('assigns /?server=<name> on choosing, and only closes for the chosen one', async () => {
    const { assign } = setup();
    renderShell();
    await userEvent.click(await trigger());
    await userEvent.click(screen.getByRole('menuitemradio', { name: /^host/ }));
    expect(assign).not.toHaveBeenCalled();
    expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    await userEvent.click(await trigger());
    await userEvent.click(await screen.findByRole('menuitemradio', { name: /home-server/ }));
    expect(assign).toHaveBeenCalledWith('/?server=home-server');
  });

  it('focuses the chosen server when opened by keyboard', async () => {
    setup({ search: '?server=lab' });
    renderShell();
    const button = await trigger('lab');
    await act(async () => button.focus());
    await userEvent.keyboard('{Enter}');
    await vi.waitFor(() => expect(screen.getByRole('menuitemradio', { name: /^lab/ })).toHaveFocus());
  });

  it('gives up on a slow server after 5 s, and a late answer after closing changes nothing', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const signals: AbortSignal[] = [];
    setup();
    const fetchMock = vi.mocked(fetch);
    const rest = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation((url, init) => {
      if (url !== '/servers/lab/api/name') return rest(url, init);
      signals.push(init!.signal!);
      return new Promise((_, reject) => init!.signal!.addEventListener('abort', () => reject(new DOMException('x', 'AbortError'))));
    });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderShell();
    await user.click(await trigger());
    expect(await screen.findByText('v0.4.1')).toBeInTheDocument();
    expect(screen.queryByText('No answer')).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(screen.getByText('No answer')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await user.click(await trigger());
    await user.keyboard('{Escape}');
    expect(signals.at(-1)!.aborted).toBe(true);
  });

  it('shows only host, Manage servers and the version without saved servers', async () => {
    setup({ saved: [] });
    renderShell();
    await userEvent.click(await trigger());
    const menu = await screen.findByRole('menu');
    expect(within(menu).getAllByRole('menuitemradio')).toHaveLength(1);
    expect(within(menu).getAllByRole('menuitem').map((i) => i.textContent)).toEqual(['Manage servers']);
    expect(menu).toHaveTextContent('This dashboard');
  });

  it.each([
    ['a rejected key', () => json({ error: 'no', code: 'wrong_key' }, 502), 'Wrong key'],
    ['an old server', () => json({ error: 'api endpoint not found' }, 404), 'Too old'],
    ['an unreadable answer', () => json({ ...info(''), runner_version: 7 }), 'No answer'],
  ])('names %s in the list', async (_, answer, text) => {
    setup({ saved: ['lab'], names: { '/servers/lab/api/name': answer } });
    renderShell();
    await userEvent.click(await trigger());
    const row = await screen.findByRole('menuitemradio', { name: /^lab/ });
    await vi.waitFor(() => expect(row).toHaveTextContent(`lab${text}`));
  });

  it('asks each server once when the saved list arrives late', async () => {
    let arrive = () => {};
    setup();
    const fetchMock = vi.mocked(fetch);
    const rest = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation((url, init) => url === '/api/servers'
      ? new Promise((resolve) => { arrive = () => resolve(rest(url, init)); })
      : rest(url, init));
    renderShell();
    await userEvent.click(await trigger());
    const menu = await screen.findByRole('menu');
    await within(menu).findAllByText('v0.4.2');
    const asked = () => fetchMock.mock.calls.filter(([url]) => url === '/api/name').length;
    const before = asked();
    await act(async () => arrive());
    expect(await within(menu).findByText('v0.4.1')).toBeInTheDocument();
    expect(asked()).toBe(before);
  });

  it('shows the full name of a server on hover', async () => {
    setup();
    renderShell();
    await userEvent.click(await trigger());
    expect(await within(await screen.findByRole('menu')).findByText('home-server')).toHaveAttribute('title', 'home-server');
  });

  it('opens Settings at Servers from Manage servers', async () => {
    setup();
    renderShell();
    await userEvent.click(await trigger());
    await userEvent.click(screen.getByRole('menuitem', { name: 'Manage servers' }));
    await vi.waitFor(() => expect(screen.getByTestId('section')).toHaveTextContent('servers'));
  });
});

describe('PhoneServerSwitch', () => {
  it('shows page title and server switch in the phone top bar and opens the sheet', async () => {
    const { assign } = setup({ phone: true });
    renderShell();
    expect(screen.getByRole('heading', { name: 'Dashboard' })).toBeInTheDocument();
    await userEvent.click(await trigger());
    const sheet = await screen.findByRole('dialog', { name: 'Servers' });
    await userEvent.click(within(sheet).getByRole('button', { name: /^host/ }));
    expect(assign).not.toHaveBeenCalled();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await userEvent.click(await trigger());
    await userEvent.click(await screen.findByRole('button', { name: /home-server/ }));
    expect(assign).toHaveBeenCalledWith('/?server=home-server');
    await userEvent.click(screen.getByRole('button', { name: 'open detail' }));
    expect(screen.queryByRole('button', { name: /^Server:/ })).not.toBeInTheDocument();
  });

  it('scrolls only the server list in the phone sheet', async () => {
    setup({ phone: true });
    renderShell();
    await userEvent.click(await trigger());
    const list = within(await screen.findByRole('dialog')).getByRole('list');
    expect(list).toHaveClass('overflow-y-auto');
    expect(list).not.toContainElement(screen.getByRole('button', { name: 'Manage servers' }));
    expect(list).not.toContainElement(screen.getByText('This dashboard'));
    await userEvent.click(screen.getByRole('button', { name: 'Manage servers' }));
    await vi.waitFor(() => expect(screen.getByTestId('section')).toHaveTextContent('servers'));
  });

  it('gives the focus back to the switch after Manage servers and closing Settings', async () => {
    setup({ phone: true });
    render(<AppProvider><AppShell><Probe /></AppShell><SettingsDialog /></AppProvider>);
    await userEvent.click(await trigger());
    await userEvent.click(await screen.findByRole('button', { name: 'Manage servers' }));
    await screen.findByRole('dialog', { name: 'Settings' });
    await userEvent.keyboard('{Escape}');
    const button = await trigger();
    await vi.waitFor(() => expect(button).toHaveFocus());
  });
});
