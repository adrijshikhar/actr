import * as React from 'react';
import { AnimateIcon } from '@animate-ui/react/icons';
import { X } from '@/components/animate-ui/icons/x';
import { useOptionalAppContext } from '@/components/settings/useOptionalAppContext';
import { cn } from '@/lib/utils';
import { Dialog, DialogClose, DialogContent, DialogTitle } from './dialog';

export interface DrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: React.ReactNode;
  footer?: React.ReactNode;
  children?: React.ReactNode;
  className?: string;
  /** No close cross: only a button in the sheet closes it. */
  locked?: boolean;
}

/** Phone sheet from the bottom. Focus trap, Escape and focus return come from the dialog. Toasts wait until it is closed. */
export function Drawer({ open, onOpenChange, title, footer, children, className, locked = false }: DrawerProps) {
  const holdToasts = useOptionalAppContext()?.setExternalDialogOpen;
  React.useEffect(() => {
    if (!open) return;
    holdToasts?.(true);
    return () => holdToasts?.(false);
  }, [open, holdToasts]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-form="drawer"
        data-side="bottom"
        aria-describedby={undefined}
        className={cn(
          'top-auto m-0 max-h-[85dvh] w-full max-w-none gap-0 overflow-hidden rounded-b-none border-x-0 border-b-0 p-0',
          className
        )}
      >
        <div className="flex min-h-13 shrink-0 items-center justify-between gap-2 pl-4 pr-1">
          <DialogTitle className="heading-16 truncate">{title}</DialogTitle>
          {!locked && (
            <AnimateIcon animateOnHover asChild>
              <DialogClose
                aria-label="Close"
                className="inline-flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center rounded-lg text-gray-1000"
              >
                <X size={20} strokeWidth={1.8} aria-hidden="true" />
              </DialogClose>
            </AnimateIcon>
          )}
        </div>
        <div
          className={cn(
            'flex min-h-0 flex-col gap-5 overflow-y-auto px-4 pt-1',
            footer ? 'pb-5' : 'pb-[calc(20px+env(safe-area-inset-bottom))]'
          )}
        >
          {children}
        </div>
        {footer && (
          <div className="flex shrink-0 gap-3 border-t bg-background-200 px-4 pb-[calc(16px+env(safe-area-inset-bottom))] pt-3 [&>*:last-child]:flex-2 *:flex-1">
            {footer}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
