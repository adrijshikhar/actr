import { render, screen, waitFor } from '@testing-library/react';
import { MotionGlobalConfig } from 'motion/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { SettingsDialog } from './SettingsDialog';

// The real animated dialog: the shared setup replaces it with one that leaves at once.
vi.unmock('@animate-ui/react/primitives/radix-ui/dialog');
beforeEach(() => { MotionGlobalConfig.skipAnimations = false; });
afterEach(() => {
  MotionGlobalConfig.skipAnimations = true;
  vi.restoreAllMocks();
});

it('stays in the page while it fades out, and then goes', async () => {
  const { rerender } = render(<SettingsDialog settingsSection="general" />);
  const dialog = screen.getByRole('dialog', { name: 'Settings' });
  rerender(<SettingsDialog settingsSection={null} />);
  expect(dialog).toBeInTheDocument();
  expect(dialog).toHaveAttribute('inert');
  await waitFor(() => expect(dialog).not.toBeInTheDocument(), { timeout: 3000 });
});

it('takes the focus in again when it is reopened while it fades out', async () => {
  // Browsers never focus something inert; jsdom does.
  const { focus } = HTMLElement.prototype;
  vi.spyOn(HTMLElement.prototype, 'focus').mockImplementation(function (this: HTMLElement, options) {
    if (!this.closest('[inert]')) focus.call(this, options);
  });
  const page = (section: 'general' | null) => (
    <><button type="button">Opener</button><SettingsDialog settingsSection={section} /></>
  );
  const { rerender } = render(page(null));
  const opener = screen.getByRole('button', { name: 'Opener' });
  opener.focus();
  rerender(page('general'));
  const dialog = screen.getByRole('dialog', { name: 'Settings' });
  rerender(page(null));
  expect(opener).toHaveFocus();
  rerender(page('general'));
  expect(screen.getByRole('dialog', { name: 'Settings' })).toBe(dialog);
  expect(dialog).not.toHaveAttribute('inert');
  expect(dialog).toContainElement(document.activeElement as HTMLElement);
  rerender(page(null));
  expect(opener).toHaveFocus();
  await waitFor(() => expect(dialog).not.toBeInTheDocument(), { timeout: 3000 });
  expect(opener).toHaveFocus();
});
