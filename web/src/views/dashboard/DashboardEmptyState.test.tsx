import { render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { FirstStartState } from './DashboardEmptyState';

const name = 'a-very-long-server-name-without-any-break';
vi.mock('@/components/ui/server-title', () => ({ useOtherServer: () => name }));

it('lets a long server name wrap in the setup text', () => {
  render(<FirstStartState isPhone onGetStarted={() => {}} />);
  expect(screen.getByText(`Run this on ${name}, in the folder of the repository:`)).toHaveClass('[overflow-wrap:anywhere]');
});
