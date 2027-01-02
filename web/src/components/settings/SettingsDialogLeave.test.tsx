import { render, screen, waitFor } from '@testing-library/react';
import { MotionGlobalConfig } from 'motion/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { SettingsDialog } from './SettingsDialog';

// The real animated dialog: the shared setup replaces it with one that leaves at once.
vi.unmock('@animate-ui/react/primitives/radix-ui/dialog');
beforeEach(() => { MotionGlobalConfig.skipAnimations = false; });
afterEach(() => { MotionGlobalConfig.skipAnimations = true; });

it('stays in the page while it fades out, and then goes', async () => {
  const { rerender } = render(<SettingsDialog settingsSection="general" />);
  const dialog = screen.getByRole('dialog', { name: 'Settings' });
  rerender(<SettingsDialog settingsSection={null} />);
  expect(dialog).toBeInTheDocument();
  expect(dialog).toHaveAttribute('inert');
  await waitFor(() => expect(dialog).not.toBeInTheDocument(), { timeout: 3000 });
});
