import * as React from 'react';
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { FlowRows, WindowedRows } from './LogRowList';
import type { LogState } from './logSession';

interface Line { id: number; count?: number }

const renderRow = (entry: Line) => <div className="line" data-testid={`row-${entry.id}`}>{`line ${entry.id}`}</div>;

function makeState(entries: Line[], fresh: number[] = []): LogState<Line> {
  return {
    entries, fresh, hasOlder: false, hasNewer: false, endRows: 0,
    loading: false, failed: false, connected: true, reset: 1, newCount: 0,
  };
}

function windowed(entries: Line[], fresh: number[], first = 0, last = entries.length) {
  return (
    <WindowedRows state={makeState(entries, fresh)} renderRow={renderRow}
      first={first} last={last} total={entries.length} />
  );
}

describe('log rows fade in once', () => {
  it('keeps the DOM node of a new row when the next line arrives', () => {
    const { rerender } = render(<FlowRows state={makeState([{ id: 1 }], [1])} renderRow={renderRow} />);
    const first = screen.getByTestId('row-1');
    expect(first).toHaveClass('row-new');
    // The fade is CSS: no animated component, which would be drawn again with every later line.
    expect(first).not.toHaveAttribute('style');

    rerender(<FlowRows state={makeState([{ id: 1 }, { id: 2 }], [2])} renderRow={renderRow} />);
    expect(screen.getByTestId('row-1')).toBe(first);
    expect(first).toHaveClass('row-new');
  });

  it('keeps the DOM node of a windowed row when the next line arrives', () => {
    const { rerender } = render(windowed([{ id: 1 }], [1]));
    const first = screen.getByTestId('row-1');

    rerender(windowed([{ id: 1 }, { id: 2 }], [2]));
    expect(screen.getByTestId('row-1')).toBe(first);
    expect(first).toHaveClass('row-new');
  });

  it('does not fade a row again after it scrolls out and back in', () => {
    const entries = [{ id: 1 }, { id: 2 }];
    const { rerender } = render(windowed(entries, [1], 0, 1));
    expect(screen.getByTestId('row-1')).toHaveClass('row-new');

    rerender(windowed(entries, [1], 1, 2));
    expect(screen.queryByTestId('row-1')).not.toBeInTheDocument();

    rerender(windowed(entries, [1], 0, 1));
    expect(screen.getByTestId('row-1')).not.toHaveClass('row-new');
  });

  it('does not fade a row again when the list is drawn anew, as in full screen', () => {
    const entries = [{ id: 1 }];
    const { unmount } = render(windowed(entries, [1]));
    expect(screen.getByTestId('row-1')).toHaveClass('row-new');
    unmount();
    render(windowed(entries, [1]));
    expect(screen.getByTestId('row-1')).not.toHaveClass('row-new');
  });

  it('never fades loaded older rows', () => {
    render(<FlowRows state={makeState([{ id: 1 }, { id: 2 }, { id: 3 }], [3])} renderRow={renderRow} />);
    expect(screen.getByTestId('row-1')).not.toHaveClass('row-new');
    expect(screen.getByTestId('row-2')).not.toHaveClass('row-new');
    expect(screen.getByTestId('row-3')).toHaveClass('row-new');
  });

  it('fades a new row once under StrictMode', () => {
    const { rerender } = render(
      <React.StrictMode><FlowRows state={makeState([{ id: 1 }], [1])} renderRow={renderRow} /></React.StrictMode>
    );
    const first = screen.getByTestId('row-1');
    expect(first).toHaveClass('row-new');

    rerender(
      <React.StrictMode><FlowRows state={makeState([{ id: 1 }, { id: 2 }], [2])} renderRow={renderRow} /></React.StrictMode>
    );
    expect(screen.getByTestId('row-1')).toBe(first);
    expect(first).toHaveClass('row-new');
  });
});
