import * as React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { AppShell } from '@/components/shell/AppShell';
import { StopDaemonDialog } from '@/components/dialogs/StopDaemonDialog';
import { SettingsDialog } from '@/components/settings/SettingsDialog';
import { SecretsView } from '@/views/SecretsView';
import { DashboardView } from '@/views/DashboardView';
import { AdminOnly } from './admin-only';
import { Button } from './button';
import { Checkbox } from './controls';
import { Select } from './select';
import { Tabs, TabsList, TabsTrigger } from './tabs';

const TIP = 'Needs an admin key';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('AdminOnly', () => {
  it('keeps a disabled control focusable and explains it', async () => {
    const click = vi.fn();
    const submit = vi.fn((e: React.FormEvent) => e.preventDefault());
    render(
      <form onSubmit={submit}>
        <AdminOnly allowed={false}><Button type="submit" disabled onClick={click} onKeyDown={click}>Stop</Button></AdminOnly>
      </form>
    );
    const button = screen.getByRole('button', { name: 'Stop' });
    expect(button).toHaveAttribute('aria-disabled', 'true');
    expect(button).toHaveAttribute('data-needs-admin');
    expect(button).not.toHaveAttribute('disabled');
    await userEvent.tab();
    expect(button).toHaveFocus();
    expect(await screen.findByRole('tooltip')).toHaveTextContent(TIP);
    expect(button).toHaveAccessibleDescription(TIP);
    await userEvent.keyboard('{Enter} ');
    await userEvent.click(button);
    expect(click).not.toHaveBeenCalled();
    expect(submit).not.toHaveBeenCalled();
    expect(button).toHaveFocus();
  });

  it('cannot change a select, a checkbox or a tab', async () => {
    const change = vi.fn();
    render(
      <>
        <AdminOnly allowed={false}>
          <Select aria-label="Policy" value="a" onChange={change}><option value="a">A</option><option value="b">B</option></Select>
        </AdminOnly>
        <AdminOnly allowed={false}><Checkbox aria-label="Tools" checked={false} onCheckedChange={change} /></AdminOnly>
        <Tabs value="one" onValueChange={change} orientation="vertical">
          <TabsList aria-label="t">
            <TabsTrigger value="one">One</TabsTrigger>
            <AdminOnly allowed={false}><TabsTrigger value="two">Two</TabsTrigger></AdminOnly>
          </TabsList>
        </Tabs>
      </>
    );
    const select = screen.getByRole('combobox', { name: 'Policy' });
    fireEvent.change(select, { target: { value: 'b' } });
    expect(select).toHaveValue('a');
    expect(change).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('checkbox', { name: 'Tools' }));
    expect(change).not.toHaveBeenCalled();
    await userEvent.keyboard(' {Enter}');
    expect(change).not.toHaveBeenCalled();
    const two = screen.getByRole('tab', { name: 'Two' });
    await userEvent.click(two);
    expect(two).toHaveFocus();
    await userEvent.keyboard('{Enter} ');
    expect(change).not.toHaveBeenCalled();
    expect(two).toHaveAttribute('data-state', 'inactive');
    // The arrows still leave the disabled tab.
    await userEvent.keyboard('{ArrowUp}');
    expect(screen.getByRole('tab', { name: 'One' })).toHaveFocus();
  });

  it.each(['{Control>}{Enter}{/Control}', '{Meta>}{Enter}{/Meta}', '{Control>} {/Control}', '{Meta>} {/Meta}'])(
    'cannot choose a tab with %s', async (keys) => {
      const change = vi.fn();
      render(
        <Tabs value="one" onValueChange={change}>
          <TabsList aria-label="t">
            <AdminOnly allowed={false}><TabsTrigger value="two">Two</TabsTrigger></AdminOnly>
          </TabsList>
        </Tabs>
      );
      act(() => screen.getByRole('tab', { name: 'Two' }).focus());
      await userEvent.keyboard(keys);
      expect(change).not.toHaveBeenCalled();
    });

  it('opens the tooltip for 4 seconds on a touch tap', () => {
    vi.useFakeTimers();
    render(<AdminOnly allowed={false}><Button>Stop</Button></AdminOnly>);
    const button = screen.getByRole('button', { name: 'Stop' });
    fireEvent.pointerDown(button, { pointerType: 'touch' });
    fireEvent.click(button);
    expect(screen.getByRole('tooltip')).toHaveTextContent(TIP);
    act(() => { vi.advanceTimersByTime(3900); });
    expect(screen.getByRole('tooltip')).toBeInTheDocument();
    act(() => { vi.advanceTimersByTime(200); });
    expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
  });

  it('keeps the same element, with the focus, when the role changes', () => {
    const { rerender } = render(<AdminOnly allowed><Button>Stop</Button></AdminOnly>);
    const button = screen.getByRole('button');
    button.focus();
    expect(button).not.toHaveAttribute('aria-disabled');
    rerender(<AdminOnly allowed={false}><Button>Stop</Button></AdminOnly>);
    expect(screen.getByRole('button')).toBe(button);
    expect(button).toHaveFocus();
    expect(button).toHaveAttribute('aria-disabled', 'true');
  });
});

