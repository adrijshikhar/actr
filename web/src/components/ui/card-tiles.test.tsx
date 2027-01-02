import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { CountTile, RunnerCard } from './card';

const runner = { name: 'r1', repo: 'acme/widgets', usedSlots: 1, maxSlots: 4, freeSlots: 3, status: 'busy' } as const;

describe('RunnerCard', () => {
  it.each([false, true])('shows the repository without its owner, full name in the tooltip (phone: %s)', (isPhone) => {
    render(<RunnerCard {...runner} isPhone={isPhone} />);
    expect(screen.getByText('widgets')).toHaveAttribute('title', 'acme/widgets');
    expect(screen.queryByText('acme/widgets')).not.toBeInTheDocument();
  });

  it.each([false, true])('says the slots once, beside the ring (phone: %s)', (isPhone) => {
    const { container, rerender } = render(<RunnerCard {...runner} maxSlots={8} freeSlots={7} isPhone={isPhone} />);
    expect(container).toHaveTextContent(/free ?of 8 slots/);
    expect(container).not.toHaveTextContent('1/8');
    rerender(<RunnerCard {...runner} usedSlots={0} maxSlots={0} freeSlots={0} isPhone={isPhone} />);
    expect(screen.getAllByText(/--/)).toHaveLength(1);
  });
});

describe('CountTile', () => {
  it('draws its icon and no chevron', () => {
    const { container } = render(<CountTile label="Active jobs" figure={2} icon={<i data-testid="icon" />} chevron />);
    expect(screen.getByTestId('icon')).toBeInTheDocument();
    expect(container.querySelector('svg')).toBeNull();
  });
});
