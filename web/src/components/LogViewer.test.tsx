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
    expect(screen.getByRole('img', { name: 'Passed' })).toHaveClass('text-green-900');
    expect(screen.queryByText('✓')).not.toBeInTheDocument();
    expect(screen.getByText('13:27:26')).toBeInTheDocument();
  });

  it('names the log time zone beside the line count', () => {
    const { rerender } = render(<LogViewer logs={['a line']} />);
    expect(screen.getByText('UTC')).toBeInTheDocument();
    rerender(<LogViewer logs={['a line']} logTimes="local" />);
    expect(screen.getByText('Local')).toBeInTheDocument();
  });

  it('draws desktop rows as high as the list counts them, numbered in one column', () => {
    render(<LogViewer logs={Array.from({ length: 1000 }, (_, i) => `line ${i}`)} />);
    const row = document.getElementById('log-line-0')!;
    expect(row).toHaveClass('h-5');
    expect(row.parentElement!.parentElement).toHaveStyle({ height: '20000px' });
    expect((row.firstElementChild as HTMLElement).style.width).toBe('4ch');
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

  const search = (text: string) => {
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Search logs input' }), { target: { value: text } });
  };

  it('opens another step at its end after scrolling up in the one before', () => {
    const logs = (name: string) => Array.from({ length: 300 }, (_, i) => `${name} ${i}`);
    const { rerender } = render(<LogViewer logs={logs('build')} source="s1" />);
    const viewport = screen.getByRole('region', { name: 'Run log output' }).querySelector('.overflow-y-auto')!;
    Object.defineProperties(viewport, { scrollHeight: { value: 6600 }, clientHeight: { value: 500 } });
    viewport.scrollTop = 2000;
    fireEvent.scroll(viewport);
    rerender(<LogViewer logs={logs('build')} source="s1" />);
    expect(viewport.scrollTop).toBe(2000);
    rerender(<LogViewer logs={logs('test')} source="s2" />);
    expect(viewport.scrollTop).toBe(6600);
  });

  it('puts the cursor in the search field after the shortcut and after the search button', () => {
    render(<LogViewer logs={['a line']} />);
    const region = screen.getByRole('region', { name: 'Run log output' });
    region.focus();
    fireEvent.keyDown(region, { key: 'f', ctrlKey: true });
    expect(screen.getByRole('textbox', { name: 'Search logs input' })).toHaveFocus();
    fireEvent.click(screen.getByRole('button', { name: 'Close search' }));
    fireEvent.click(screen.getByRole('button', { name: 'Search logs' }));
    expect(screen.getByRole('textbox', { name: 'Search logs input' })).toHaveFocus();
  });

  it('shows the latest phone page again on resume', () => {
    render(<LogViewer logs={Array.from({ length: 1200 }, (_, i) => `line ${i}`)} isPhone />);
    const viewport = screen.getByRole('region', { name: 'Run log output' }).querySelector('.overflow-y-auto')!;
    Object.defineProperties(viewport, { scrollHeight: { value: 100_000 }, clientHeight: { value: 500 } });
    fireEvent.click(screen.getByRole('button', { name: 'Earlier lines' }));
    viewport.scrollTop = 0;
    fireEvent.scroll(viewport);
    fireEvent.click(screen.getByRole('button', { name: 'Resume autoscroll to bottom' }));
    expect(screen.getByText('line 1199')).toBeInTheDocument();
  });

  it('moves the desktop view up with the selected match when the tail drops a line', () => {
    const { rerender } = render(<LogViewer logs={['old line', 'needle', 'recent line']} />);
    search('needle');
    const viewport = screen.getByRole('region', { name: 'Run log output' }).querySelector('.overflow-y-auto')!;
    viewport.scrollTop = 500;
    rerender(<LogViewer logs={['needle', 'recent line', 'new line']} />);
    expect(viewport.scrollTop).toBe(480);
  });

  it('keeps the phone page of the selected match when lines arrive', () => {
    const lines = Array.from({ length: 1200 }, (_, i) => i === 700 ? 'needle' : `line ${i}`);
    const { rerender } = render(<LogViewer logs={lines} isPhone />);
    search('needle');
    rerender(<LogViewer logs={[...lines, 'new line']} isPhone />);
    expect(screen.getByText('needle')).toBeInTheDocument();
  });
});
