import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { RunnerInfo } from '@/lib/api';
import { RunnersView } from '../RunnersView';

const SAMPLE_RUNNERS: RunnerInfo[] = [
  {
    name: 'actr-mac-01',
    repo: 'adrijshikhar/actr',
    labels: ['self-hosted', 'macOS'],
    max_concurrency: 4,
    active_slots: 2,
    queued_jobs: 3,
    status: 'busy',
  },
  {
    name: 'aim-mac-01',
    repo: 'adrijshikhar/aim',
    labels: ['self-hosted'],
    max_concurrency: 1,
    active_slots: 0,
    queued_jobs: 0,
    status: 'idle',
  },
];

describe('RunnersView', () => {
  it('renders summary card and compact RunnerCards without labels, queued badges, or refresh button', () => {
    render(<RunnersView runners={SAMPLE_RUNNERS} onRefresh={vi.fn()} />);

    expect(screen.getByText('2 of 5 slots in use')).toBeInTheDocument();
    expect(screen.getByText('1 busy · 1 idle')).toBeInTheDocument();

    expect(screen.getByText('actr-mac-01')).toBeInTheDocument();
    expect(screen.getByText('2/4')).toBeInTheDocument();
    expect(screen.getByText('2 free')).toBeInTheDocument();
    expect(screen.getByText('of 4 slots')).toBeInTheDocument();
    expect(screen.getByText('Busy')).toBeInTheDocument();

    expect(screen.getByText('aim-mac-01')).toBeInTheDocument();
    expect(screen.getByText('0/1')).toBeInTheDocument();
    expect(screen.getByText('1 free')).toBeInTheDocument();
    expect(screen.getByText('of 1 slots')).toBeInTheDocument();
    expect(screen.getByText('Idle')).toBeInTheDocument();

    expect(screen.queryByRole('button', { name: /Refresh/i })).not.toBeInTheDocument();
    expect(screen.queryByText(/Registered Runners/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/Labels/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/queued/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/Runner log/i)).not.toBeInTheDocument();
  });

  it('renders empty state with no fake data when runners list is empty', () => {
    render(<RunnersView runners={[]} onRefresh={vi.fn()} />);

    expect(screen.getByText('No runners configured')).toBeInTheDocument();
    expect(screen.queryByText(/slots in use/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/Runner log/i)).not.toBeInTheDocument();
  });

  it('renders loading skeletons when loading with no runners yet', () => {
    const { container } = render(<RunnersView runners={[]} onRefresh={vi.fn()} isLoading />);
    expect(screen.queryByText('No runners configured')).not.toBeInTheDocument();
    expect(container.querySelectorAll('.animate-pulse').length).toBeGreaterThan(0);
  });
});
