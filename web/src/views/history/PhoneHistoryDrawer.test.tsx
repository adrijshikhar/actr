import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MotionGlobalConfig } from 'motion/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@/components/ui/tooltip';
import { PhoneHistory } from './PhoneHistory';
import { useHistoryFilters } from './useHistoryFilters';

// The real animated dialog: the shared setup replaces it with one that leaves at once.
vi.unmock('@animate-ui/react/primitives/radix-ui/dialog');
beforeEach(() => { MotionGlobalConfig.skipAnimations = false; });
afterEach(() => {
  MotionGlobalConfig.skipAnimations = true;
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function Harness() {
  const filters = useHistoryFilters(null);
  return <TooltipProvider><PhoneHistory {...filters} onSelectRun={() => {}} /></TooltipProvider>;
}

it('stays in the page while the filter drawer closes, and starts fresh at the next opening', async () => {
  vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve(Response.json({ runs: [], total: 0 }))));
  // Browsers never focus something inert; jsdom does.
  const { focus } = HTMLElement.prototype;
  vi.spyOn(HTMLElement.prototype, 'focus').mockImplementation(function (this: HTMLElement, options) {
    if (!this.closest('[inert]')) focus.call(this, options);
  });
  const user = userEvent.setup();
  render(<Harness />);
  const opener = screen.getByRole('button', { name: 'Filter runs' });

  await user.click(opener);
  const dialog = screen.getByRole('dialog', { name: 'Filter runs' });
  await user.click(within(dialog).getByRole('button', { name: 'Failed' }));
  await user.click(within(dialog).getByRole('button', { name: 'Close' }));
  expect(dialog).toBeInTheDocument();

  // Reopened while it still closes: the choice that was not applied is gone.
  await user.click(opener);
  const again = screen.getByRole('dialog', { name: 'Filter runs' });
  expect(within(again).getByRole('button', { name: 'Failed' })).toHaveAttribute('aria-pressed', 'false');
  await user.click(within(again).getByRole('button', { name: 'Close' }));
  await waitFor(() => expect(screen.queryByRole('dialog', { hidden: true })).not.toBeInTheDocument(), { timeout: 3000 });
  expect(opener).toHaveFocus();
});
