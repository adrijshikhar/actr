import * as React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SettingsSection } from '@/context/AppContext';
import type { RunnerInfo, RunRecord, ServiceStatusResponse, StatusResponse } from '@/lib/api';
import { SettingsDialog, type SettingsDialogProps } from './SettingsDialog';

const BASE_STATUS: StatusResponse = {
  version: 'v0.5.0',
  daemon_connected: true,
  active_jobs: 2,
  total_runners: 4,
  host_cpu: 20,
  host_mem_used: 1024,
  host_mem_total: 4096,
  uptime_seconds: 3600,
};

const BASE_RUNNERS: RunnerInfo[] = [
  { repo: 'a/b', name: 'r1', labels: ['self-hosted'], max_concurrency: 2, active_slots: 1, status: 'busy' },
  { repo: 'a/b', name: 'r2', labels: ['self-hosted'], max_concurrency: 2, active_slots: 0, status: 'idle' },
];

function renderSettings(overrides: Partial<SettingsDialogProps> = {}) {
  const props: SettingsDialogProps = {
    settingsSection: 'general',
    closeSettings: vi.fn(),
    openSettings: vi.fn(),
    theme: 'system',
    setTheme: vi.fn(),
    logTimes: 'utc',
    setLogTimes: vi.fn(),
    serviceStatus: { status: 'running' },
    status: BASE_STATUS,
    runners: BASE_RUNNERS,
    runs: [] as RunRecord[],
    handleStartDaemon: vi.fn().mockResolvedValue(undefined),
    handleStopDaemon: vi.fn().mockResolvedValue(undefined),
    serviceActionPending: false,
    isPhone: false,
    pushToast: vi.fn(),
    setStopModalOpen: vi.fn(),
    setActiveTab: vi.fn(),
    ...overrides,
  };
  return { ...render(<SettingsDialog {...props} />), props };
}

function StatefulSettings({ initialSection = 'general' as SettingsSection, isPhone = false }) {
  const [section, setSection] = React.useState<SettingsSection | null>(initialSection);
  return (
    <SettingsDialog
      settingsSection={section}
      openSettings={(next = 'general') => setSection(next)}
      closeSettings={() => setSection(null)}
      theme="system"
      setTheme={vi.fn()}
      logTimes="utc"
      setLogTimes={vi.fn()}
      serviceStatus={{ status: 'running' }}
      status={BASE_STATUS}
      runners={BASE_RUNNERS}
      runs={[]}
      handleStartDaemon={vi.fn().mockResolvedValue(undefined)}
      handleStopDaemon={vi.fn().mockResolvedValue(undefined)}
      serviceActionPending={false}
      isPhone={isPhone}
      pushToast={vi.fn()}
      setStopModalOpen={vi.fn()}
      setActiveTab={vi.fn()}
    />
  );
}

