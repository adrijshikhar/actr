import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { LogViewer } from './LogViewer';

describe('log search scrolling', () => {
  const scrollTo = vi.fn();
  const scrollIntoView = vi.fn();
  beforeEach(() => {
    vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} });
    Element.prototype.scrollTo = scrollTo;
    Element.prototype.scrollIntoView = scrollIntoView;
    scrollTo.mockClear();
    scrollIntoView.mockClear();
  });
  afterEach(() => vi.unstubAllGlobals());

  it.each([false, true])('scrolls to a phone match after changing pages (fullscreen: %s)', (fullscreen) => {
    const lines = Array.from({ length: 1200 }, (_, i) => i === 20 ? 'needle' : `line ${i}`);
    render(<LogViewer logs={lines} isPhone />);
    if (fullscreen) fireEvent.click(screen.getByRole('button', { name: 'Full screen' }));
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Search logs input' }), { target: { value: 'needle' } });
    expect(screen.getByText('needle')).toBeInTheDocument();
    expect(scrollIntoView).toHaveBeenCalledWith({ block: 'center', behavior: 'smooth' });
  });

  it('does not scroll an unchanged desktop match when logs arrive', () => {
    const logs = ['needle', 'another line'];
    const { rerender } = render(<LogViewer logs={logs} />);
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Search logs input' }), { target: { value: 'needle' } });
    expect(scrollTo).toHaveBeenCalledTimes(1);
    rerender(<LogViewer logs={[...logs, 'new line']} />);
    expect(scrollTo).toHaveBeenCalledTimes(1);
  });

  it('keeps the selected match in place when a live tail evicts an earlier line', () => {
    const { rerender } = render(<LogViewer logs={['old line', 'needle', 'recent line']} />);
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Search logs input' }), { target: { value: 'needle' } });
    expect(scrollTo).toHaveBeenCalledTimes(1);
    rerender(<LogViewer logs={['needle', 'recent line', 'new line']} />);
    expect(scrollTo).toHaveBeenCalledTimes(1);
  });
});
