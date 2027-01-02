import * as React from 'react';
import { deleteSecret } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Note } from '@/components/ui/note';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { ServerTitle, useAskedServer } from '@/components/ui/server-title';
import { cn } from '@/lib/utils';
import { extractErrorMessage } from './helpers';

export interface DeleteSecretDialogProps {
  targetKey: string | null;
  isPhone: boolean;
  onClose: () => void;
  onDeleted: (key: string) => Promise<void> | void;
  onRestoreFocus: (deleted: boolean) => void;
}

function useDeleteSecretAction(
  targetKey: string | null,
  onDeleted: DeleteSecretDialogProps['onDeleted'],
  onClose: () => void
) {
  const wasDeletedRef = React.useRef(false);
  const [deleting, setDeleting] = React.useState(false);
  const [deleteError, setDeleteError] = React.useState<string | null>(null);

  React.useEffect(() => {
    setDeleteError(null);
    if (targetKey) wasDeletedRef.current = false;
  }, [targetKey]);

  const confirmDelete = async () => {
    if (!targetKey) return;
    try {
      setDeleting(true);
      setDeleteError(null);
      await deleteSecret(targetKey);
      wasDeletedRef.current = true;
      await onDeleted(targetKey);
      onClose();
    } catch (err) {
      setDeleteError(extractErrorMessage(err, 'Failed to delete secret.'));
    } finally {
      setDeleting(false);
    }
  };

  return { wasDeletedRef, deleting, deleteError, confirmDelete };
}

/** Gives the focus back after the dialog closed: the row's button, or Add secret once the row is gone. */
function useRestoreFocus(
  open: boolean,
  wasDeletedRef: React.RefObject<boolean>,
  onRestoreFocus: (deleted: boolean) => void
) {
  const wasOpen = React.useRef(open);
  React.useEffect(() => {
    if (wasOpen.current && !open) onRestoreFocus(wasDeletedRef.current ?? false);
    wasOpen.current = open;
  }, [open, wasDeletedRef, onRestoreFocus]);
}

export function DeleteSecretDialog({ targetKey, isPhone, onClose, onDeleted, onRestoreFocus }: DeleteSecretDialogProps) {
  const { wasDeletedRef, deleting, deleteError, confirmDelete } = useDeleteSecretAction(targetKey, onDeleted, onClose);
  useRestoreFocus(Boolean(targetKey), wasDeletedRef, onRestoreFocus);
  // The text stays while the dialog fades out.
  const shownKey = React.useRef(targetKey);
  if (targetKey) shownKey.current = targetKey;
  const handleOpenChange = (open: boolean) => { if (!open && !deleting) onClose(); };
  const size = isPhone ? 'large' : 'medium';
  const server = useAskedServer();

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={Boolean(targetKey)}
      onOpenChange={handleOpenChange}
      title={<ServerTitle server={server} isPhone={isPhone} end="">Delete secret</ServerTitle>}
      footer={
        <>
          <Button autoFocus variant="secondary" size={size} disabled={deleting} onClick={() => handleOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="error" size={size} pending={deleting} pendingLabel="Deleting…" onClick={() => void confirmDelete()}>
            Delete secret
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-2">
        <div className="label-14-mono break-all font-medium">{shownKey.current}</div>
        <p className={cn('text-gray-900', isPhone ? 'copy-16' : 'copy-14')}>
          It will be deleted for good. Runs that use it may fail.
        </p>
      </div>
      {deleteError && <Note tone="red">{deleteError}</Note>}
    </ResponsiveDialog>
  );
}
