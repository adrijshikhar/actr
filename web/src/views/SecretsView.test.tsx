import * as React from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AppShell } from '@/components/shell/AppShell';
import { TooltipProvider } from '@/components/ui/tooltip';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { SecretsView } from './SecretsView';

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

function renderWithTooltip(ui: React.ReactElement) {
  return render(<TooltipProvider>{ui}</TooltipProvider>);
}

function SecretsTabHarness() {
  const { setActiveTab } = useAppContext();
  React.useEffect(() => { setActiveTab('secrets'); }, [setActiveTab]);
  return <SecretsView />;
}

describe('SecretsView list and layout', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('shows singular count, Key and Stored in columns, and no scope/date columns', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      jsonRes([{ key: 'NPM_TOKEN', provider: 'keychain', scope: 'global', updatedAt: '2026-01-01T00:00:00Z' }])
    ));
    renderWithTooltip(<SecretsView />);
    expect(await screen.findByText('1 secret')).toBeInTheDocument();
    expect(screen.getByText('NPM_TOKEN')).toBeInTheDocument();
    expect(screen.getByText('macOS Keychain')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete NPM_TOKEN' })).toBeInTheDocument();
    expect(screen.queryByText('Scope')).not.toBeInTheDocument();
    expect(screen.queryByText('Updated')).not.toBeInTheDocument();
  });

  it('hides secret data and actions when access is unauthorized', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonRes({ error: 'unauthorized' }, 401)));
    render(<AppProvider><TooltipProvider><SecretsView secrets={[{ key: 'STALE', provider: 'keychain' }]} /></TooltipProvider></AppProvider>);
    await waitFor(() => expect(screen.queryByText('STALE')).not.toBeInTheDocument());
    expect(screen.getByText('--')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add secret' })).not.toBeInTheDocument();
    expect(screen.queryByText('No secrets stored')).not.toBeInTheDocument();
  });

  it('shows EmptyState when zero secrets exist', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonRes([])));
    renderWithTooltip(<SecretsView />);
    expect(await screen.findByText('0 secrets')).toBeInTheDocument();
    expect(screen.getByText('No secrets stored')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Add secret' }).length).toBeGreaterThanOrEqual(1);
  });
});

describe('SecretsView while the count is unknown', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  it('shows -- and a skeleton while loading, never 0 secrets', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})));
    renderWithTooltip(<SecretsView />);
    expect(screen.getByRole('heading', { name: '--' })).toBeInTheDocument();
    expect(screen.getByLabelText('Loading secrets')).toHaveAttribute('aria-busy', 'true');
    expect(screen.queryByText('0 secrets')).not.toBeInTheDocument();
    expect(screen.queryByText('No secrets stored')).not.toBeInTheDocument();
  });

  it('shows -- and no endless skeleton after an error, also after Dismiss', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn(() => jsonRes({ error: 'vault locked' }, 500)));
    renderWithTooltip(<SecretsView />);
    expect(await screen.findByRole('alert')).toHaveTextContent('vault locked');
    await user.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(screen.getAllByText('--').length).toBeGreaterThan(0);
    expect(screen.queryByLabelText('Loading secrets')).not.toBeInTheDocument();
    expect(screen.queryByText('No secrets stored')).not.toBeInTheDocument();
    expect(screen.queryByText('0 secrets')).not.toBeInTheDocument();
  });
});