describe('SettingsDialog navigation and Rule 4 exclusions', () => {
  beforeEach(() => { localStorage.clear(); });
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

  it('switches sections on desktop', async () => {
    const user = userEvent.setup();
    render(<StatefulSettings />);
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['General', 'Servers', 'Daemon', 'Updates', 'Storage', 'Access keys', 'Shortcuts', 'Help']);
    await user.click(screen.getByRole('tab', { name: 'Daemon' }));
    expect(screen.getByText('Connected to')).toBeInTheDocument();
    expect(screen.getByText('GitHub')).toBeInTheDocument();
    expect(screen.getByText('1 repository')).toBeInTheDocument();
    expect(screen.queryByText(/is available/)).not.toBeInTheDocument();
    expect(screen.queryByText('Daemon socket')).not.toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Shortcuts' }));
    expect(screen.getByText('On Windows and Linux, use Ctrl for the first key.')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Help' }));
    expect(screen.getByRole('link', { name: 'Documentation' })).toBeInTheDocument();
  });

  it('hides Shortcuts tab on phone and renders top horizontal tab strip', async () => {
    const user = userEvent.setup();
    render(<StatefulSettings isPhone />);
    expect(screen.getByRole('tablist', { name: 'Settings sections' })).toBeInTheDocument();
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['General', 'Servers', 'Daemon', 'Updates', 'Storage', 'Access keys', 'Help']);
    screen.getByRole('tab', { name: 'General' }).focus();
    await user.keyboard('{ArrowRight}');
    await waitFor(() => expect(screen.getByRole('tab', { name: 'Servers' })).toHaveFocus());
    await user.keyboard('{ArrowRight}');
    await waitFor(() => expect(screen.getByRole('tab', { name: 'Daemon' })).toHaveFocus());
    expect(screen.getByText('This dashboard')).toBeInTheDocument();
  });

  it('marks Updates when a new version is there', () => {
    renderSettings({ updateAvailable: true });
    expect(screen.getByRole('tab', { name: /^Updates, update available/i })).toBeInTheDocument();
  });

  it('applies theme and log times immediately', async () => {
    const user = userEvent.setup();
    const { props } = renderSettings();
    await user.click(screen.getByRole('radio', { name: 'Light' }));
    expect(props.setTheme).toHaveBeenCalledWith('light');
    await user.click(screen.getByRole('radio', { name: 'Local' }));
    expect(props.setLogTimes).toHaveBeenCalledWith('local');
  });
});

describe('SettingsDialog fail alert toggle permissions', () => {
  beforeEach(() => { localStorage.clear(); });
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

  it('requests permission only when turned on and persists granted state', async () => {
    const user = userEvent.setup();
    const requestPermission = vi.fn().mockResolvedValue('granted');
    vi.stubGlobal('Notification', { permission: 'default', requestPermission });
    renderSettings();
    const toggle = screen.getByRole('switch', { name: 'Alert me when a run fails' });
    expect(toggle).toHaveAttribute('aria-checked', 'false');
    expect(requestPermission).not.toHaveBeenCalled();
    await user.click(toggle);
    await waitFor(() => expect(toggle).toHaveAttribute('aria-checked', 'true'));
    expect(requestPermission).toHaveBeenCalledTimes(1);
    expect(localStorage.getItem('actr.failAlerts')).toBe('true');
    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-checked', 'false');
    expect(requestPermission).toHaveBeenCalledTimes(1);
  });

  it('keeps switch off and shows warning when permission is denied', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('Notification', { permission: 'default', requestPermission: vi.fn().mockResolvedValue('denied') });
    renderSettings();
    const toggle = screen.getByRole('switch', { name: 'Alert me when a run fails' });
    await user.click(toggle);
    expect(await screen.findByText('Blocked in the browser settings.')).toBeInTheDocument();
    expect(toggle).toHaveAttribute('aria-checked', 'false');
  });

  it('handles missing Notification API without throwing', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('Notification', undefined);
    renderSettings();
    const toggle = screen.getByRole('switch', { name: 'Alert me when a run fails' });
    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-checked', 'false');
    expect(screen.getByText('Notifications are unavailable in this browser.')).toBeInTheDocument();
  });

  it('General shows This browser only when logged in, and Log out posts /api/logout', async () => {
    const user = userEvent.setup();
    const { unmount } = renderSettings();
    expect(screen.queryByText('This browser')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Log out' })).not.toBeInTheDocument();
    unmount();

    const reload = vi.fn();
    vi.stubGlobal('location', { ...window.location, reload });
    const fetchMock = vi.fn(() => Promise.resolve(new Response(JSON.stringify({ ok: true }), { status: 200 })));
    vi.stubGlobal('fetch', fetchMock);
    localStorage.setItem('actr.session', 'proof-1');

    renderSettings();
    expect(screen.getByText('This browser')).toBeInTheDocument();
    expect(screen.getByText('Logged in for up to 30 days.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Log out' }));

    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
    expect(fetchMock).toHaveBeenCalledWith('/api/logout', expect.objectContaining({ method: 'POST' }));
    expect(localStorage.getItem('actr.session')).toBeNull();
  });
});

