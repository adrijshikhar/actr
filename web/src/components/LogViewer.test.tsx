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

  it('hides endgroup lines and puts the group and check marks in their own column', () => {
    render(<LogViewer logs={['##[group]Set up job', '\u001b[32m✓ Toolchain ready\u001b[0m', '##[endgroup]', '2027-01-01T13:27:26Z done']} />);
    expect(screen.getByText('3 lines')).toBeInTheDocument();
    expect(screen.queryByText(/endgroup/)).not.toBeInTheDocument();
    expect(screen.getByText('Set up job')).toBeInTheDocument();
    expect(screen.getByText('Toolchain ready')).toBeInTheDocument();
    expect(screen.getByText('✓')).toHaveClass('text-green-900');
    expect(screen.getByText('13:27:26')).toBeInTheDocument();
  });

  it('scrolls to a phone match after changing pages', () => {
    const lines = Array.from({ length: 1200 }, (_, i) => i === 20 ? 'needle' : `line ${i}`);
    render(<LogViewer logs={lines} isPhone />);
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

  it.each([['Next match', '2 of 3', '1 of 2'], ['Previous match', '3 of 3', '2 of 2']])('keeps the selected match when a live tail evicts an earlier match (%s)', (button, before, after) => {
    const logs = ['needle 1', 'x', 'needle 2', 'y', 'needle 3', 'z'];
    const { rerender } = render(<LogViewer logs={logs} />);
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Search logs input' }), { target: { value: 'needle' } });
    fireEvent.click(screen.getByRole('button', { name: button }));
    expect(screen.getByText(before)).toBeInTheDocument();
    expect(scrollTo).toHaveBeenCalledTimes(2);
    rerender(<LogViewer logs={[...logs.slice(1), 'new line']} />);
    expect(screen.getByText(after)).toBeInTheDocument();
    expect(scrollTo).toHaveBeenCalledTimes(2);
  });

  it('does not scroll when a live tail evicts the selected match', () => {
    let logs = Array.from({ length: 20 }, (_, i) => `needle ${i}`);
    const { rerender } = render(<LogViewer logs={logs} />);
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Search logs input' }), { target: { value: 'needle' } });
    for (let i = 20; i < 25; i++) {
      logs = [...logs.slice(1), `needle ${i}`];
      rerender(<LogViewer logs={logs} />);
    }
    expect(scrollTo).toHaveBeenCalledTimes(1);
  });

  it('leaves the bottom for a match and resumes following after scrolling back down', () => {
    const logs = ['needle', ...Array.from({ length: 4999 }, (_, i) => `line ${i}`)];
    const { rerender } = render(<LogViewer logs={logs} />);
    const viewport = screen.getByRole('region', { name: 'Run log output' }).querySelector('.overflow-y-auto')!;
    Object.defineProperties(viewport, { scrollHeight: { value: 100_000 }, clientHeight: { value: 500 } });
    const scrollToPosition = (top: number) => { viewport.scrollTop = top; fireEvent.scroll(viewport); };
    scrollToPosition(99_500);
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Search logs input' }), { target: { value: 'needle' } });

    // First frame of the smooth scroll, still close to the bottom.
    scrollToPosition(99_490);
    rerender(<LogViewer logs={[...logs, 'new line']} />);
    expect(viewport.scrollTop).toBe(99_490);

    scrollToPosition(99_500);
    rerender(<LogViewer logs={[...logs, 'new line', 'newer line']} />);
    expect(viewport.scrollTop).toBe(100_000);
  });
});
