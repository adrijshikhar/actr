import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PageBoundary } from './PageBoundary';

function Broken(): never {
  throw new Error('boom');
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('PageBoundary', () => {
  it('shows a Reload button that reloads the page', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    const reload = vi.fn();
    vi.stubGlobal('location', { reload });
    render(<PageBoundary resetKey="history"><Broken /></PageBoundary>);
    expect(screen.getByRole('heading', { name: 'This page could not be shown' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Reload' }));
    expect(reload).toHaveBeenCalled();
  });

  it('draws the page again after going to another menu item', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    const { rerender } = render(<PageBoundary resetKey="history"><Broken /></PageBoundary>);
    rerender(<PageBoundary resetKey="secrets"><p>Secrets page</p></PageBoundary>);
    expect(screen.getByText('Secrets page')).toBeInTheDocument();
  });
});
