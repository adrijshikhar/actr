import * as React from 'react';
import * as DialogPrimitive from '@animate-ui/react/primitives/radix-ui/dialog';
import { motionTokens } from '@animate-ui/react/utils/motion';
import { useIsPresent } from 'motion/react';
import { cn } from '@/lib/utils';

const Dialog = DialogPrimitive.Root;
const DialogTrigger = DialogPrimitive.Trigger;
const DialogPortal = DialogPrimitive.Portal;
const DialogClose = DialogPrimitive.Close;

const DialogOverlay = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Overlay>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Overlay>
>(({ className, ...props }, ref) => (
  <DialogPrimitive.Overlay
    ref={ref}
    // The panel leaves with this; the library's own backdrop would stay longer.
    exitTransition={motionTokens.transition.dismiss}
    className={cn(
      'fixed inset-0 z-50 bg-backdrop',
      className
    )}
    {...props}
  />
));
DialogOverlay.displayName = DialogPrimitive.Overlay.displayName;

type ContentProps = React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content>;

// Radix gives focus back only to a DialogTrigger. Most of our dialogs are opened by state,
// so remember what had the focus. This mounts when the dialog opens, before focus moves in.
const FocusReturningContent = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Content>,
  ContentProps
>(({ onCloseAutoFocus, ...props }, ref) => {
  const [opener, setOpener] = React.useState(() => document.activeElement);
  const contentRef = React.useRef<React.ComponentRef<typeof DialogPrimitive.Content>>(null);
  React.useImperativeHandle(ref, () => contentRef.current!, []);
  // False once the library's AnimatePresence starts to remove the dialog, while it still fades.
  const isPresent = useIsPresent();
  const returnedRef = React.useRef(false);

  const returnFocus = (event: Event) => {
    onCloseAutoFocus?.(event);
    if (event.defaultPrevented || !(opener instanceof HTMLElement) || !opener.isConnected) return;
    if (opener === document.body) return;
    event.preventDefault();
    opener.focus();
  };

  // Leaving: the focus goes back now, not when the fade ends. The content is inert from this render on.
  React.useLayoutEffect(() => {
    if (isPresent) {
      if (!returnedRef.current) return;
      // Opened again while it still faded: Radix moves the focus in only when a dialog mounts.
      returnedRef.current = false;
      setOpener(document.activeElement);
      contentRef.current?.focus();
      return;
    }
    returnedRef.current = true;
    returnFocus(new Event('closeautofocus', { cancelable: true }));
  }, [isPresent]);

  return (
    <DialogPrimitive.Content
      ref={contentRef}
      inert={!isPresent || undefined}
      onCloseAutoFocus={(event) => {
        // Already done when the dialog started to leave: Radix must not move the focus again.
        if (returnedRef.current) {
          event.preventDefault();
          return;
        }
        returnFocus(event);
      }}
      {...props}
    />
  );
});
FocusReturningContent.displayName = 'FocusReturningContent';

const DialogContent = React.forwardRef<React.ComponentRef<typeof DialogPrimitive.Content>, ContentProps>(
  ({ className, ...props }, ref) => (
    <DialogPortal>
      <DialogOverlay />
      <FocusReturningContent
        ref={ref}
        data-form="dialog"
        className={cn(
          // Centred without translate: motion owns the transform. The library opens a dialog with a tilt,
          // a zoom and a blur that no prop turns off; only the fade is wanted. Drawers still slide.
          'not-data-[side]:transform-none! not-data-[side]:filter-none!',
          'fixed inset-0 z-50 m-auto flex h-fit max-h-[calc(100dvh-32px)] w-[calc(100%-32px)] max-w-[540px] flex-col gap-5 overflow-y-auto rounded-xl border bg-background-100 p-5 text-gray-1000 focus:outline-hidden [&.h-dvh]:max-h-none',
          className
        )}
        {...props}
      />
    </DialogPortal>
  )
);
DialogContent.displayName = DialogPrimitive.Content.displayName;

function DialogHeader({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('flex flex-col gap-2 text-left', className)} {...props} />;
}

function DialogFooter({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        // Flush with the edges of DialogContent (p-5).
        '-mx-5 -mb-5 flex h-14 shrink-0 items-center justify-between gap-2 rounded-b-[11px] border-t bg-background-200 px-5 pt-px *:only:ml-auto',
        className
      )}
      {...props}
    />
  );
}

function DialogBody({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('flex flex-col gap-5', className)} {...props} />;
}

const DialogTitle = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Title>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Title>
>(({ className, ...props }, ref) => (
  <DialogPrimitive.Title
    ref={ref}
    className={cn('heading-20 text-gray-1000', className)}
    {...props}
  />
));
DialogTitle.displayName = DialogPrimitive.Title.displayName;

const DialogDescription = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Description>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Description>
>(({ className, ...props }, ref) => (
  <DialogPrimitive.Description
    ref={ref}
    className={cn('copy-14 text-gray-900', className)}
    {...props}
  />
));
DialogDescription.displayName = DialogPrimitive.Description.displayName;

export {
  Dialog,
  DialogPortal,
  DialogOverlay,
  DialogTrigger,
  DialogClose,
  DialogContent,
  DialogHeader,
  DialogBody,
  DialogFooter,
  DialogTitle,
  DialogDescription,
};