describe('SecretsView key validation and Replace secret', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('keeps Save disabled until both fields are filled', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => jsonRes([])));
    renderWithTooltip(<SecretsView />);
    await screen.findByText('0 secrets');
    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);

    const save = screen.getByRole('button', { name: 'Save secret' });
    expect(save).toBeDisabled();
    await user.type(screen.getByLabelText(/Key name/), 'API_KEY');
    expect(save).toBeDisabled();
    await user.type(screen.getByLabelText(/Secret value/), 'v');
    expect(save).toBeEnabled();
  });

  it('rejects spaces and equals signs in key name on blur and submit', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn().mockResolvedValue(jsonRes([]));
    vi.stubGlobal('fetch', fetchMock);
    renderWithTooltip(<SecretsView />);
    await screen.findByText('0 secrets');
    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);

    const keyInput = screen.getByLabelText(/Key name/);
    expect(keyInput).toHaveFocus();
    await user.type(keyInput, 'BAD KEY');
    await user.tab();
    expect(screen.getByText('No spaces and no equals sign.')).toHaveAttribute('id', expect.stringContaining('-error'));

    await user.clear(keyInput);
    await user.type(keyInput, 'A=B');
    await user.type(screen.getByLabelText(/Secret value/), 'val');
    await user.click(screen.getByRole('button', { name: 'Save secret' }));
    expect(screen.getByText('No spaces and no equals sign.')).toHaveAttribute('id', expect.stringContaining('-error'));
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('shows Replace secret warning and button label when trimmed key exists', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonRes([{ key: 'GITHUB_TOKEN', provider: 'keychain' }])));
    renderWithTooltip(<SecretsView />);
    await screen.findByText('1 secret');
    await user.click(screen.getByRole('button', { name: 'Add secret' }));

    await user.type(screen.getByLabelText(/Key name/), ' GITHUB_TOKEN ');
    expect(screen.getByText('This name exists. Saving replaces its value.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Replace secret' })).toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Replace secret' })).toBeInTheDocument();
  });

  it('waits for a fresh list and asks for confirmation before replacing a newly discovered key', async () => {
    const user = userEvent.setup();
    let finishList!: (response: Response) => void;
    const pendingList = new Promise<Response>((resolve) => { finishList = resolve; });
    const existingKey = [{ key: 'GITHUB_TOKEN', provider: 'keychain' }];
    const fetchMock = vi.fn().mockResolvedValueOnce(await jsonRes([])).mockReturnValueOnce(pendingList);
    const save = vi.fn(() => jsonRes({ status: 'saved', key: 'GITHUB_TOKEN' }, 201));
    fetchMock.mockImplementation((_url: string, init?: RequestInit) =>
      init?.method === 'POST' ? save() : jsonRes(existingKey)
    );
    vi.stubGlobal('fetch', fetchMock);
    renderWithTooltip(<SecretsView />);
    await screen.findByText('No secrets stored');
    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);

    const keyInput = screen.getByLabelText(/Key name/);
    await user.type(keyInput, ' GITHUB_TOKEN ');
    await user.type(screen.getByLabelText(/Secret value/), 'val');
    await user.click(screen.getByRole('button', { name: 'Save secret' }));
    expect(fetchMock).toHaveBeenLastCalledWith('/api/secrets', expect.not.objectContaining({ method: 'POST' }));
    expect(keyInput).toHaveAttribute('readonly');
    expect(save).not.toHaveBeenCalled();

    finishList(await jsonRes(existingKey));
    const replaceButton = await screen.findByRole('button', { name: 'Replace secret' });
    expect(screen.getByText('This name exists. Saving replaces its value.')).toBeInTheDocument();
    expect(save).not.toHaveBeenCalled();

    await user.click(replaceButton);
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(save).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls.slice(0, 4).map(([, init]) => init?.method ?? 'GET')).toEqual([
      'GET', 'GET', 'GET', 'POST',
    ]);
  });

  it('shows the list error inline and does not write the secret when the fresh list fails', async () => {
    const user = userEvent.setup();
    const save = vi.fn(() => jsonRes({ status: 'saved', key: 'SSH_KEY' }, 201));
    const fetchMock = vi.fn().mockResolvedValueOnce(await jsonRes([]));
    fetchMock.mockImplementation((_url: string, init?: RequestInit) =>
      init?.method === 'POST' ? save() : jsonRes({ error: 'failed to list secrets' }, 500)
    );
    vi.stubGlobal('fetch', fetchMock);
    renderWithTooltip(<SecretsView />);
    await screen.findByText('No secrets stored');
    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);
    await user.type(screen.getByLabelText(/Key name/), 'SSH_KEY');
    await user.type(screen.getByLabelText(/Secret value/), 'val');
    await user.click(screen.getByRole('button', { name: 'Save secret' }));

    const dialog = within(screen.getByRole('dialog', { name: 'Add secret' }));
    expect(await dialog.findByRole('alert')).toHaveTextContent('failed to list secrets');
    expect(screen.getByRole('button', { name: 'Save secret' })).toBeEnabled();
    expect(save).not.toHaveBeenCalled();
  });
});

