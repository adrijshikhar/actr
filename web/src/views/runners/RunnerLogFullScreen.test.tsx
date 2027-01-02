import * as React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MotionGlobalConfig } from 'motion/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { RunnerLogPanel } from './RunnerLogPanel';

vi.mock('./runnerEventsApi', async (load) => ({
  ...await load<typeof import('./runnerEventsApi')>(),
  fetchRunnerEvents: vi.fn().mockResolvedValue({ events: [], has_more: false, cursor: 0 }),
  openRunnerEventStream: vi.fn(() => () => {}),
}));
// The real animated dialog: the shared setup replaces it with one that leaves at once.
vi.unmock('@animate-ui/react/primitives/radix-ui/dialog');

const watched: Element[] = [];
class Watcher {
  observe(element: Element) { watched.push(element); }
  unobserve() {}
  disconnect() {}
}
beforeEach(() => {
  MotionGlobalConfig.skipAnimations = false;
  vi.stubGlobal('IntersectionObserver', Watcher);
});
afterEach(() => {
  MotionGlobalConfig.skipAnimations = true;
  vi.unstubAllGlobals();
});

function Panel() {
  const refreshRef = React.useRef<(() => void) | null>(null);
  return <RunnerLogPanel runners={[]} daemonRunning timeMode="utc" refreshRef={refreshRef} />;
}

it('watches the log on screen after full screen is opened again while it fades out', async () => {
  render(<Panel />);
  await screen.findByText('No entries yet');
  fireEvent.click(screen.getByRole('button', { name: 'Full screen' }));
  const dialog = await screen.findByRole('dialog');
  fireEvent.click(screen.getByRole('button', { name: 'Exit full screen' }));
  expect(dialog).toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Full screen', hidden: true }));
  expect(screen.getByRole('dialog')).toBe(dialog);
  await waitFor(() => expect(watched.at(-1)).toBe(screen.getByRole('log')));
  expect(dialog).toContainElement(watched.at(-1) as HTMLElement);
});
