import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, it, vi } from 'vitest';
import { NewKeyDialog } from '@/components/settings/KeyDialogs';
import { AppProvider } from './AppContext';

afterEach(() => vi.unstubAllGlobals());

it('treats an answer that breaks off as no answer and reloads the keys', async () => {
  vi.stubGlobal('fetch', vi.fn(async (url: string) =>
    new Response(url === '/api/keys' ? '{"name":"ci","ke' : '[]', { status: url === '/api/keys' ? 201 : 200 })));
  const onChanged = vi.fn();
  const user = userEvent.setup();
  render(<AppProvider><NewKeyDialog onClose={() => {}} onChanged={onChanged} /></AppProvider>);
  await user.type(screen.getByLabelText('Name *'), 'ci');
  await user.click(screen.getByRole('button', { name: 'Create key' }));
  expect(await screen.findByText('No answer. Check the list before you try again.')).toBeInTheDocument();
  await waitFor(() => expect(onChanged).toHaveBeenCalled());
});