describe('SecretsView multi-line secret submission', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('preserves newlines in multi-line secret value without trimming', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url === '/api/secrets' && init?.method === 'POST') return jsonRes({ status: 'saved', key: 'SSH_KEY' }, 201);
      return jsonRes([]);
    });
    vi.stubGlobal('fetch', fetchMock);
    renderWithTooltip(<SecretsView />);
    await screen.findByText('0 secrets');
    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);

    await user.type(screen.getByLabelText(/Key name/), '  SSH_KEY  ');
    await user.type(screen.getByLabelText(/Secret value/), 'line1\n  line2  \n');
    await user.click(screen.getByRole('button', { name: 'Save secret' }));

    await waitFor(() => {
      const postCall = fetchMock.mock.calls.find((c) => c[1]?.method === 'POST');
      const body = JSON.parse(String(postCall?.[1]?.body));
      expect(body.key).toBe('SSH_KEY');
      expect(body.value).toBe('line1\n  line2  \n');
    });
  });

  it('shows inline error inside Add secret dialog when save fails', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url === '/api/secrets' && init?.method === 'POST') return jsonRes({ error: 'vault locked' }, 500);
      return jsonRes([]);
    }));
    renderWithTooltip(<SecretsView />);
    await screen.findByText('0 secrets');
    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);
    await user.type(screen.getByLabelText(/Key name/), 'SSH_KEY');
    await user.type(screen.getByLabelText(/Secret value/), 'val');
    await user.click(screen.getByRole('button', { name: 'Save secret' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('vault locked');
  });
});

describe('SecretsView Delete dialog and AppShell integration', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('moves focus to Add secret after a delete', async () => {
    const user = userEvent.setup();
    let deleted = false;
    vi.stubGlobal('fetch', vi.fn().mockImplementation((_url: string, init?: RequestInit) => {
      if (init?.method === 'DELETE') { deleted = true; return jsonRes({ status: 'deleted', key: 'NPM_TOKEN' }); }
      return jsonRes(deleted ? [] : [{ key: 'NPM_TOKEN', provider: 'keychain' }]);
    }));
    renderWithTooltip(<SecretsView />);
    await user.click(await screen.findByRole('button', { name: 'Delete NPM_TOKEN' }));
    await user.click(screen.getByRole('button', { name: 'Delete secret' }));
    await screen.findByText('0 secrets');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getAllByRole('button', { name: 'Add secret' })[0]).toHaveFocus();
  });

  it('focuses Cancel first in Delete secret dialog and restores focus on Escape', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonRes([{ key: 'NPM_TOKEN', provider: 'keychain' }])));
    renderWithTooltip(<SecretsView />);
    const deleteBtn = await screen.findByRole('button', { name: 'Delete NPM_TOKEN' });
    await user.click(deleteBtn);
    expect(screen.getByText('It will be deleted for good. Runs that use it may fail.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(deleteBtn).toHaveFocus();
  });

  it('pushes success toast via AppContext and refreshes via the card Reload button', async () => {
    const user = userEvent.setup();
    let secretsCalls = 0;
    let saved = false;
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url === '/api/secrets' && init?.method === 'POST') { saved = true; return jsonRes({ status: 'saved', key: 'API_KEY' }, 201); }
      if (url === '/api/secrets') { secretsCalls += 1; return jsonRes(saved ? [{ key: 'API_KEY', provider: 'keychain' }] : []); }
      if (url.startsWith('/api/status')) return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0, total_runners: 1, host_cpu: 5, host_mem_used: 100, host_mem_total: 1000, uptime_seconds: 10 });
      if (url.startsWith('/api/runs')) return jsonRes({ runs: [], total: 0, limit: 25, offset: 0 });
      return jsonRes(url.startsWith('/api/runners') ? [] : { status: 'running' });
    }));

    render(<AppProvider><AppShell><SecretsTabHarness /></AppShell></AppProvider>);
    await screen.findByText('0 secrets');
    const callsBefore = secretsCalls;
    await user.click(screen.getByRole('button', { name: 'Reload' }));
    await waitFor(() => expect(secretsCalls).toBeGreaterThan(callsBefore));

    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);
    await user.type(screen.getByLabelText(/Key name/), 'API_KEY');
    await user.type(screen.getByLabelText(/Secret value/), 'secret-val');
    await user.click(screen.getByRole('button', { name: 'Save secret' }));
    expect(await screen.findByText('Secret API_KEY saved')).toBeInTheDocument();
  });
});

