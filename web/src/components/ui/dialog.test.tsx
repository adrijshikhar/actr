import { render } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Dialog, DialogContent, DialogTitle } from './dialog';

// The closing state of the library's presence: the test flips it while the dialog stays open.
const presence = vi.hoisted(() => ({ present: true }));
vi.mock('motion/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('motion/react')>()),
  useIsPresent: () => presence.present,
}));

function Harness({ open, onCloseAutoFocus }: { open: boolean; onCloseAutoFocus?: (event: Event) => void }) {
  return (
    <>
      <button type="button">Opener</button>
      <Dialog open={open}>
        <DialogContent aria-describedby={undefined} onCloseAutoFocus={onCloseAutoFocus}>
          <DialogTitle>Title</DialogTitle>
          <button type="button">Inside</button>
        </DialogContent>
      </Dialog>
    </>
  );
}

// Radix runs its close-focus handler in a timer, after the unmount.
const tick = () => new Promise((resolve) => setTimeout(resolve, 0));

function openFrom(opener: HTMLElement, props: { onCloseAutoFocus?: (event: Event) => void } = {}) {
  opener.focus();
  const view = render(<Harness open={false} {...props} />);
  view.rerender(<Harness open {...props} />);
  return view;
}

describe('dialog focus when it leaves', () => {
  it('gives the focus back to the opener as soon as the dialog starts to leave, and makes it inert', () => {
    presence.present = true;
    const view = render(<Harness open={false} />);
    const opener = view.getByRole('button', { name: 'Opener' });
    opener.focus();
    const focus = vi.spyOn(opener, 'focus');
    view.rerender(<Harness open />);
    presence.present = false;
    view.rerender(<Harness open />);
    expect(focus).toHaveBeenCalledTimes(1);
    expect(view.getByRole('dialog')).toHaveAttribute('inert');
    presence.present = true;
  });

  it('does not move the focus a second time when the dialog unmounts', async () => {
    presence.present = true;
    const onCloseAutoFocus = vi.fn();
    const view = render(<Harness open={false} onCloseAutoFocus={onCloseAutoFocus} />);
    const opener = view.getByRole('button', { name: 'Opener' });
    opener.focus();
    const focus = vi.spyOn(opener, 'focus');
    view.rerender(<Harness open onCloseAutoFocus={onCloseAutoFocus} />);
    presence.present = false;
    view.rerender(<Harness open onCloseAutoFocus={onCloseAutoFocus} />);
    view.rerender(<Harness open={false} onCloseAutoFocus={onCloseAutoFocus} />);
    await tick();
    presence.present = true;
    expect(focus).toHaveBeenCalledTimes(1);
    expect(onCloseAutoFocus).toHaveBeenCalledTimes(1);
  });

  it('an onCloseAutoFocus that prevents the default wins when the dialog starts to leave', () => {
    presence.present = true;
    const onCloseAutoFocus = vi.fn((event: Event) => event.preventDefault());
    const view = render(<Harness open={false} onCloseAutoFocus={onCloseAutoFocus} />);
    const opener = view.getByRole('button', { name: 'Opener' });
    opener.focus();
    const focus = vi.spyOn(opener, 'focus');
    view.rerender(<Harness open onCloseAutoFocus={onCloseAutoFocus} />);
    presence.present = false;
    view.rerender(<Harness open onCloseAutoFocus={onCloseAutoFocus} />);
    presence.present = true;
    expect(focus).not.toHaveBeenCalled();
    expect(onCloseAutoFocus).toHaveBeenCalledTimes(1);
  });

  it('still gives the focus back on close when the dialog is not leaving', async () => {
    presence.present = true;
    const opener = document.createElement('button');
    document.body.append(opener);
    opener.focus();
    const view = openFrom(opener);
    view.rerender(<Harness open={false} />);
    await tick();
    expect(document.activeElement).toBe(opener);
    opener.remove();
  });
});
