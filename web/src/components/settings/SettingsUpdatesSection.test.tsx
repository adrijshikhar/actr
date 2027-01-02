import * as React from 'react';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AppShell } from '@/components/shell/AppShell';
import { AppProvider, useAppContext, type SettingsSection } from '@/context/AppContext';
import { fakeServer } from '@/test/update-server';
import { DashboardView } from '@/views/DashboardView';
import { SettingsDialog } from './SettingsDialog';

function Open({ section }: { section: SettingsSection }) {
  const { openSettings } = useAppContext();
  React.useEffect(() => { openSettings(section); }, [openSettings, section]);
  return null;
}

const open = (section: SettingsSection = 'updates') =>
  render(<AppProvider><Open section={section} /><SettingsDialog /></AppProvider>);

beforeEach(() => { localStorage.clear(); sessionStorage.clear(); });
afterEach(() => { vi.unstubAllGlobals(); });

describe('Updates section', () => {
  it('offers Update now with one button when no job runs', async () => {
    const server = fakeServer();
    open();
    expect(await screen.findByText('actr v0.6.0 is available')).toBeInTheDocument();
    expect(screen.getByText('This computer runs v0.5.0. Updating restarts the daemon.')).toBeInTheDocument();
    expect(screen.getByText('The daemon restarts. No job is running.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Update when jobs finish' })).not.toBeInTheDocument();
    const link = screen.getByRole('link', { name: "What's new" });
    expect(link).toHaveAttribute('rel', 'noreferrer');
    expect(link).toHaveAttribute('target', '_blank');

    // A job can have started since the last count, so no confirmation means: never interrupt.
    await userEvent.click(screen.getByRole('button', { name: 'Update now' }));
    expect(await screen.findByText('Starts in a moment. New jobs wait.')).toBeInTheDocument();
    expect(server.calls).toContain('POST /api/update/install {"when":"idle"}');
    await waitFor(() => expect(screen.getByRole('status')).toHaveFocus());
  });

  it('asks before Update now interrupts jobs', async () => {
    const server = fakeServer({ jobs_running: 3 });
    server.activeJobs = 3;
    open();
    expect(await screen.findByText('3 jobs are running')).toBeInTheDocument();
    expect(screen.getByText('Update when jobs finish: new jobs wait until then.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Update now' }));
    expect(screen.getByRole('dialog', { name: 'Update now?' })).toBeInTheDocument();
    expect(screen.getByText('3 running jobs will be interrupted.')).toBeInTheDocument();
    expect(screen.getByText('The daemon and this dashboard restart.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(server.calls.some((c) => c.startsWith('POST /api/update/install'))).toBe(false);

    await userEvent.click(screen.getByRole('button', { name: 'Update when jobs finish' }));
    expect(await screen.findByText('Update to v0.6.0 is waiting')).toBeInTheDocument();
    expect(screen.getByText('Starts when 3 running jobs finish. New jobs wait.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel update' }));
    expect(await screen.findByText('3 jobs are running')).toBeInTheDocument();
    expect(server.calls).toContain('DELETE /api/update/install');
  });

  it('shows the server sentence after a failure and retries without interrupting jobs', async () => {
    const server = fakeServer({ state: 'failed', error: 'The download failed or was damaged. Nothing was changed.' });
    open();
    expect(await screen.findByText(server.update.error)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(server.calls).toContain('POST /api/update/install {"when":"idle"}');
  });

  it('says inside Settings that the update could not start', async () => {
    const server = fakeServer();
    server.installCode = 409;
    open();
    await userEvent.click(await screen.findByRole('button', { name: 'Update now' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not start the update. nope');
  });

  it('shows the running update after Update now is confirmed', async () => {
    const server = fakeServer({ jobs_running: 1 });
    server.activeJobs = 1;
    open();
    await userEvent.click(await screen.findByRole('button', { name: 'Update now' }));
    await userEvent.click(within(screen.getByRole('dialog', { name: 'Update now?' })).getByRole('button', { name: 'Update now' }));
    expect(await screen.findByText('Updating to v0.6.0')).toBeInTheDocument();
    expect(screen.getByText('The dashboard comes back by itself.')).toBeInTheDocument();
    expect(server.calls).toContain('POST /api/update/install {"when":"now"}');
  });

  it('checks again when up to date and says when that fails', async () => {
    const server = fakeServer({ latest: '0.5.0', available: false });
    server.checkCode = 502;
    open();
    expect(await screen.findByText('actr v0.5.0 is up to date')).toBeInTheDocument();
    expect(screen.getByText(/^Checked \d+s ago\.$/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Check now' }));
    expect(await screen.findByText('Could not look for a new version.')).toBeInTheDocument();
  });

  it('has no buttons for a development build', async () => {
    fakeServer({ blocked: 'development', current: 'dev', available: false });
    open();
    expect(await screen.findByText('This is a development build.')).toBeInTheDocument();
    expect(screen.getByText('It does not update itself.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Check now|Update/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
  });

  it.each([['not_writable'], ['unsupported']] as const)('gives the command when %s', async (blocked) => {
    fakeServer({ blocked, command: 'brew upgrade --cask actr' });
    open();
    expect(await screen.findByText('Update it by hand on that computer.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy command brew upgrade --cask actr' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Update now' })).not.toBeInTheDocument();
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('saves the policy at once and brings the old value back on an error', async () => {
    const server = fakeServer();
    open();
    const select = await screen.findByRole('combobox', { name: 'Install updates' });
    await userEvent.selectOptions(select, 'nightly');
    expect(server.calls).toContain('PUT /api/update/policy {"policy":"nightly"}');
    server.policyCode = 500;
    await userEvent.selectOptions(select, 'idle');
    await waitFor(() => expect(select).toHaveValue('nightly'));
  });

  it('says that a daemon in a terminal must be restarted there', async () => {
    fakeServer({ restart_by_hand: true });
    open();
    expect(await screen.findByText('The daemon runs in a terminal and still has the old version. Restart it there.')).toBeInTheDocument();
  });

  it('keeps the rest of Settings when the endpoint fails, and tries again', async () => {
    const server = fakeServer();
    server.updateCode = 503;
    open();
    expect(await screen.findByText('Not available right now.')).toBeInTheDocument();
    server.updateCode = 200;
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('actr v0.6.0 is available')).toBeInTheDocument();
  });
});

describe('update marks outside the section', () => {
  it('links to Updates from the Daemon section', async () => {
    fakeServer();
    open('daemon');
    expect(await screen.findByText('v0.6.0 is available.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Updates' }));
    expect(await screen.findByText('actr v0.6.0 is available')).toBeInTheDocument();
  });

  it('marks the Settings button in the sidebar', async () => {
    fakeServer();
    render(<AppProvider><AppShell><span /></AppShell></AppProvider>);
    expect(await screen.findByRole('button', { name: /Settings.*update available/ })).toBeInTheDocument();
  });

  it('marks the Settings button on the phone', async () => {
    fakeServer();
    vi.stubGlobal('innerWidth', 390);
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }));
    render(<AppProvider><AppShell><span /></AppShell></AppProvider>);
    await waitFor(() => expect(screen.getByRole('button', { name: 'Settings' })).toHaveAccessibleDescription('update available'));
  });

  it('shows the waiting note on the dashboard with Cancel update', async () => {
    const server = fakeServer({ state: 'waiting', jobs_running: 3 });
    render(<AppProvider><DashboardView status={null} runs={[]} runners={[]} onSelectRun={() => {}} /></AppProvider>);
    expect(await screen.findByText('Update to v0.6.0 is waiting')).toBeInTheDocument();
    expect(screen.getByText('It starts when 3 running jobs finish. New jobs wait.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel update' }));
    await waitFor(() => expect(screen.queryByText('Update to v0.6.0 is waiting')).not.toBeInTheDocument());
    expect(server.calls).toContain('DELETE /api/update/install');
  });
});
