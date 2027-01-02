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

    const fetchMock = vi.fn(() => {
      if (mode === 'wrong_key') return jsonRes({ error: 'wrong key', code: 'wrong_key' }, 401);
      if (mode === 'network') return Promise.reject(new TypeError('Failed to fetch'));
      return jsonRes({ proof: 'session-proof', role: 'admin' });
    });
    vi.stubGlobal('fetch', fetchMock);

    render(<LoginPage onDone={onDone} />);

    expect(screen.getByRole('heading', { name: 'Log in to actr' })).toBeInTheDocument();
    const input = screen.getByLabelText('Access key') as HTMLInputElement;
    expect(input).toHaveFocus();
    expect(input).toHaveAttribute('type', 'password');
    expect(input).toHaveAttribute('autocomplete', 'current-password');
    expect(screen.getByText(/Lost it\? Run/)).toBeInTheDocument();
    expect(screen.getByText('actr keys rotate main')).toBeInTheDocument();
    expect(screen.getByRole('heading').nextElementSibling).toHaveTextContent(window.location.host);

    await user.click(screen.getByRole('button', { name: 'Log in' }));
    expect(fetchMock).not.toHaveBeenCalled();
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
