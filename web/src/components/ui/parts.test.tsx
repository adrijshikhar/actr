import { act, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import * as React from 'react';
import { RefreshCw } from 'lucide-react';
import { describe, expect, it, vi } from 'vitest';
import { IconButton, ReloadButton } from './button';
import { Drawer } from './drawer';
import { OptionGroup } from './phone';
import { ResponsiveDialog } from './responsive-dialog';
import { RollingCount } from './rolling-count';
import { StatusIcon } from './status-icon';
import { ToastCard, ToastProvider, ToastViewport } from './toast';

describe('buttons', () => {
  it('ReloadButton runs once and blocks a second click until done', async () => {
    let finish = () => {};
    const onReload = vi.fn(() => new Promise<void>((resolve) => { finish = resolve; }));
    render(<ReloadButton onReload={onReload} />);
    const button = screen.getByRole('button', { name: 'Reload' });
    fireEvent.click(button);
    fireEvent.click(button);
    expect(onReload).toHaveBeenCalledTimes(1);
    expect(button).toHaveAttribute('aria-busy', 'true');
    await act(async () => finish());
    expect(button).not.toHaveAttribute('aria-busy');
    fireEvent.click(button);
    expect(onReload).toHaveBeenCalledTimes(2);
  });

  it('IconButton has its label as name and tooltip', async () => {
    const user = userEvent.setup();
    render(<IconButton label="Copy logs" icon={RefreshCw} />);
    await user.tab();
    expect(screen.getByRole('button', { name: 'Copy logs' })).toHaveFocus();
    expect(await screen.findByRole('tooltip')).toHaveTextContent('Copy logs');
  });
});

function Opener({ isPhone }: { isPhone: boolean }) {
  const [open, setOpen] = React.useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>Open</button>
      <ResponsiveDialog isPhone={isPhone} open={open} onOpenChange={setOpen} title="Filter runs">
        Body
      </ResponsiveDialog>
    </>
  );
}

describe('dialogs and drawers', () => {
  it('ResponsiveDialog chooses by isPhone', () => {
    const { rerender } = render(
      <ResponsiveDialog isPhone open onOpenChange={() => {}} title="T">Body</ResponsiveDialog>
    );
    expect(screen.getByRole('dialog')).toHaveAttribute('data-form', 'drawer');
    rerender(<ResponsiveDialog isPhone={false} open onOpenChange={() => {}} title="T">Body</ResponsiveDialog>);
    expect(screen.getByRole('dialog')).toHaveAttribute('data-form', 'dialog');
  });

  it.each([true, false])('closes on Escape and gives focus back (phone: %s)', async (isPhone) => {
    const user = userEvent.setup();
    render(<Opener isPhone={isPhone} />);
    await user.click(screen.getByRole('button', { name: 'Open' }));
    expect(screen.getByRole('dialog', { name: 'Filter runs' })).toContainElement(document.activeElement as HTMLElement);
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await vi.waitFor(() => expect(screen.getByRole('button', { name: 'Open' })).toHaveFocus());
  });

  it('Drawer shows title and footer, and its cross closes it', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    render(<Drawer open onOpenChange={onOpenChange} title="Steps" footer={<button type="button">Done</button>}>x</Drawer>);
    expect(screen.getByRole('button', { name: 'Done' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Close' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe('OptionGroup, status icons and toast actions', () => {
  it('OptionGroup marks the chosen option and reports a choice', async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    const options = [{ value: 'all', label: 'All' }, { value: 'failed', label: 'Failed' }];
    render(<OptionGroup label="Status" value="all" options={options} onValueChange={onValueChange} />);
    expect(screen.getByRole('group', { name: 'Status' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true');
    await user.click(screen.getByRole('button', { name: 'Failed' }));
    expect(onValueChange).toHaveBeenCalledWith('failed');
  });

  it.each([['busy', 'Busy'], ['idle', 'Idle'], ['offline', 'Offline'], ['running', 'Running']])(
    'StatusIcon %s is named %s',
    (status, name) => {
      render(<StatusIcon status={status} />);
      expect(screen.getByRole('img', { name })).toBeInTheDocument();
    }
  );

  it('RollingCount shows the number, and -- for null', () => {
    const { rerender, container } = render(<RollingCount value={null} />);
    expect(container).toHaveTextContent('--');
    rerender(<RollingCount value={5} />);
    expect(container).toHaveTextContent(/^5$/);
  });

  it('a toast with two actions runs the chosen one and closes', async () => {
    const user = userEvent.setup();
    const onDismiss = vi.fn();
    const onRetry = vi.fn();
    render(
      <ToastProvider>
        <ToastCard
          item={{
            id: 't', kind: 'error', title: 'It started and then stopped', priorityGroup: 'default', createdAt: 1,
            actions: [{ label: 'View log', onClick: () => {} }, { label: 'Try again', onClick: onRetry }],
          }}
          onDismiss={onDismiss}
        />
        <ToastViewport />
      </ToastProvider>
    );
    expect(screen.getByRole('button', { name: 'View log' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalled();
    expect(onDismiss).toHaveBeenCalledWith('t');
  });
});
