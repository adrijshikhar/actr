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
});

describe('CountTile', () => {
  it('draws its icon and no chevron', () => {
    const { container } = render(<CountTile label="Active jobs" figure={2} icon={<i data-testid="icon" />} chevron />);
    expect(screen.getByTestId('icon')).toBeInTheDocument();
    expect(container.querySelector('svg')).toBeNull();
  });
});