describe('SettingsDialog Daemon display states', () => {
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

  it('renders running, stopped, and not installed states', () => {
    const { rerender } = renderSettings({ settingsSection: 'daemon', serviceStatus: { status: 'running' } });
    expect(screen.getByText('Running')).toBeInTheDocument();
    expect(screen.getByText('2 jobs running on 1 of 2 runners')).toBeInTheDocument();

    rerender(<SettingsDialog settingsSection="daemon" serviceStatus={{ status: 'installed/stopped' }} status={{ ...BASE_STATUS, daemon_connected: false, active_jobs: 0 }} runners={BASE_RUNNERS} runs={[]} />);
    expect(screen.getByText('Stopped')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Start daemon' })).toBeInTheDocument();

    rerender(<SettingsDialog settingsSection="daemon" serviceStatus={{ status: 'not installed' }} status={{ ...BASE_STATUS, daemon_connected: false, active_jobs: 0 }} runners={BASE_RUNNERS} runs={[]} />);
    expect(screen.getByRole('button', { name: 'Copy command actr service install' })).toBeInTheDocument();
  });

  it('renders terminal and stopping states', () => {
    const { rerender } = renderSettings({ settingsSection: 'daemon', serviceStatus: { status: 'stopped' }, status: BASE_STATUS });
    expect(screen.getByText('Stop it there with Ctrl C.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Stop daemon' })).not.toBeInTheDocument();

    rerender(<SettingsDialog settingsSection="daemon" serviceStatus={{ status: 'running' }} status={BASE_STATUS} runners={BASE_RUNNERS} runs={[]} serviceActionPending />);
    expect(screen.getByText('Stopping')).toBeInTheDocument();
    expect(screen.getByText('This can take up to 30 seconds.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Restart' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Stop daemon' })).toBeDisabled();
  });
});

describe('SettingsDialog Daemon actions', () => {
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

  it('opens stop modal when Stop daemon is clicked with active jobs', async () => {
    const user = userEvent.setup();
    const setStopModalOpen = vi.fn();
    renderSettings({ settingsSection: 'daemon', setStopModalOpen });
    await user.click(screen.getByRole('button', { name: 'Stop daemon' }));
    expect(setStopModalOpen).toHaveBeenCalledWith(true);
  });

  it('confirms Restart when active jobs > 0 and focuses Cancel first', async () => {
    const user = userEvent.setup();
    renderSettings({ settingsSection: 'daemon' });
    await user.click(screen.getByRole('button', { name: 'Restart' }));
    expect(await screen.findByText('Restart the daemon?')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus());
  });

  it('restarts directly when active jobs is 0 via stop -> service poll -> start -> check', async () => {
    const user = userEvent.setup();
    const pushToast = vi.fn();
    const calls: string[] = [];
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      calls.push(`${init?.method ?? 'GET'} ${url}`);
      const svcCount = calls.filter((c) => c === 'GET /api/service').length;
      const body: ServiceStatusResponse = url === '/api/service' && svcCount === 1 ? { status: 'stopped' } : { status: 'running' };
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
    }));

    renderSettings({ settingsSection: 'daemon', status: { ...BASE_STATUS, active_jobs: 0 }, pushToast });
    await user.click(screen.getByRole('button', { name: 'Restart' }));
    await waitFor(() => expect(pushToast).toHaveBeenCalledWith(expect.objectContaining({ kind: 'success', title: 'Daemon restarted' })));
    expect(calls).toEqual(['POST /api/service/stop', 'GET /api/service', 'POST /api/service/start', 'GET /api/service']);
  });

  it('shows Did not start error line with Try again when start fails', async () => {
    const user = userEvent.setup();
    renderSettings({
      settingsSection: 'daemon',
      serviceStatus: { status: 'stopped' },
      status: { ...BASE_STATUS, daemon_connected: false, active_jobs: 0 },
      handleStartDaemon: vi.fn().mockResolvedValue({
        title: 'The start command failed',
        description: 'The cause is in ~/.actr/web.log',
      }),
    });
    await user.click(screen.getByRole('button', { name: 'Start daemon' }));
    expect(await screen.findByText('The start command failed. The cause is in ~/.actr/web.log')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});

describe('SettingsDialog Daemon log, GitHub and failures', () => {
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });
  const stopped = { serviceStatus: { status: 'stopped' }, status: { ...BASE_STATUS, daemon_connected: false, active_jobs: 0 } };

  it('opens the daemon log and keeps Settings open', async () => {
    const user = userEvent.setup();
    const openDaemonLog = vi.fn();
    const { props } = renderSettings({ settingsSection: 'daemon', openDaemonLog });
    expect(screen.getByText('What the daemon writes, without the output of jobs.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'View log' }));
    expect(openDaemonLog).toHaveBeenCalledTimes(1);
    expect(props.closeSettings).not.toHaveBeenCalled();
  });

  it('opens Runners from the GitHub row, and has no link when stopped', async () => {
    const user = userEvent.setup();
    const { props, unmount } = renderSettings({ settingsSection: 'daemon' });
    await user.click(screen.getByRole('button', { name: 'Runners' }));
    expect(props.setActiveTab).toHaveBeenCalledWith('runners');
    expect(props.closeSettings).toHaveBeenCalled();
    unmount();
    renderSettings({ settingsSection: 'daemon', ...stopped });
    expect(screen.getByText('Not connected')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Runners' })).not.toBeInTheDocument();
  });

  it('puts the red note in place of the log row when the daemon stops right after start', async () => {
    const user = userEvent.setup();
    const openDaemonLog = vi.fn();
    renderSettings({
      settingsSection: 'daemon', ...stopped, openDaemonLog,
      handleStartDaemon: vi.fn().mockResolvedValue({ title: 'It started and then stopped', description: 'The daemon log shows the cause.' }),
    });
    await user.click(screen.getByRole('button', { name: 'Start daemon' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('It started and then stopped. The daemon log shows the cause.');
    expect(screen.queryByText('What the daemon writes, without the output of jobs.')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'View log' }));
    expect(openDaemonLog).toHaveBeenCalledTimes(1);
  });

  it('has no View log when the start command itself failed', async () => {
    const user = userEvent.setup();
    renderSettings({
      settingsSection: 'daemon', ...stopped,
      handleStartDaemon: vi.fn().mockResolvedValue({ title: 'The start command failed', description: 'The cause is in ~/.actr/web.log' }),
    });
    await user.click(screen.getByRole('button', { name: 'Start daemon' }));
    await screen.findByRole('alert');
    expect(screen.queryByRole('button', { name: 'View log' })).not.toBeInTheDocument();
  });
});

describe('SettingsDialog layers and focus', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it.each([false, true])('Esc closes only the Restart confirmation, then Settings (phone %s)', async (isPhone) => {
    const user = userEvent.setup();
    function Opener() {
      const [open, setOpen] = React.useState(false);
      return (
        <>
          <button type="button" onClick={() => setOpen(true)}>Open settings</button>
          <SettingsDialog settingsSection={open ? 'daemon' : null} closeSettings={() => setOpen(false)}
            serviceStatus={{ status: 'running' }} status={BASE_STATUS} runners={BASE_RUNNERS} runs={[]} isPhone={isPhone} />
        </>
      );
    }
    render(<Opener />);
    await user.click(screen.getByRole('button', { name: 'Open settings' }));
    expect(screen.getByRole('tab', { name: 'Daemon' })).toHaveFocus();
    await user.click(screen.getByRole('button', { name: 'Restart' }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus());
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Restart' })).toHaveFocus());
    expect(screen.queryByText('Restart the daemon?')).not.toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Open settings' })).toHaveFocus());
  });
});
