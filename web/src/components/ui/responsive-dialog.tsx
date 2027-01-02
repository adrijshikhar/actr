import { Dialog, DialogBody, DialogContent, DialogFooter, DialogTitle } from './dialog';
import { Drawer, type DrawerProps } from './drawer';

export interface ResponsiveDialogProps extends DrawerProps {
  isPhone: boolean;
}

/** Dialog on the desktop, Drawer on the phone. */
export function ResponsiveDialog({ isPhone, ...props }: ResponsiveDialogProps) {
  if (isPhone) return <Drawer {...props} />;
  const { open, onOpenChange, title, footer, children, className } = props;
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent aria-describedby={undefined} className={className}>
        <DialogBody>
          <DialogTitle>{title}</DialogTitle>
          {children}
        </DialogBody>
        {footer && <DialogFooter>{footer}</DialogFooter>}
      </DialogContent>
    </Dialog>
  );
}
