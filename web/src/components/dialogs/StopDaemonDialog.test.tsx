import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { StopDaemonDialog, shouldConfirmStop } from './StopDaemonDialog';

function jsonRes(body: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  );
}

describe('shouldConfirmStop', () => {
  it('returns false for 0 or negative active jobs and true for 1 or more', () => {
    expect(shouldConfirmStop(0)).toBe(false);
    expect(shouldConfirmStop(-1)).toBe(false);
    expect(shouldConfirmStop(1)).toBe(true);
    expect(shouldConfirmStop(3)).toBe(true);
  });
});

describe('StopDaemonDialog copy and initial focus', () => {
  afterEach(() => { vi.restoreAllMocks(); });

  it('shows singular and plural running job text and focuses Cancel first', async () => {
    const { rerender } = render(<StopDaemonDialog open onOpenChange={vi.fn()} activeJobs={1} />);
    expect(screen.getByText('Stop the daemon?')).toBeInTheDocument();
    expect(screen.getByText('1 running job will be interrupted.')).toBeInTheDocument();
    expect(screen.getByText('Live log streams will disconnect.')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus());

    rerender(<StopDaemonDialog open onOpenChange={vi.fn()} activeJobs={3} />);
    expect(screen.getByText('3 running jobs will be interrupted.')).toBeInTheDocument();
  });
});

describe('StopDaemonDialog Stopping polling', () => {
  afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers(); });

  it('shows Stopping state with disabled buttons while polling /api/service until stopped', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const onOpenChange = vi.fn();
    const onStopSuccess = vi.fn();
    let servicePolls = 0;

    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url === '/api/service/stop' && init?.method === 'POST') return jsonRes({ status: 'stopped' });
      if (url === '/api/service') {
        servicePolls += 1;
        return jsonRes({ status: servicePolls >= 2 ? 'installed/stopped' : 'running' });
      }
      return jsonRes({});
    }));

    render(<StopDaemonDialog open onOpenChange={onOpenChange} activeJobs={2} onStopSuccess={onStopSuccess} pollIntervalMs={1000} />);
    await user.click(screen.getByRole('button', { name: 'Stop daemon' }));

    expect(await screen.findByText('Stopping')).toBeInTheDocument();
    expect(screen.getByText('This can take up to 30 seconds.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Stop daemon|Stopping/ })).toBeDisabled();

    await act(async () => { await vi.advanceTimersByTimeAsync(1100); });
    await waitFor(() => expect(onStopSuccess).toHaveBeenCalledTimes(1));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe('StopDaemonDialog error handling', () => {
  afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers(); });

  it('shows inline error inside dialog if stop command fails', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => {
      if (url === '/api/service/stop') return jsonRes({ error: 'service stop failed' }, 500);
      return jsonRes({ status: 'running' });
    }));

    render(<StopDaemonDialog open onOpenChange={onOpenChange} activeJobs={2} />);
    await user.click(screen.getByRole('button', { name: 'Stop daemon' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('service stop failed');
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
    expect(screen.getByRole('button', { name: 'Cancel' })).not.toBeDisabled();
    expect(screen.getByRole('button', { name: 'Stop daemon' })).not.toBeDisabled();
  });

  it('shows inline timeout error when daemon remains running after timeout', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url === '/api/service/stop' && init?.method === 'POST') return jsonRes({ status: 'stopped' });
      return jsonRes({ status: 'running' });
    }));

    render(<StopDaemonDialog open onOpenChange={vi.fn()} activeJobs={2} pollIntervalMs={50} timeoutMs={80} />);
    await user.click(screen.getByRole('button', { name: 'Stop daemon' }));
    await act(async () => { await vi.advanceTimersByTimeAsync(120); });

    expect(await screen.findByRole('alert')).toHaveTextContent('Could not stop daemon.');
    expect(screen.getByRole('button', { name: 'Stop daemon' })).not.toBeDisabled();
  });
});

describe('StopDaemonDialog phone drawer', () => {
  it('uses a drawer and focuses Cancel', async () => {
    render(<StopDaemonDialog open isPhone onOpenChange={vi.fn()} activeJobs={2} />);
    expect(screen.getByRole('dialog')).toHaveAttribute('data-form', 'drawer');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus());
  });
});
