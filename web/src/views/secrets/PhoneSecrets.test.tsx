import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@/components/ui/tooltip';
import { AppProvider } from '@/context/AppContext';
import { SecretsView } from '../SecretsView';

function stubPhone() {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: true, media: query, addEventListener() {}, removeEventListener() {},
  }));
  vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) =>
    Promise.resolve(Response.json(
      url === '/api/secrets' ? [{ key: 'NPM_TOKEN', provider: 'keychain' }]
        : url.startsWith('/api/runs') ? { runs: [], total: 0 } : []
    ))
  ));
}

describe('SecretsView on the phone', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('lists rows without a table and opens the drawers', async () => {
    stubPhone();
    const user = userEvent.setup();
    render(<AppProvider><TooltipProvider><SecretsView /></TooltipProvider></AppProvider>);

    expect(await screen.findByText('NPM_TOKEN')).toBeInTheDocument();
    expect(screen.getByText('macOS Keychain')).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Delete NPM_TOKEN' }));
    expect(screen.getByRole('dialog', { name: 'Delete secret' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus();
    await user.keyboard('{Escape}');

    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    expect(screen.getByRole('dialog', { name: 'Add secret' })).toBeInTheDocument();
    expect(screen.getByLabelText(/Key name/)).toHaveAttribute('placeholder', 'For example API_KEY');
    expect(screen.getByLabelText(/Key name/)).toHaveFocus();
  });
});