describe('SecretsView older answers', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  it('does not bring a deleted secret back from a late answer', async () => {
    const user = userEvent.setup();
    const old = [{ key: 'NPM_TOKEN', provider: 'keychain' }];
    let finishSlow!: (response: Response) => void;
    const slow = new Promise<Response>((resolve) => { finishSlow = resolve; });
    let lists = 0;
    let deleted = false;
    vi.stubGlobal('fetch', vi.fn((_url: string, init?: RequestInit) => {
      if (init?.method === 'DELETE') { deleted = true; return jsonRes({ status: 'deleted', key: 'NPM_TOKEN' }); }
      lists += 1;
      if (lists === 2) return slow;
      return jsonRes(deleted ? [] : old);
    }));
    const { rerender } = renderWithTooltip(<SecretsView />);
    await screen.findByText('1 secret');
    await user.click(screen.getByRole('button', { name: 'Reload' }));
    await user.click(screen.getByRole('button', { name: 'Delete NPM_TOKEN' }));
    await user.click(screen.getByRole('button', { name: 'Delete secret' }));
    await screen.findByText('0 secrets');

    finishSlow(await jsonRes(old));
    rerender(<TooltipProvider><SecretsView secrets={[...old]} /></TooltipProvider>);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.getByText('0 secrets')).toBeInTheDocument();
  });
});

describe('SecretsView and the role', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  const info = (role: string) => ({ name: 'box', own_name: false, runner_version: '', web_version: '0.6.0', role, unencrypted: false });

  function stubRole(answer: () => Promise<Response>) {
    const fetchMock = vi.fn((url: string) => {
      if (url === '/api/name') return answer();
      if (url === '/api/servers') return jsonRes({ servers: [] });
      if (url === '/api/secrets') return jsonRes([]);
      if (url.startsWith('/api/status')) return jsonRes({ version: 'v0.5.0', daemon_connected: true, active_jobs: 0 });
      if (url.startsWith('/api/runs')) return jsonRes({ runs: [], total: 0 });
      return jsonRes(url.startsWith('/api/runners') ? [] : { status: 'running' });
    });
    vi.stubGlobal('fetch', fetchMock);
    return () => fetchMock.mock.calls.filter(([url]) => url === '/api/secrets').length;
  }

  function Harness() {
    const { setActiveTab, servers } = useAppContext();
    React.useEffect(() => { setActiveTab('secrets'); }, [setActiveTab]);
    return (
      <>
        <button type="button" onClick={() => void servers.reload()}>ask again</button>
        <SecretsView />
      </>
    );
  }

  it('asks for no secrets and offers Try again when the role question failed', async () => {
    let up = false;
    const secretCalls = stubRole(() => (up ? jsonRes(info('admin')) : jsonRes({ error: 'boom' }, 500)));
    const user = userEvent.setup();
    renderWithTooltip(<AppProvider><Harness /></AppProvider>);
    const retry = await screen.findByRole('button', { name: 'Try again' });
    expect(secretCalls()).toBe(0);
    expect(screen.queryByRole('button', { name: 'Add secret' })).not.toBeInTheDocument();
    up = true;
    await user.click(retry);
    expect(await screen.findByText('0 secrets')).toBeInTheDocument();
  });

  it('keeps Add secret disabled while the role is unknown', () => {
    const secretCalls = stubRole(() => new Promise<Response>(() => {}));
    renderWithTooltip(<AppProvider><Harness /></AppProvider>);
    expect(screen.getAllByRole('button', { name: 'Add secret' })[0]).toBeDisabled();
    expect(secretCalls()).toBe(0);
  });

  it('closes the open dialog when the role turns out to be observer', async () => {
    let role = 'admin';
    stubRole(() => jsonRes(info(role)));
    const user = userEvent.setup();
    renderWithTooltip(<AppProvider><Harness /></AppProvider>);
    await screen.findByText('0 secrets');
    await user.click(screen.getAllByRole('button', { name: 'Add secret' })[0]);
    expect(screen.getByRole('dialog', { name: 'Add secret' })).toBeInTheDocument();
    role = 'observer';
    // The dialog hides the rest of the page from roles and pointer.
    fireEvent.click(screen.getByText('ask again'));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByText('Needs an admin key')).toBeInTheDocument();
  });
});
