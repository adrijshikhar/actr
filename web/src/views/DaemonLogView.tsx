import * as React from 'react';
import { Dialog, DialogContent } from '@/components/ui/dialog';
import { useAppContext } from '@/context/AppContext';
import { DesktopDaemonLog } from './daemon-log/DesktopDaemonLog';
import { PhoneDaemonLog } from './daemon-log/PhoneDaemonLog';

/** Full screen over everything. A dialog, so that it stacks over Settings, Esc closes it first and focus returns. */
export function DaemonLogView() {
  const { closeDaemonLog, daemonLogOpen, isPhone } = useAppContext();
  const titleId = React.useId();
  const content = React.useRef<HTMLDivElement>(null);
  const Body = isPhone ? PhoneDaemonLog : DesktopDaemonLog;
  return (
    <Dialog open={daemonLogOpen} onOpenChange={(open) => { if (!open) closeDaemonLog(); }}>
      <DialogContent ref={content} aria-labelledby={titleId} aria-describedby={undefined}
        // On the phone a focused search field would open the keyboard.
        onOpenAutoFocus={isPhone ? (event) => { event.preventDefault(); content.current?.focus(); } : undefined}
        className="m-0 flex h-dvh max-h-none w-screen max-w-none flex-col gap-0 overflow-hidden rounded-none border-0 p-0 pt-[env(safe-area-inset-top)]">
        <Body titleId={titleId} onClose={closeDaemonLog} />
      </DialogContent>
    </Dialog>
  );
}