const json = (body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } }));

const UPDATE = { current: '0.5.0', latest: '0.6.0', available: true, state: '', policy: 'ask', jobs_running: 1, release_url: '' };

function stub(role: 'admin' | 'observer', update: object = {}) {
  const fetchMock = vi.fn((url: string, _init?: RequestInit) => {
    if (url === '/api/name') return json({ name: 'box', own_name: false, runner_version: '', web_version: '0.5.0', role, unencrypted: false });
    if (url === '/api/servers') return json({ servers: [] });
    if (url === '/api/status') return json({ daemon_connected: false, active_jobs: 0, total_runners: 1, version: '0.5.0' });
    if (url === '/api/service') return json({ status: 'stopped' });
    if (url === '/api/runners') return json([]);
    if (url.startsWith('/api/runs')) return json({ runs: [], total: 0 });
    if (url === '/api/secrets') return json([]);
    if (url === '/api/update') return json({ ...UPDATE, ...update });
    if (url === '/api/storage') {
      return json({ scanned_at: '2027-01-01T00:00:00Z', total_bytes: 10, items: [{ id: 'tools', bytes: 10 }], limits: { runs: 1, days: 1, log_mb: 1 } });
    }
    return json({});
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

function Page({ section }: { section?: string }) {
  const app = useAppContext();
  const { openSettings, setActiveTab, setStopModalOpen } = app;
  return (
    <>
      <AppShell slots={{ renderSettingsDialog: () => <SettingsDialog />, renderStopDialog: () => <StopDaemonDialog /> }}>
        {app.activeTab === 'secrets' ? <SecretsView /> : <DashboardView status={app.status} runs={app.runs} runners={app.runners} onSelectRun={() => {}} />}
      </AppShell>
      <button type="button" onClick={() => openSettings(section as never)}>go settings</button>
      <button type="button" onClick={() => setActiveTab('secrets')}>go secrets</button>
      <button type="button" onClick={() => setStopModalOpen(true)}>go stop</button>
      <button type="button" onClick={() => void app.refreshAll()}>go reload</button>
    </>
  );
}

const renderPage = (section?: string) => render(<AppProvider><Page section={section} /></AppProvider>);
const disabled = (element: HTMLElement) => expect(element).toHaveAttribute('aria-disabled', 'true');
/** The name is loaded once the Secrets entry took the role over. */
const ready = () => vi.waitFor(() => disabled(screen.getByRole('button', { name: 'Secrets' })));

async function openSection(section: string) {
  renderPage(section);
  await ready();
  await userEvent.click(screen.getByRole('button', { name: 'go settings' }));
  return within(await screen.findByRole('dialog'));
}

describe('an observer', () => {
  it('sees disabled controls in the shell and in the stop dialog', async () => {
    stub('observer');
    renderPage();
    await ready();
    disabled(await screen.findByRole('button', { name: 'Start daemon' }));
    await userEvent.click(screen.getByRole('button', { name: 'Server: host' }));
    disabled(await screen.findByRole('menuitem', { name: 'Manage servers' }));
    await userEvent.keyboard('{Escape}{Escape}');
    await userEvent.click(screen.getByRole('button', { name: 'go stop' }));
    disabled(await screen.findByRole('button', { name: 'Stop daemon' }));
  });

  it('cannot open the Servers and Access keys tabs', async () => {
    const fetchMock = stub('observer');
    const dialog = await openSection('general');
    for (const name of ['Servers', 'Access keys']) {
      const tab = dialog.getByRole('tab', { name });
      disabled(tab);
      await userEvent.click(tab);
      expect(tab).toHaveAttribute('aria-selected', 'false');
    }
    expect(fetchMock.mock.calls.some(([url]) => url === '/api/keys')).toBe(false);
  });

  it('gets no key list when the section is opened from elsewhere', async () => {
    const fetchMock = stub('observer');
    const dialog = await openSection('keys');
    expect(dialog.getByText(TIP)).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([url]) => url === '/api/keys')).toBe(false);
  });

  it('sees disabled daemon controls', async () => {
    stub('observer');
    const dialog = await openSection('daemon');
    disabled(await dialog.findByRole('button', { name: 'Start daemon' }));
  });

  it.each([
    ['available', {}, ['Update now', 'Update when jobs finish']],
    ['waiting', { state: 'waiting' }, ['Cancel update']],
    ['failed', { state: 'failed' }, ['Try again']],
    ['up to date', { available: false }, ['Check now']],
  ])('sees disabled update controls: %s', async (_, update, names) => {
    stub('observer', update);
    const dialog = await openSection('updates');
    for (const name of names) disabled(await dialog.findByRole('button', { name }));
    disabled(dialog.getByRole('combobox', { name: 'Install updates' }));
  });

  it('sees a disabled Cancel update on the Dashboard', async () => {
    stub('observer', { state: 'waiting' });
    renderPage();
    await ready();
    disabled(await screen.findByRole('button', { name: 'Cancel update' }));
  });

  it('sees disabled storage controls', async () => {
    const fetchMock = stub('observer');
    const dialog = await openSection('storage');
    const box = await dialog.findByRole('checkbox', { name: /^Tools/ });
    disabled(box);
    const checked = box.getAttribute('aria-checked');
    await userEvent.click(box);
    expect(box).toHaveAttribute('aria-checked', checked);
    disabled(dialog.getByRole('button', { name: /^Clean up/ }));
    disabled(dialog.getByRole('button', { name: 'Save changes' }));
    expect(fetchMock.mock.calls.every(([, init]) => (init?.method ?? 'GET') === 'GET')).toBe(true);
  });

  it('asks for no secrets and shows no error', async () => {
    const fetchMock = stub('observer');
    window.history.replaceState(null, '', '/secrets');
    renderPage();
    expect(await screen.findByText(TIP, { ignore: '[hidden]' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'go reload' }));
    await userEvent.click(screen.getByRole('button', { name: 'go secrets' }));
    expect(fetchMock.mock.calls.some(([url]) => url === '/api/secrets')).toBe(false);
    expect(screen.queryByText(/Failed to communicate/)).not.toBeInTheDocument();
  });
});

it('disables the Secrets entry, Manage servers and both tabs on a phone', async () => {
  stub('observer');
  vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  renderPage();
  await ready();
  await userEvent.click(screen.getByRole('button', { name: 'Server: host' }));
  disabled(await screen.findByRole('button', { name: 'Manage servers' }));
  await userEvent.keyboard('{Escape}{Escape}');
  await userEvent.click(screen.getByRole('button', { name: 'go settings' }));
  const dialog = within(await screen.findByRole('dialog', { name: 'Settings' }));
  for (const name of ['Servers', 'Access keys']) disabled(dialog.getByRole('tab', { name }));
});

it('leaves all controls enabled for an admin', async () => {
  const fetchMock = stub('admin');
  window.history.replaceState(null, '', '/secrets');
  renderPage('storage');
  await vi.waitFor(() => expect(fetchMock.mock.calls.some(([url]) => url === '/api/secrets')).toBe(true));
  await userEvent.click(screen.getByRole('button', { name: 'go settings' }));
  await screen.findByRole('checkbox', { name: /^Tools/ });
  expect(document.querySelector('[data-needs-admin]')).toBeNull();
  expect(screen.queryByText(TIP)).not.toBeInTheDocument();
});
