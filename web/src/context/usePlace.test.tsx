import { act, render, screen, waitFor } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { usePlace } from './usePlace';

const closeOverlays = vi.fn();
function Page() {
  const { activeTab, activeRunId, setActiveTab, openRunDetail } = usePlace(closeOverlays);
  return (
    <>
      <p>{activeTab} {activeRunId}</p>
      <button type="button" onClick={() => setActiveTab('runners')}>runners</button>
      <button type="button" onClick={() => openRunDetail('a b')}>run</button>
    </>
  );
}
const click = (name: string) => act(() => screen.getByRole('button', { name }).click());

it('goes back and forward between the pages of the app', async () => {
  render(<Page />);
  const start = window.history.length;
  click('runners');
  click('runners');
  expect(window.history.length).toBe(start + 1); // the same page twice is one step
  click('run');
  expect(window.location.pathname).toBe('/runs/a%20b');
  expect(screen.getByText('run-detail a b')).toBeInTheDocument();

  act(() => window.history.back());
  await waitFor(() => expect(screen.getByText('runners', { selector: 'p' })).toBeInTheDocument());
  expect(closeOverlays).toHaveBeenCalledOnce();
  act(() => window.history.back());
  await waitFor(() => expect(screen.getByText('dashboard')).toBeInTheDocument());
  act(() => window.history.forward());
  await waitFor(() => expect(screen.getByText('runners', { selector: 'p' })).toBeInTheDocument());
});

it.each([
  ['/vitals', 'vitals'], ['/runners/log', 'runner-log'], ['/history/', 'history'], ['/runs/abc', 'run-detail abc'],
  ['/nonsense', 'dashboard'], ['/runs/%zz', 'dashboard'],
])('opens %s', (path, text) => {
  window.history.replaceState(null, '', path);
  render(<Page />);
  expect(screen.getByText(text)).toBeInTheDocument();
});
