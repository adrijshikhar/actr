import { act, render, screen, waitFor } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { usePlace } from './usePlace';

const closeOverlays = vi.fn();
function Page() {
  const { activeTab, activeRunId, setActiveTab, openRunDetail, goBackTo } = usePlace(closeOverlays);
  return (
    <>
      <p>{activeTab} {activeRunId}</p>
      <button type="button" onClick={() => setActiveTab('runners')}>runners</button>
      <button type="button" onClick={() => setActiveTab('history')}>history</button>
      <button type="button" onClick={() => openRunDetail('a b')}>run</button>
      <button type="button" onClick={() => goBackTo('history')}>arrow</button>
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

it('takes one step back with the arrow of the page, so the browser does not reopen what was left', async () => {
  render(<Page />);
  click('runners');
  click('history');
  click('run');
  const steps = window.history.length;
  click('arrow');
  await waitFor(() => expect(screen.getByText('history', { selector: 'p' })).toBeInTheDocument());
  expect(window.history.length).toBe(steps);
  act(() => window.history.back());
  await waitFor(() => expect(screen.getByText('runners', { selector: 'p' })).toBeInTheDocument());
});

it('puts the parent page in the place of a run that was opened from elsewhere', async () => {
  render(<Page />);
  click('runners');
  click('run');
  const steps = window.history.length;
  click('arrow');
  expect(screen.getByText('history', { selector: 'p' })).toBeInTheDocument();
  expect(window.location.pathname).toBe('/history');
  expect(window.history.length).toBe(steps);
  act(() => window.history.back());
  await waitFor(() => expect(screen.getByText('runners', { selector: 'p' })).toBeInTheDocument());
});

it('adds no step for the open page when its address ends with a slash', () => {
  window.history.replaceState(null, '', '/history/');
  render(<Page />);
  const steps = window.history.length;
  click('history');
  expect(window.history.length).toBe(steps);
});

it.each([
  ['/vitals', 'vitals'], ['/runners/log', 'runner-log'], ['/history/', 'history'], ['/runs/abc', 'run-detail abc'],
  ['/nonsense', 'dashboard'], ['/runs/%zz', 'dashboard'],
])('opens %s', (path, text) => {
  window.history.replaceState(null, '', path);
  render(<Page />);
  expect(screen.getByText(text, { selector: 'p' })).toBeInTheDocument();
});

it('keeps ?server at every move, and the state of a replaced entry', async () => {
  window.history.replaceState(null, '', '/?server=lab');
  render(<Page />);
  click('runners');
  click('run');
  expect(window.location.search).toBe('?server=lab');
  window.history.replaceState({ ...window.history.state, other: 1 }, '');
  click('arrow');
  expect(window.location.pathname + window.location.search).toBe('/history?server=lab');
  expect(window.history.state).toMatchObject({ other: 1 });
  click('runners');
  expect(window.location.search).toBe('?server=lab');
});
